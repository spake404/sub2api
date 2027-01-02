//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupFailoverHTTPBudgetsSurviveFreshGin(t *testing.T) {
	for _, phase := range []string{"upload_timeout", "pre_output_budget"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cfg := &config.Config{}
				if phase == "upload_timeout" {
					cfg.Gateway.OpenAIUploadTimeoutSeconds = 3
				} else {
					cfg.Gateway.OpenAIPreOutputBudgetSeconds = 3
				}
				svc := &OpenAIGatewayService{cfg: cfg}
				root := WithAPIKeyGroupFailover(context.Background(), NewAPIKeyGroupFailover())
				attempt := func() (*http.Request, *openAIHTTPPhaseGuard) {
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					ctx := svc.withOpenAIHTTPBudget(root, c)
					req := httptest.NewRequest(http.MethodPost, "https://example.test/v1/responses", nil).WithContext(ctx)
					return svc.guardOpenAIHTTPRequest(req, &Account{ID: 1, Platform: PlatformOpenAI})
				}
				firstReq, first := attempt()
				time.Sleep(2 * time.Second)
				first.close()
				nextReq, next := attempt()
				defer next.close()
				require.Same(t, firstReq.Context().Value(openAIHTTPBudgetKey{}), nextReq.Context().Value(openAIHTTPBudgetKey{}))
				time.Sleep(1500 * time.Millisecond)
				synctest.Wait()
				var phaseErr *openAIHTTPPhaseTimeout
				require.ErrorAs(t, context.Cause(nextReq.Context()), &phaseErr)
				require.Equal(t, phase, phaseErr.phase)
			})
		})
	}
}

func TestGroupFailoverProbeSkipsModelCooldown(t *testing.T) {
	base, group := issue1081RoutingContext(t, true, []int64{1})
	account := issue1081RoutingAccount(10, 1, 1)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	openai := &OpenAIGatewayService{cfg: cfg}
	router := GatewayGroupRouter{GatewayService: &GatewayService{accountRepo: newGroupAwareMockRepo([]Account{account}), cfg: cfg}, OpenAI: openai}
	transient := openai.getOpenAIAccountModelTransientState()
	model := openAIAccountModelTransientModel(canonicalOpenAIAccountSchedulingModel(&account, issue1081RoutingModel))
	transient.recordFailure(account.ID, model, time.Now())
	transient.recordFailure(account.ID, model, time.Now())
	state := NewAPIKeyGroupFailover()
	key := &APIKey{ID: 1, UserID: 8, User: &User{ID: 8}, GroupIDs: []int64{1, 2}, GroupID: &group.ID, Group: group}
	require.True(t, state.Activate(key, []byte(`{"model":"fixture","input":"ok"}`), true))
	ctx := WithAPIKeyGroupFailover(base, state)
	probe, err := router.ProbeAPIKeyGroup(ctx, group, issue1081RoutingModel, "token")
	require.NoError(t, err)
	require.False(t, probe.Available)
	probe, err = router.ProbeAPIKeyGroup(base, group, issue1081RoutingModel, "token")
	require.NoError(t, err)
	require.True(t, probe.Available, "disabled must not apply the new probe")
	const public = "fixture-public-alias"
	openai.channelService = newTestChannelService(makeStandardRepo(Channel{
		ID: 3, Status: StatusActive, GroupIDs: []int64{group.ID},
		ModelMapping: map[string]map[string]string{PlatformOpenAI: {public: issue1081RoutingModel}},
	}, map[int64]string{group.ID: PlatformOpenAI}))
	probe, err = router.ProbeAPIKeyGroup(ctx, group, public, "token")
	require.NoError(t, err)
	require.False(t, probe.Available, "public alias must not escape the mapped model's cooldown")
	transient.recordSuccess(account.ID, model)
	for _, name := range []string{issue1081RoutingModel, public} {
		probe, err = router.ProbeAPIKeyGroup(ctx, group, name, "token")
		require.NoError(t, err)
		require.True(t, probe.Available, "probe and final selection must use the same model: %s", name)
	}
}

