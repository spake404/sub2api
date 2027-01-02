//go:build unit

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const failoverFixtureBody = `{"model":"fixture","input":"hello"}`

// An upstream rejection without a code, a type or client wording: not a
// request error, not a credential verdict. It may rotate accounts inside the
// group but must never be replayed against another group.
const unclassifiedRejection = `{"error":{"message":"controlled upstream failure"}}`

// A relay can restate the HTTP status without identifying a cause.
const relayUnclassified400 = `{"error":{"code":"bad_response_status_code","message":"openai_error","type":"bad_response_status_code"}}`

func failoverFixtureKey(group int64, count int) *service.APIKey {
	ids := make([]int64, count)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	return &service.APIKey{ID: 7, UserID: 8, GroupID: &group, GroupIDs: ids,
		Group: &service.Group{ID: group, Platform: service.PlatformOpenAI},
		User:  &service.User{ID: 8}}
}

// Neither a late queue error nor an empty handler return can mask the expiry
// of the request. A committed final-group ping needs an SSE error, not new headers.
func TestGroupFailoverHTTPSilenceDeadline(t *testing.T) {
	for _, mode := range []string{"queue", "empty", "heartbeat", "committed_failure"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				path, input := "/v1/responses", `{"model":"fixture","input":"hello","stream":true}`
				if mode == "committed_failure" {
					path, input = "/v1/chat/completions", `{"model":"fixture","messages":[{"role":"user","content":"hi"}],"stream":true}`
				}
				attempts := 0
				router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					attempts++
					ctx := r.Context()
					state := service.APIKeyGroupFailoverFromContext(ctx)
					key := failoverFixtureKey(int64(attempts), 2)
					require.True(t, state.ActivateForPath(ctx, key, []byte(input), true, r.URL.Path))
					state.Select(key)
					if attempts == 1 {
						time.Sleep(4 * time.Minute)
						require.True(t, state.CapacityMiss(ctx))
						http.Error(w, "discarded", 503)
						return
					}
					if mode == "heartbeat" || mode == "committed_failure" {
						require.True(t, state.BeginHeartbeat())
						w.Header().Set("Content-Type", "text/event-stream")
						_, _ = io.WriteString(w, ": ping\n\n")
						w.(http.Flusher).Flush()
					}
					select {
					case <-ctx.Done():
					case <-time.After(361 * time.Second):
						t.Fatal("second group exceeded the shared silence budget")
					}
					if mode == "queue" {
						w.Header().Set("Content-Length", "4")
						http.Error(w, "late", http.StatusTooManyRequests)
						w.(http.Flusher).Flush()
					}
					if mode == "committed_failure" {
						_, _ = io.WriteString(w, "event: error\ndata: late\n\n")
					}
				})
				start := time.Now()
				rec := httptest.NewRecorder()
				req := httptest.NewRequest("POST", path, strings.NewReader(input))
				groupFailoverHandler(router).ServeHTTP(rec, req)
				require.Equal(t, 600*time.Second, time.Since(start))
				require.NoError(t, req.Context().Err())
				require.Equal(t, 2, attempts)
				body := rec.Body.String()
				require.NotContains(t, body, "discarded")
				require.NotContains(t, body, "late")
				require.Contains(t, body, "group_failover_silence_timeout")
				if mode == "heartbeat" || mode == "committed_failure" {
					require.Equal(t, 200, rec.Code)
					require.True(t, strings.HasPrefix(body, ": ping\n\n"))
					require.Equal(t, 1, strings.Count(body, "event: "))
					if mode == "heartbeat" {
						require.Contains(t, body, "event: response.failed\n")
						require.Contains(t, body, `"sequence_number":0`)
					} else {
						require.Contains(t, body, "event: error\n")
					}
				} else {
					require.Equal(t, 504, rec.Code)
					require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
					require.Empty(t, rec.Header().Get("Content-Length"))
				}
			})
		})
	}
}

