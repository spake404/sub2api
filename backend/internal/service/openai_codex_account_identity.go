package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const codexAccountIdentityNamespaceVersion = "v1"

const codexAccountIdentitySourceContextKey = "openai_codex_account_identity_source"

// prepareCodexAccountIdentitySource resolves credential shadows once per selected
// attempt. The handler reuses gin.Context across failover attempts, so every entry
// point overwrites the staged source before projecting outbound identity.
func (s *OpenAIGatewayService) prepareCodexAccountIdentitySource(ctx context.Context, c *gin.Context, account *Account) (*Account, error) {
	source := account
	if account != nil && account.IsShadow() {
		resolved, err := resolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return nil, err
		}
		source = resolved
	}
	if c != nil {
		c.Set(codexAccountIdentitySourceContextKey, source)
	}
	return source, nil
}

func codexAccountIdentitySource(c *gin.Context, fallback *Account) *Account {
	if c != nil {
		if staged, ok := c.Get(codexAccountIdentitySourceContextKey); ok {
			if source, ok := staged.(*Account); ok && source != nil {
				return source
			}
		}
	}
	return fallback
}

// codexClientSessionID returns the client's own session header, before any
// outbound rewrite.
func codexClientSessionID(c *gin.Context) string {
	if c == nil || c.Request == nil {
		return ""
	}
	return extractClientSessionID(c.Request.Header)
}

// codexAccountIdentityNamespace returns a stable, credential-scoped namespace.
// Multiple local rows that use the same ChatGPT account intentionally share the
// same namespace. Setup tokens use an irreversible bearer fingerprint because
// they have no refresh lifecycle or imported account metadata. Refreshable OAuth
// otherwise falls back only to a persistent fingerprint seed: local row IDs are
// deployment-relative and must never become upstream identity.
func codexAccountIdentityNamespace(account *Account) string {
	if account != nil && account.AuthConnectionID != "" {
		return "connection:" + account.AuthConnectionID
	}
	if account == nil || !account.IsOpenAIOAuthLike() {
		return ""
	}
	if upstreamAccountID := strings.TrimSpace(account.GetChatGPTAccountID()); upstreamAccountID != "" {
		if upstreamUserID := strings.TrimSpace(account.GetCredential("chatgpt_user_id")); upstreamUserID != "" {
			return "chatgpt:" + upstreamAccountID + ":user:" + upstreamUserID
		}
		return "chatgpt:" + upstreamAccountID
	}
	if seed, ok := codexFingerprintSeed(account.Extra); ok {
		return "seed:" + seed
	}
	if account.Type == AccountTypeSetupToken {
		if token := strings.TrimSpace(account.GetOpenAIAccessToken()); token != "" {
			sum := sha256.Sum256([]byte("openai-setup-token:" + token))
			return fmt.Sprintf("setup-token:%x", sum[:16])
		}
	}
	return ""
}

// isolateOpenAIUpstreamSessionID preserves the existing API-key isolation while
// adding the selected OAuth credential namespace. A scheduler failover therefore
// cannot send the same session/conversation identity through two upstream accounts.
func isolateOpenAIUpstreamSessionID(apiKeyID int64, account *Account, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	namespace := codexAccountIdentityNamespace(account)
	if namespace == "" {
		return isolateOpenAISessionID(apiKeyID, raw)
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("u%d:a%s:%s", apiKeyID, namespace, raw)))
	return fmt.Sprintf("%x", sum[:8])
}

// resolveCodexUpstreamSessionUUID derives a deterministic UUIDv4 for a Codex
// session/cache key, matching the exact namespace used for prompt_cache_key and
// client_metadata.session_id so that outbound `session-id` / `session_id`
// headers and body cache keys never diverge.
func resolveCodexUpstreamSessionUUID(apiKeyID int64, account *Account, raw string) string {
	return resolveCodexUpstreamIdentityUUID(apiKeyID, account, "session", raw)
}

// resolveCodexUpstreamIdentityUUID derives a deterministic UUIDv4 for a Codex
// identity kind ("session", "thread", "prompt-cache", etc.), falling back to
// an API-key-scoped UUIDv4 when the account has no upstream credential namespace.
func resolveCodexUpstreamIdentityUUID(apiKeyID int64, account *Account, kind, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if codexAccountIdentityNamespace(account) != "" {
		return scopeCodexAccountIdentityValue(account, apiKeyID, kind, raw)
	}
	return deriveStableUUIDv4(fmt.Sprintf(
		"sub2api:codex-account-identity:%s:user:%d:kind:%s:value:%s",
		codexAccountIdentityNamespaceVersion,
		apiKeyID,
		kind,
		raw,
	))
}

// setCodexSessionHeaders writes the canonical hyphenated `session-id` header
// expected by the ChatGPT/Codex Responses backend for cache affinity, alongside
// `session_id` for legacy compatibility.
func setCodexSessionHeaders(headers http.Header, sessionUUID string) {
	sessionUUID = strings.TrimSpace(sessionUUID)
	if headers == nil || sessionUUID == "" {
		return
	}
	headers.Set("session-id", sessionUUID)
	headers.Set("session_id", sessionUUID)
}

