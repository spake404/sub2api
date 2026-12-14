package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type ingressAdminRepo struct {
	pr612AdminSettingRepo
	err error
}

func (r *ingressAdminRepo) Set(ctx context.Context, key, value string) error {
	if r.err != nil {
		return r.err
	}
	return r.pr612AdminSettingRepo.Set(ctx, key, value)
}

func (r *ingressAdminRepo) GetValue(ctx context.Context, key string) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	return r.pr612AdminSettingRepo.GetValue(ctx, key)
}

func TestOpenAIWebSocketIngressAdmin(t *testing.T) {
	repo := &ingressAdminRepo{}
	repo.values = map[string]string{}
	svc := service.NewSettingService(repo, nil)
	h := NewSettingHandler(svc, nil, nil, nil, nil, nil, nil)
	const path = "/api/v1/admin/settings/openai-websocket-ingress"
	router := gin.New()
	router.GET(path, h.GetOpenAIWebSocketIngressSettings)
	router.PUT(path, h.UpdateOpenAIWebSocketIngressSettings)
	request := func(method, body string, status int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, "%s %s: %s", method, body, rec.Body.String())
		return rec.Body.String()
	}
	const on = `{"code":0,"message":"success","data":{"enabled":true}}`
	const off = `{"code":0,"message":"success","data":{"enabled":false}}`
	require.JSONEq(t, on, request(http.MethodGet, "", http.StatusOK))
	require.True(t, svc.IsOpenAIWebSocketIngressEnabled(t.Context()))
	for _, body := range []string{
		``, `{`, `{}`, `null`, `false`, `{"enabled":null}`, `{"enabled":"false"}`,
		`{"enabled":0}`, `{"enabled":1}`, `{"enabled":[]}`, `{"enabled":false} {}`,
	} {
		request(http.MethodPut, body, http.StatusBadRequest)
	}
	require.Empty(t, repo.values)
	require.JSONEq(t, off, request(http.MethodPut, `{"enabled":false}`, http.StatusOK))
	require.False(t, svc.IsOpenAIWebSocketIngressEnabled(t.Context()))
	require.Equal(t, map[string]string{"openai_websocket_ingress_enabled": "false"}, repo.values)
	require.JSONEq(t, off, request(http.MethodGet, "", http.StatusOK))

	repo.err = errors.New("DB offline")
	request(http.MethodGet, "", http.StatusInternalServerError)
	request(http.MethodPut, `{"enabled":true}`, http.StatusInternalServerError)
	require.False(t, svc.IsOpenAIWebSocketIngressEnabled(t.Context()))
	repo.err = nil
	require.JSONEq(t, off, request(http.MethodGet, "", http.StatusOK))
	require.JSONEq(t, on, request(http.MethodPut, `{"enabled":true}`, http.StatusOK))
	require.True(t, svc.IsOpenAIWebSocketIngressEnabled(t.Context()))
	require.JSONEq(t, on, request(http.MethodGet, "", http.StatusOK))
}
