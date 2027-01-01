//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

type discountSettlementLogs struct {
	*openAIRecordUsageLogRepoStub
	grant float64
}

func (r *discountSettlementLogs) UsageDiscountRate(context.Context, int64, int64, time.Time, float64) (float64, error) {
	return r.grant, nil
}

func TestUsageDiscountFrozenSettlement(t *testing.T) {
	// 1000 个输入 token 共 2 个源币单位。报价、日志与钱包扣款必须使用同一份冻结汇率。
	for _, tc := range []struct {
		name, source, wallet string
		current, grant       float64
		custom               bool
		total, rate, charge  float64
	}{
		{"disabled", "USD", "USD", .17, 0, false, 2, .17, .34},
		{"normal", "USD", "USD", .17, .1632, false, 2, .1632, .3264},
		{"converted", "USD", "CNY", .17, .1632, false, 14.4, .1632, 2.35008},
		{"native", "CNY", "CNY", .17, .1632, false, 2, .1632, .3264},
		{"fixed channel", "USD", "CNY", .17, .1632, true, 14.4, .17, 2.448},
		{"lower manual", "USD", "USD", .15, .1632, false, 2, .15, .30},
		{"free", "USD", "USD", 0, .1632, false, 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := &discountSettlementLogs{&openAIRecordUsageLogRepoStub{inserted: true}, tc.grant}
			users := &openAIRecordUsageUserRepoStub{}
			svc := newOpenAIRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{}, nil)
			svc.resolver = NewModelPricingResolver(nil, svc.billingService)
			snapshot := &customAPITaskPrice{
				Version: customAPITaskPricingVersion, Kind: CustomAPIPerToken, Rate: &tc.current, HasCustomRate: tc.custom,
				Settlement: &BillingSettlementConfig{Currency: tc.wallet, USDToCNYRate: 7.2},
				Candidates: []customAPITaskPriceCard{{
					Model: "gpt-5.1", Mode: BillingModeToken, Currency: tc.source, TimeMultiplier: 1, ModelMultiplier: 1,
					Base: &ModelPricing{InputPricePerToken: .002},
				}},
			}
			err := svc.RecordUsage(t.Context(), &OpenAIRecordUsageInput{
				Result: &OpenAIForwardResult{
					RequestID: "discount-" + tc.name, Model: "gpt-5.1", Usage: OpenAIUsage{InputTokens: 1000}, Duration: time.Second,
					CustomMeter: &CustomAPIMeter{Kind: CustomAPIPerToken},
					PricingTask: &PricingTask{CreatedAt: time.Now(), customAPIPrice: snapshot},
				},
				APIKey: &APIKey{ID: 1001, UserID: 2001, GroupID: i64p(11), Group: &Group{ID: 11, RateMultiplier: .17}},
				User:   &User{ID: 2001}, Account: &Account{ID: 3001, Extra: map[string]any{AccountCostMultiplierExtraKey: .12}},
			})
			require.NoError(t, err)
			log := logs.lastLog
			require.NotNil(t, log)
			require.InDelta(t, tc.total, log.TotalCost, 1e-12)
			require.Equal(t, tc.rate, log.RateMultiplier)
			require.InDelta(t, tc.charge, log.ActualCost, 1e-12)
			require.InDelta(t, tc.charge, users.lastAmount, 1e-12)
			if tc.rate < tc.current {
				require.NotNil(t, log.DiscountOriginalRate)
				require.Equal(t, tc.current, *log.DiscountOriginalRate)
			} else {
				require.Nil(t, log.DiscountOriginalRate)
			}
		})
	}
}

func TestUsageDiscountSettlementToleranceAndPeak(t *testing.T) {
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, timezone.Location())
	key := &APIKey{GroupID: i64p(1), Group: &Group{ID: 1, RateMultiplier: .17}}
	account := &Account{Extra: map[string]any{AccountCostMultiplierExtraKey: .12}}
	for _, tc := range []struct {
		name         string
		actual, want float64
		eligible     bool
	}{
		{"roundoff", 2.4480000000005, 2.35008, true},
		{"different charge", 2.448000000002, 2.448000000002, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cost := &CostBreakdown{TotalCost: 14.4, ActualCost: tc.actual}
			rate, original := applyUsageDiscount(t.Context(), discountReaderStub{}, nil, key, &User{ID: 2}, account, at, cost, .17, func() bool { return false })
			require.InDelta(t, tc.want, cost.ActualCost, 1e-14)
			if tc.eligible {
				require.Equal(t, .1632, rate)
				require.Equal(t, .17, *original)
			} else {
				require.Equal(t, .17, rate)
				require.Nil(t, original)
			}
		})
	}
	key.Group = &Group{ID: 1, SubscriptionType: SubscriptionTypeSubscription, RateMultiplier: .17, PeakRateEnabled: true, PeakStart: "11:00", PeakEnd: "13:00", PeakRateMultiplier: 2}
	current, _ := computePeakAwareMultipliers(key, .17, at)
	require.Equal(t, .34, current)
	cost := &CostBreakdown{TotalCost: 2, ActualCost: .68}
	rate, original := applyUsageDiscount(t.Context(), discountReaderStub{}, nil, key, &User{ID: 2}, account, at, cost, current, func() bool { return false })
	require.Equal(t, .34, rate)
	require.Nil(t, original)
	require.Equal(t, .68, cost.ActualCost)
}
