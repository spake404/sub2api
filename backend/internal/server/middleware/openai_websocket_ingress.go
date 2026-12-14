package middleware

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// OpenAIWebSocketIngress runs after key authentication but before pod routing
// and the 101 upgrade. Codex can retry over HTTP on a handshake 426 without
// uploading a response.create frame or waiting for the first-message timeout.
func OpenAIWebSocketIngress(settings *service.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isResponsesWebSocketRoute(c) || !isWebSocketUpgradeRequest(c) ||
			settings == nil || settings.IsOpenAIWebSocketIngressEnabled(c.Request.Context()) {
			c.Next()
			return
		}

		service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.Header("Cache-Control", "no-store")
		c.AbortWithStatusJSON(http.StatusUpgradeRequired, gin.H{
			"error": gin.H{
				"type":    "invalid_request_error",
				"code":    "openai_websocket_ingress_disabled",
				"message": "Responses WebSocket is disabled. Use HTTP POST /v1/responses instead.",
			},
		})
	}
}
