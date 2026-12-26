package handler

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Separate, opt-in machine credential. Browser cookies and panel tokens do
// not grant worker access. This route is independent of the new-order gate
// so an already dispatched sale can finish after checkout is switched off.
func (h *CatfkHandler) Assistant(c *gin.Context) {
	key := os.Getenv("LIANDONG_ASSISTANT_TOKEN")
	auth := c.GetHeader("Authorization")
	if len(key) < 40 || strings.TrimSpace(key) != key || c.GetHeader("Origin") != "" || subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+key)) != 1 {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	switch c.Param("action") {
	case "poll":
		var beat service.LiandongHeartbeat
		if c.ShouldBindJSON(&beat) != nil || len(beat.Faces) > 9 || len(beat.Prices) > 9 {
			c.AbortWithStatus(400)
			return
		}
		task, err := h.shop.AssistantPoll(c.Request.Context(), beat)
		if err != nil {
			c.AbortWithStatus(503)
			return
		}
		c.JSON(200, gin.H{"task": task, "targets": h.shop.AssistantTargets(c.Request.Context())})
	case "report":
		var r service.LiandongReceipt
		if c.ShouldBindJSON(&r) != nil {
			c.AbortWithStatus(400)
			return
		}
		if err := h.shop.AssistantReport(c.Request.Context(), r); err != nil {
			c.AbortWithStatus(409)
			return
		}
		c.JSON(200, gin.H{"accepted": true})
	default:
		c.AbortWithStatus(404)
	}
}