// No per-group timer: slow failures can still recover within the shared window.
// Neither five slow groups nor twenty faster groups incur a timeout surcharge.
func TestGroupFailoverSlowFailuresSwitchWithoutGroupTimer(t *testing.T) {
	for _, groups := range []int{5, 20} {
		t.Run(map[int]string{5: "five_groups", 20: "twenty_groups"}[groups], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				state := NewAPIKeyGroupFailover()
				defer state.Close()
				parent, cancel := context.WithCancel(context.Background())
				defer cancel()
				ctx := WithAPIKeyGroupFailover(parent, state)
				body := []byte(`{"model":"fixture","input":"hello","stream":true}`)
				ids := make([]int64, groups)
				for i := range ids {
					ids[i] = int64(i + 1)
				}
				key := &APIKey{ID: 7, UserID: 8, User: &User{ID: 8}, GroupIDs: ids}
				start := time.Now()
				pause := 65 * time.Second
				if groups == 20 {
					pause = 29 * time.Second
				}
				for i, id := range ids {
					key.GroupID, key.Group = &id, &Group{ID: id, Platform: PlatformOpenAI}
					require.True(t, state.Activate(key, body, true))
					state.Select(key)
					require.Equal(t, i+1 < len(ids), state.HasAlternative(), "every remaining group is a real alternative")
					require.Equal(t, i+1 < len(ids), state.SuppressHeartbeat(), "heartbeat waits only while another group could serve")
					req := httptest.NewRequest(http.MethodPost, "https://example.test/v1/responses", nil).WithContext(ctx)
					req, guard := guardGroupFailoverAttempt(req)
					require.NotNil(t, guard, "the final group shares the same silence budget")
					require.NoError(t, req.Context().Err())
					time.Sleep(pause)
					require.NoError(t, req.Context().Err(), "group %d: silence alone must not cancel the attempt", id)
					require.Equal(t, i+1 < len(ids), state.SuppressHeartbeat())
					guard.close()
					state.beginUpstreamAttempt()
					state.observeUpstreamResult(ctx, &http.Response{StatusCode: 502}, nil)
					require.True(t, state.ForwardFailure(ctx), "group %d: an explicit upstream failure certifies the move", id)
					if i+1 < len(ids) {
						require.Equal(t, body, state.Next(ctx))
					} else {
						require.Nil(t, state.Next(ctx), "the last group keeps its ordinary account retries")
						require.False(t, state.SuppressHeartbeat(), "the last group keeps its normal heartbeat")
					}
				}
				require.Equal(t, time.Duration(groups)*pause, time.Since(start))
				require.Zero(t, state.HeaderTimeoutRetries(), "no synthetic timeout surcharge was added")
				require.NoError(t, parent.Err(), "the inbound request is never canceled by the group logic")
			})
		})
	}
}

func TestGroupFailoverAbsoluteSilenceBudget(t *testing.T) {
	for _, mode := range []string{"detached", "heartbeat_on_last_group", "waiting_for_slot", "usage", "semantic", "nonstream", "off", "closed", "client_cancel"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				state := NewAPIKeyGroupFailover()
				defer state.Close()
				client, disconnect := context.WithCancel(context.Background())
				defer disconnect()
				ctx := WithAPIKeyGroupFailover(client, state)
				ids := []int64{1, 2, 3}
				if mode == "heartbeat_on_last_group" {
					ids = ids[:2]
				}
				key := &APIKey{ID: 7, UserID: 8, User: &User{ID: 8}, GroupIDs: ids}
				body := []byte(`{"model":"fixture","input":"hello","stream":true}`)
				if mode == "nonstream" {
					body = []byte(`{"model":"fixture","input":"hello"}`)
				}
				selectGroup := func(id int64) {
					key.GroupID, key.Group = &id, &Group{ID: id, Platform: PlatformOpenAI}
					require.Equal(t, mode != "off", state.ActivateForPath(ctx, key, body, mode != "off", "/v1/responses"))
					if mode != "off" {
						state.Select(key)
					}
				}
				selectGroup(1)
				time.Sleep(480 * time.Second)
				if mode != "off" {
					require.True(t, state.CapacityMiss(ctx))
					require.Equal(t, body, state.Next(ctx))
					selectGroup(2)
				}
				req := httptest.NewRequestWithContext(context.WithoutCancel(ctx), "POST", "/v1/responses", nil)
				var guard *apiKeyGroupAttemptGuard
				if mode != "waiting_for_slot" {
					req, guard = guardGroupFailoverAttempt(req)
					defer guard.close()
				}
				time.Sleep(119 * time.Second)
				require.NoError(t, ctx.Err())
				require.NoError(t, req.Context().Err())
				switch mode {
				case "heartbeat_on_last_group":
					require.True(t, state.BeginHeartbeat())
					state.OutputStarted()
				case "usage":
					state.observeProgress(&OpenAIUsage{InputTokens: 1}, false)
				case "semantic":
					state.observeProgress(nil, true)
				case "closed":
					state.Close()
				case "client_cancel":
					disconnect()
				}
				time.Sleep(time.Second)
				synctest.Wait()
				switch mode {
				case "detached", "heartbeat_on_last_group", "waiting_for_slot":
					require.Error(t, ctx.Err(), "all attempts share the original 600s")
					require.NoError(t, client.Err())
					if mode != "waiting_for_slot" {
						require.Error(t, req.Context().Err())
						require.Equal(t, context.Cause(ctx), context.Cause(req.Context()))
					}
					require.False(t, state.SuppressHeartbeat())
					require.False(t, state.CapacityMiss(ctx))
					require.Nil(t, state.Next(ctx))
					require.Zero(t, state.HeaderTimeoutRetries())
				case "client_cancel":
					require.ErrorIs(t, context.Cause(req.Context()), context.Canceled)
				default:
					time.Sleep(30 * time.Minute)
					require.NoError(t, ctx.Err(), "ineligible and progressing requests have no total runtime cap")
					require.NoError(t, req.Context().Err())
				}
			})
		})
	}
}

