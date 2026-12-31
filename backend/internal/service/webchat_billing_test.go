package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWebChatBillingGroupConstraint(t *testing.T) {
	id, other := int64(54), int64(53)
	for _, rate := range []float64{0, 0.2} {
		ctx := context.Background()
		key, err := (&APIKeyService{}).applyGroupPolicy(ctx, &APIKey{UserID: 7, Name: "WebChat (Auto) [54]", GroupID: &id, Group: &Group{ID: id, RateMultiplier: 1, FallbackGroupID: &other, FallbackGroupIDOnInvalidRequest: &other}})
		require.NoError(t, err)
		ctx = WithAPIKeyGroupConstraint(ctx, key)
		group, ok := primaryOnlyGroupFromContext(ctx)
		require.True(t, ok)
		require.Equal(t, id, group)
		require.False(t, accountAllowedByAPIKeyGroup(ctx, &Account{GroupIDs: []int64{other}}))
		gateway := &OpenAIGatewayService{userGroupRateResolver: newUserGroupRateResolver(&userGroupRateResolverRepoStub{rate: &rate}, nil, 0, nil, "test")}
		require.Equal(t, rate, gateway.ResolveUserGroupRateMultiplier(ctx, key.UserID, group, key.Group.RateMultiplier))
	}
}
