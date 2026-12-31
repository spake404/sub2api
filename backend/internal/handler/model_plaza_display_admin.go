package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *ModelPlazaHandler) AdminGetDisplay(c *gin.Context) {
	cfg, err := h.settingService.GetModelPlazaDisplay(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *ModelPlazaHandler) AdminUpdateDisplay(c *gin.Context) {
	var cfg service.ModelPlazaDisplayConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.BadRequest(c, "invalid model plaza display payload")
		return
	}
	if err := h.settingService.UpdateModelPlazaDisplay(c.Request.Context(), cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}
