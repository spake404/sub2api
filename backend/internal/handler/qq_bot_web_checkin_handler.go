package handler

import (
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/qqbot"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func (h *QQBotHandler) CheckinStatus(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请先登录")
		return
	}
	status, err := h.bot.WebCheckinStatus(c.Request.Context(), subject.UserID)
	if errors.Is(err, qqbot.ErrWebCheckinAccount) {
		response.BadRequest(c, err.Error())
		return
	}
	if err != nil {
		response.InternalError(c, "读取签到状态失败")
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, status)
}

func (h *QQBotHandler) PerformCheckin(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请先登录")
		return
	}
	result, err := h.bot.PerformWebCheckin(c.Request.Context(), subject.UserID)
	var unavailable *qqbot.WebCheckinUnavailable
	if errors.As(err, &unavailable) || errors.Is(err, qqbot.ErrRewardBudget) || errors.Is(err, qqbot.ErrWebCheckinAccount) {
		response.BadRequest(c, err.Error())
		return
	}
	if err != nil {
		response.InternalError(c, "签到失败，请稍后再试")
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, result)
}
