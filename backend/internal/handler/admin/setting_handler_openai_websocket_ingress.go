package admin

import (
	"encoding/json"
	"io"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// GET /api/v1/admin/settings/openai-websocket-ingress
func (h *SettingHandler) GetOpenAIWebSocketIngressSettings(c *gin.Context) {
	enabled, err := h.settingService.GetOpenAIWebSocketIngressEnabled(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"enabled": enabled})
}

// PUT /api/v1/admin/settings/openai-websocket-ingress
func (h *SettingHandler) UpdateOpenAIWebSocketIngressSettings(c *gin.Context) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(c.Request.Body)
	if err := decoder.Decode(&req); err != nil || req.Enabled == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		response.BadRequest(c, "enabled is required and must be a boolean")
		return
	}
	if err := h.settingService.SetOpenAIWebSocketIngressEnabled(c.Request.Context(), *req.Enabled); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"enabled": *req.Enabled})
}
