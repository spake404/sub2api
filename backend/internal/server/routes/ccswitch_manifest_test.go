package routes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type ccTransport func(*http.Request) (*http.Response, error)

func (f ccTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCCSwitchManifest(t *testing.T) {
	const valid = `{"version":"8.7.6","tag":"v8.7.6","pubDate":"2026-01-01T00:00:00Z","files":[{"name":"CC-Switch-v8.7.6-Windows.msi","size":42,"url":"https://dl.ccswitch.io/v8.7.6/CC-Switch-v8.7.6-Windows.msi"}]}`
	for _, tc := range []struct {
		name, body   string
		status, want int
	}{
		{"valid", valid, 200, 200},
		{"host", strings.Replace(valid, ".io/", ".io.invalid/", 1), 200, 502},
		{"path", strings.Replace(valid, ".io/", ".io/../", 1), 200, 502},
		{"extension", strings.ReplaceAll(valid, ".msi", ".exe"), 200, 502},
		{"oversize", valid + strings.Repeat(" ", 128<<10), 200, 502},
		{"redirect", valid, 302, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			handler := newCCSwitchManifestHandler(ccTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.String() != ccOrigin+"manifest.json" || req.Method != "GET" || req.Header.Get("Authorization")+req.Header.Get("Cookie") != "" {
					t.Fatal("unexpected outbound request")
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			}))
			for range 2 {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest("GET", "/?url=ignored", nil)
				c.Request.Header.Set("Authorization", "fixture")
				c.Request.Header.Set("Cookie", "fixture")
				handler(c)
				c.Writer.WriteHeaderNow()
				if w.Code != tc.want || (w.Code == 200 && !strings.Contains(w.Body.String(), `"Windows.msi":42`)) || strings.Contains(w.Body.String(), "https:") {
					t.Fatalf("%d %s", w.Code, w.Body)
				}
			}
			if calls != 1 {
				t.Fatalf("upstream calls: %d", calls)
			}
		})
	}
}
