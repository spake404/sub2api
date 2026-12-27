//go:build unit

package routes

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMCMarketInternalAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		secret, supplied string
		status           int
		code             string
	}{
		{"", "absent", 503, "MARKET_UNAVAILABLE"},
		{"configured", "wrong", 401, "INVALID_MARKET_SECRET"},
		{"configured", "", 401, "INVALID_MARKET_SECRET"},
	} {
		r := gin.New()
		RegisterMCMarketInternal(r.Group("/api/v1"), &handler.MCMarketHandler{}, tc.secret)
		require.Len(t, r.Routes(), 8)
		for _, route := range r.Routes() {
			req := httptest.NewRequest(route.Method, concretePolicyPath(route.Path), nil)
			req.Header.Set("X-MC-Market-Secret", tc.supplied)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, tc.status, w.Code, route.Path)
			require.Contains(t, w.Body.String(), `"error_code":"`+tc.code+`"`)
		}
	}
	r := gin.New()
	RegisterMCMarketInternal(r.Group("/api/v1"), &handler.MCMarketHandler{Service: &service.MCMarketService{}}, "configured")
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{
		{`{"buyer_user_id":3,"seller_user_id":2,"multi_root_authors":[{"user_id":1},{"user_id":2}]}`, 400, "INVALID_SETTLEMENT"},
		{`{"buyer_user_id":3,"seller_user_id":2,"royalty_split_pending_confirmation":true}`, 400, "INVALID_SETTLEMENT"},
		{`{"buyer_user_id":1,"seller_user_id":1}`, 400, "SELF_PURCHASE"},
		{`{"paid_price_units":1.1}`, 400, "INVALID_REQUEST"},
	} {
		req := httptest.NewRequest("POST", "/api/v1/internal/mc-market/settle", strings.NewReader(tc.body))
		req.Header.Set("X-MC-Market-Secret", "configured")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
		require.Contains(t, w.Body.String(), tc.code)
	}
}

func TestMCMarketJWTRequired(t *testing.T) {
	r := gin.New()
	seen := 0
	RegisterUserRoutes(r.Group("/api/v1"), policyHandlers(), func(c *gin.Context) { seen++; c.AbortWithStatus(401) }, func(c *gin.Context) { c.Next() }, nil, nil)
	for _, path := range []string{"creator/summary", "creator/orders", "purchases"} {
		req := httptest.NewRequest("GET", "/api/v1/mc-market/"+path+"?buyer_id=1&user_id=1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, 401, w.Code)
	}
	require.Equal(t, 3, seen)
}
