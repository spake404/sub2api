//go:build unit

package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLiandongAdminPilotBoundary(t *testing.T) {
	t.Setenv("LIANDONG_ASSISTANT_TOKEN", "")
	t.Setenv("LIANDONG_ADMIN_TEST", "false")
	h := NewCatfkHandler(nil)
	api := gin.New()
	api.POST("/liandong/:action", func(c *gin.Context) {
		if c.GetHeader("Role") != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 17})
		}
		c.Set(string(middleware.ContextKeyUserRole), c.GetHeader("Role"))
		h.Liandong(c)
	})
	call := func(role, action string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/liandong/"+action, strings.NewReader("{}"))
		req.Header.Set("Role", role)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return w
	}
	for _, action := range []string{"readiness", "order", "check", "cancel", "products", "probe"} {
		require.Equal(t, 401, call("", action).Code)
	}
	for _, role := range []string{"user", "observer"} {
		require.Equal(t, 403, call(role, "probe").Code)
		require.Equal(t, 200, call(role, "readiness").Code)
		require.Equal(t, 200, call(role, "products").Code)
	}
	r := call("admin", "readiness")
	require.Equal(t, 200, r.Code)
	require.Contains(t, r.Body.String(), "unpaired")
	require.Equal(t, 200, call("admin", "products").Code)
}
