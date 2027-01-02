package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

type apiKeyGroupFailoverContextKey struct{}

// APIKeyGroupFailover belongs to one HTTP request, never a cached key/session.
// Every attempt gets a fresh Gin context. Input, exclusions and the logical
// request's global RPM admission survive; target-group policies are rechecked.
type APIKeyGroupFailover struct {
	mu                           sync.Mutex
	body                         []byte
	releaseBody                  func()
	keyID, userID, groupID       int64
	visited                      map[int64]bool
	configured                   map[int64]bool
	path                         string
	lastGroup, progress          bool
	groupOnly                    bool // never cleared by another account's failure
	upstreamAttempted            bool
	active, closed, output, miss bool
	userRPMCounted               bool
	upstreamObserved             bool
	headerTimeoutRetries         int
	firstOutputTimeouts          int // site silence switches, not billable header retries
	affinity                     *groupFailoverAffinity
	streaming                    bool
	parent                       context.Context
	cancel                       context.CancelCauseFunc
	silenceDeadline              time.Time
	silenceTimer                 *time.Timer
	streamCommitted              bool // actual wire commitment, not a staged Gin write
	httpBudget                   *openAIHTTPBudget
	// Supplementary capacity hints, never admission or account selection.
	// A failed probe keeps an alternative possible for this request.
	alternativeProbes map[int64]apiKeyGroupAlternativeProbe
}

type apiKeyGroupAlternativeProbe struct {
	model string
	// alternative is also true for an inconclusive probe: unknown capacity
	// keeps the alternative possible, never "unavailable".
	alternative bool
}

func NewAPIKeyGroupFailover() *APIKeyGroupFailover {
	return &APIKeyGroupFailover{visited: make(map[int64]bool)}
}

func APIKeyGroupFailoverFromContext(ctx context.Context) *APIKeyGroupFailover {
	state, _ := ctx.Value(apiKeyGroupFailoverContextKey{}).(*APIKeyGroupFailover)
	return state
}

func (s *APIKeyService) APIKeyGroupFailoverEnabled(ctx context.Context) bool {
	if s == nil {
		return false
	}
	enabled, err := s.multiGroupEnabled(ctx)
	if err != nil || !enabled {
		return false
	}
	policy, ok := s.groupPolicy.(interface{ APIKeyGroupFailoverEnabled(context.Context) bool })
	return ok && policy.APIKeyGroupFailoverEnabled(ctx)
}

func (s *APIKeyGroupFailover) Activate(key *APIKey, body []byte, enabled bool) bool {
	return s.ActivateForPath(context.Background(), key, body, enabled, "/v1/responses")
}

// ActivateForPath runs after auth and body admission. Each fresh attempt checks
// current permissions; never expand the original destination set during replay.
func (s *APIKeyGroupFailover) ActivateForPath(ctx context.Context, key *APIKey, body []byte, enabled bool, path string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = false
	if !enabled || s.closed || s.output || s.progress || key == nil || key.User == nil || key.TeamID != nil || key.PrimaryOnlyGroupID() != 0 {
		return false
	}
	ids := key.ConfiguredGroupIDs()
	if len(ids) < 2 {
		return false
	}
	if s.body == nil {
		// Ingress already enforces the route's size limit. Replay shares its
		// memory budget instead of imposing a second byte limit.
		if len(body) == 0 || ctx.Err() != nil {
			return false
		}
		// A Gin attempt releases its own ingress reservation on return. Charge
		// the replay copy separately until the outer HTTP coordinator closes;
		// also leave room for the JSON decoder and strings while validating.
		memory, release := pkghttputil.WithRequestBodyMemoryScope(ctx)
		n := int64(len(body))
		if pkghttputil.ReserveRequestBodyMemory(memory, 4*n) != nil {
			release()
			logger.FromContext(ctx).Debug("gateway.group_failover_replay_budget_exhausted", zap.Int64("body_bytes", n))
			return false
		}
		if !safeGroupFailoverBody(body, path) {
			release()
			return false
		}
		pkghttputil.ReleaseRequestBodyMemory(memory, 3*n)
		s.streaming = gjson.GetBytes(body, "stream").Bool()
		s.body, s.releaseBody = bytes.Clone(body), release
		s.keyID, s.userID, s.path = key.ID, key.UserID, path
		s.configured = make(map[int64]bool, len(ids))
		for _, id := range ids {
			s.configured[id] = true
		}
	} else if key.ID != s.keyID || key.UserID != s.userID || path != s.path || !bytes.Equal(body, s.body) {
		return false
	}
	s.active, s.lastGroup = true, false
	return true
}

func (s *APIKeyGroupFailover) Active() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active && !s.closed && !s.output
}

func (s *APIKeyGroupFailover) Retrying() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.visited) > 0
}

func (s *APIKeyGroupFailover) Excludes(id int64) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.visited[id] || (s.configured != nil && !s.configured[id])
}

