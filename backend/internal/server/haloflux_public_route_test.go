//go:build unit

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPublicHaloFluxStatsRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &handler.Handlers{}
	fill := func(v reflect.Value) {
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.Kind() == reflect.Pointer && f.Type().Elem().Kind() == reflect.Struct {
				f.Set(reflect.New(f.Type().Elem()))
			}
		}
	}
	fill(reflect.ValueOf(h).Elem())
	fill(reflect.ValueOf(h.Admin).Elem())
	pass := func(c *gin.Context) { c.Next() }
	cfg := &config.Config{}
	cfg.Pricing.DataDir = t.TempDir()
	registerRoutes(r, h, pass, pass, pass, pass, pass, pass, nil, nil, nil, nil, nil, cfg, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/haloflux/stats?trafficMin=30&matrixHours=24", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))

	var payload map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.Equal(t, true, payload["ok"])
	require.NotEmpty(t, payload["models"])
	require.NotEmpty(t, payload["recent"])
}