func TestGroupFailoverHTTPFreshAttemptsAndReleaseOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	var events []string
	attempts := 0
	router.Use(func(c *gin.Context) {
		attempts++
		n := attempts
		_, exists := c.Get("attempt-only")
		require.False(t, exists, "Gin state must not leak between attempts")
		require.Empty(t, c.GetHeader("X-Attempt-Only"))
		c.Set("attempt-only", true)
		c.Request.Header.Set("X-Attempt-Only", "mutated")
		events = append(events, fmt.Sprintf("auth%d", n))
		defer func() { events = append(events, fmt.Sprintf("release%d", n)) }()
		c.Next()
	})
	router.POST("/v1/responses", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		require.Equal(t, failoverFixtureBody, string(body))
		state := service.APIKeyGroupFailoverFromContext(c.Request.Context())
		key := failoverFixtureKey(int64(attempts), 2)
		require.True(t, state.Activate(key, body, true))
		state.Select(key)
		if attempts == 1 {
			require.True(t, state.CapacityMiss(c.Request.Context()))
			c.Header("X-Abandoned", "must-not-leak")
			c.JSON(503, gin.H{"error": "local capacity"})
			return
		}
		require.True(t, state.Excludes(1))
		state.Close()
		c.JSON(200, gin.H{"result": "served"})
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(failoverFixtureBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	groupFailoverHandler(router).ServeHTTP(rec, req)
	require.Equal(t, 200, rec.Code)
	require.JSONEq(t, `{"result":"served"}`, rec.Body.String())
	require.Empty(t, rec.Header().Get("X-Abandoned"))
	require.Empty(t, req.Header.Get("X-Attempt-Only"))
	require.Equal(t, []string{"auth1", "release1", "auth2", "release2"}, events)
}

func TestGroupFailoverOnlyExactAliasPaths(t *testing.T) {
	for _, uri := range []string{"/v1/v1/responses", "/responses?", "/responses?a=b", "/%72esponses", "//responses", "/chat/completions"} {
		req := httptest.NewRequest(http.MethodPost, uri, nil)
		req.URL.Path = "/v1/responses"
		groupFailoverHandler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			require.Nil(t, service.APIKeyGroupFailoverFromContext(r.Context()), uri)
		})).ServeHTTP(httptest.NewRecorder(), req)
	}
}

func TestGroupFailoverHTTPNeverRetriesOutputOrUpstreamErrors(t *testing.T) {
	for _, mode := range []string{"502", "503", "flush", "sse", "headers", "empty200"} {
		t.Run(mode, func(t *testing.T) {
			router := gin.New()
			attempts := 0
			router.POST("/v1/responses", func(c *gin.Context) {
				attempts++
				state := service.APIKeyGroupFailoverFromContext(c.Request.Context())
				key := failoverFixtureKey(1, 3)
				require.True(t, state.Activate(key, []byte(failoverFixtureBody), true))
				state.Select(key)
				switch mode {
				case "502", "503":
					state.Close() // the handler closes eligibility before upstream dispatch
					if mode == "502" {
						c.String(502, "upstream")
					} else {
						c.String(503, "upstream")
					}
				case "flush":
					c.Writer.Flush()
				case "sse":
					c.String(200, ": heartbeat\n\n")
					c.Writer.Flush()
				case "headers":
					c.Writer.WriteHeader(204)
					c.Writer.WriteHeaderNow()
				case "empty200":
					c.Writer.WriteHeader(200)
					c.Writer.WriteHeaderNow()
				}
				require.False(t, state.CapacityMiss(c.Request.Context()))
			})
			rec := httptest.NewRecorder()
			groupFailoverHandler(router).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(failoverFixtureBody)))
			require.Equal(t, 1, attempts)
		})
	}
}

func TestGroupFailoverHTTPExhaustionAndCancellationPreserveError(t *testing.T) {
	for _, tc := range []struct {
		name         string
		groups, want int
		cancel       bool
	}{
		{"two_groups", 2, 2, false}, {"all_five", 5, 5, false}, {"all_twenty", 20, 20, false}, {"canceled", 3, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			router := gin.New()
			attempts, released := 0, 0
			router.Use(func(c *gin.Context) { defer func() { released++ }(); c.Next() })
			router.POST("/v1/responses", func(c *gin.Context) {
				attempts++
				state := service.APIKeyGroupFailoverFromContext(c.Request.Context())
				key := failoverFixtureKey(int64(attempts), tc.groups)
				require.True(t, state.Activate(key, []byte(failoverFixtureBody), true))
				state.Select(key)
				require.True(t, state.CapacityMiss(c.Request.Context()))
				c.String(503, "capacity-%d", attempts)
				if tc.cancel {
					cancel()
				}
			})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(failoverFixtureBody)).WithContext(ctx)
			groupFailoverHandler(router).ServeHTTP(rec, req)
			require.Equal(t, tc.want, attempts)
			require.Equal(t, attempts, released)
			require.Equal(t, 503, rec.Code)
			require.Equal(t, fmt.Sprintf("capacity-%d", attempts), rec.Body.String())
		})
	}
}