func TestGroupFailoverWindowSurvivesAttemptOwnerCleanup(t *testing.T) {
	state, c, _ := failoverWindowFixture(t)
	ctx, cancel := context.WithCancel(c.Request.Context())
	state.observeUpstreamResult(ctx, nil, io.EOF)
	require.True(t, state.ForwardFailure(ctx))
	cancel()
	// Next receives the logical inbound request, not the canceled attempt owner.
	require.NotNil(t, state.Next(c.Request.Context()))
}

// Usage or output observed on the stream ends replay eligibility, but keeps a
// healthy upstream alive: the group logic never cancels on progress.
func TestGroupFailoverProgressEndsReplayNotTheAttempt(t *testing.T) {
	for _, reason := range []string{"usage", "output"} {
		t.Run(reason, func(t *testing.T) {
			state, c, _ := failoverWindowFixture(t)
			req := httptest.NewRequest(http.MethodPost, "https://example.test/v1/responses", nil).WithContext(c.Request.Context())
			req, guard := guardGroupFailoverAttempt(req)
			require.NotNil(t, guard)
			defer guard.close()
			if reason == "usage" {
				state.observeProgress(&OpenAIUsage{InputTokens: 1}, false)
			} else {
				state.OutputStarted()
			}
			select {
			case <-req.Context().Done():
				t.Fatal("progress must keep a healthy upstream alive")
			case <-time.After(150 * time.Millisecond):
			}
			require.False(t, state.SuppressHeartbeat())
			require.False(t, state.HasAlternative())
			require.False(t, state.ForwardFailure(c.Request.Context()), "observed usage must never be replayed")
		})
	}
}

