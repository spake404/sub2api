//go:build unit

package service

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekUFPriceOnly(t *testing.T) {
	const a = "deepseek-v4.1-flash-1017-ultrafast-peak"
	const b = "deepseek-v4.1-flash-1214-ultrafast-peak"
	catalog := domesticPricingService(t, "")
	require.Nil(t, catalog.GetIdentifiedModelPricing("deepseek-v4.1-flash-1214"))
	for _, id := range []string{"deepseek-v4.1-flash-1215-ultrafast-peak", a + "-other", "other/" + b} {
		require.Nil(t, catalog.GetIdentifiedModelPricing(id))
	}
	svc := newPlazaServiceWithBilling(nil, []Group{{ID: 64, Platform: PlatformDeepseek, RateMultiplier: 1}}, map[int64]string{64: PlatformDeepseek}, catalog)
	svc.gatewayService = &GatewayService{accountRepo: &modelsListAccountRepoStub{byGroup: map[int64][]Account{64: {plazaMappedAccount(569, PlatformDeepseek, a, b)}}}}
	// 广场探针使用当前时间，固定在低谷，避免工作日高峰影响基础价断言。
	synctest.Test(t, func(t *testing.T) {
		for _, mode := range []string{ModelPlazaModeV1, ModelPlazaModeV2} {
			groups, err := svc.ListGroupsForMode(t.Context(), mode)
			require.NoError(t, err)
			require.Len(t, groups, 1)
			require.Equal(t, int64(64), groups[0].ID)
			models := plazaModelsByName(groups[0].Models)
			require.Len(t, models, 2)
			for _, id := range []string{a, b} {
				require.Contains(t, models, id)
				require.InDelta(t, 1e-6, *models[id].Pricing.InputPrice, 1e-15)
			}
		}
	})
	for _, prices := range []*PricingService{catalog, nil} {
		bill := NewBillingService(&config.Config{}, prices)
		for _, model := range []string{a, b} {
			for _, hour := range []int{0, 1} {
				cost, err := bill.CalculateCostUnified(CostInput{Model: model, Tokens: UsageTokens{InputTokens: 1000, OutputTokens: 100, CacheReadTokens: 1000}, RateMultiplier: 1.25, Resolver: NewModelPricingResolver(nil, bill), PricingAt: time.Date(2026, 12, 8, hour, 0, 0, 0, time.UTC)})
				require.NoError(t, err)
				require.InDelta(t, cost.TotalCost*1.25, cost.ActualCost, 1e-12)
				require.InDelta(t, 0.00142*float64(hour+1), cost.TotalCost, 1e-12)
			}
		}
	}
	account := plazaMappedAccount(569, PlatformDeepseek, a, b)
	groupID := int64(64)
	for i, id := range []string{a, b} {
		base := []string{"deepseek-v4.1-flash-1017", "deepseek-v4.1-flash-1214"}[i]
		require.Equal(t, id, account.GetMappedModel(id))
		require.True(t, account.IsModelSupportedInGroup(&groupID, id))
		require.False(t, account.IsModelSupportedInGroup(&groupID, base))
		require.True(t, UserGroupDeniesModel([]string{id}, id))
		require.False(t, UserGroupDeniesModel([]string{base}, id))
		card := &LiteLLMModelPricing{InputCostPerToken: float64(i+3) * 1e-6}
		card.priceOverrides.input = true
		catalog.pricingData[base] = card
		require.Same(t, card, catalog.GetIdentifiedModelPricing(id))
		require.Same(t, card, catalog.GetModelPricing(id))
		actual, err := NewBillingService(&config.Config{}, catalog).GetModelPricing(id)
		require.NoError(t, err)
		require.Equal(t, card.InputCostPerToken, actual.InputPricePerToken)
	}
}
