package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func RegisterMCMarketInternal(v1 *gin.RouterGroup, h *handler.MCMarketHandler, secret string) {
	m := v1.Group("/internal/mc-market", handler.MCMarketInternalAuth(secret))
	m.GET("/author-profiles", h.AuthorProfiles)
	m.POST("/settle", h.Settle)
	m.GET("/orders/lookup", h.Lookup)
	m.GET("/buyer/:user_id/entitlements", h.Entitlements)
	m.GET("/buyer/:user_id/wallet-eligibility", h.Wallet)
	m.GET("/creator/:user_id/summary", h.Summary)
	m.GET("/admin/orders", h.AdminOrders)
	m.POST("/admin/orders/:id/refund", h.Refund(true))
	m.GET("/admin/reconciliation/:user_id", h.Reconciliation)
}