// ensureCodexFallbackThreadHeader populates `thread-id` from the resolved
// outbound `session-id` when the caller did not supply an explicit `thread-id`.
// Must run AFTER applyCodexAccountIdentityHeaders so the synthesized UUID is
// not double-namespaced.
func ensureCodexFallbackThreadHeader(headers http.Header) {
	if headers == nil || strings.TrimSpace(headers.Get("thread-id")) != "" {
		return
	}
	if sid := strings.TrimSpace(headers.Get("session-id")); sid != "" {
		headers.Set("thread-id", sid)
	}
}

func scopeCodexAccountIdentityValue(account *Account, apiKeyID int64, kind, raw string) string {
	raw = strings.TrimSpace(raw)
	namespace := codexAccountIdentityNamespace(account)
	if raw == "" || namespace == "" {
		return raw
	}
	return deriveStableUUIDv4(fmt.Sprintf(
		"sub2api:codex-account-identity:%s:user:%d:account:%s:kind:%s:value:%s",
		codexAccountIdentityNamespaceVersion,
		apiKeyID,
		namespace,
		kind,
		raw,
	))
}

var codexAccountIdentityFields = []struct {
	name string
	kind string
}{
	{name: "installation_id", kind: "installation"},
	{name: "x-codex-installation-id", kind: "installation"},
	{name: "session_id", kind: "session"},
	{name: "session-id", kind: "session"},
	{name: "thread_id", kind: "thread"},
	{name: "thread-id", kind: "thread"},
	{name: "parent_thread_id", kind: "thread"},
	{name: "x-codex-parent-thread-id", kind: "thread"},
	{name: "turn_id", kind: "turn"},
	{name: "turn-id", kind: "turn"},
	{name: "window_id", kind: "window"},
	{name: "x-codex-window-id", kind: "window"},
	{name: "x-client-request-id", kind: "request"},
}

func shouldApplyCodexAccountIdentity(account *Account) bool {
	return account != nil && (account.UsesOpenAICodexProtocol() || codexAccountIdentityNamespace(account) != "")
}

func applyCodexAccountIdentityFields(values map[string]any, account *Account, apiKeyID int64) bool {
	if values == nil || !shouldApplyCodexAccountIdentity(account) {
		return false
	}
	changed := false
	for _, field := range codexAccountIdentityFields {
		raw, ok := values[field.name].(string)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		next := resolveCodexUpstreamIdentityUUID(apiKeyID, account, field.kind, raw)
		if next != raw {
			values[field.name] = next
			changed = true
		}
	}
	return changed
}

func applyCodexAccountIdentityEmbeddedMetadata(values map[string]any, account *Account, apiKeyID int64) bool {
	raw, ok := values[openAIWSTurnMetadataHeader].(string)
	if !ok || strings.TrimSpace(raw) == "" {
		return false
	}
	metadata := map[string]any{}
	if err := decodeOpenAIJSONUseNumber([]byte(raw), &metadata); err != nil || metadata == nil {
		return false
	}
	if !applyCodexAccountIdentityFields(metadata, account, apiKeyID) {
		return false
	}
	rebuilt, err := marshalCodexTurnMetadata(metadata)
	if err != nil {
		return false
	}
	values[openAIWSTurnMetadataHeader] = string(rebuilt)
	return true
}

// codexPromptCacheKeyKind scopes a prompt_cache_key that names the client's
// session in the session namespace, so it stays equal to the scoped session.
// Codex derives the key from its session-id header, which matches
// client_metadata.session_id except on an ephemeral fork such as thread/sample:
// the fork names itself in the metadata but keeps its parent's header and key.
// When the caller provided neither bodySessionID nor any session header (e.g.,
// a plain /v1/responses request carrying only prompt_cache_key), prompt_cache_key
// IS the sole session seed and must also use the "session" namespace so the
// synthesized `session-id` header and body `prompt_cache_key` remain identical.
func codexPromptCacheKeyKind(promptCacheKey, bodySessionID string, clientSessionIDs ...string) string {
	hasAnyExplicitSession := strings.TrimSpace(bodySessionID) != ""
	for _, sessionID := range append([]string{bodySessionID}, clientSessionIDs...) {
		trimmed := strings.TrimSpace(sessionID)
		if trimmed != "" {
			hasAnyExplicitSession = true
			if promptCacheKey == trimmed {
				return "session"
			}
		}
	}
	if !hasAnyExplicitSession {
		return "session"
	}
	return "prompt-cache"
}

func applyCodexAccountIdentityClientMetadataMap(requestBody map[string]any, account *Account, apiKeyID int64, clientSessionIDs ...string) bool {
	if requestBody == nil || !shouldApplyCodexAccountIdentity(account) {
		return false
	}
	changed := applyCodexAccountIdentitySectionMap(requestBody, account, apiKeyID, clientSessionIDs...)
	if response, ok := requestBody["response"].(map[string]any); ok {
		if applyCodexAccountIdentitySectionMap(response, account, apiKeyID, clientSessionIDs...) {
			changed = true
		}
	}
	return changed
}

