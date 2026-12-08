package admin

import (
	"encoding/json"
	"io"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// UpdateModelOverview handles PUT /api/v1/admin/settings/model-overview.
func (h *SettingHandler) UpdateModelOverview(c *gin.Context) {
	var req *service.ModelOverviewConfig
	decoder := json.NewDecoder(c.Request.Body)
	if err := decoder.Decode(&req); err != nil || req == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		response.BadRequest(c, "Invalid model overview config")
		return
	}
	cfg, err := h.settingService.UpdateModelOverviewConfig(c.Request.Context(), *req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	middleware.SetAuditAction(c, "settings.model_overview.update")
	response.Success(c, cfg)
}
