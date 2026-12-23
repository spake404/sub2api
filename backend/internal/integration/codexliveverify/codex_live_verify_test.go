package codexliveverify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type liveAuthPayload struct {
	AccessToken string `json:"accessToken"`
	Account     struct {
		ID       string `json:"id"`
		PlanType string `json:"planType"`
	} `json:"account"`
	User struct {
		ID string `json:"id"`
	} `json:"user"`
}

func loadLiveAuth(t *testing.T) liveAuthPayload {
	t.Helper()
	path := strings.TrimSpace(os.Getenv("SUB2_LIVE_AUTH_FILE"))
	if path == "" {
		t.Skip("SUB2_LIVE_AUTH_FILE not set")
	}
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var auth liveAuthPayload
	if gjson.GetBytes(raw, "accounts.0.credentials.access_token").Exists() {
		auth.AccessToken = gjson.GetBytes(raw, "accounts.0.credentials.access_token").String()
		auth.Account.ID = gjson.GetBytes(raw, "accounts.0.credentials.chatgpt_account_id").String()
		auth.Account.PlanType = gjson.GetBytes(raw, "accounts.0.credentials.plan_type").String()
		auth.User.ID = gjson.GetBytes(raw, "accounts.0.credentials.chatgpt_user_id").String()
	} else {
		require.NoError(t, json.Unmarshal(raw, &auth))
	}
	require.NotEmpty(t, auth.AccessToken)
	require.NotEmpty(t, auth.Account.ID)
	return auth
}

type liveAccountRepo struct {
	service.AccountRepository
	mu      sync.Mutex
	account *service.Account
}

func (r *liveAccountRepo) GetByID(_ context.Context, _ int64) (*service.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.account, nil
}

func (r *liveAccountRepo) GetOpenAITurnAdmission(_ context.Context, _ int64) (*service.Account, *service.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.account, nil, nil
}

func (r *liveAccountRepo) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	return nil
}

type capturedWire struct {
	URL      string
	Headers  http.Header
	Body     []byte
	RespHdr  http.Header
	RespBody string
	Status   int
}

type wireInspectingUpstream struct {
	delegate service.HTTPUpstream
	mu       sync.Mutex
	wires    []capturedWire
}

func (u *wireInspectingUpstream) record(req *http.Request, resp *http.Response) {
	var bodyCopy []byte
	if req.GetBody != nil {
		if rc, err := req.GetBody(); err == nil {
			bodyCopy, _ = io.ReadAll(rc)
			_ = rc.Close()
		}
	}
	var respHdr http.Header
	var respBodyPreview string
	status := 0
	if resp != nil {
		respHdr = resp.Header.Clone()
		status = resp.StatusCode
		if status >= 400 && resp.Body != nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			respBodyPreview = string(b)
			resp.Body = io.NopCloser(bytes.NewReader(b))
		}
	}
	u.mu.Lock()
	u.wires = append(u.wires, capturedWire{
		URL:      req.URL.String(),
		Headers:  req.Header.Clone(),
		Body:     bodyCopy,
		RespHdr:  respHdr,
		RespBody: respBodyPreview,
		Status:   status,
	})
	u.mu.Unlock()
}

func (u *wireInspectingUpstream) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	var saved []byte
	if req.Body != nil {
		saved, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(saved))
		req.ContentLength = int64(len(saved))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(saved)), nil
		}
	}
	resp, err := u.delegate.Do(req, proxyURL, accountID, accountConcurrency)
	u.record(req, resp)
	return resp, err
}

func (u *wireInspectingUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	var saved []byte
	if req.Body != nil {
		saved, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(saved))
		req.ContentLength = int64(len(saved))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(saved)), nil
		}
	}
	resp, err := u.delegate.DoWithTLS(req, proxyURL, accountID, accountConcurrency, profile)
	u.record(req, resp)
	return resp, err
}

func (u *wireInspectingUpstream) reset() {
	u.mu.Lock()
	u.wires = nil
	u.mu.Unlock()
}

