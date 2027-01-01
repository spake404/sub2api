package handler

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type MCMarketHandler struct{ Service *service.MCMarketService }

func mcFailure(c *gin.Context, status int, code, message string, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	details["error_code"] = code
	c.AbortWithStatusJSON(status, gin.H{"code": status, "message": message, "data": details})
}

func mcReply(c *gin.Context, data any, err error) {
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "message": "ok", "data": data})
		return
	}
	var e *service.MCMarketError
	switch {
	case errors.As(err, &e):
		mcFailure(c, e.Status, e.Code, e.Message, e.Details)
	case errors.Is(err, sql.ErrNoRows):
		mcFailure(c, 404, "ORDER_NOT_FOUND", "订单不存在", nil)
	default:
		_ = c.Error(err)
		mcFailure(c, 500, "MARKET_INTERNAL_ERROR", "模型交易处理失败", nil)
	}
}

func MCMarketInternalAuth(secret string) gin.HandlerFunc {
	secret = strings.TrimSpace(secret)
	expected := sha256.Sum256([]byte(secret))
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if secret == "" {
			mcFailure(c, 503, "MARKET_UNAVAILABLE", "未配置模型交易内部密钥", nil)
			return
		}
		key := c.GetHeader("X-MC-Market-Secret")
		// 仅作者资料接口兼容 v16.2 契约头，其他路由继续使用原密钥头。
		if strings.HasSuffix(c.FullPath(), "/mc-market/author-profiles") {
			if internal := c.GetHeader("X-MC-Market-Internal-Secret"); internal != "" {
				key = internal
			}
		}
		supplied := sha256.Sum256([]byte(key))
		if subtle.ConstantTimeCompare(expected[:], supplied[:]) != 1 {
			mcFailure(c, 401, "INVALID_MARKET_SECRET", "内部认证失败", nil)
			return
		}
		c.Next()
	}
}

func mcID(c *gin.Context, value string) int64 {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		mcFailure(c, 400, "INVALID_ID", "编号必须为正整数", nil)
		return 0
	}
	return id
}
func mcSubject(c *gin.Context) int64 {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID < 1 {
		mcFailure(c, 401, "AUTH_REQUIRED", "请先登录", nil)
		return 0
	}
	return subject.UserID
}
func mcFilter(c *gin.Context) service.MCOrderFilter {
	page, size := response.ParsePagination(c)
	return service.MCOrderFilter{Page: page, PageSize: size, Role: c.Query("role"), WorkID: c.Query("work_id"), Status: c.Query("status")}
}

func mcBind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(v); err != nil {
		mcFailure(c, 400, "INVALID_REQUEST", "请求正文无效", nil)
		return false
	}
	return true
}

func (h *MCMarketHandler) Settle(c *gin.Context) {
	var r service.MCSettlement
	if !mcBind(c, &r) {
		return
	}
	res, err := h.Service.Settle(c.Request.Context(), r)
	mcReply(c, res, err)
}

func (h *MCMarketHandler) AuthorProfiles(c *gin.Context) {
	values := c.QueryArray("user_ids")
	if len(values) != 1 {
		mcFailure(c, http.StatusBadRequest, "INVALID_USER_IDS", "请提供一组作者编号", nil)
		return
	}
	var ids []int64
	for part := range strings.SplitSeq(values[0], ",") {
		part = strings.TrimSpace(part)
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || strings.HasPrefix(part, "+") {
			mcFailure(c, http.StatusBadRequest, "INVALID_USER_IDS", "作者编号格式无效", nil)
			return
		}
		ids = append(ids, id)
	}
	profiles, err := h.Service.GetAuthorProfiles(c.Request.Context(), ids)
	if err != nil {
		mcReply(c, nil, err)
		return
	}
	response.Success(c, gin.H{"profiles": profiles})
}

func (h *MCMarketHandler) Lookup(c *gin.Context) {
	key := c.Query("idempotency_key")
	var buyer int64
	if key == "" {
		buyer = mcID(c, c.Query("buyer_user_id"))
		if buyer == 0 {
			return
		}
	}
	o, err := h.Service.Lookup(c.Request.Context(), key, buyer, c.Query("work_id"))
	mcReply(c, gin.H{"order": o}, err)
}

func (h *MCMarketHandler) Entitlements(c *gin.Context) {
	uid := mcID(c, c.Param("user_id"))
	if uid == 0 {
		return
	}
	entries, err := h.Service.Entitlements(c.Request.Context(), uid)
	mcReply(c, gin.H{"entitlements": entries}, err)
}

func (h *MCMarketHandler) Wallet(c *gin.Context) {
	uid := mcID(c, c.Param("user_id"))
	if uid == 0 {
		return
	}
	w, err := h.Service.WalletEligibility(c.Request.Context(), uid)
	mcReply(c, w, err)
}

func (h *MCMarketHandler) Summary(c *gin.Context) {
	var uid int64
	if c.Param("user_id") != "" {
		uid = mcID(c, c.Param("user_id"))
	} else {
		uid = mcSubject(c)
	}
	if uid == 0 {
		return
	}
	res, err := h.Service.GetCreatorSummary(c.Request.Context(), uid, mcFilter(c))
	mcReply(c, res, err)
}

func (h *MCMarketHandler) UserOrders(creator bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := mcSubject(c)
		if uid == 0 {
			return
		}
		res, err := h.Service.Orders(c.Request.Context(), mcFilter(c), uid, creator)
		mcReply(c, res, err)
	}
}

func (h *MCMarketHandler) AdminOrders(c *gin.Context) {
	f := mcFilter(c)
	f.Query = c.Query("q")
	for name, dst := range map[string]*int64{"seller_id": &f.SellerID, "buyer_id": &f.BuyerID, "root_author_id": &f.RootID} {
		if v := c.Query(name); v != "" {
			*dst = mcID(c, v)
			if *dst == 0 {
				return
			}
		}
	}
	res, err := h.Service.Orders(c.Request.Context(), f, 0, false)
	mcReply(c, res, err)
}

func (h *MCMarketHandler) Refund(internal bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var r service.MCRefund
		id := mcID(c, c.Param("id"))
		if id == 0 || !mcBind(c, &r) {
			return
		}
		if !internal {
			r.ActorUserID = mcSubject(c)
			if r.ActorUserID == 0 {
				return
			}
		}
		res, err := h.Service.RefundOrder(c.Request.Context(), id, r)
		mcReply(c, res, err)
	}
}

func (h *MCMarketHandler) Reconciliation(c *gin.Context) {
	uid := mcID(c, c.Param("user_id"))
	if uid == 0 {
		return
	}
	res, err := h.Service.GetUserReconciliation(c.Request.Context(), uid, mcFilter(c))
	mcReply(c, res, err)
}

// MyWallet 只接受认证主体，不复用内部接口传入的用户编号。
func (h *MCMarketHandler) MyWallet(c *gin.Context) {
	uid := mcSubject(c)
	if uid == 0 {
		return
	}
	c.Header("Cache-Control", "no-store")
	w, err := h.Service.WalletEligibility(c.Request.Context(), uid)
	mcReply(c, w, err)
}
