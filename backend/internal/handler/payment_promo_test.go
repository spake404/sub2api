package handler

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestCheckoutRechargeBonusPromoWindow(t *testing.T) {
	cfg := &service.PaymentConfig{RechargeBonusStartsAt: "2027-01-01T00:00:00+08:00", RechargeBonusEndsAt: "2027-01-02T00:00:00+08:00", RechargeBonusTiers: []service.RechargeBonusTier{{MinAmount: 50, BonusPercent: 12}}, RechargeBonusNotice: "元旦加赠"}
	start, _ := time.Parse(time.RFC3339, cfg.RechargeBonusStartsAt)
	end, _ := time.Parse(time.RFC3339, cfg.RechargeBonusEndsAt)
	for _, at := range []time.Time{start.Add(-time.Nanosecond), end} {
		tiers, notice := checkoutRechargeBonus(cfg, at)
		require.Equal(t, []service.RechargeBonusTier{}, tiers)
		require.Empty(t, notice)
	}
	tiers, notice := checkoutRechargeBonus(cfg, start)
	require.Len(t, tiers, 1)
	require.Equal(t, "元旦加赠", notice)
}

func TestCheckoutRechargeBonusHTTP(t *testing.T) {
	db, err := sql.Open("sqlite", "file:promo_checkout?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	require.NoError(t, err)
	defer db.Close()
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	defer client.Close()
	repo := &staticHandlerSettingRepo{values: map[string]string{service.SettingRechargeBonusTiers: `[{"min_amount":50,"bonus_percent":12}]`, service.SettingRechargeBonusNotice: "元旦加赠"}}
	cfg := service.NewPaymentConfigService(client, repo, nil)
	handler := NewPaymentHandler(nil, cfg)
	router := gin.New()
	router.GET("/api/v1/payment/checkout-info", handler.GetCheckoutInfo)
	for _, offset := range []time.Duration{time.Hour, -time.Hour, 0} {
		repo.values[service.SettingRechargeBonusStartsAt] = ""
		repo.values[service.SettingRechargeBonusEndsAt] = ""
		if offset > 0 {
			repo.values[service.SettingRechargeBonusStartsAt] = time.Now().Add(offset).Format(time.RFC3339)
		}
		if offset < 0 {
			repo.values[service.SettingRechargeBonusEndsAt] = time.Now().Add(offset).Format(time.RFC3339)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/payment/checkout-info", nil))
		require.Equal(t, 200, w.Code)
		var body struct {
			Data checkoutInfoResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		if offset == 0 {
			require.Len(t, body.Data.RechargeBonusTiers, 1)
			require.Equal(t, "元旦加赠", body.Data.RechargeBonusNotice)
		} else {
			require.Contains(t, w.Body.String(), `"recharge_bonus_tiers":[]`)
			require.Contains(t, w.Body.String(), `"recharge_bonus_notice":""`)
		}
	}
}
