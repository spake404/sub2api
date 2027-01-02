//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// A rejection that no classifier recognizes may come from a request the upstream
// already processed. Other accounts of the same group stay eligible, but no
// later failure or selection miss may replay it in another group (#1622 #2).
const (
	relayUnclassified400 = `{"error":{"code":"bad_response_status_code","message":"openai_error","type":"bad_response_status_code"}}`
	genericRejection     = `{"error":{"message":"controlled upstream failure"}}`
)

func responsesGroupFixture(t *testing.T) (*APIKeyGroupFailover, *gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	const path = "/v1/responses"
	state := NewAPIKeyGroupFailover()
	t.Cleanup(state.Finish)
	id := int64(1)
	key := &APIKey{ID: 7, UserID: 8, User: &User{ID: 8}, GroupID: &id, GroupIDs: []int64{1, 2}, Group: &Group{ID: 1, Platform: PlatformOpenAI}}
	body := `{"model":"gpt-5.1","input":"hello","stream":false}`
	require.True(t, state.ActivateForPath(context.Background(), key, []byte(body), true, path))
	state.Select(key)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(WithAPIKeyGroupFailover(context.Background(), state))
	return state, c, rec
}

func rejectionResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func rejectionService() *OpenAIGatewayService {
	// A managed gateway always has an account repository; it lets the
	// model-not-found 400 be recognized as an account-level rejection.
	return &OpenAIGatewayService{accountRepo: &mockAccountRepoForGemini{}}
}

