package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/qqbot"
	"github.com/gin-gonic/gin"
)

const maxSkillUploadBytes = 5 << 20

func (h *QQBotHandler) ListSkills(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	items, err := h.bot.ListSkills(c.Request.Context())
	if err != nil {
		response.InternalError(c, "读取 Skill 列表失败")
		return
	}
	response.Success(c, gin.H{"items": items})
}

func (h *QQBotHandler) GetSkill(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	item, err := h.bot.GetSkill(c.Request.Context(), c.Param("id"))
	if errors.Is(err, qqbot.ErrSkillNotFound) {
		response.NotFound(c, err.Error())
		return
	}
	if err != nil {
		response.InternalError(c, "读取 Skill 详情失败")
		return
	}
	response.Success(c, item)
}

func (h *QQBotHandler) PreviewGitHubSkill(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var req qqbot.SkillGitHubPreviewRequest
	if !decodeStrictJSON(c.Request.Body, &req) || strings.TrimSpace(req.URL) == "" {
		response.BadRequest(c, "请提供有效的 GitHub 仓库地址")
		return
	}
	preview, err := h.bot.PreviewGitHubSkill(c.Request.Context(), req.URL)
	if err != nil {
		writeSkillError(c, err, "解析 GitHub Skill 失败")
		return
	}
	response.Success(c, preview)
}

func (h *QQBotHandler) ConfirmGitHubSkill(c *gin.Context) {
	h.confirmSkillImport(c, "github")
}

func (h *QQBotHandler) PreviewZipSkill(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSkillUploadBytes+(64<<10))
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请上传有效的 ZIP 压缩包")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxSkillUploadBytes+1))
	if err != nil || len(data) > maxSkillUploadBytes {
		response.BadRequest(c, "ZIP 压缩包不能超过 5 MB")
		return
	}
	name := ""
	if header != nil {
		name = header.Filename
	}
	preview, err := h.bot.PreviewZipSkill(c.Request.Context(), name, data)
	if err != nil {
		writeSkillError(c, err, "解析 ZIP Skill 失败")
		return
	}
	response.Success(c, preview)
}

func (h *QQBotHandler) ConfirmZipSkill(c *gin.Context) {
	h.confirmSkillImport(c, "zip")
}

func (h *QQBotHandler) confirmSkillImport(c *gin.Context, sourceType string) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var req qqbot.SkillInstallOptions
	if !decodeStrictJSON(c.Request.Body, &req) {
		response.BadRequest(c, "安装参数格式不正确")
		return
	}
	skill, err := h.bot.ConfirmSkillImport(c.Request.Context(), sourceType, req)
	if err != nil {
		writeSkillError(c, err, "安装 Skill 失败")
		return
	}
	response.Success(c, skill)
}

func (h *QQBotHandler) CreateManualSkill(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	var req qqbot.SkillManualCreateRequest
	if !decodeStrictJSON(c.Request.Body, &req) {
		response.BadRequest(c, "手动创建参数格式不正确")
		return
	}
	skill, err := h.bot.CreateManualSkill(c.Request.Context(), req)
	if err != nil {
		writeSkillError(c, err, "创建 Skill 失败")
		return
	}
	response.Success(c, skill)
}

func (h *QQBotHandler) UpdateSkill(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var req qqbot.SkillUpdateRequest
	if !decodeStrictJSON(c.Request.Body, &req) {
		response.BadRequest(c, "Skill 更新参数格式不正确")
		return
	}
	skill, err := h.bot.UpdateSkill(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		writeSkillError(c, err, "更新 Skill 失败")
		return
	}
	response.Success(c, skill)
}

func (h *QQBotHandler) SyncSkill(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	res, err := h.bot.SyncSkill(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeSkillError(c, err, "同步 Skill 失败")
		return
	}
	response.Success(c, res)
}

func (h *QQBotHandler) DeleteSkill(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !requireQQBotAdmin(c) {
		return
	}
	err := h.bot.DeleteSkill(c.Request.Context(), c.Param("id"))
	if errors.Is(err, qqbot.ErrSkillNotFound) {
		response.NotFound(c, err.Error())
		return
	}
	if err != nil {
		response.InternalError(c, "卸载 Skill 失败")
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func writeSkillError(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, qqbot.ErrSkillNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, qqbot.ErrSkillConflict):
		response.Error(c, http.StatusConflict, err.Error())
	case errors.Is(err, qqbot.ErrSkillInvalid):
		response.BadRequest(c, err.Error())
	default:
		response.InternalError(c, fallback)
	}
}

func decodeStrictJSON(body io.Reader, dst any) bool {
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	var extra any
	return dec.Decode(dst) == nil && dec.Decode(&extra) == io.EOF
}
