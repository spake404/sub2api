//go:build unit

package routes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/serverless"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const ingressTestAuth = "Bearer fixture-key"

func newOpenAIWebSocketIngressRouter(t *testing.T, enabled bool) (*gin.Engine, *serverlessAdmissionStore, *issue1081RoutingUpstream) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{RunMode: config.RunModeSimple, Gateway: config.GatewayConfig{MaxBodySize: 1 << 20, TextMaxBodySize: 1 << 20}}
	settings := service.NewSettingService(&unionSettings{values: map[string]string{
		"openai_websocket_ingress_enabled": strconv.FormatBool(enabled),
	}}, cfg)
	store := &serverlessAdmissionStore{}
	manager, err := serverless.New(serverless.Runtime{}, nil, store)
	require.NoError(t, err)
	t.Cleanup(manager.Stop)
	settings.Serverless = manager

	// Use real API-key auth and a single OpenAI group. HTTP fallback terminates
	// at the in-memory upstream, while WS clients close before response.create.
	f := newUnionFixture()
	f.key.GroupIDs = []int64{1}
	keys := service.NewAPIKeyService(&unionKeys{key: f.key}, nil, f.groups, f.subs, f.rates, nil, cfg)
	account := service.Account{
		ID: 101, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{1},
		Credentials: map[string]any{"api_key": "fixture-upstream", "model_mapping": map[string]any{"fixture-model": "fixture-model"}},
		Extra:       map[string]any{"openai_responses_supported": true},
	}
	accounts := &issue1081SchedulingAccounts{groups: map[int64][]service.Account{1: {account}}}
	schedulerCfg := &config.Config{RunMode: config.RunModeStandard, Gateway: cfg.Gateway}
	upstream := &issue1081RoutingUpstream{}
	openAI := service.NewOpenAIGatewayService(accounts, nil, nil, nil, nil, nil, nil, nil, schedulerCfg,
		nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil, nil, nil, nil)
	t.Cleanup(openAI.CloseOpenAIWSPool)
	billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	r := gin.New()
	RegisterGatewayRoutes(r, &handler.Handlers{
		Gateway:       &handler.GatewayHandler{},
		OpenAIGateway: handler.NewOpenAIGatewayHandler(openAI, service.NewConcurrencyService(nil), billing, keys, nil, nil, nil, nil, cfg),
		AsyncImage:    handler.NewAsyncImageHandler(nil, nil),
	}, middleware.NewAPIKeyAuthMiddleware(keys, nil, cfg), keys, nil, nil, settings, nil, cfg)
	return r, store, upstream
}

func checkIngressHandshake(t *testing.T, router http.Handler, path, auth string, wantStatus int) gjson.Result {
	t.Helper()
	srv := httptest.NewServer(router)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	headers := http.Header{}
	if auth != "" {
		headers.Set("Authorization", auth)
	}
	conn, resp, err := websocket.Dial(ctx, srv.URL+path, &websocket.DialOptions{HTTPHeader: headers})
	if conn != nil {
		defer conn.CloseNow()
	}
	require.NotNil(t, resp, "handshake %s: %v", path, err)
	require.Equal(t, wantStatus, resp.StatusCode, "handshake %s: %v", path, err)
	if wantStatus == http.StatusSwitchingProtocols {
		require.NoError(t, err)
		require.NotNil(t, conn)
		return gjson.Result{}
	}
	require.Error(t, err)
	require.Nil(t, conn)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.True(t, gjson.ValidBytes(body), "%s: %s", path, body)
	return gjson.ParseBytes(body)
}

func TestOpenAIWebSocketIngress(t *testing.T) {
	for _, path := range []string{"/v1/responses", "/responses", "/backend-api/codex/responses"} {
		t.Run("enabled"+path, func(t *testing.T) {
			r, _, _ := newOpenAIWebSocketIngressRouter(t, true)
			checkIngressHandshake(t, r, path, ingressTestAuth, http.StatusSwitchingProtocols)
		})
		t.Run("disabled"+path, func(t *testing.T) {
			r, store, upstream := newOpenAIWebSocketIngressRouter(t, false)
			unauth := checkIngressHandshake(t, r, path, "", http.StatusUnauthorized)
			require.Equal(t, "API_KEY_REQUIRED", unauth.Get("code").String())

			// Composite routing skips resolution for GET, but still records entry.
			trace := requesttiming.New(time.Now(), 0)
			traced := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				r.ServeHTTP(w, req.WithContext(requesttiming.With(req.Context(), trace)))
			})
			blocked := checkIngressHandshake(t, traced, path, ingressTestAuth, http.StatusUpgradeRequired)
			require.Equal(t, "openai_websocket_ingress_disabled", blocked.Get("error.code").String())
			require.Zero(t, store.reads, "rejection must precede Pod routing")
			var stages []string
			trace.WhenFinished(func(snapshot requesttiming.Snapshot) {
				for _, span := range snapshot.Spans {
					stages = append(stages, span.Name)
				}
			})
			trace.Finish(http.StatusUpgradeRequired, false)
			require.Contains(t, stages, "api_key_auth")
			require.NotContains(t, stages, "composite_routing")

			require.Empty(t, upstream.accounts, "rejected upgrade must never reach upstream")

			// Retry the same endpoint over HTTP with the gate still disabled.
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"fixture-model","input":"fixture","stream":false}`))
			req.Header.Set("Authorization", ingressTestAuth)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, "fixture", gjson.GetBytes(w.Body.Bytes(), "id").String())
			require.Equal(t, []int64{101}, upstream.accounts, "one upload after HTTP fallback")
			require.Positive(t, store.reads, "HTTP fallback should reach Pod routing")

			// A plain GET has its own 426 from the WebSocket handler.
			get := httptest.NewRequest(http.MethodGet, path, nil)
			get.Header.Set("Authorization", ingressTestAuth)
			plain := httptest.NewRecorder()
			r.ServeHTTP(plain, get)
			require.Equal(t, http.StatusUpgradeRequired, plain.Code, plain.Body.String())
			require.False(t, gjson.GetBytes(plain.Body.Bytes(), "error.code").Exists())
			require.Contains(t, gjson.GetBytes(plain.Body.Bytes(), "error.message").String(), "WebSocket upgrade required")
		})
	}
}

func TestOpenAIWebSocketIngressLeavesOtherUpgradesAlone(t *testing.T) {
	r, _, _ := newOpenAIWebSocketIngressRouter(t, false)
	// An OpenAI group still gets the Grok routes' own platform rejection.
	for _, path := range []string{"/v1/realtime", "/realtime", "/v1/tts"} {
		t.Run(strings.TrimPrefix(path, "/"), func(t *testing.T) {
			body := checkIngressHandshake(t, r, path, ingressTestAuth, http.StatusNotFound)
			require.Equal(t, "not_found_error", body.Get("error.type").String())
		})
	}
}
