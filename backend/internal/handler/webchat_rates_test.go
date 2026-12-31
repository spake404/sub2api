//go:build unit

package handler

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type webChatGroups struct{ service.GroupRepository }

func (webChatGroups) ListActive(context.Context) ([]service.Group, error) {
	return []service.Group{{ID: 53, RateMultiplier: 0.5}, {ID: 54, RateMultiplier: 1}}, nil
}

type webChatSubs struct {
	service.UserSubscriptionRepository
}

func (webChatSubs) ListActiveByUserID(context.Context, int64) ([]service.UserSubscription, error) {
	return nil, nil
}

type webChatRates struct {
	service.UserGroupRateRepository
	err error
}

func (s *webChatRates) GetByUserID(_ context.Context, id int64) (map[int64]float64, error) {
	if id != 7 {
		return nil, errors.New("wrong owner")
	}
	return map[int64]float64{54: 0}, s.err
}

func TestWebChatAvailableRates(t *testing.T) {
	rates := &webChatRates{}
	h := NewAPIKeyHandler(service.NewAPIKeyService(nil, issue1081HandlerUsers{}, webChatGroups{}, webChatSubs{}, rates, nil, &config.Config{}))
	request := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		c.Request = httptest.NewRequest("GET", "/groups/available"+query, nil)
		h.GetAvailableGroups(c)
		return w
	}
	w := request("?include_rates=1")
	require.Equal(t, 200, w.Code)
	require.Equal(t, "0.5", gjson.Get(w.Body.String(), "data.0.effective_rate_multiplier").Raw)
	require.Equal(t, "0", gjson.Get(w.Body.String(), "data.1.effective_rate_multiplier").Raw)
	rates.err = errors.New("unavailable")
	require.Equal(t, 503, request("?include_rates=1").Code)
	require.Equal(t, 200, request("").Code)
}
