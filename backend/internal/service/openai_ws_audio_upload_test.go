//go:build unit

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIWSAudioUploadTiming(t *testing.T) {
	for _, audioFirst := range []bool{false, true} {
		name := "plain-first"
		if audioFirst {
			name = "audio-first"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			sockets := make(chan *websocket.Conn, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				sockets <- conn
			}))
			defer srv.Close()
			client, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
			require.NoError(t, err)
			defer client.CloseNow()
			conn := <-sockets
			defer conn.CloseNow()
			// Model a long idle gap between frames and 1.234 ms per body read.
			var ticks atomic.Int64
			clock := requesttiming.WithClock(ctx, func() time.Time {
				i := ticks.Add(1) - 1
				return time.Unix(100+i/2, (i%2)*1234000)
			})
			socketCtx := WithOpenAIWSAudio(clock, 4096)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequestWithContext(socketCtx, "GET", "/v1/responses", nil)
			const plain = `{"type":"response.create","input":"hi"}`
			type result struct {
				body    []byte
				arrival time.Time
				ms      float64
				n       int64
				err     error
			}
			first := make(chan result, 1)
			go func() {
				_, body, arrival, ms, n, err := ReadOpenAIWSClientMessageWithUpload(socketCtx, conn, 5*time.Second, websocket.StatusPolicyViolation, "timeout")
				first <- result{body, arrival, ms, n, err}
			}()
			var reader *openAIWSIngressReader
			for i, audio := range []bool{audioFirst, !audioFirst, true, false} {
				if i == 1 {
					reader = openAIWSGetIngressReader(c, conn)
				}
				payload := plain
				wantBytes, wantMs := int64(len(plain)), 1.23
				if audio {
					for _, step := range []struct{ input, ack string }{{audioCreate, "content_part_buffer.created"}, {audioAppend, "content_part_buffer.appended"}, {audioAppend, "content_part_buffer.appended"}} {
						require.NoError(t, client.Write(ctx, websocket.MessageText, []byte(step.input)))
						_, ack, err := client.Read(ctx)
						require.NoError(t, err)
						require.Equal(t, step.ack, gjson.GetBytes(ack, "type").Str)
					}
					payload = audioTurn
					wantBytes = int64(len(audioCreate) + 2*len(audioAppend) + len(audioTurn))
					wantMs = 4.94
				}
				require.NoError(t, client.Write(ctx, websocket.MessageText, []byte(payload)))
				var got result
				if i == 0 {
					got = <-first
				} else {
					if i == 2 {
						adapter := &openAIWSClientFrameConn{conn: conn, reader: reader}
						_, got.body, got.err = adapter.ReadFrame(socketCtx)
					} else {
						_, got.body, got.err = reader.read(socketCtx)
					}
					require.NoError(t, got.err)
					u := reader.lastUpload.Load()
					require.NotNil(t, u)
					got.arrival = u.arrival
					n, ms := OpenAIWSRetryUpload(c, u.arrival)
					require.NotNil(t, n)
					require.NotNil(t, ms)
					got.n, got.ms = *n, *ms
					stale, _ := OpenAIWSRetryUpload(c, u.arrival.Add(-time.Second))
					require.Nil(t, stale)
				}
				require.NoError(t, got.err)
				require.Equal(t, wantBytes, got.n)
				require.Equal(t, wantMs, got.ms)
				require.Equal(t, time.Unix(99+ticks.Load()/2, 1234000), got.arrival)
				if audio {
					require.Contains(t, string(got.body), "data:audio/pcm;base64,AQIBAg==")
					require.NotEqual(t, got.n, int64(len(got.body)))
				} else {
					require.Equal(t, plain, string(got.body))
				}
				FinishOpenAIWSAudioTurn(socketCtx)
			}
		})
	}
}

func TestOpenAIWSAudioUploadFollowsBuffer(t *testing.T) {
	b := &wsAudioBuffers{limit: 4096}
	process := func(body string) wsClientUpload {
		u := wsClientUpload{bytes: int64(len(body)), elapsed: time.Millisecond}
		_, _, err := b.processUpload([]byte(body), 1, &u)
		require.NoError(t, err)
		return u
	}
	other := func(body string) string { return strings.ReplaceAll(body, "demo", "another") }
	process(audioCreate)
	process(other(audioCreate))
	process(audioAppend)
	process(other(audioAppend))
	process(other(audioAppend))
	u := process(`{"type":"response.create","input":"text"}`)
	require.Equal(t, 1.0, u.milliseconds())
	b.limit = 1
	_, _, err := b.processUpload([]byte(audioTurn), 1, &wsClientUpload{})
	require.Error(t, err)
	b.limit = 4096
	u = process(audioTurn)
	require.Equal(t, 3.0, u.milliseconds())
	require.Equal(t, int64(len(audioCreate+audioAppend+audioTurn)), u.bytes)
	u = process(other(audioTurn))
	require.Equal(t, 4.0, u.milliseconds())
	require.Equal(t, int64(len(other(audioCreate+audioAppend+audioAppend+audioTurn))), u.bytes)
}
