package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"net/http"
)

func (h *AuthHandler) WebChatSession(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	sid := c.GetString(middleware.ContextKeySessionID)
	if !ok || sid == "" {
		response.Unauthorized(c, "Session required")
		return
	}
	if c.Request.Method == http.MethodPost {
		if err := h.authService.RevokeSessionFamily(c.Request.Context(), sid); err != nil {
			response.InternalError(c, "Session service unavailable")
			return
		}
		c.Status(http.StatusNoContent)
		return
	}
	live, err := h.authService.WebChatSessionActive(c.Request.Context(), subject.UserID, sid)
	if err != nil {
		response.InternalError(c, "Session service unavailable")
		return
	}
	if !live {
		c.JSON(401, gin.H{"code": "TOKEN_REVOKED", "message": "Session ended"})
		return
	}
	c.Header("Cache-Control", "no-store")
	if c.Query("profile") == "1" {
		h.GetCurrentUser(c)
		return
	}
	response.Success(c, gin.H{"id": subject.UserID, "email": c.GetString(middleware.ContextKeyAuthEmail), "role": c.GetString(string(middleware.ContextKeyUserRole))})
}