func (u *wireInspectingUpstream) last() capturedWire {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.wires) == 0 {
		return capturedWire{}
	}
	return u.wires[len(u.wires)-1]
}

func TestLiveProbeModels(t *testing.T) {
	auth := loadLiveAuth(t)
	cfg := &config.Config{}
	upstream := repository.NewHTTPUpstream(cfg)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://chatgpt.com/backend-api/codex/models?client_version=0.172.0", nil)
	require.NoError(t, err)
	req.Host = "chatgpt.com"
	req.Header.Set("Authorization", "Bearer "+auth.AccessToken)
	req.Header.Set("chatgpt-account-id", auth.Account.ID)
	req.Header.Set("User-Agent", service.CodexCanonicalUserAgent())
	req.Header.Set("originator", "codex_cli_rs")
	req.Header.Set("version", service.CodexCanonicalClientVersion())
	req.Header.Set("Accept", "application/json")

	proxyURL := strings.TrimSpace(os.Getenv("SUB2_LIVE_PROXY"))
	if proxyURL == "" {
		proxyURL = "http://127.0.0.1:7897"
	}
	resp, err := upstream.Do(req, proxyURL, 1, 5)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	t.Logf("models status=%d bytes=%d", resp.StatusCode, len(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("models failed status=%d body=%s", resp.StatusCode, string(body))
	}
	var slugs []string
	gjson.GetBytes(body, "models.#.slug").ForEach(func(_, v gjson.Result) bool {
		slugs = append(slugs, v.String())
		return true
	})
	t.Logf("available models (%d): %v", len(slugs), slugs)

	// Minimal direct POST probe to see if this token's client_id is accepted by /backend-api/codex/responses
	minPayload := []byte(`{"model":"gpt-5.6-sol","instructions":"Reply OK.","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}],"stream":true,"store":false}`)
	postReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://chatgpt.com/backend-api/codex/responses", bytes.NewReader(minPayload))
	require.NoError(t, err)
	postReq.Host = "chatgpt.com"
	postReq.Header.Set("Authorization", "Bearer "+auth.AccessToken)
	postReq.Header.Set("chatgpt-account-id", auth.Account.ID)
	postReq.Header.Set("User-Agent", service.CodexCanonicalUserAgent())
	postReq.Header.Set("originator", "codex_cli_rs")
	postReq.Header.Set("version", service.CodexCanonicalClientVersion())
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("Accept", "text/event-stream")
	postReq.Header.Set("session-id", uuid.NewString())
	postResp, err := upstream.Do(postReq, proxyURL, 1, 5)
	require.NoError(t, err)
	defer func() { _ = postResp.Body.Close() }()
	postBody, _ := io.ReadAll(postResp.Body)
	t.Logf("direct POST /responses status=%d body_preview=%.300s", postResp.StatusCode, string(postBody))
}

// buildLargeReferenceDoc produces ~2,400 tokens of deterministic structured technical text
// so that Turn 1 immediately exceeds OpenAI's 1,024-token prompt cache threshold.
func buildLargeReferenceDoc(tag string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "=== SYSTEM ARCHITECTURE SPECIFICATION [%s] ===\n", tag)
	for i := 1; i <= 48; i++ {
		fmt.Fprintf(&b,
			"Module-%02d (SubSystem-Alpha-%02d): Handles distributed shard coordination, Raft quorum lease validation, "+
				"idempotent write-ahead journal compaction, adaptive backpressure windowing (min_window=%d, max_window=%d), "+
				"deterministic session affinity routing over consistent ring partition #%03d, and zero-copy frame serialization.\n",
			i, i, i*16, i*128, i*7,
		)
	}
	return b.String()
}