func TestGroupFailoverClientCancelReachesDetachedAttempt(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	state := NewAPIKeyGroupFailover()
	id := int64(1)
	key := &APIKey{ID: 7, UserID: 8, User: &User{ID: 8}, GroupID: &id, GroupIDs: []int64{1, 2}, Group: &Group{ID: 1, Platform: PlatformOpenAI}}
	require.True(t, state.Activate(key, []byte(`{"model":"fixture","input":"hello","stream":true}`), true))
	state.Select(key)
	ctx := WithAPIKeyGroupFailover(root, state)
	// Model egress detachment: cancellation must be relayed by the group guard.
	req := httptest.NewRequest(http.MethodPost, "https://example.test/v1/responses", nil).WithContext(context.WithoutCancel(ctx))
	req, guard := guardGroupFailoverAttempt(req)
	require.NotNil(t, guard)
	defer guard.close()
	cancel()
	select {
	case <-req.Context().Done():
		require.ErrorIs(t, req.Context().Err(), context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("detached pre-output attempt ignored client cancellation")
	}
	require.False(t, state.SuppressHeartbeat())
}

func TestGroupFailoverNonStreamingHasNoGuard(t *testing.T) {
	state := NewAPIKeyGroupFailover()
	id := int64(1)
	key := &APIKey{ID: 7, UserID: 8, User: &User{ID: 8}, GroupID: &id, GroupIDs: []int64{1, 2}, Group: &Group{ID: 1, Platform: PlatformOpenAI}}
	require.True(t, state.Activate(key, []byte(`{"model":"fixture","input":"hello","stream":false}`), true))
	state.Select(key)
	ctx := WithAPIKeyGroupFailover(context.Background(), state)
	req := httptest.NewRequest(http.MethodPost, "https://example.test/v1/responses", nil).WithContext(ctx)
	_, guard := guardGroupFailoverAttempt(req)
	require.Nil(t, guard, "buffered unary output has no streaming guard")
	require.False(t, state.SuppressHeartbeat())
}

// Upstream keepalive frames are forwarded whole, in order, both while a
// replay is still possible and once it is not; suppression is decided per
// frame and never splits a frame.
func TestGroupFailoverKeepaliveFrameStaysWhole(t *testing.T) {
	state, seeded, _ := failoverWindowFixture(t)
	c, rec := newKeepaliveForwardContext()
	c.Request = seeded.Request
	pr, pw := io.Pipe()
	defer pw.Close()
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: pr}
	svc := newKeepaliveForwardService(0)
	svc.cfg = &config.Config{} // No periodic heartbeat: exercise upstream framing only.
	finished := make(chan error, 1)
	go func() {
		_, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, &Account{ID: 1, Platform: PlatformOpenAI}, time.Now(), "fixture", "fixture")
		finished <- err
	}()
	_, err := io.WriteString(pw, "event: keepalive\n"+upstreamKeepaliveData+"\n")
	require.NoError(t, err)
	// Let the rest of the same event arrive after a pause. Its prefix and suffix
	// stay suppressed as one frame; the next frame must be intact.
	time.Sleep(210 * time.Millisecond)
	// Semantic output on the stream ends replay eligibility, so the frames
	// that follow are forwarded whole instead of suppressed.
	state.observeProgress(nil, true)
	require.False(t, state.SuppressHeartbeat())
	_, err = io.WriteString(pw, "\n"+upstreamKeepaliveEvent+"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\nevent: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n")
	require.NoError(t, err)
	_ = pw.Close()
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("stream did not finish")
	}
	body := rec.Body.String()
	require.True(t, strings.HasPrefix(body, upstreamKeepaliveEvent), body)
	require.Equal(t, 1, strings.Count(body, `"type":"keepalive"`), body)
	require.Contains(t, body, `"delta":"ok"`)
}

// A parent that already left forbids any new upstream submission; nothing is
// sent and no timeout is billed.
func TestGroupFailoverCanceledParentNeverSubmits(t *testing.T) {
	state, c, cancel := failoverWindowFixture(t)
	cancel()
	transport := &recordingOKUpstream{}
	svc := &OpenAIGatewayService{httpUpstream: transport}
	req := httptest.NewRequest(http.MethodPost, "https://example.test/v1/responses", nil).WithContext(c.Request.Context())
	account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	resp, err := svc.doOpenAIProxyAttempt(req, account, runtimeProxyEgress{proxyID: 0})
	require.Nil(t, resp)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, transport.calls, "a departed client cannot cause another POST")
	require.False(t, state.ForwardFailure(c.Request.Context()))
}

// The transport can remain active on nothing but keepalives. Neither a
// metadata event nor a ping is enough to keep an eligible request alive.
func TestGroupFailoverResponsesHeartbeatsAreNotProgress(t *testing.T) {
	for _, mode := range []string{"native", "passthrough"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, c, _ := failoverWindowFixture(t)
				ctx := c.Request.Context()
				req, guard := guardGroupFailoverAttempt(c.Request.WithContext(context.WithoutCancel(ctx)))
				require.NotNil(t, guard)
				defer guard.close()
				start := time.Now()
				resp := scriptedStream(req, io.EOF,
					scriptedChunk{time.Second, ": comment\n\n" + upstreamKeepaliveEvent},
					scriptedChunk{time.Second, "event: ping\ndata: {\"type\":\"ping\"}\n\n"},
					scriptedChunk{11 * time.Minute, "data: [DONE]\n\n"})
				defer resp.Body.Close()
				svc := newKeepaliveForwardService(0)
				account := relayTestAccount(1, "https://example.test")
				if mode == "native" {
					_, _ = svc.handleStreamingResponse(ctx, resp, c, account, start, "fixture", "fixture")
				} else {
					_, _ = svc.handleStreamingResponsePassthrough(ctx, resp, c, account, start, "fixture", "fixture")
				}
				require.True(t, GroupFailoverSilenceExpired(ctx))
				require.Equal(t, 10*time.Minute, time.Since(start))
			})
		})
	}
}

