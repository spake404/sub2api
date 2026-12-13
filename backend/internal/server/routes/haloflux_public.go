package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterPublicHaloFluxRoutes registers the unauthenticated, IP-rate-limited,
// strictly desensitized real-time HaloFlux telemetry endpoint for /home and /login.
func RegisterPublicHaloFluxRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	limiter *middleware.PanelRateLimiter,
) {
	hf := v1.Group("/public/haloflux")
	if limiter != nil {
		hf.Use(limiter.PublicIP())
	}
	var usageH *handler.UsageHandler
	if h != nil {
		usageH = h.Usage
	}
	hf.GET("/stats", usageH.GetPublicHaloFluxStats)
}
