//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const uf1017 = "deepseek-v4.1-flash-1017-ultrafast-peak"
const uf1214 = "deepseek-v4.1-flash-1214-ultrafast-peak"

type ufCatalogRepo struct{ service.AccountRepository }

func (ufCatalogRepo) ListSchedulableModelCatalogByGroupIDs(context.Context, []int64) (map[int64][]service.Account, error) {
	return map[int64][]service.Account{64: {{
		ID: 569, Platform: service.PlatformDeepseek, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
		Credentials: map[string]any{"model_mapping": map[string]any{uf1017: uf1017, uf1214: uf1214}},
	}}}, nil
}

func TestDeepSeekUFCatalogEndpoints(t *testing.T) {
	cfg := &config.Config{}
	settings := &settingHandlerPublicRepoStub{values: map[string]string{
		service.SettingKeyModelPlazaEnabled: "true", service.SettingKeyModelPlazaMode: "v2", service.SettingKeyModelOverviewAllowAnonymous: "true",
	}}
	groups := plazaVaryGroupRepo{groups: []service.Group{{ID: 64, Platform: service.PlatformDeepseek, RateMultiplier: 1, Status: service.StatusActive, SubscriptionType: "standard"}}}
	gateway := newGatewayModelsHandlerForTest(ufCatalogRepo{}).gatewayService
	catalog := service.NewPricingService(cfg, nil)
	billing := service.NewBillingService(cfg, catalog)
	h := NewModelPlazaHandler(service.NewModelPlazaService(plazaVaryChannelRepo{}, groups, catalog, billing, service.NewModelPricingResolver(nil, billing), gateway), nil, service.NewSettingService(settings, cfg), nil)
	for path, call := range map[string]func(*gin.Context){"model-overview": h.GetOverview, "model-plaza": h.Get} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/"+path, nil)
		call(c)
		require.Equal(t, http.StatusOK, w.Code)
		g := gjson.GetBytes(w.Body.Bytes(), "data.groups.0")
		require.Equal(t, int64(64), g.Get("id").Int(), w.Body.String())
		require.Equal(t, 1.0, g.Get("rate_multiplier").Float())
		if path == "model-overview" {
			require.Equal(t, int64(2), g.Get("model_count").Int())
		} else {
			require.ElementsMatch(t, []string{uf1017, uf1214}, []string{g.Get("models.0.name").String(), g.Get("models.1.name").String()})
		}
	}
}
