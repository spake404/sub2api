//go:build unit

package requesttiming

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type delayedChunkReader struct {
	chunks [][]byte
	index  int
	step   func()
}

func (r *delayedChunkReader) Read(p []byte) (int, error) {
	if r.step != nil {
		r.step()
	}
	if r.index >= len(r.chunks) {
		return 0, io.EOF
	}
	n := copy(p, r.chunks[r.index])
	r.index++
	return n, nil
}

func TestMeterRequestBody_MeasuresBytesAndUploadDurationIdempotently(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	reader := &delayedChunkReader{
		chunks: [][]byte{[]byte(`{"model":"gpt-5",`), []byte(`"input":"hello"}`)},
		step: func() {
			now = now.Add(15 * time.Millisecond)
		},
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", io.NopCloser(reader))
	req = req.WithContext(WithClock(req.Context(), func() time.Time { return now }))

	MeterRequestBody(req)
	// Second call must not double-wrap.
	MeterRequestBody(req)

	raw, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	require.Len(t, raw, 33)

	obs, ok := ObserveInboundBody(req.Context())
	require.True(t, ok)
	require.Equal(t, int64(33), obs.Bytes)
	// 3 Read calls (chunk1, chunk2, EOF), each advancing fake clock by 15ms.
	require.Equal(t, 45.0, obs.ReadMs)
}

func TestMeterRequestBody_SkipsGETAndHandlesEmptyPOST(t *testing.T) {
	getReq := httptest.NewRequest(http.MethodGet, "/v1/responses", strings.NewReader(""))
	MeterRequestBody(getReq)
	_, ok := ObserveInboundBody(getReq.Context())
	require.False(t, ok)

	emptyPost := httptest.NewRequest(http.MethodPost, "/v1/responses", http.NoBody)
	MeterRequestBody(emptyPost)
	obs, ok := ObserveInboundBody(emptyPost.Context())
	require.True(t, ok)
	require.Equal(t, int64(0), obs.Bytes)
	require.Equal(t, 0.0, obs.ReadMs)
}
