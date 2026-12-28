//go:build unit

package routes

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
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
		require.Len(t, r.Routes(), 9)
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

func TestMCMarketAuthorProfiles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	require.NoError(t, err)
	defer db.Close()
	r := gin.New()
	RegisterMCMarketInternal(r.Group("/api/v1"), &handler.MCMarketHandler{Service: service.NewMCMarketService(db, nil)}, "configured")
	const path = "/api/v1/internal/mc-market/author-profiles"
	const header = "X-MC-Market-Internal-Secret"
	request := func(url, key, value string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", url, nil)
		if key != "" {
			req.Header.Set(key, value)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		return w
	}
	require.Equal(t, 401, request(path+"?user_ids=1", "", "").Code)
	require.Equal(t, 401, request(path+"?user_ids=1", header, "wrong").Code)
	require.Equal(t, 401, request("/api/v1/internal/mc-market/orders/lookup", header, "configured").Code)
	ids := make([]string, 201)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	for _, query := range []string{"", "?user_ids=", "?user_ids=1,,3", "?user_ids=1,x", "?user_ids=1.5",
		"?user_ids=9223372036854775808", "?user_ids=1&user_ids=2", "?user_ids=" + strings.Join(ids, ",")} {
		w := request(path+query, header, "configured")
		require.Equal(t, 400, w.Code)
		require.Contains(t, w.Body.String(), "INVALID_USER_IDS")
	}
	for _, key := range []string{header, "X-MC-Market-Secret"} {
		mock.ExpectQuery(`SELECT id, COALESCE(username, ''), COALESCE(email, '') FROM users WHERE id = ANY($1) AND deleted_at IS NULL`).
			WithArgs("{1,126,224}").
			WillReturnRows(sqlmock.NewRows([]string{"id", "username", "email"}).
				AddRow(1, "联系a＠b.cn", "alice123@gmail.com").
				AddRow(126, "", "ab@qq.com")).RowsWillBeClosed()
		w := request(path+"?user_ids=1,126,224,1,-3,0", key, "configured")
		require.Equal(t, 200, w.Code)
		require.JSONEq(t, `{"code":0,"message":"success","data":{"profiles":{
			"1":{"user_id":1,"username_display":"联系*@*.cn","masked_email":"al***3@g***.com","default_display_name":"联系*@*.cn","fallback_source":"username"},
			"126":{"user_id":126,"username_display":"","masked_email":"a*@q*.com","default_display_name":"a*@q*.com","fallback_source":"masked_email"}
		}}}`, w.Body.String())
	}
	require.NoError(t, mock.ExpectationsWereMet())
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