// The ordinary first-output reader runs on the final group. Its buffering
// must not hide metered metadata from the protocol reader until expiry.
func TestGroupFailoverLastGroupReadAheadReleasesUsage(t *testing.T) {
	for _, tc := range []struct{ path, payload string }{
		{"/v1/responses", `{"type":"response.in_progress","response":{"usage":{"input_tokens":2}}}`},
		{"/v1/chat/completions", `{"choices":[],"usage":{"prompt_tokens":2}}`},
	} {
		t.Run(strings.TrimPrefix(tc.path, "/v1/"), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				state, c, _ := failoverWindowFixture(t)
				state.lastGroup = true
				account := relayTestAccount(1, "https://example.test")
				flow := enabledTestFailover()
				flow.turn = &failoverTurn{account: account, site: "example.test"}
				ctx := WithRequestFailover(c.Request.Context(), flow)
				req, err := http.NewRequestWithContext(ctx, "POST", "https://example.test"+tc.path, strings.NewReader(`{"model":"fixture","stream":true}`))
				require.NoError(t, err)
				start := time.Now()
				resp, err := sendWithFailover(req, account, func(req *http.Request) (*http.Response, error) {
					return scriptedStream(req, nil, scriptedChunk{time.Second, "data: " + tc.payload + "\n\n"}), nil
				})
				require.NoError(t, err)
				defer resp.Body.Close()
				require.Equal(t, time.Second, time.Since(start))
				time.Sleep(11 * time.Minute)
				require.NoError(t, ctx.Err(), "usage lifts the request-wide limit too")
			})
		})
	}
}

func TestGroupFailoverProgressiveUsageBypassesTransportReadAhead(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		t.Run(map[bool]string{false: "native", true: "passthrough"}[passthrough], func(t *testing.T) {
			state, c, cancel := failoverWindowFixture(t)
			defer cancel()
			account := relayTestAccount(1, "https://example.test")
			settings := DefaultRequestFailoverSettings()
			settings.Enabled = true
			flow := &RequestFailover{settings: settings, maxSwitches: 3, sites: make(map[string]*failedSite)}
			flow.turn = &failoverTurn{account: account, site: "example.test"}
			ctx := context.WithValue(c.Request.Context(), requestFailoverContextKey{}, flow)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.test/v1/responses", strings.NewReader(`{"model":"fixture","input":"hello","stream":true}`))
			require.NoError(t, err)
			req, guard := guardGroupFailoverAttempt(req)
			require.NotNil(t, guard)
			reader, writer := io.Pipe()
			defer writer.Close()
			t.Cleanup(func() { _ = reader.Close() })
			response := make(chan *http.Response, 1)
			errors := make(chan error, 1)
			go func() {
				res, err := sendWithFailover(req, account, func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: reader}, nil
				})
				res, err = guard.finish(res, err)
				response <- res
				errors <- err
			}()
			var resp *http.Response
			select {
			case resp = <-response:
			case <-time.After(250 * time.Millisecond):
				_ = reader.Close()
				t.Fatal("raw transport read-ahead hid the response from the usage parser")
			}
			require.NoError(t, <-errors)
			defer resp.Body.Close()
			parsed := make(chan *OpenAIUsage, 1)
			parseErr := make(chan error, 1)
			go func() {
				svc := newKeepaliveForwardService(0)
				if passthrough {
					res, err := svc.handleStreamingResponsePassthrough(ctx, resp, c, account, time.Now(), "fixture", "fixture")
					parsed <- res.usage
					parseErr <- err
				} else {
					res, err := svc.handleStreamingResponse(ctx, resp, c, account, time.Now(), "fixture", "fixture")
					parsed <- res.usage
					parseErr <- err
				}
			}()
			_, err = io.WriteString(writer, "event: response.in_progress\ndata: {\"type\":\"response.in_progress\",\"response\":{\"usage\":{\"input_tokens\":3,\"output_tokens\":1}}}\n\n")
			require.NoError(t, err)
			select {
			case <-req.Context().Done():
				t.Fatal("progressive usage must keep the attempt alive")
			case <-time.After(650 * time.Millisecond):
			}
			require.False(t, state.HasAlternative(), "observed progressive usage ends replay eligibility")
			_, err = io.WriteString(writer, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_usage\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":3,\"output_tokens\":1}}}\n\n")
			require.NoError(t, err)
			_ = writer.Close()
			select {
			case usage := <-parsed:
				require.Equal(t, 3, usage.InputTokens)
				require.Equal(t, 1, usage.OutputTokens)
				require.NoError(t, <-parseErr)
			case <-time.After(time.Second):
				t.Fatal("stream did not finish")
			}
		})
	}
}
