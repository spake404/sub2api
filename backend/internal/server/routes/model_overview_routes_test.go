package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type overviewSettingsRepo struct {
	service.SettingRepository
	values map[string]string
}

func (r *overviewSettingsRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

func (r *overviewSettingsRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	values := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			values[key] = value
		}
	}
	return values, nil
}

type overviewUsers struct {
	service.UserRepository
	users map[int64]service.User
}

func (r overviewUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	user, ok := r.users[id]
	if !ok {
		return nil, service.ErrUserNotFound
	}
	return &user, nil
}

func (overviewUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

func (overviewUsers) UpdateUserLastActiveAt(context.Context, int64, time.Time) error {
	return nil
}

type overviewSubscriptions struct {
	service.UserSubscriptionRepository
}

func (overviewSubscriptions) ListActiveByUserID(context.Context, int64) ([]service.UserSubscription, error) {
	return nil, nil
}

type overviewGroups struct{ service.GroupRepository }

func (overviewGroups) ListActive(context.Context) ([]service.Group, error) {
	return []service.Group{
		{ID: 7, Platform: service.PlatformOpenAI},
		{ID: 8, Platform: service.PlatformOpenAI, IsExclusive: true},
	}, nil
}

type overviewAccounts struct{ service.AccountRepository }

func (overviewAccounts) ListSchedulableModelCatalogByGroupIDs(_ context.Context, ids []int64) (map[int64][]service.Account, error) {
	out := make(map[int64][]service.Account)
	for _, id := range ids {
		out[id] = []service.Account{{
			ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Schedulable: true, Status: service.StatusActive,
			Credentials: map[string]any{"model_mapping": map[string]any{"gpt-5": "gpt-5"}},
		}}
	}
	return out, nil
}

type overviewChannels struct{ service.ChannelRepository }

func (overviewChannels) ListAll(context.Context) ([]service.Channel, error) {
	inputPrice := 1e-6
	return []service.Channel{{
		ID: 1, Status: service.StatusActive, GroupIDs: []int64{7, 8},
		ModelPricing: []service.ChannelModelPricing{{Platform: service.PlatformOpenAI, Models: []string{"gpt-5"}, BillingMode: service.BillingModeToken, InputPrice: &inputPrice}},
	}}, nil
}

func TestModelOverviewRoutes_AdminWriteAndPlazaRead(t *testing.T) {
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "model-overview-test-secret", ExpireHour: 1}}
	repo := &overviewSettingsRepo{values: map[string]string{service.SettingKeyModelPlazaEnabled: "true"}}
	settings := service.NewSettingService(repo, cfg)
	users := overviewUsers{users: map[int64]service.User{
		1: {ID: 1, Role: service.RoleAdmin, Status: service.StatusActive},
		2: {ID: 2, Role: service.RoleUser, Status: service.StatusActive, AllowedGroups: []int64{8}},
	}}
	userService := service.NewUserService(users, nil, nil, nil)
	auth := service.NewAuthService(nil, users, nil, nil, cfg, settings, nil, nil, nil, nil, nil, nil, nil)
	adminUser, regularUser := users.users[1], users.users[2]
	adminToken, err := auth.GenerateToken(context.Background(), &adminUser)
	require.NoError(t, err)
	userToken, err := auth.GenerateToken(context.Background(), &regularUser)
	require.NoError(t, err)

	apiKeys := service.NewAPIKeyService(nil, users, nil, overviewSubscriptions{}, nil, nil, cfg)
	gateway := service.NewGatewayService(overviewAccounts{},
		nil, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	plaza := service.NewModelPlazaService(overviewChannels{}, overviewGroups{}, nil, service.NewBillingService(cfg, nil), nil, gateway)
	handlers := &handler.Handlers{
		Admin:      &handler.AdminHandlers{Setting: adminhandler.NewSettingHandler(settings, nil, nil, nil, nil, nil, nil)},
		ModelPlaza: handler.NewModelPlazaHandler(plaza, apiKeys, settings, service.NewModelPlazaPerformanceService(plaza, nil, nil)),
	}
	router := gin.New()
	v1 := router.Group("/api/v1")
	RegisterAdminRoutes(v1, handlers, middleware.NewAdminAuthMiddleware(auth, userService, nil, nil),
		middleware.NewAuditLogMiddleware(nil), middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	RegisterModelPlazaRoutes(v1, handlers, middleware.NewOptionalJWTAuthMiddleware(auth, userService, nil, nil), nil, nil)

	const adminPath = "/api/v1/admin/settings/model-overview"
	const plazaPath = "/api/v1/model-plaza"
	const input = `{"rate_description":"  Rates  ","cards":[{"group_id":7,"title":" Public ","sort_order":3,"hidden":true},{"group_id":7,"title":"Duplicate"},{"group_id":0},{"group_id":8,"title":" Exclusive "}]}`
	request := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	readPlaza := func(token string) *service.ModelOverviewConfig {
		w := request(http.MethodGet, plazaPath, token, "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var reply struct {
			Data struct {
				ModelOverview *service.ModelOverviewConfig `json:"model_overview"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply))
		return reply.Data.ModelOverview
	}

	require.Equal(t, http.StatusUnauthorized, request(http.MethodPut, adminPath, "", input).Code)
	require.Equal(t, http.StatusForbidden, request(http.MethodPut, adminPath, userToken, input).Code)
	require.Equal(t, http.StatusNotFound, request(http.MethodPut, plazaPath, userToken, input).Code)
	require.Equal(t, http.StatusBadRequest, request(http.MethodPut, adminPath, adminToken, "null").Code)
	require.NotContains(t, repo.values, service.SettingKeyModelOverviewConfig)
	require.Nil(t, readPlaza(""))

	w := request(http.MethodPut, adminPath, adminToken, input)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	want := service.ModelOverviewConfig{RateDescription: "Rates", Cards: []service.ModelOverviewCardConfig{
		{GroupID: 7, Title: "Public", SortOrder: 3, Hidden: true},
		{GroupID: 8, Title: "Exclusive"},
	}}
	var reply struct {
		Data service.ModelOverviewConfig `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply))
	require.Equal(t, want, reply.Data)
	wantJSON, err := json.Marshal(want)
	require.NoError(t, err)
	require.JSONEq(t, string(wantJSON), repo.values[service.SettingKeyModelOverviewConfig])
	require.Equal(t, &want, readPlaza(userToken))
	want.Cards = want.Cards[:1]
	require.Equal(t, &want, readPlaza(""))

	const overviewPath = "/api/v1/model-overview"
	repo.values[service.SettingKeyModelOverviewAllowAnonymous] = "false"
	require.Equal(t, http.StatusUnauthorized, request(http.MethodGet, overviewPath, "", "").Code)
	require.Nil(t, readPlaza(""))
	require.Equal(t, http.StatusOK, request(http.MethodGet, overviewPath, userToken, "").Code)
	repo.values[service.SettingKeyModelOverviewAllowAnonymous] = "true"
	repo.values[service.SettingKeyModelPlazaRequireAuth] = "true"
	require.Equal(t, http.StatusUnauthorized, request(http.MethodGet, plazaPath, "", "").Code)
	w = request(http.MethodGet, overviewPath, "", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.NotContains(t, w.Body.String(), "Exclusive")
	require.NotContains(t, w.Body.String(), "Public")
	require.Contains(t, w.Body.String(), `"can_view_prices":false`)
	w = request(http.MethodGet, overviewPath, adminToken, "")
	require.Contains(t, w.Body.String(), `"title":"Public"`)
	require.Contains(t, w.Body.String(), `"can_view_prices":true`)

	w = request(http.MethodPut, adminPath, adminToken, "{}")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = request(http.MethodGet, overviewPath, "", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"model_count":1`)
	require.NotContains(t, w.Body.String(), `"models"`)
	require.NotContains(t, w.Body.String(), `"pricing"`)
	require.NotContains(t, w.Body.String(), `"id":8`)
	repo.values[service.SettingKeyModelPlazaRequireAuth] = "false"
	require.Nil(t, readPlaza(""))
	repo.values[service.SettingKeyModelPlazaEnabled] = "false"
	require.Equal(t, http.StatusNotFound, request(http.MethodGet, overviewPath, "", "").Code)
}
