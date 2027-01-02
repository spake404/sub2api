package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/qqbot"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestQQBotSkillsHandlerAuthAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewQQBotHandler(qqbot.New(nil, qqTestEncryptor{}, true, nil))

	t.Run("rejects non-admin callers with 403 and no-store header", func(t *testing.T) {
		r := gin.New()
		r.GET("/skills", func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUserRole), "user")
			h.ListSkills(c)
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/skills", nil))
		require.Equal(t, http.StatusForbidden, rec.Code)
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	})

	t.Run("rejects unknown JSON fields on GitHub preview and manual create", func(t *testing.T) {
		r := gin.New()
		r.POST("/github/preview", func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUserRole), "admin")
			h.PreviewGitHubSkill(c)
		})
		r.POST("/manual", func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUserRole), "admin")
			h.CreateManualSkill(c)
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/github/preview", bytes.NewBufferString(`{"url":"https://github.com/a/b","extra":true}`))
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

		rec2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPost, "/manual", bytes.NewBufferString(`{"skill_md":"# hi","unknown":1}`))
		r.ServeHTTP(rec2, req2)
		require.Equal(t, http.StatusBadRequest, rec2.Code)
	})
}
