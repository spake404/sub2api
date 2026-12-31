//go:build unit

package middleware

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type webChatKeyRepo struct {
	service.APIKeyRepository
	key *service.APIKey
}

func (r *webChatKeyRepo) GetByKeyForAuth(context.Context, string) (*service.APIKey, error) {
	k := *r.key
	return &k, nil
}

func TestWebChatGatewayPin(t *testing.T) {
	id, other := int64(54), int64(53)
	group := &service.Group{ID: id, Status: service.StatusActive, RateMultiplier: 0.2, FallbackGroupID: &other, FallbackGroupIDOnInvalidRequest: &other}
	cfg := &config.Config{}
	repo := &webChatKeyRepo{}
	svc := service.NewAPIKeyService(repo, nil, creditFallbackGroups{groups: map[int64]*service.Group{id: group}}, nil, nil, nil, cfg)
	for _, name := range []string{"WebChat (Auto) [54]", "WebChat Media (54)", "ordinary", "WebChat (Auto) [53]"} {
		t.Run(name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
			c.Request.Header.Set("X-WebChat-Group", "53")
			key := &service.APIKey{ID: 1, Name: name, UserID: 2, User: &service.User{ID: 2, Status: service.StatusActive}, Group: group, GroupID: &id, GroupIDs: []int64{id}}
			repo.key = key
			authenticated, err := svc.GetByKeyUncached(c.Request.Context(), "fixture")
			require.NoError(t, err)
			selected, err := selectAPIKeyRequestGroup(c, svc, nil, cfg, authenticated, false)
			require.NoError(t, err)
			pinned, err := svc.PinAPIKeyGroup(c.Request.Context(), key, id)
			require.NoError(t, err)
			for _, k := range []*service.APIKey{selected, pinned} {
				require.Equal(t, id, *k.GroupID)
				require.Equal(t, id, k.Group.ID)
				require.Equal(t, 0.2, k.Group.RateMultiplier)
				if name == "ordinary" || name == "WebChat (Auto) [53]" {
					require.Equal(t, &other, k.Group.FallbackGroupID)
					require.Equal(t, &other, k.Group.FallbackGroupIDOnInvalidRequest)
				} else {
					require.Nil(t, k.Group.FallbackGroupID)
					require.Nil(t, k.Group.FallbackGroupIDOnInvalidRequest)
					require.Equal(t, id, k.PrimaryOnlyGroupID())
				}
			}
			require.NotNil(t, group.FallbackGroupID)
		})
	}
}