func TestGroupFailoverHTTPErrorRestrictsAmbiguousRejection(t *testing.T) {
	account := &Account{ID: 11, Type: AccountTypeAPIKey, Platform: PlatformOpenAI}
	cases := []struct {
		name       string
		status     int
		body       string
		complete   bool
		restricted bool // later failures and selection misses never leave the group
		terminal   bool // nothing rotates at all
		metered    bool // terminal, and the observed usage stays billable
	}{
		{name: "relay unclassified 400", status: http.StatusBadRequest, body: relayUnclassified400, complete: true, restricted: true},
		{name: "unclassified 400", status: http.StatusBadRequest, body: genericRejection, complete: true, restricted: true},
		{name: "generic 403", status: http.StatusForbidden, body: genericRejection, complete: true, restricted: true},
		{name: "model not found 400 stays account class", status: http.StatusBadRequest, body: `{"error":{"code":"model_not_found","message":"The model 'gpt-x' does not exist"}}`, complete: true},
		{name: "no available accounts 400 stays account class", status: http.StatusBadRequest, body: `{"error":{"code":"no_available_accounts","message":"no available accounts for model gpt-x"}}`, complete: true},
		{name: "access state 400 stays account class", status: http.StatusBadRequest, body: `{"error":{"code":"account_deactivated","message":"account deactivated"}}`, complete: true},
		{name: "access state 403 stays account class", status: http.StatusForbidden, body: `{"error":{"code":"account_deactivated","message":"account deactivated"}}`, complete: true},
		{name: "wallet 403 stays account class", status: http.StatusForbidden, body: `{"error":{"code":"insufficient_balance","message":"insufficient balance"}}`, complete: true},
		{name: "recoverable 502 keeps groups", status: http.StatusBadGateway, body: `{"error":{"message":"temporary upstream failure"}}`, complete: true},
		{name: "rate limit keeps groups", status: http.StatusTooManyRequests, body: `{"error":{"type":"rate_limit_error","message":"slow down"}}`, complete: true},
		{name: "deterministic 400 is terminal", status: http.StatusBadRequest, body: `{"error":{"type":"invalid_request_error","message":"invalid input"}}`, complete: true, terminal: true},
		{name: "session blocked 403 is terminal", status: http.StatusForbidden, body: `{"error":{"code":"session_blocked_by_cyber_policy","message":"session blocked"}}`, complete: true, terminal: true},
		{name: "metered 400 is terminal", status: http.StatusBadRequest, body: `{"error":{"message":"controlled upstream failure"},"usage":{"input_tokens":7,"output_tokens":3}}`, complete: true, terminal: true, metered: true},
		// Review #6: a truncated rejection cannot be classified, so the adapter's
		// own effort downgrade and request-filtered recovery stay out of reach and
		// nothing replays the request, not even inside the group.
		{name: "truncated effort 400 is terminal", status: http.StatusBadRequest, body: `{"error":{"type":"invalid_request_error","code":"unsupported_value","param":"reasoning_effort","message":"Unsupported value: 'xhigh'`, complete: false, terminal: true},
		{name: "truncated 403 is terminal", status: http.StatusForbidden, body: `{"error":{"message":"account deactiv`, complete: false, terminal: true},
		{name: "truncated 502 is terminal", status: http.StatusBadGateway, body: `{"error":{"message":"temporary upstre`, complete: false, terminal: true},
	}
	svc := rejectionService()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			state, c, _ := responsesGroupFixture(t)
			partial, terminal := svc.groupFailoverHTTPError(c, account, rejectionResponse(tc.status, tc.body), []byte(tc.body), tc.complete)
			require.Equal(t, tc.terminal, terminal)
			if tc.metered {
				require.NotNil(t, partial, "observed usage stays billable")
			} else {
				require.Nil(t, partial, "an unmetered rejection settles nothing")
			}
			if tc.terminal {
				require.False(t, state.Active(), "a terminal rejection closes group failover")
				require.False(t, state.ForwardFailure(ctx))
				require.False(t, state.CapacityMiss(ctx))
				require.Nil(t, state.Next(ctx))
				return
			}
			require.True(t, state.Active())
			// A selection miss before any upstream attempt of this group.
			require.Equal(t, !tc.restricted, state.CapacityMiss(ctx), "capacity miss")

			state, c, _ = responsesGroupFixture(t)
			resp := rejectionResponse(tc.status, tc.body)
			_, terminal = svc.groupFailoverHTTPError(c, account, resp, []byte(tc.body), tc.complete)
			require.False(t, terminal)
			state.observeUpstreamResult(ctx, resp, nil)
			require.True(t, state.CanRetryForward(), "other accounts of this group stay eligible")
			require.Equal(t, !tc.restricted, state.ForwardFailure(ctx), "forward failure")
			if tc.restricted {
				require.Nil(t, state.Next(ctx), "an ambiguous rejection never reaches another group")
				return
			}
			require.NotNil(t, state.Next(ctx))
		})
	}
	t.Run("switch off", func(t *testing.T) {
		state, c, _ := responsesGroupFixture(t)
		state.Close()
		resp := rejectionResponse(http.StatusBadRequest, genericRejection)
		partial, terminal := svc.groupFailoverHTTPError(c, account, resp, []byte(genericRejection), true)
		require.False(t, terminal)
		require.Nil(t, partial)
		require.False(t, groupFailoverAmbiguousRejectionMarked(c, resp), "the switch-off path never marks a response")
		require.False(t, state.ForwardFailure(context.Background()))
		require.False(t, state.CapacityMiss(context.Background()))
	})
}

