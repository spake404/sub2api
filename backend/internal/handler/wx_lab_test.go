package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWxLabBoundary(t *testing.T) {
	l := &WxLab{secret: strings.Repeat("a", 64)}
	api := gin.New()
	api.POST("/worker", l.Worker)
	api.POST("/test/:action", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUserRole), c.GetHeader("Role"))
		uid := int64(1)
		if c.GetHeader("Other") != "" {
			uid = 2
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: uid})
		l.Admin(c)
	})
	send := func(path, role, body string, code int) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		if role == "worker" {
			req.Header.Set("Authorization", "Bearer "+l.secret)
		}
		if role == "other" {
			role = "admin"
			req.Header.Set("Other", "yes")
		}
		req.Header.Set("Role", role)
		api.ServeHTTP(w, req)
		require.Equal(t, code, w.Code, w.Body.String())
	}
	for _, role := range []string{"user", "observer", ""} {
		for _, a := range []string{"status", "start", "pay", "cancel", "repair"} {
			send("/test/"+a, role, "{}", 403)
		}
	}
	send("/worker", "admin", "{}", 404)
	send("/test/start", "admin", `{"face":50}`, 503)
	send("/worker", "worker", `{"online":true}`, 200)
	send("/test/start", "admin", `{"face":51}`, 400)
	send("/test/start", "admin", `{"face":50}`, 200)
	send("/test/status", "other", "{}", 409)
	send("/test/pay", "admin", "{}", 409)
	id := l.state.ID
	send("/worker", "worker", `{"online":true,"id":"`+id+`","face":50,"stage":"pending","scan":"https://example.org"}`, 400)
	send("/worker", "worker", `{"online":true,"id":"`+id+`","face":50,"stage":"pending","scan":"http://192.168.1.8:23456/scan/0123456789abcdef0123456789abcdef"}`, 200)
	send("/test/pay", "admin", `{"id":"`+id+`"}`, 200)
	send("/test/pay", "admin", `{"id":"`+id+`"}`, 409)
	send("/worker", "worker", `{"online":true,"id":"`+id+`","face":50,"stage":"credited","action":"pay"}`, 200)
	send("/test/pay", "admin", `{"id":"`+id+`"}`, 409)
}
