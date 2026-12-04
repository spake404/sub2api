package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestWebCheckinRoutesRequireUserAuth(t *testing.T) {
	router := gin.New()
	RegisterUserRoutes(router.Group("/api/v1"), &handler.Handlers{QQBot: handler.NewQQBotHandler(nil)},
		func(c *gin.Context) { c.Next() }, func(c *gin.Context) { c.Next() }, nil, nil)
	const path = "/api/v1/user/qqbot/checkin"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
			require.Equal(t, http.StatusUnauthorized, recorder.Code)
			require.Contains(t, recorder.Body.String(), "请先登录")
		})
	}
}
