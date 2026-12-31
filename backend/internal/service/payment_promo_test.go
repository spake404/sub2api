package service

import (
	"context"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

func TestPaymentOrderPaidPrincipalCNY(t *testing.T) {
	for _, test := range []struct {
		provider, currency string
		paid, fee          float64
		snapshot           any
		want               float64
	}{
		{"easypay", "", 45, 0, nil, 45},
		{"easypay", "CNY", 46.35, 3, nil, 45},
		{"easypay", "CNY", 46.36, 3, 45.0, 45},
		{"liandong", "CNY", 46.35, 3, nil, 45},
		{"liandong", "CNY", 45, 0, "45.00", 45},
		{"bepusdt", "CNY", 1000, 0, nil, 1000},
		{"bepusdt", "USDT", 138, 0, nil, 0},
		{"bepusdt", "USD", 138, 0, nil, 0},
		{"bepusdt", "USD", 138, 0, "1000.00", 1000},
		{"bepusdt", "unknown", 138, 0, nil, 0},
	} {
		o := &dbent.PaymentOrder{Amount: 1200, BonusAmount: 200, OrderType: payment.OrderTypeBalance, PayAmount: test.paid, FeeRate: test.fee, ProviderSnapshot: map[string]any{"currency": test.currency, "provider_key": test.provider}}
		if test.snapshot != nil {
			o.ProviderSnapshot["paid_principal_cny"] = test.snapshot
		}
		require.Equal(t, test.want, PaymentOrderPaidPrincipalCNY(o), "%+v", test)
		o.OrderType = payment.OrderTypeSubscription
		require.Zero(t, PaymentOrderPaidPrincipalCNY(o))
	}
}

func TestRechargeBonusPromoWindow(t *testing.T) {
	ctx := context.Background()
	start, end := "2027-01-01T00:00:00+08:00", "2027-01-02T00:00:00+08:00"
	repo := &paymentConfigSettingRepoStub{values: map[string]string{SettingBalanceRechargeMult: "1", SettingRechargeBonusTiers: `[{"min_amount":50,"bonus_percent":12},{"min_amount":1000,"bonus_percent":20}]`}}
	svc := &PaymentConfigService{settingRepo: repo}
	require.NoError(t, svc.UpdatePaymentConfig(ctx, UpdatePaymentConfigRequest{RechargeBonusStartsAt: &start, RechargeBonusEndsAt: &end}))
	cfg, e := svc.GetPaymentConfig(ctx)
	require.NoError(t, e)
	ld := &CatfkService{settings: &SettingService{settingRepo: repo}}
	begin, _ := time.Parse(time.RFC3339, start)
	cutoff, _ := time.Parse(time.RFC3339, end)
	pool := &dbent.LotteryPool{GrantEnabled: true, GrantStartsAt: &begin, GrantEndsAt: &cutoff}
	for _, conf := range []*PaymentConfig{cfg, ld.liandongPaymentConfig(ctx, 0)} {
		require.Equal(t, start, conf.RechargeBonusStartsAt)
		require.Equal(t, end, conf.RechargeBonusEndsAt)
		for _, at := range []time.Time{begin.Add(-time.Nanosecond), cutoff, cutoff.Add(time.Second)} {
			require.False(t, poolGrantWindowActive(pool, at))
			require.Equal(t, rechargeBonusQuote{PayBase: 50, Credited: 50}, quoteRechargeBonusAt(conf, 50, "CNY", at))
		}
		for _, at := range []time.Time{begin, cutoff.Add(-time.Nanosecond)} {
			require.True(t, poolGrantWindowActive(pool, at))
			require.Equal(t, rechargeBonusQuote{PayBase: 50, Credited: 56, Bonus: 6, Percent: 12}, quoteRechargeBonusAt(conf, 50, "CNY", at))
			require.Equal(t, 1200.0, quoteRechargeBonusAt(conf, 1000, "CNY", at).Credited)
		}
	}
	pool.GrantEnabled = false
	require.False(t, poolGrantWindowActive(pool, begin))
	for _, bad := range []string{" ", "bad", "2027-01-01T00:00:00", "2027-01-01T00:00:00+24:00", "2027-01-01T0:00:00Z", end} {
		require.Error(t, svc.UpdatePaymentConfig(ctx, UpdatePaymentConfigRequest{RechargeBonusStartsAt: &bad}))
		cfg.RechargeBonusStartsAt = bad
		require.False(t, cfg.IsRechargeBonusActiveAt(begin))
	}
	empty := ""
	require.NoError(t, svc.UpdatePaymentConfig(ctx, UpdatePaymentConfigRequest{RechargeBonusStartsAt: &empty}))
	require.Equal(t, end, repo.values[SettingRechargeBonusEndsAt])
	require.Empty(t, repo.values[SettingRechargeBonusStartsAt])
	repo.values[SettingRechargeBonusEndsAt] = "invalid"
	q, e := ld.quoteLiandongOrder(ctx, 1, 50, 5150, 3, 0)
	require.NoError(t, e)
	require.Equal(t, 50.0, q.principalCNY)
	require.Zero(t, q.bonusCents)
	repo.values[SettingRechargeBonusEndsAt] = ""
	q, e = ld.quoteLiandongOrder(ctx, 1, 50, 5150, 3, 0)
	require.NoError(t, e)
	require.Equal(t, 50.0, q.principalCNY)
	require.Equal(t, 600, q.bonusCents)
}

func TestRechargeBonusLiandongTargetsWindow(t *testing.T) {
	repo := &paymentConfigSettingRepoStub{values: map[string]string{SettingBalanceRechargeMult: "1", SettingRechargeBonusMode: "discount", SettingRechargeBonusTiers: `[{"min_amount":50,"bonus_percent":12}]`}}
	ld := &CatfkService{settings: &SettingService{settingRepo: repo}}
	ctx := t.Context()
	require.Equal(t, 4400, ld.AssistantTargets(ctx)["ube62u"])
	repo.values[SettingRechargeBonusStartsAt] = time.Now().Add(time.Hour).Format(time.RFC3339)
	require.Equal(t, 5000, ld.AssistantTargets(ctx)["ube62u"])
	repo.values[SettingRechargeBonusStartsAt] = ""
	repo.values[SettingRechargeBonusEndsAt] = time.Now().Add(-time.Hour).Format(time.RFC3339)
	require.Equal(t, 5000, ld.AssistantTargets(ctx)["ube62u"])
}
