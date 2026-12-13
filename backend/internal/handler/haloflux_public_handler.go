package handler

import (
	"context"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// GetPublicHaloFluxStats serves the desensitized real-time telemetry payload
// for the /home and /login HaloFlux HUD.
// GET /api/v1/public/haloflux/stats
func (h *UsageHandler) GetPublicHaloFluxStats(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var svc *service.UsageService
	if h != nil {
		svc = h.usageService
	}
	var ctx context.Context
	if c.Request != nil {
		ctx = c.Request.Context()
	} else {
		ctx = context.Background()
	}
	snap := svc.GetPublicHaloFluxStats(ctx)
	c.JSON(http.StatusOK, snap)
}