// Under group failover an ambiguous 400 keeps the in-group account rotation
// that #5479 otherwise denies to deterministic client errors. Only the very
// response groupFailoverHTTPError judged may skip the request-scoped verdict;
// explicit request errors, other responses and the switch-off path keep it.
func TestGroupFailoverAmbiguous400KeepsAccountRotation(t *testing.T) {
	account := &Account{ID: 11, Type: AccountTypeAPIKey, Platform: PlatformOpenAI}
	svc := rejectionService()
	handlers := map[string]func(c *gin.Context, resp *http.Response) int{
		"responses": func(c *gin.Context, resp *http.Response) int {
			_, err := svc.handleErrorResponse(c.Request.Context(), resp, c, account, nil, "gpt-5.1")
			require.Error(t, err)
			return c.Writer.Status()
		},
		"chat completions": func(c *gin.Context, resp *http.Response) int {
			_, err := svc.handleCompatErrorResponse(resp, c, account, writeChatCompletionsError, "gpt-5.1")
			require.Error(t, err)
			return c.Writer.Status()
		},
	}
	for adapter, write := range handlers {
		t.Run(adapter, func(t *testing.T) {
			t.Run("ambiguous 400", func(t *testing.T) {
				for _, body := range []string{genericRejection, relayUnclassified400} {
					state, c, rec := responsesGroupFixture(t)
					resp := rejectionResponse(http.StatusBadRequest, body)
					_, terminal := svc.groupFailoverHTTPError(c, account, resp, []byte(body), true)
					require.False(t, terminal)
					state.observeUpstreamResult(c.Request.Context(), resp, nil)
					require.Equal(t, http.StatusBadRequest, write(c, resp))
					require.Equal(t, http.StatusBadRequest, rec.Code)
					require.False(t, IsOpsRequestScopedError(c), "an ambiguous 400 may still rotate accounts in this group")
					require.True(t, state.Active())
					require.True(t, state.CanRetryForward())
				}
			})
			t.Run("deterministic 400 stays request scoped", func(t *testing.T) {
				const body = `{"error":{"type":"invalid_request_error","message":"invalid input"}}`
				state, c, rec := responsesGroupFixture(t)
				resp := rejectionResponse(http.StatusBadRequest, body)
				_, terminal := svc.groupFailoverHTTPError(c, account, resp, []byte(body), true)
				require.True(t, terminal)
				require.Equal(t, http.StatusBadRequest, write(c, resp))
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.True(t, IsOpsRequestScopedError(c))
				require.False(t, state.Active())
			})
			t.Run("another response stays request scoped", func(t *testing.T) {
				state, c, _ := responsesGroupFixture(t)
				judged := rejectionResponse(http.StatusBadRequest, genericRejection)
				_, terminal := svc.groupFailoverHTTPError(c, account, judged, []byte(genericRejection), true)
				require.False(t, terminal)
				require.True(t, state.Active())
				// A 400 that never passed the group-failover filter (a local
				// error, a later compatibility retry) keeps the #5479 verdict.
				require.Equal(t, http.StatusBadRequest, write(c, rejectionResponse(http.StatusBadRequest, genericRejection)))
				require.True(t, IsOpsRequestScopedError(c))
			})
			t.Run("switch off stays request scoped", func(t *testing.T) {
				state, c, rec := responsesGroupFixture(t)
				state.Close()
				require.Equal(t, http.StatusBadRequest, write(c, rejectionResponse(http.StatusBadRequest, genericRejection)))
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.True(t, IsOpsRequestScopedError(c), "#5479 keeps deterministic 400s away from every account")
			})
		})
	}
	t.Run("marker is nil safe", func(t *testing.T) {
		require.False(t, groupFailoverAmbiguousRejectionMarked(nil, nil))
		require.False(t, groupFailoverAmbiguousRejectionMarked(&gin.Context{}, rejectionResponse(http.StatusBadRequest, genericRejection)))
	})
}

// Review #6 regression: the truncated body of an effort rejection is terminal,
// so the native adapter returns before its effort downgrade or request-filtered
// replay and the client still receives the deterministic 400.
func TestGroupFailoverTruncatedRejectionNeverRotates(t *testing.T) {
	account := &Account{ID: 11, Type: AccountTypeAPIKey, Platform: PlatformOpenAI}
	svc := rejectionService()
	const truncated = `{"error":{"type":"invalid_request_error","code":"unsupported_value","param":"reasoning_effort","message":"Unsupported value: 'xhigh'`
	state, c, rec := responsesGroupFixture(t)
	resp := rejectionResponse(http.StatusBadRequest, truncated)
	_, terminal := svc.groupFailoverHTTPError(c, account, resp, []byte(truncated), false)
	require.True(t, terminal)
	require.False(t, state.Active(), "an unreadable rejection is closed before any compatibility retry")
	require.False(t, groupFailoverAmbiguousRejectionMarked(c, resp))
	_, err := svc.handleErrorResponse(c.Request.Context(), resp, c, account, nil, "gpt-5.1")
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.True(t, IsOpsRequestScopedError(c))
	require.False(t, state.ForwardFailure(c.Request.Context()))
}