func applyCodexAccountIdentitySectionMap(requestBody map[string]any, account *Account, apiKeyID int64, clientSessionIDs ...string) bool {
	if requestBody == nil || !shouldApplyCodexAccountIdentity(account) {
		return false
	}
	changed := false
	clientMetadata, _ := requestBody["client_metadata"].(map[string]any)
	originalBodySessionID := ""
	if clientMetadata != nil {
		originalBodySessionID, _ = clientMetadata["session_id"].(string)
		if applyCodexAccountIdentityFields(clientMetadata, account, apiKeyID) {
			changed = true
		}
		if applyCodexAccountIdentityEmbeddedMetadata(clientMetadata, account, apiKeyID) {
			changed = true
		}
	}
	if raw, ok := requestBody["prompt_cache_key"].(string); ok && strings.TrimSpace(raw) != "" {
		kind := codexPromptCacheKeyKind(raw, originalBodySessionID, clientSessionIDs...)
		next := resolveCodexUpstreamIdentityUUID(apiKeyID, account, kind, raw)
		if next != raw {
			requestBody["prompt_cache_key"] = next
			changed = true
		}
	}
	return changed
}

// applyCodexAccountIdentityClientMetadataRaw scopes only the small identity
// subobjects with gjson/sjson. The passthrough hot path never unmarshals the
// potentially multi-megabyte request body.
func applyCodexAccountIdentityClientMetadataRaw(body []byte, account *Account, apiKeyID int64, clientSessionIDs ...string) ([]byte, bool, error) {
	if len(body) == 0 || !shouldApplyCodexAccountIdentity(account) {
		return body, false, nil
	}
	root := parseRawJSONView(body)
	if !root.IsObject() {
		return body, false, nil
	}

	next := body
	changed := false
	for _, prefix := range []string{"", "response."} {
		originalBodySessionID := ""
		if cm := root.Get(prefix + "client_metadata"); cm.IsObject() {
			clientMetadata := map[string]any{}
			if err := decodeOpenAIJSONUseNumber([]byte(cm.Raw), &clientMetadata); err != nil {
				return body, false, fmt.Errorf("decode client_metadata for account identity: %w", err)
			}
			originalBodySessionID, _ = clientMetadata["session_id"].(string)
			metadataChanged := applyCodexAccountIdentityFields(clientMetadata, account, apiKeyID)
			if applyCodexAccountIdentityEmbeddedMetadata(clientMetadata, account, apiKeyID) {
				metadataChanged = true
			}
			if metadataChanged {
				raw, err := json.Marshal(clientMetadata)
				if err != nil {
					return body, false, fmt.Errorf("encode account-scoped client_metadata: %w", err)
				}
				var setErr error
				next, setErr = sjson.SetRawBytes(next, prefix+"client_metadata", raw)
				if setErr != nil {
					return body, false, fmt.Errorf("splice account-scoped client_metadata: %w", setErr)
				}
				changed = true
			}
		}
		if promptCacheKey := root.Get(prefix + "prompt_cache_key"); promptCacheKey.Type == gjson.String && strings.TrimSpace(promptCacheKey.String()) != "" {
			raw := promptCacheKey.String()
			kind := codexPromptCacheKeyKind(raw, originalBodySessionID, clientSessionIDs...)
			scoped := resolveCodexUpstreamIdentityUUID(apiKeyID, account, kind, raw)
			if scoped != raw {
				rewritten, err := sjson.SetBytes(next, prefix+"prompt_cache_key", scoped)
				if err != nil {
					return body, false, fmt.Errorf("splice account-scoped prompt_cache_key: %w", err)
				}
				next = rewritten
				changed = true
			}
		}
	}
	return next, changed, nil
}

func applyCodexAccountIdentityHeaders(headers http.Header, account *Account, apiKeyID int64) {
	if headers == nil || !shouldApplyCodexAccountIdentity(account) {
		return
	}
	for _, field := range codexAccountIdentityFields {
		// Session headers (`session-id` / `session_id`) are rebuilt separately
		// by each request builder so they stay synchronized with prompt_cache_key
		// and ephemeral fork parent affinity.
		if field.name == "session_id" || field.name == "session-id" {
			continue
		}
		raw := strings.TrimSpace(headers.Get(field.name))
		if raw != "" {
			headers.Set(field.name, resolveCodexUpstreamIdentityUUID(apiKeyID, account, field.kind, raw))
		}
	}
	if raw := strings.TrimSpace(headers.Get(openAIWSTurnMetadataHeader)); raw != "" {
		metadata := map[string]any{}
		if err := json.Unmarshal([]byte(raw), &metadata); err == nil && metadata != nil && applyCodexAccountIdentityFields(metadata, account, apiKeyID) {
			if rebuilt, err := marshalCodexTurnMetadata(metadata); err == nil {
				headers.Set(openAIWSTurnMetadataHeader, string(rebuilt))
			}
		}
	}
}