// Do not sacrifice the final group's account retries for an inactive,
// disallowed or empty binding. Quality routing already probes all candidates;
// sticky/price routing may have stopped early, so only check until we find one.
func (s *APIKeyGroupFailover) checkAlternatives(ctx context.Context, router APIKeyGroupRouter, candidates []apiKeyGroupCandidate, selected int64, model string) {
	probeCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	for _, candidate := range candidates {
		group := candidate.key.Group
		if group.ID == selected || group.Platform != PlatformOpenAI || s.Excludes(group.ID) {
			continue
		}
		// Selection probes always supersede an older hint, including errors:
		// unknown capacity must not suppress a later group attempt.
		alternative := candidate.probeFailed || candidate.availability.Available
		if !candidate.probed {
			if cached, ok := s.cachedAlternative(group.ID, model); ok {
				if cached {
					return
				}
				continue
			}
			if probeCtx.Err() != nil {
				return
			}
			availability, err := router.ProbeAPIKeyGroup(probeCtx, group, model, "token")
			alternative = err != nil || probeCtx.Err() != nil || availability.Available
		}
		s.rememberAlternative(group.ID, model, alternative)
		if alternative {
			return
		}
	}
	s.mu.Lock()
	s.lastGroup = true
	s.mu.Unlock()
}

func (s *APIKeyGroupFailover) cachedAlternative(groupID int64, model string) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	probe, ok := s.alternativeProbes[groupID]
	return probe.alternative, ok && probe.model == model
}

func (s *APIKeyGroupFailover) rememberAlternative(groupID int64, model string, alternative bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.alternativeProbes == nil {
		s.alternativeProbes = make(map[int64]apiKeyGroupAlternativeProbe)
	}
	s.alternativeProbes[groupID] = apiKeyGroupAlternativeProbe{model: model, alternative: alternative}
}

// HasAlternative keeps the existing account retry path on the last routable
// group. A probe is a hint, never permission to skip a target's admission.
func (s *APIKeyGroupFailover) HasAlternative() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.replayableLocked() && s.hasAlternativeLocked()
}

func (s *APIKeyGroupFailover) replayableLocked() bool {
	return s.active && !s.closed && !s.output && !s.progress && s.groupID != 0 && !s.visited[s.groupID] &&
		(s.parent == nil || s.parent.Err() == nil)
}

func (s *APIKeyGroupFailover) hasAlternativeLocked() bool {
	return !s.lastGroup && len(s.visited)+1 < len(s.configured)
}

func (s *APIKeyGroupFailover) Select(key *APIKey) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == nil || key.Group == nil || key.Group.Platform != PlatformOpenAI || key.GroupID == nil || !s.configured[*key.GroupID] || s.visited[*key.GroupID] {
		s.closed = true
		s.stopSilenceLocked()
		return
	}
	s.groupID = *key.GroupID
	s.armSilenceLocked()
}

// Close permanently ends eligibility on policy rejection, cancellation,
// uncertain accounting, panic or a response-writer observation bypass.
func (s *APIKeyGroupFailover) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.stopSilenceLocked()
	if s.releaseBody != nil {
		s.releaseBody()
		s.body, s.releaseBody = nil, nil
	}
}

// OutputStarted includes headers, Flush and keepalives, not just semantic bytes.
func (s *APIKeyGroupFailover) OutputStarted() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.output = true
}

// restrictToGroup preserves account recovery, but a later selection miss or
// transport error must never turn an ambiguous rejection into cross-group replay.
func (s *APIKeyGroupFailover) restrictToGroup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groupOnly = true
}

// CapacityMiss certifies a real local account-selection capacity failure.
// Forward errors use ForwardFailure after policy/accounting checks instead.
func (s *APIKeyGroupFailover) CapacityMiss(ctx context.Context) bool {
	return s.certifyFailure(ctx, false)
}

// CanRetryForward checks this attempt without consuming the group. The account
// scheduler must be allowed to choose a different account in this group first.
func (s *APIKeyGroupFailover) CanRetryForward() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.upstreamObserved && s.replayableLocked() && s.hasAlternativeLocked()
}

// ForwardFailure requires fresh transport evidence. It is NOT proof that the
// provider did no work. The handler must also reject policy/ownership errors.
func (s *APIKeyGroupFailover) ForwardFailure(ctx context.Context) bool {
	return s.certifyFailure(ctx, true)
}

// Reset before EVERY native HTTP attempt, including internal compatibility
// retries. An earlier network response must not license a later local denial.
func (s *APIKeyGroupFailover) beginUpstreamAttempt() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.upstreamAttempted = true
	s.upstreamObserved = false
}