func TestGroupFailoverHTTPPendingErrorFlushPreserves503(t *testing.T) {
	for _, mode := range []string{"gateway_flush", "closed_flush", "unwrap_flush"} {
		t.Run(mode, func(t *testing.T) {
			router := gin.New()
			attempts := 0
			router.POST("/v1/responses", func(c *gin.Context) {
				attempts++
				state := service.APIKeyGroupFailoverFromContext(c.Request.Context())
				key := failoverFixtureKey(1, 3)
				require.True(t, state.Activate(key, []byte(failoverFixtureBody), true))
				state.Select(key)
				require.True(t, state.CapacityMiss(c.Request.Context()))
				c.Header("X-Local-Capacity", "preserved")
				c.String(503, "local capacity exhausted")
				require.True(t, state.CertifiedMiss())
				switch mode {
				case "gateway_flush":
					require.NoError(t, service.FlushGatewayResponse(c.Writer))
				case "closed_flush":
					state.Close()
					c.Writer.Flush()
				case "unwrap_flush":
					unwrapper, ok := c.Writer.(interface{ Unwrap() http.ResponseWriter })
					require.True(t, ok)
					attempt := unwrapper.Unwrap()
					underlying := attempt.(interface{ Unwrap() http.ResponseWriter }).Unwrap()
					require.NoError(t, http.NewResponseController(underlying).Flush())
				}
				require.False(t, state.CertifiedMiss())
			})
			rec := httptest.NewRecorder()
			groupFailoverHandler(router).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(failoverFixtureBody)))
			require.Equal(t, 1, attempts)
			require.Equal(t, 503, rec.Code)
			require.Equal(t, "local capacity exhausted", rec.Body.String())
			require.Equal(t, "preserved", rec.Header().Get("X-Local-Capacity"))
			require.True(t, rec.Flushed)
		})
	}
}

func TestGroupFailoverHTTPRecoveredCleanupPanicIsTerminal(t *testing.T) {
	for _, failure := range []any{"fixture cleanup failure", &net.OpError{Op: "write", Err: &os.SyscallError{Syscall: "write", Err: errors.New("broken pipe")}}} {
		t.Run(fmt.Sprint(failure), func(t *testing.T) {
			router := gin.New()
			router.Use(middleware.Recovery())
			attempts := 0
			router.Use(func(c *gin.Context) {
				attempts++
				c.Next()
				panic(failure)
			})
			router.POST("/v1/responses", func(c *gin.Context) {
				state := service.APIKeyGroupFailoverFromContext(c.Request.Context())
				require.True(t, state.Activate(failoverFixtureKey(int64(attempts), 3), []byte(failoverFixtureBody), true))
				state.Select(failoverFixtureKey(int64(attempts), 3))
				require.True(t, state.CapacityMiss(c.Request.Context()))
				c.String(503, "local capacity")
			})
			rec := httptest.NewRecorder()
			groupFailoverHandler(router).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(failoverFixtureBody)))
			require.Equal(t, 1, attempts, "a recovered middleware/cleanup panic must never authorize replay")
			require.Equal(t, 503, rec.Code)
		})
	}
}

func TestGroupFailoverHTTPTargetPolicyDenialIsTerminal(t *testing.T) {
	router := gin.New()
	attempts, forwarded := 0, 0
	router.Use(func(c *gin.Context) {
		attempts++
		if attempts == 2 {
			c.AbortWithStatusJSON(403, gin.H{"error": "target policy"})
			return
		}
		c.Next()
	})
	router.POST("/v1/responses", func(c *gin.Context) {
		state := service.APIKeyGroupFailoverFromContext(c.Request.Context())
		key := failoverFixtureKey(1, 3)
		require.True(t, state.Activate(key, []byte(failoverFixtureBody), true))
		state.Select(key)
		if state.CapacityMiss(c.Request.Context()) {
			c.String(503, "capacity")
			return
		}
		forwarded++
	})
	rec := httptest.NewRecorder()
	groupFailoverHandler(router).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/responses", strings.NewReader(failoverFixtureBody)))
	require.Equal(t, 2, attempts)
	require.Zero(t, forwarded)
	require.Equal(t, 403, rec.Code)
	require.JSONEq(t, `{"error":"target policy"}`, rec.Body.String())
}
