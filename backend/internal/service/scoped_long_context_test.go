package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestScopedLongContextCustomerCharges(t *testing.T) {
	for _, kind := range []string{AccountTypeOAuth, AccountTypeSetupToken, AccountTypeAPIKey} {
		for _, tc := range []struct {
			model string
			n     int
			high  bool
			price float64
		}{
			{"gpt-6.3-astra", 271999, false, 8}, {"gpt-6.3-astra", 272000, false, 8},
			{"gpt-6.3-astra", 272001, true, 16}, {"openai/gpt-6.3-astra-max", 300000, true, 16},
			{"gpt-6.3-astra-2026-12-11", 300000, true, 16}, {"gpt-6.2-sol", 300000, false, 2},
			{"gpt-6.2-astra", 300000, false, 8}, {"gpt-6.2-astra-pro", 300000, false, 8},
		} {
			repo := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			key := openAIRecordUsageAPIKeyWithGroup(svc, 101, true)
			key.Group.LongContextPricingModels = []string{"gpt-6.3-astra"}
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{APIKey: key, User: &User{ID: 201}, Account: &Account{ID: 301, Platform: PlatformOpenAI, Type: kind, Extra: map[string]any{openAILongContextBillingEnabledKey: true}}, Result: &OpenAIForwardResult{Model: tc.model, UpstreamModel: tc.model, RequestID: "scope", Usage: OpenAIUsage{InputTokens: tc.n, CacheReadInputTokens: 80000, OutputTokens: 1000}}})
			require.NoError(t, err)
			require.Equal(t, tc.high, repo.lastLog.LongContextBillingApplied, kind, tc.model)
			require.InDelta(t, float64(tc.n-80000)*tc.price/1e6, repo.lastLog.InputCost, 1e-9, kind, tc.model)
			if tc.high {
				require.InDelta(t, 0.060, repo.lastLog.OutputCost, 1e-9)
				require.InDelta(t, 0.064, repo.lastLog.CacheReadCost, 1e-9)
			}
		}
	}
}

func TestScopedLongContextIntervalAndFuture(t *testing.T) {
	svc := NewBillingService(nil, nil)
	r := NewModelPricingResolver(nil, svc)
	g := &Group{LongContextPricingEnabled: true, LongContextPricingModels: []string{"gpt-6.3-astra"}}
	for _, model := range []string{"gpt-6.3-astra", "gpt-6.3-astra-pro", "future-model"} {
		p := r.Resolve(context.Background(), PricingInput{Model: model, Group: g})
		p.BasePricing = &ModelPricing{InputPricePerToken: 1e-6}
		p.Intervals = []PricingInterval{{MinTokens: 272000, InputMultiplier: pricingMultiplier(3)}}
		on := true
		cost, err := svc.CalculateCostUnified(CostInput{Model: model, Group: g, Tokens: UsageTokens{InputTokens: 300000}, RateMultiplier: 1, Resolver: r, Resolved: p, LongContextBillingEnabled: &on, DisableModelLongContextPricing: true})
		require.NoError(t, err)
		want := 0.3
		if model == "gpt-6.3-astra" {
			want = 0.9
		}
		require.InDelta(t, want, cost.ActualCost, 1e-9)
	}
}