func TestLiveCodexMultiModeCacheHitRate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	auth := loadLiveAuth(t)

	proxyURL := strings.TrimSpace(os.Getenv("SUB2_LIVE_PROXY"))
	if proxyURL == "" {
		proxyURL = "http://127.0.0.1:7897"
	}
	model := strings.TrimSpace(os.Getenv("SUB2_LIVE_MODEL"))
	if model == "" {
		model = "gpt-5.4"
	}

	proxyID := int64(1)
	proxyObj := &service.Proxy{
		ID:       proxyID,
		Protocol: "http",
		Host:     "127.0.0.1",
		Port:     7897,
		Status:   service.StatusActive,
	}

	cfg := &config.Config{}
	inspector := &wireInspectingUpstream{delegate: repository.NewHTTPUpstream(cfg)}
	repo := &liveAccountRepo{}
	gw := service.NewOpenAIGatewayService(
		repo, nil, nil, nil, nil, nil, nil, nil, cfg,
		nil, nil, service.NewBillingService(cfg, nil), nil, nil,
		inspector, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil,
	)
	t.Cleanup(gw.CloseOpenAIWSPool)

	newAccount := func(id int64, passthrough bool) *service.Account {
		return &service.Account{
			ID:          id,
			Name:        fmt.Sprintf("live-plus-%d", id),
			Platform:    service.PlatformOpenAI,
			Type:        service.AccountTypeOAuth,
			Status:      service.StatusActive,
			Schedulable: true,
			Concurrency: 5,
			ProxyID:     &proxyID,
			Proxy:       proxyObj,
			Credentials: map[string]any{
				"access_token":       auth.AccessToken,
				"chatgpt_account_id": auth.Account.ID,
				"chatgpt_user_id":    auth.User.ID,
				"plan_type":          auth.Account.PlanType,
			},
			Extra: map[string]any{
				"openai_oauth_passthrough": passthrough,
				"openai_ws_force_http":     true,
			},
		}
	}

	apiKey := &service.APIKey{ID: 8801, UserID: 1001}

	questions := []string{
		"According to Module-05, what are its min_window and max_window values? Reply in one short sentence.",
		"Now check Module-14: what consistent ring partition number does it use? Reply in one short sentence.",
		"Compare Module-05 and Module-22 max_window values and state their difference in one short sentence.",
		"Finally check Module-33: what are its min_window, max_window, and partition number? Reply in one short sentence.",
	}

	// 1 & 2: Official Codex CLI (/v1/responses, non-passthrough & passthrough)
	for _, tc := range []struct {
		name        string
		passthrough bool
		accountID   int64
	}{
		{name: "1_Codex_Responses_Transformed", passthrough: false, accountID: 101},
		{name: "2_Codex_Responses_Passthrough", passthrough: true, accountID: 102},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := newAccount(tc.accountID, tc.passthrough)
			repo.mu.Lock()
			repo.account = acc
			repo.mu.Unlock()

			clientSessionUUID := uuid.NewString()
			clientThreadUUID := uuid.NewString()
			clientInstallUUID := uuid.NewString()
			refDoc := buildLargeReferenceDoc(tc.name + "-" + clientSessionUUID[:8])

			inputItems := []map[string]any{
				{
					"type": "message",
					"role": "developer",
					"content": []map[string]any{
						{"type": "input_text", "text": "You are a precise architecture assistant. Use the following specification:\n\n" + refDoc},
					},
				},
			}

			turnState := ""
			for turnIdx, q := range questions {
				inputItems = append(inputItems, map[string]any{
					"type": "message",
					"role": "user",
					"content": []map[string]any{
						{"type": "input_text", "text": q},
					},
				})

				reqMap := map[string]any{
					"model":               model,
					"instructions":        "Answer concisely and accurately based on the specification.",
					"input":               inputItems,
					"stream":              false,
					"store":               false,
					"parallel_tool_calls": true,
					"prompt_cache_key":    clientSessionUUID,
					"reasoning":           map[string]any{"effort": "low"},
					"client_metadata": map[string]any{
						"x-codex-installation-id": clientInstallUUID,
						"session_id":              clientSessionUUID,
						"thread_id":               clientThreadUUID,
						"x-codex-window-id":       clientThreadUUID + ":0",
					},
				}
				bodyBytes, err := json.Marshal(reqMap)
				require.NoError(t, err)

				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(bodyBytes))
				c.Set("api_key", apiKey)
				c.Request.Header.Set("Content-Type", "application/json")
				c.Request.Header.Set("User-Agent", "codex_cli_rs/0.172.0 (Windows NT 10.0; x86_64) xterm-256color")
				c.Request.Header.Set("originator", "codex_cli_rs")
				c.Request.Header.Set("version", "0.172.0")
				c.Request.Header.Set("session-id", clientSessionUUID)
				c.Request.Header.Set("thread-id", clientThreadUUID)
				c.Request.Header.Set("x-codex-installation-id", clientInstallUUID)
				c.Request.Header.Set("x-codex-window-id", clientThreadUUID+":0")
				c.Request.Header.Set("x-codex-exclude", "tools")
				c.Request.Header.Set("x-codex-beta-features", "remote_compaction_v2")
				if turnState != "" {
					c.Request.Header.Set("x-codex-turn-state", turnState)
				}

				inspector.reset()
				res, err := gw.Forward(context.Background(), c, acc, bodyBytes)
				if err != nil {
					t.Logf("wire status=%d resp_hdr=%v resp_body=%s", inspector.last().Status, inspector.last().RespHdr, inspector.last().RespBody)
				}
				require.NoError(t, err, "turn %d failed: %s", turnIdx+1, rec.Body.String())
				require.NotNil(t, res)

				wire := inspector.last()
				outSessionHyphen := wire.Headers.Get("session-id")
				outSessionUnder := wire.Headers.Get("session_id")
				outThread := wire.Headers.Get("thread-id")
				outCacheKey := gjson.GetBytes(wire.Body, "prompt_cache_key").String()
				outMetaSession := gjson.GetBytes(wire.Body, "client_metadata.session_id").String()
				outExclude := wire.Headers.Get("x-codex-exclude")
				outInclude := gjson.GetBytes(wire.Body, "include").Raw
				outTurnStateSent := wire.Headers.Get("x-codex-turn-state")
				respTurnState := rec.Header().Get("X-Codex-Turn-State")
				if respTurnState != "" {
					turnState = respTurnState
				}

				// Verify strict Codex alignment invariants!
				require.NotEmpty(t, outSessionHyphen, "outbound session-id header must be present")
				_, uuidErr := uuid.Parse(outSessionHyphen)
				require.NoError(t, uuidErr, "outbound session-id must be valid UUID")
				require.Equal(t, outSessionHyphen, outCacheKey, "outbound session-id header must equal body prompt_cache_key")
				require.Equal(t, outSessionHyphen, outMetaSession, "outbound session-id header must equal client_metadata.session_id")
				require.Equal(t, outSessionHyphen, outSessionUnder, "outbound session_id must match session-id")
				require.NotEmpty(t, outThread, "outbound thread-id must be present")
				require.Equal(t, "tools", outExclude, "x-codex-exclude must pass through for Codex CLI")
				require.Contains(t, outInclude, "reasoning.encrypted_content", "include must carry reasoning.encrypted_content")

				replyText := gjson.GetBytes(rec.Body.Bytes(), "output.#(type==\"message\").content.0.text").String()
				hitRate := 0.0
				if res.Usage.InputTokens > 0 {
					hitRate = float64(res.Usage.CacheReadInputTokens) * 100.0 / float64(res.Usage.InputTokens)
				}
				t.Logf("[%s] Turn %d | HTTP=%d | Model=%s | Input=%d | Cached=%d (%.1f%%) | Output=%d | Latency=%dms | session-id==cache_key=%v (%s) | turn_state_sent=%v->recv=%v | Reply=%q",
					tc.name, turnIdx+1, wire.Status, res.UpstreamResponseModel,
					res.Usage.InputTokens, res.Usage.CacheReadInputTokens, hitRate, res.Usage.OutputTokens,
					res.Duration.Milliseconds(),
					outSessionHyphen == outCacheKey, outSessionHyphen,
					outTurnStateSent != "", respTurnState != "",
					replyText,
				)

				inputItems = append(inputItems, map[string]any{
					"type": "message",
					"role": "assistant",
					"content": []map[string]any{
						{"type": "output_text", "text": replyText},
					},
				})
				time.Sleep(400 * time.Millisecond)
			}
		})
	}

	// 3: Claude Code (/v1/messages -> ForwardAsAnthropic)
	t.Run("3_ClaudeCode_Messages", func(t *testing.T) {
		acc := newAccount(103, false)
		repo.mu.Lock()
		repo.account = acc
		repo.mu.Unlock()

		claudeSessionUUID := uuid.NewString()
		refDoc := buildLargeReferenceDoc("ClaudeCode-" + claudeSessionUUID[:8])
		userIDJSON, _ := json.Marshal(map[string]string{
			"device_id":    strings.Repeat("a", 64),
			"account_uuid": "",
			"session_id":   claudeSessionUUID,
		})

		var messages []map[string]any
		for turnIdx, q := range questions {
			messages = append(messages, map[string]any{
				"role":    "user",
				"content": q,
			})
			reqMap := map[string]any{
				"model":      "claude-sonnet-4-5",
				"max_tokens": 256,
				"stream":     false,
				"metadata": map[string]any{
					"user_id": string(userIDJSON),
				},
				"system": []map[string]any{
					{
						"type":          "text",
						"text":          "You are a precise architecture assistant. Use the following specification:\n\n" + refDoc,
						"cache_control": map[string]any{"type": "ephemeral"},
					},
				},
				"messages": messages,
			}
			bodyBytes, err := json.Marshal(reqMap)
			require.NoError(t, err)

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(bodyBytes))
			c.Set("api_key", apiKey)
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("User-Agent", "claude-cli/1.0.50 (external, cli)")
			c.Request.Header.Set("anthropic-version", "2023-06-01")

			inspector.reset()
			res, err := gw.ForwardAsAnthropic(context.Background(), c, acc, bodyBytes, "", model)
			require.NoError(t, err, "turn %d failed: %s", turnIdx+1, rec.Body.String())
			require.NotNil(t, res)

			wire := inspector.last()
			outSessionHyphen := wire.Headers.Get("session-id")
			outThread := wire.Headers.Get("thread-id")
			outCacheKey := gjson.GetBytes(wire.Body, "prompt_cache_key").String()
			outExclude := wire.Headers.Get("x-codex-exclude")
			outTurnStateSent := wire.Headers.Get("x-codex-turn-state")

			require.NotEmpty(t, outSessionHyphen)
			_, uuidErr := uuid.Parse(outSessionHyphen)
			require.NoError(t, uuidErr)
			require.Equal(t, outSessionHyphen, outCacheKey, "Messages bridge session-id header must equal body prompt_cache_key")
			require.Equal(t, outSessionHyphen, outThread, "Messages bridge thread-id must be populated")
			if turnIdx > 0 {
				require.NotEmpty(t, outTurnStateSent, "Messages bridge must replay upstream turn-state on follow-up turns")
			}
			require.Empty(t, outExclude, "Conservative policy: do not force x-codex-exclude on third-party clients")

			replyText := gjson.GetBytes(rec.Body.Bytes(), "content.#(type==\"text\").text").String()
			hitRate := 0.0
			if res.Usage.InputTokens > 0 {
				hitRate = float64(res.Usage.CacheReadInputTokens) * 100.0 / float64(res.Usage.InputTokens)
			}
			t.Logf("[3_ClaudeCode_Messages] Turn %d | HTTP=%d | Model=%s | Input=%d | Cached=%d (%.1f%%) | Output=%d | Latency=%dms | session-id==cache_key=%v (%s) | turn_state_sent=%v | Reply=%q",
				turnIdx+1, wire.Status, res.UpstreamResponseModel,
				res.Usage.InputTokens, res.Usage.CacheReadInputTokens, hitRate, res.Usage.OutputTokens,
				res.Duration.Milliseconds(),
				outSessionHyphen == outCacheKey, outSessionHyphen,
				outTurnStateSent != "",
				replyText,
			)

			messages = append(messages, map[string]any{
				"role":    "assistant",
				"content": replyText,
			})
			time.Sleep(400 * time.Millisecond)
		}
	})

	// 4: Standard Chat Completions (/v1/chat/completions -> ForwardAsChatCompletions)
	t.Run("4_ChatCompletions_Client", func(t *testing.T) {
		acc := newAccount(104, false)
		repo.mu.Lock()
		repo.account = acc
		repo.mu.Unlock()

		chatTag := uuid.NewString()[:8]
		refDoc := buildLargeReferenceDoc("ChatCompletions-" + chatTag)
		messages := []map[string]any{
			{
				"role":    "system",
				"content": "You are a precise architecture assistant. Use the following specification:\n\n" + refDoc,
			},
		}

		for turnIdx, q := range questions {
			messages = append(messages, map[string]any{
				"role":    "user",
				"content": q,
			})
			reqMap := map[string]any{
				"model":            model,
				"stream":           false,
				"reasoning_effort": "low",
				"messages":         messages,
			}
			bodyBytes, err := json.Marshal(reqMap)
			require.NoError(t, err)

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(bodyBytes))
			c.Set("api_key", apiKey)
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("User-Agent", "OpenAI/Python 1.65.0")

			inspector.reset()
			res, err := gw.ForwardAsChatCompletions(context.Background(), c, acc, bodyBytes, "", "")
			require.NoError(t, err, "turn %d failed: %s", turnIdx+1, rec.Body.String())
			require.NotNil(t, res)

			wire := inspector.last()
			outSessionHyphen := wire.Headers.Get("session-id")
			outThread := wire.Headers.Get("thread-id")
			outCacheKey := gjson.GetBytes(wire.Body, "prompt_cache_key").String()
			outExclude := wire.Headers.Get("x-codex-exclude")
			outTurnStateSent := wire.Headers.Get("x-codex-turn-state")

			require.NotEmpty(t, outSessionHyphen)
			_, uuidErr := uuid.Parse(outSessionHyphen)
			require.NoError(t, uuidErr)
			require.Equal(t, outSessionHyphen, outCacheKey, "ChatCompletions bridge session-id header must equal body prompt_cache_key")
			require.Equal(t, outSessionHyphen, outThread, "ChatCompletions bridge thread-id must be populated")
			if turnIdx > 0 {
				require.NotEmpty(t, outTurnStateSent, "ChatCompletions bridge must replay upstream turn-state on follow-up turns")
			}
			require.Empty(t, outExclude, "Conservative policy: do not force x-codex-exclude on third-party clients")

			replyText := gjson.GetBytes(rec.Body.Bytes(), "choices.0.message.content").String()
			hitRate := 0.0
			if res.Usage.InputTokens > 0 {
				hitRate = float64(res.Usage.CacheReadInputTokens) * 100.0 / float64(res.Usage.InputTokens)
			}
			t.Logf("[4_ChatCompletions_Client] Turn %d | HTTP=%d | Model=%s | Input=%d | Cached=%d (%.1f%%) | Output=%d | Latency=%dms | session-id==cache_key=%v (%s) | turn_state_sent=%v | Reply=%q",
				turnIdx+1, wire.Status, res.UpstreamResponseModel,
				res.Usage.InputTokens, res.Usage.CacheReadInputTokens, hitRate, res.Usage.OutputTokens,
				res.Duration.Milliseconds(),
				outSessionHyphen == outCacheKey, outSessionHyphen,
				outTurnStateSent != "",
				replyText,
			)

			messages = append(messages, map[string]any{
				"role":    "assistant",
				"content": replyText,
			})
			time.Sleep(400 * time.Millisecond)
		}
	})
}