// Called at the native HTTP transport boundary AFTER local service admission.
// A generic error returned by doOpenAIUpstream is not sufficient. Accept real
// HTTP responses or typed network/timeout failures, never arbitrary 4xx/5xx
// manufactured by a handler or a local error string. This is NOT an unsent proof.
func (s *APIKeyGroupFailover) observeUpstreamResult(ctx context.Context, resp *http.Response, err error) {
	if s == nil {
		return
	}
	observed := resp != nil && resp.StatusCode >= 100
	var opErr *net.OpError
	var dnsErr *net.DNSError
	var timeout net.Error
	var phase *openAIHTTPPhaseTimeout
	var silent *firstOutputTimeoutError
	if err != nil && (errors.As(context.Cause(ctx), &phase) || errors.Is(context.Cause(ctx), context.DeadlineExceeded)) {
		observed = true
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		observed = observed || errors.As(err, &opErr) || errors.As(err, &dnsErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &phase) || errors.As(err, &silent) || (errors.As(err, &timeout) && timeout.Timeout())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.upstreamAttempted = true
	s.upstreamObserved = observed
}

func (s *APIKeyGroupFailover) AddHeaderTimeoutRetries(count int) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headerTimeoutRetries += count
}

func (s *APIKeyGroupFailover) HeaderTimeoutRetries() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.headerTimeoutRetries
}

func (s *APIKeyGroupFailover) certifyFailure(ctx context.Context, forward bool) bool {
	if s == nil || ctx.Err() != nil || InflightReservationFromContext(ctx).Uncertain() || TeamRequestFromContext(ctx).Uncertain() || OpenAIAgentRecoveryNoReplay(ctx) {
		return false
	}
	// Read before locking the group. Account scheduling has its own mutex.
	timeouts := RequestFailoverFromContext(ctx).firstOutputTimeoutCount()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.groupOnly || !s.replayableLocked() {
		return false
	}
	if (forward && !s.upstreamObserved) || (!forward && s.upstreamAttempted) {
		return false
	}
	// A capacity-only attempt may have no account loop at all.
	s.firstOutputTimeouts = max(s.firstOutputTimeouts, timeouts)
	s.visited[s.groupID] = true
	s.miss = true
	return true
}

func (s *APIKeyGroupFailover) CertifiedMiss() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.miss && !s.output && !s.progress && !s.closed
}

// Next runs only after the complete previous admission/handler has unwound.
func (s *APIKeyGroupFailover) Next(ctx context.Context) []byte {
	if s == nil || ctx.Err() != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.miss || s.closed || s.output || s.progress || s.groupOnly || s.lastGroup || len(s.visited) >= len(s.configured) || (s.parent != nil && s.parent.Err() != nil) {
		return nil
	}
	s.miss, s.active, s.groupID = false, false, 0
	s.upstreamAttempted, s.upstreamObserved = false, false
	return s.body
}

// UserRPMCounted is deliberately independent of Active: a later attempt can
// lose replay eligibility, but must not double-count this logical request.
func (s *APIKeyGroupFailover) UserRPMCounted(userID int64) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userID == userID && s.userRPMCounted
}

func (s *APIKeyGroupFailover) MarkUserRPMCounted(userID int64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.userID == userID && s.keyID != 0 {
		s.userRPMCounted = true
	}
}

// Explicit session labels are routing hints, not upstream response ownership.
// Do not normalize conflicting aliases or invalid labels into shared bindings.
func GroupFailoverClientSession(h http.Header) (id, kind string, valid bool) {
	for name, values := range h {
		var currentKind string
		switch http.CanonicalHeaderKey(name) {
		case "Session-Id", "Session_id", "X-Session-Id", "X-Session_id":
			currentKind = openAIClientSessionKindSession
		case "Conversation-Id", "Conversation_id":
			currentKind = openAIClientSessionKindThread
		default:
			continue
		}
		if len(values) != 1 {
			return "", "", false
		}
		if strings.IndexFunc(values[0], func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
			return "", "", false
		}
		value := strings.TrimSpace(values[0])
		if value == "" || sanitizeSessionID(value) != value {
			return "", "", false
		}
		if id != "" && (value != id || kind != currentKind) {
			return "", "", false
		}
		id, kind = value, currentKind
	}
	return id, kind, true
}

func SafeGroupFailoverHeaders(h http.Header, forwardTimeoutHeaders ...bool) bool {
	if _, _, valid := GroupFailoverClientSession(h); !valid {
		return false
	}
	for name := range h {
		switch http.CanonicalHeaderKey(name) {
		case "Session-Id", "Session_id", "X-Session-Id", "X-Session_id", "Conversation-Id", "Conversation_id":
		case "Authorization", "X-Api-Key", "Content-Type", "Content-Length", "Accept", "Accept-Encoding", "Accept-Language", "User-Agent", "Connection", "Host", "X-Request-Id", "X-Client-Request-Id", "X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Real-Ip", "Cf-Connecting-Ip", "Traceparent", "Tracestate":
		case "X-Stainless-Lang", "X-Stainless-Package-Version", "X-Stainless-Os", "X-Stainless-Arch",
			"X-Stainless-Runtime", "X-Stainless-Runtime-Version", "X-Stainless-Async", "X-Stainless-Retry-Count":
		case "X-Stainless-Read-Timeout":
			if len(forwardTimeoutHeaders) > 0 && forwardTimeoutHeaders[0] {
				return false
			}
		default:
			return false
		}
	}
	return h.Get("Content-Encoding") == ""
}