// Review #6 at the adapter seam: a truncated effort rejection reaches neither
// the effort downgrade nor any replay. The stub counts every upstream send.
func TestGroupFailoverTruncatedEffortRejectionNeverReplays(t *testing.T) {
	const effortRejection = `{"error":{"type":"invalid_request_error","code":"unsupported_value","param":"reasoning_effort","message":"Unsupported reasoning_effort. Supported values are: low, medium, high."}}`
	reject := func(complete bool) *http.Response {
		var reader io.Reader = strings.NewReader(effortRejection)
		if !complete {
			// The transport cut the body short: a read error follows the prefix.
			reader = &openAIStreamReadThenErrorCloser{reader: strings.NewReader(effortRejection), err: io.ErrUnexpectedEOF}
		}
		return &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(reader)}
	}
	success := func() *http.Response {
		return openAIResetRetryStreamResponse("ok", io.NopCloser(strings.NewReader(openAIResetRetryCompletedStream)))
	}
	activate := func(t *testing.T, c *gin.Context) *APIKeyGroupFailover {
		t.Helper()
		state := NewAPIKeyGroupFailover()
		t.Cleanup(state.Finish)
		id := int64(1)
		key := &APIKey{ID: 7, UserID: 8, User: &User{ID: 8}, GroupID: &id, GroupIDs: []int64{1, 2}, Group: &Group{ID: 1, Platform: PlatformOpenAI}}
		require.True(t, state.ActivateForPath(context.Background(), key, []byte(`{"model":"gpt-5.5","stream":true,"input":"hi"}`), true, "/v1/responses"))
		state.Select(key)
		c.Request = c.Request.WithContext(WithAPIKeyGroupFailover(c.Request.Context(), state))
		return state
	}
	type rejectionAdapter struct {
		forward       func(svc *OpenAIGatewayService, ctx context.Context, c *gin.Context, account *Account, body []byte) error
		requestScoped bool // the ordinary error handler records the #5479 verdict
	}
	adapters := map[string]rejectionAdapter{
		"native": {requestScoped: true, forward: func(svc *OpenAIGatewayService, ctx context.Context, c *gin.Context, account *Account, body []byte) error {
			_, err := svc.Forward(ctx, c, account, body)
			return err
		}},
		"passthrough": {forward: func(svc *OpenAIGatewayService, ctx context.Context, c *gin.Context, account *Account, body []byte) error {
			_, err := svc.forwardOpenAIPassthrough(ctx, c, account, body, body, "gpt-5.5", false, nil, true, time.Now())
			return err
		}},
	}
	for adapter, adapterCase := range adapters {
		forward := adapterCase.forward
		t.Run(adapter, func(t *testing.T) {
			t.Run("truncated body never reaches the effort downgrade", func(t *testing.T) {
				upstream := &openAIResetRetryUpstream{responses: []*http.Response{reject(false), success()}}
				c, rec, body, svc := newOpenAIResetRetryForward(t, upstream, nil)
				state := activate(t, c)
				require.Error(t, forward(svc, c.Request.Context(), c, newOpenAIResetRetryAccount(), body))
				require.Len(t, upstream.bodies, 1, "no same-account effort retry, no account or group replay")
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.False(t, state.Active())
				require.Equal(t, adapterCase.requestScoped, IsOpsRequestScopedError(c))
				require.False(t, state.ForwardFailure(c.Request.Context()))
				require.Nil(t, state.Next(c.Request.Context()))
			})
			t.Run("complete body keeps the effort downgrade", func(t *testing.T) {
				// Switch-off control: the same stub would retry with a lower effort.
				upstream := &openAIResetRetryUpstream{responses: []*http.Response{reject(true), success()}}
				c, _, body, svc := newOpenAIResetRetryForward(t, upstream, nil)
				require.NoError(t, forward(svc, c.Request.Context(), c, newOpenAIResetRetryAccount(), body))
				require.Len(t, upstream.bodies, 2)
			})
			t.Run("complete invalid_request_error stays terminal", func(t *testing.T) {
				// A determined request error ends the request under group failover;
				// the in-group rotation of an ambiguous 400 does not apply to it.
				upstream := &openAIResetRetryUpstream{responses: []*http.Response{reject(true), success()}}
				c, rec, body, svc := newOpenAIResetRetryForward(t, upstream, nil)
				state := activate(t, c)
				require.Error(t, forward(svc, c.Request.Context(), c, newOpenAIResetRetryAccount(), body))
				require.Len(t, upstream.bodies, 1)
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.False(t, state.Active())
			})
		})
	}
}
