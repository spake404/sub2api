package handler_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	mid "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"net"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type profile struct{ service.UserRepository }

func (profile) GetByID(_ context.Context, id int64) (*service.User, error) {
	now := time.Now()
	return &service.User{ID: id, Email: "user@test.invalid", Username: "fixture", Status: "active", Role: "user", LastActiveAt: &now}, nil
}
func (profile) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) { return nil, nil }
func (profile) ListUserAuthIdentities(context.Context, int64) ([]service.UserAuthIdentityRecord, error) {
	return nil, nil
}

type settings struct{ service.SettingRepository }

func (settings) GetValue(_ context.Context, key string) (string, error) {
	if key == service.SettingKeySessionBindingEnabled {
		return "true", nil
	}
	return "", service.ErrSettingNotFound
}

const prefix = "/api/v1/auth/webchat/"

func TestWebChatSessionChain(t *testing.T) {
	addr := os.Getenv("CHAT_TEST_REDIS")
	if addr == "" {
		t.Skip("ephemeral loopback Redis required")
	}
	host, _, err := net.SplitHostPort(addr)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", host)
	c := redis.NewClient(&redis.Options{Addr: addr})
	defer c.Close()
	ctx := context.Background()
	require.NoError(t, c.Ping(ctx).Err())
	size, err := c.DBSize(ctx).Result()
	require.NoError(t, err)
	require.Zero(t, size, "use an isolated empty Redis database")
	var cfg config.Config
	secret := make([]byte, 32)
	rand.Read(secret)
	cfg.JWT.Secret = hex.EncodeToString(secret)
	cfg.JWT.ExpireHour = 24
	cfg.JWT.RefreshTokenExpireDays = 30
	cache := repository.NewRefreshTokenCache(c)
	st := service.NewSettingService(settings{}, &cfg)
	auth := service.NewAuthService(nil, profile{}, nil, cache, &cfg, st, nil, nil, nil, nil, nil, nil, nil)
	users := service.NewUserService(profile{}, nil, nil, nil)
	h := handler.NewAuthHandler(&cfg, auth, users, st, nil, nil, nil, nil)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	require.NoError(t, r.SetTrustedProxies([]string{"127.0.0.1"}))
	r.Use(mid.SessionBindingContext(&cfg))
	limiter := mid.NewPanelRateLimiter(c, st)
	routes.RegisterAuthRoutes(r.Group("/api/v1"), &handler.Handlers{Auth: h}, mid.NewJWTAuthMiddleware(auth, users, st, nil), nil, c, st, limiter)
	issue := func(id int64) *service.TokenPair {
		u, _ := profile{}.GetByID(ctx, id)
		pair, e := auth.GenerateTokenPair(service.WithSessionBinding(ctx, &service.SessionBinding{IP: "127.0.0.1", UserAgent: "chat-fixture"}), u, "")
		require.NoError(t, e)
		return pair
	}
	call := func(token, route, ua string) (int, string) {
		method := "GET"
		if route == "logout" {
			method = "POST"
		}
		req := httptest.NewRequest(method, prefix+route, nil)
		req.RemoteAddr = "127.0.0.1:7654"
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var v struct {
			Code any
			Data struct {
				ID       int
				Username string
			}
		}
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		if route == "session?profile=1" && w.Code == 200 && v.Data.Username != "fixture" {
			return 599, "profile missing"
		}
		return w.Code, fmt.Sprint(v.Code)
	}
	check := func(token, route string, want int, why string) {
		t.Helper()
		status, code := call(token, route, "chat-fixture")
		require.Equal(t, want, status, code)
		if why != "" {
			require.Equal(t, why, code)
		}
	}
	a, b := issue(31), issue(31)
	check(a.AccessToken, "session", 200, "")
	check(b.AccessToken, "session?profile=1", 200, "")
	claims, e := auth.ValidateToken(a.AccessToken)
	require.NoError(t, e)
	noSID := *claims
	noSID.SessionID = ""
	legacy, e := jwt.NewWithClaims(jwt.SigningMethodHS256, noSID).SignedString([]byte(cfg.JWT.Secret))
	require.NoError(t, e)
	check(legacy, "session", 401, "")
	check(a.AccessToken, "logout", 204, "")
	check(a.AccessToken, "session", 401, "TOKEN_REVOKED")
	check(b.AccessToken, "session", 200, "")
	status, code := call(b.AccessToken, "session", "other-client")
	require.Equal(t, 401, status)
	require.Equal(t, "SESSION_BINDING_MISMATCH", code)
	check(b.AccessToken, "session", 401, "TOKEN_REVOKED")
	t.Log("real JWT, SessionBinding, registered Gin routes, profile, missing SID, device A logout, B active, fingerprint mismatch passed")
	rot := issue(32)
	rc := service.WithSessionBinding(ctx, &service.SessionBinding{IP: "127.0.0.1", UserAgent: "chat-fixture"})
	for i := 0; i < 28; i++ {
		next, e := auth.RefreshTokenPair(rc, rot.RefreshToken)
		require.NoError(t, e)
		rot = &next.TokenPair
	}
	claim, e := auth.ValidateToken(rot.AccessToken)
	require.NoError(t, e)
	members, e := cache.GetFamilyTokenHashes(ctx, claim.SessionID)
	require.NoError(t, e)
	require.GreaterOrEqual(t, len(members), 29)
	before := time.Now()
	check(rot.AccessToken, "session", 200, "")
	t.Logf("28 rotations, %d members, batched family read and middleware %s", len(members), time.Since(before))
	require.NoError(t, auth.RevokeAllUserTokens(ctx, 32))
	check(rot.AccessToken, "session", 401, "TOKEN_REVOKED")
	pair := issue(33)
	var ok, limited atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 31; j++ {
				status, _ := call(pair.AccessToken, "session", "chat-fixture")
				if status == 200 {
					ok.Add(1)
				} else if status == 429 {
					limited.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(240), ok.Load())
	require.Equal(t, int32(8), limited.Load())
	t.Log("real Redis PanelRateLimiter 8 simultaneous clients: 240 accepted, 8 HTTP 429")
}
