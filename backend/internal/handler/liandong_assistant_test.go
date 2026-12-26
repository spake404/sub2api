//go:build unit

package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLiandongAssistantAccess(t *testing.T) {
	key := strings.Repeat("x", 48)
	route := gin.New()
	h := NewCatfkHandler(nil)
	route.POST("/api/v1/liandong-assistant/:action", h.Assistant)
	for _, tc := range []struct {
		env, token, origin, body string
		want                     int
	}{
		{"", "", "", "{}", 404},
		{"tiny", "tiny", "", "{}", 404},
		{key, "invalid", "", "{}", 404},
		{key, key, "https://example.org", "{}", 404},
		{key, key, "", "{", 400},
		{key, key, "", strings.Repeat(" ", 4200) + "{}", 400},
	} {
		t.Setenv("LIANDONG_ASSISTANT_TOKEN", tc.env)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/liandong-assistant/poll", strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		req.Header.Set("Origin", tc.origin)
		route.ServeHTTP(w, req)
		require.Equal(t, tc.want, w.Code)
	}
}
