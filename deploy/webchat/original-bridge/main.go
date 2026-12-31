package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName = "sub2_webchat_session"
	sessionTTL        = 7 * 24 * time.Hour
)

type UserRecord struct {
	LogoutRef        string
	groups           []availableGroupDTO
	read             *readState
	Device, Callback string
	Until            int64
	Images           bool
	Client           browserInfo
	UserID           int64            `json:"user_id"`
	Email            string           `json:"email"`
	Name             string           `json:"name"`
	Role             string           `json:"role"`
	KeyID            int64            `json:"key_id,omitempty"`
	APIKey           string           `json:"api_key"`
	BearerToken      string           `json:"bearer_token,omitempty"`
	AllGroupIDs      []int64          `json:"all_group_ids,omitempty"`
	SelectedGroupID  int64            `json:"selected_group_id,omitempty"`
	ModelGroups      map[string]int64 `json:"model_groups,omitempty"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

type SessionPayload struct {
	Device string
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Exp    int64  `json:"exp"`
}

type Bridge struct {
	submitLocks   [64]sync.Mutex
	sub2apiURL    string
	openwebuiURL  *url.URL
	sub2apiParsed *url.URL
	basePath      string
	dataDir       string
	keyName       string
	secret        []byte
	httpClient    *http.Client
	catalog       *ModelCatalog
	mediaToken    string
	mediaKeys     mediaKeyCache

	mu    sync.RWMutex
	users map[string]UserRecord

	owuiProxy *httputil.ReverseProxy
	v1Proxy   *httputil.ReverseProxy
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadOrCreateSecret(dataDir string) ([]byte, error) {
	if s := strings.TrimSpace(os.Getenv("SESSION_SECRET")); s != "" {
		return []byte(s), nil
	}
	p := filepath.Join(dataDir, "session.secret")
	if b, err := os.ReadFile(p); err == nil && len(bytes.TrimSpace(b)) >= 32 {
		return bytes.TrimSpace(b), nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	hexSecret := hex.EncodeToString(buf)
	if err := os.WriteFile(p, []byte(hexSecret), 0o600); err != nil {
		return nil, err
	}
	return []byte(hexSecret), nil
}

func newBridge() (*Bridge, error) {
	sub2Str := strings.TrimRight(envOr("SUB2API_URL", "http://sub2api:8080"), "/")
	owuiStr := strings.TrimRight(envOr("OPENWEBUI_URL", "http://sub2api-openwebui:8080"), "/")
	basePath := "/" + strings.Trim(envOr("PUBLIC_BASE_PATH", "/chat"), "/")
	dataDir := envOr("DATA_DIR", "/data")
	keyName := envOr("WEBCHAT_KEY_NAME", "WebChat (Auto)")

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	secret, err := loadOrCreateSecret(dataDir)
	if err != nil {
		return nil, err
	}
	owuiParsed, err := url.Parse(owuiStr)
	if err != nil {
		return nil, err
	}
	sub2Parsed, err := url.Parse(sub2Str)
	if err != nil {
		return nil, err
	}

	b := &Bridge{
		sub2apiURL:    sub2Str,
		openwebuiURL:  owuiParsed,
		sub2apiParsed: sub2Parsed,
		basePath:      basePath,
		dataDir:       dataDir,
		keyName:       keyName,
		secret:        secret,
		httpClient:    &http.Client{Timeout: 20 * time.Second},
		catalog:       newModelCatalog(),
		mediaToken:    os.Getenv("WEBCHAT_MEDIA_TOKEN"),
		mediaKeys:     mediaKeyCache{keys: make(map[mediaKeyID]string)},
		users:         make(map[string]UserRecord),
	}
	b.httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	b.owuiProxy = httputil.NewSingleHostReverseProxy(owuiParsed)
	b.owuiProxy.FlushInterval = -1
	origDirector := b.owuiProxy.Director
	b.owuiProxy.Director = func(req *http.Request) {
		origDirector(req)
		req.Host = owuiParsed.Host
		req.Header.Del("X-Sub2-User-Email")
		req.Header.Del("X-Sub2-User-Name")
		req.Header.Del("X-Sub2-User-Role")
		if sess, ok := b.verifySession(req); ok {
			req.Header.Set("X-Sub2-User-Email", sess.Email)
			req.Header.Set("X-Sub2-User-Name", url.PathEscape(sess.Name))
			req.Header.Set("X-Sub2-User-Role", sess.Role)
		}
	}
	b.owuiProxy.ModifyResponse = func(resp *http.Response) error {
		if loc := resp.Header.Get("Location"); loc != "" {
			if strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") && !strings.HasPrefix(loc, b.basePath+"/") && loc != b.basePath {
				resp.Header.Set("Location", b.basePath+loc)
			}
		}
		return nil
	}

	b.v1Proxy = httputil.NewSingleHostReverseProxy(sub2Parsed)
	b.v1Proxy.FlushInterval = -1
	origV1Director := b.v1Proxy.Director
	b.v1Proxy.Director = func(req *http.Request) {
		origV1Director(req)
		req.Host = sub2Parsed.Host
		req.Header.Del(deviceHeader)
		req.Header.Del("Cookie")
	}

	return b, nil
}

func (b *Bridge) signSession(p SessionPayload) (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, b.secret)
	mac.Write([]byte(enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return enc + "." + sig, nil
}

func (b *Bridge) verifySession(r *http.Request) (SessionPayload, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return SessionPayload{}, false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return SessionPayload{}, false
	}
	mac := hmac.New(sha256.New, b.secret)
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return SessionPayload{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return SessionPayload{}, false
	}
	var p SessionPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return SessionPayload{}, false
	}
	if p.Email == "" || time.Now().Unix() > p.Exp {
		return SessionPayload{}, false
	}
	return p, true
}

func (b *Bridge) sub2Request(ctx context.Context, method, path, bearer string, body any) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.sub2apiURL+path, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	if client, ok := ctx.Value(clientCtx{}).(browserInfo); ok {
		req.Header.Set("User-Agent", client.ua)
		if client.addr != "" {
			req.Header.Set("X-Forwarded-For", client.addr)
		}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return data, resp.StatusCode, err
}

var errPanelLimit = errors.New("panel rate limited")

type availableGroupDTO struct {
	Status         string  `json:"status"`
	Images         bool    `json:"allow_image_generation"`
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Platform       string  `json:"platform"`
	RateMultiplier float64 `json:"rate_multiplier"`
}

func (b *Bridge) fetchAvailableGroups(ctx context.Context, bearer string) ([]availableGroupDTO, error) {
	raw, code, err := b.sub2Request(ctx, http.MethodGet, "/api/v1/groups/available", bearer, nil)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		if code == 429 {
			return nil, errPanelLimit
		}
		return nil, fmt.Errorf("groups/available status %d", code)
	}
	var resp struct {
		Data []availableGroupDTO `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// A group-scoped key is never rebound while an earlier reply is streaming.
func (b *Bridge) chatKey(ctx context.Context, rec UserRecord, gid int64) (int64, string, int) {
	lock := &b.submitLocks[(uint64(rec.UserID)*31+uint64(gid))%64]
	lock.Lock()
	defer lock.Unlock()
	current, status := b.validate(ctx, rec, true)
	if status != 200 {
		return 0, "", status
	}
	if !slices.Contains(current.AllGroupIDs, gid) {
		return 0, "", 403
	}
	return b.findChatKey(ctx, current, gid, false)
}
func (b *Bridge) findChatKey(ctx context.Context, current UserRecord, gid int64, locked bool) (int64, string, int) {
	name := fmt.Sprintf("%s [%d]", b.keyName, gid)
	type chatKey struct {
		ID                int64
		Name, Key, Status string
		Groups            []int64 `json:"group_ids"`
	}
	valid := func(k chatKey) bool {
		return k.ID > 0 && k.Key != "" && k.Status == "active" && len(k.Groups) == 1 && k.Groups[0] == gid
	}
	raw, status, err := b.sub2Request(ctx, "GET", "/api/v1/keys?page=1&page_size=100&search="+url.QueryEscape(name), current.BearerToken, nil)
	var list struct{ Data struct{ Items []chatKey } }
	if status == 403 || status == 429 {
		return 0, "", status
	}
	if err != nil || status != 200 || json.Unmarshal(raw, &list) != nil || list.Data.Items == nil {
		return 0, "", 503
	}
	for _, k := range list.Data.Items {
		if k.Name == name {
			if !valid(k) {
				return 0, "", 403
			}
			return k.ID, k.Key, 200
		}
	}
	if !locked {
		unlock, e := b.lockCreation(ctx, current.UserID)
		if e != nil {
			return 0, "", 503
		}
		defer unlock()
		verified, code := b.validate(ctx, current, true)
		if code != 200 {
			return 0, "", code
		}
		if !slices.Contains(verified.AllGroupIDs, gid) {
			return 0, "", 403
		}
		return b.findChatKey(ctx, verified, gid, true)
	}
	raw, status, err = b.sub2Request(ctx, "POST", "/api/v1/keys", current.BearerToken, map[string]any{"name": name, "group_ids": []int64{gid}})
	var created struct{ Data chatKey }
	if status == 403 || status == 429 {
		return 0, "", status
	}
	if err != nil || status/100 != 2 || json.Unmarshal(raw, &created) != nil || created.Data.Name != name || !valid(created.Data) {
		return 0, "", 503
	}
	return created.Data.ID, created.Data.Key, 200
}
func extractBearer(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (b *Bridge) handleSSOExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	bearer := extractBearer(r)
	if bearer == "" {
		http.Error(w, `{"error":"missing bearer token"}`, http.StatusUnauthorized)
		return
	}

	raw, code, err := b.sub2Request(r.Context(), http.MethodGet, "/api/v1/auth/webchat/session?profile=1", bearer, nil)
	if err != nil {
		http.Error(w, `{"error":"upstream auth unavailable"}`, http.StatusBadGateway)
		return
	}
	if code != http.StatusOK {
		if code == 401 {
			var result struct {
				Code string `json:"code"`
			}
			if json.Unmarshal(raw, &result) == nil {
				switch result.Code {
				case "TOKEN_REVOKED", "USER_INACTIVE", "USER_NOT_FOUND", "SESSION_BINDING_MISMATCH":
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(401)
					_ = json.NewEncoder(w).Encode(result)
					return
				}
			}
		}
		if code != 401 && code != 403 && code != 429 {
			code = 503
		}
		http.Error(w, `{"error":"invalid session"}`, code)
		return
	}
	var meResp struct {
		Data struct {
			ID       int64   `json:"id"`
			Email    string  `json:"email"`
			Username string  `json:"username"`
			Role     string  `json:"role"`
			Balance  float64 `json:"balance"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &meResp); err != nil || meResp.Data.Email == "" || meResp.Data.ID <= 0 {
		http.Error(w, `{"error":"invalid user profile"}`, http.StatusUnauthorized)
		return
	}

	displayName := strings.TrimSpace(meResp.Data.Username)
	if displayName == "" {
		displayName = strings.Split(meResp.Data.Email, "@")[0]
	}
	owuiRole := "user"
	if strings.EqualFold(meResp.Data.Role, "admin") {
		owuiRole = "admin"
	}

	rec := UserRecord{LogoutRef: randomID(), read: &readState{}, Device: randomID(), Callback: randomID(), UserID: meResp.Data.ID, Email: meResp.Data.Email, Name: displayName, Role: owuiRole, BearerToken: bearer, Client: clientInfo(r), Until: time.Now().Add(sessionTTL).Unix()}
	prior, _ := b.verifySession(r)
	b.mu.Lock()
	for id, old := range b.users {
		if old.Until <= time.Now().Unix() {
			delete(b.users, id)
		}
	}
	if old, ok := b.users[prior.Device]; ok {
		if old.UserID == rec.UserID && old.Email == rec.Email {
			if old.BearerToken == bearer {
				rec.LogoutRef = old.LogoutRef
			}
			rec.Device = old.Device
			rec.Callback = old.Callback
			rec.SelectedGroupID = old.SelectedGroupID
			rec.ModelGroups = old.ModelGroups
		} else {
			delete(b.users, prior.Device)
		}
	}
	// The live profile check above also authorizes the immediate browser navigation.
	snapshot := rec
	snapshot.read = nil
	ready := make(chan struct{})
	close(ready)
	rec.read.last[0] = &readFlight{record: snapshot, client: rec.Client, status: 200, ready: ready, until: time.Now().Add(readLifetime)}
	b.users[rec.Device] = rec
	b.mu.Unlock()
	token, err := b.signSession(SessionPayload{Device: rec.Device,
		Email: meResp.Data.Email,
		Name:  displayName,
		Role:  owuiRole,
		Exp:   time.Now().Add(sessionTTL).Unix(),
	})
	if err != nil {
		http.Error(w, `{"error":"failed to sign session"}`, http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     b.basePath,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":         true,
		"email":      meResp.Data.Email,
		"name":       displayName,
		"balance":    meResp.Data.Balance,
		"logout_ref": rec.LogoutRef,
	})
}

func (b *Bridge) handleGroupsList(w http.ResponseWriter, r *http.Request) {
	sess, ok := b.verifySession(r)
	_ = sess
	if !ok {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	rec := current(r)
	groups := rec.groups
	type groupOut struct {
		ID             int64   `json:"id"`
		Name           string  `json:"name"`
		Platform       string  `json:"platform"`
		RateMultiplier float64 `json:"rate_multiplier"`
		ModelCount     int     `json:"model_count"`
	}
	items := make([]groupOut, 0, len(groups))
	for _, g := range groups {
		if g.Status != "active" {
			continue
		}
		mc := 0
		if entry, exists := b.catalog.Group(r.Context(), g.ID); exists {
			mc = len(entry.Models)
		}
		if mc == 0 {
			continue
		}
		items = append(items, groupOut{
			ID:             g.ID,
			Name:           g.Name,
			Platform:       g.Platform,
			RateMultiplier: g.RateMultiplier,
			ModelCount:     mc,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"selected_group_id": rec.SelectedGroupID,
		"groups":            items,
	})
}

func (b *Bridge) handleGroupSelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess, ok := b.verifySession(r)
	_ = sess
	if !ok {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	bearer := extractBearer(r)
	if bearer == "" {
		http.Error(w, `{"error":"missing bearer"}`, http.StatusUnauthorized)
		return
	}
	var req struct {
		GroupID int64 `json:"group_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	allIDs := current(r).AllGroupIDs
	allowed := req.GroupID == 0 || slices.Contains(allIDs, req.GroupID)
	if !allowed {
		http.Error(w, `{"error":"group not available"}`, http.StatusForbidden)
		return
	}

	rec := current(r)
	rec.Email = sess.Email
	rec.AllGroupIDs = allIDs
	rec.SelectedGroupID = req.GroupID
	rec.UpdatedAt = time.Now()
	b.saveUser(rec)

	targetGroupIDs := allIDs
	if req.GroupID > 0 {
		targetGroupIDs = []int64{req.GroupID}
	}
	models := b.catalog.ModelsForGroups(r.Context(), targetGroupIDs)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":                true,
		"selected_group_id": req.GroupID,
		"models":            models,
	})
}

func (b *Bridge) handleModelGroups(w http.ResponseWriter, r *http.Request) {
	sess, ok := b.verifySession(r)
	_ = sess
	if !ok {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	rec := current(r)
	userRates := map[int64]float64{}
	if bearer := extractBearer(r); bearer != "" {
		if pRaw, pCode, pErr := b.sub2Request(r.Context(), http.MethodGet, "/api/v1/model-plaza", bearer, nil); pErr == nil && pCode == http.StatusOK {
			var plazaResp struct {
				Data struct {
					Groups []struct {
						ID                 int64    `json:"id"`
						RateMultiplier     float64  `json:"rate_multiplier"`
						UserRateMultiplier *float64 `json:"user_rate_multiplier"`
					} `json:"groups"`
				} `json:"data"`
			}
			if json.Unmarshal(pRaw, &plazaResp) == nil && len(plazaResp.Data.Groups) > 0 {
				for _, pg := range plazaResp.Data.Groups {

					if pg.UserRateMultiplier != nil && *pg.UserRateMultiplier > 0 {
						userRates[pg.ID] = *pg.UserRateMultiplier
					} else if pg.RateMultiplier > 0 {
						userRates[pg.ID] = pg.RateMultiplier
					}
				}
			}
		}
	}
	modelsMap := b.catalog.ModelGroupsMap(r.Context(), rec.AllGroupIDs, userRates)
	selected := rec.ModelGroups
	if selected == nil {
		selected = map[string]int64{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"selected_group_id": rec.SelectedGroupID,
		"selected_groups":   selected,
		"models":            modelsMap,
	})
}

func (b *Bridge) handleModelGroupSelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess, ok := b.verifySession(r)
	_ = sess
	if !ok {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	var req struct {
		Model   string `json:"model"`
		GroupID int64  `json:"group_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.GroupID <= 0 {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	rec := current(r)
	allIDs := rec.AllGroupIDs
	entry, ok := b.catalog.Group(r.Context(), req.GroupID)
	if !ok || !slices.Contains(allIDs, req.GroupID) || req.Model == "" || !entry.ModelSet[req.Model] {
		http.Error(w, "group not available", 403)
		return
	}
	if rec.ModelGroups == nil {
		rec.ModelGroups = map[string]int64{}
	}
	if req.Model != "" {
		rec.ModelGroups[req.Model] = req.GroupID
	}
	rec.Email = sess.Email
	if len(allIDs) > 0 {
		rec.AllGroupIDs = allIDs
	}
	rec.SelectedGroupID = req.GroupID
	rec.UpdatedAt = time.Now()
	b.saveUser(rec)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       true,
		"model":    req.Model,
		"group_id": req.GroupID,
	})
}

func (b *Bridge) handleV1Models(w http.ResponseWriter, r *http.Request, rec UserRecord) {
	groupIDs := rec.AllGroupIDs
	if len(groupIDs) == 0 && rec.SelectedGroupID > 0 {
		groupIDs = []int64{rec.SelectedGroupID}
	}
	models := b.catalog.ModelsForGroups(r.Context(), groupIDs)
	if models == nil {
		models = []string{}
	}
	now := time.Now().Unix()
	data := make([]map[string]any, 0, len(models))
	for _, m := range models {
		data = append(data, map[string]any{
			"id":       m,
			"object":   "model",
			"created":  now,
			"owned_by": "sub2api",
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data":   data,
	})
}

func (b *Bridge) handleV1Proxy(w http.ResponseWriter, r *http.Request) {
	rec := current(r)
	r.Header.Del("X-OpenWebUI-User-Email")
	r.Header.Del("X-OpenWebUI-User-Name")
	r.Header.Del("X-OpenWebUI-User-Id")
	r.Header.Del("X-OpenWebUI-User-Role")

	if r.URL.Path == "/v1/models" && r.Method == http.MethodGet {
		b.handleV1Models(w, r, rec)
		return
	}

	if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" {
		http.NotFound(w, r)
		return
	}
	{
		rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
		if err != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		var chatReq openAIChatRequest
		if json.Unmarshal(rawBody, &chatReq) != nil || chatReq.Model == "" {
			http.Error(w, "invalid model", 400)
			return
		}
		{
			groups := b.catalog.ModelGroupsMap(r.Context(), rec.AllGroupIDs, nil)[chatReq.Model]
			if len(groups) == 0 {
				http.Error(w, "model unavailable", 403)
				return
			}
			targetGID := rec.ModelGroups[chatReq.Model]
			if targetGID == 0 {
				targetGID = rec.SelectedGroupID
			}
			if targetGID == 0 {
				targetGID = groups[0].ID
			}
			allowed := false
			for _, g := range groups {
				if g.ID == targetGID {
					allowed = true
				}
			}
			if !allowed {
				http.Error(w, "group unavailable", 403)
				return
			}
			var status int
			rec.KeyID, rec.APIKey, status = b.chatKey(r.Context(), rec, targetGID)
			if status != 200 {
				if status == 403 {
					http.Error(w, "当前分组无权创建聊天密钥或已达数量上限，请核对分组与配额", status)
				} else {
					http.Error(w, "chat key unavailable", status)
				}
				return
			}
			r.Header.Set("Authorization", "Bearer "+rec.APIKey)
			platform := b.catalog.ResolvePlatform(r.Context(), targetGID, rec.AllGroupIDs, chatReq.Model)
			switch platform {
			case "anthropic":
				b.handleAnthropicCompat(w, r, chatReq, rec.APIKey)
				return
			case "gemini":
				b.handleGeminiCompat(w, r, chatReq, rec.APIKey)
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(rawBody))
		r.ContentLength = int64(len(rawBody))
	}

	r.Header.Set("Authorization", "Bearer "+rec.APIKey)
	b.v1Proxy.ServeHTTP(w, r)
}

func (b *Bridge) handleLoaderJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(embeddedLoader)
}

func (b *Bridge) handleCustomCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(mainWindowCustomCSS))
}

func isBrowserPageNav(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	p := r.URL.Path
	if strings.HasPrefix(p, "/_app/") || strings.HasPrefix(p, "/static/") ||
		strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/ws/") ||
		strings.HasPrefix(p, "/openai/") || strings.HasPrefix(p, "/ollama/") ||
		strings.HasPrefix(p, "/sub2api/") || p == "/manifest.json" || p == "/favicon.ico" {
		return false
	}
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "text/html") || accept == ""
}

func (b *Bridge) handleFilteredOWUIModels(w http.ResponseWriter, r *http.Request) {
	sess, ok := b.verifySession(r)
	_ = sess
	if !ok {
		b.owuiProxy.ServeHTTP(w, r)
		return
	}
	rec := current(r)
	allowed := b.catalog.AllowedModelSet(r.Context(), rec.AllGroupIDs)

	// Proxy to Open WebUI /api/models (force refresh if needed) and filter strictly by allowed catalog
	u := *b.openwebuiURL
	u.Path = r.URL.Path
	q := r.URL.Query()
	q.Set("refresh", "true")
	u.RawQuery = q.Encode()

	upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		b.owuiProxy.ServeHTTP(w, r)
		return
	}
	for k, vv := range r.Header {
		if strings.EqualFold(k, "Accept-Encoding") {
			continue
		}
		for _, v := range vv {
			upstreamReq.Header.Add(k, v)
		}
	}
	upstreamReq.Header.Set("X-Sub2-User-Email", sess.Email)
	upstreamReq.Header.Set("X-Sub2-User-Name", url.PathEscape(sess.Name))
	upstreamReq.Header.Set("X-Sub2-User-Role", sess.Role)

	resp, err := b.httpClient.Do(upstreamReq)
	if err != nil {
		b.owuiProxy.ServeHTTP(w, r)
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
		return
	}

	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
		return
	}
	rawList, _ := payload["data"].([]any)
	filtered := make([]any, 0, len(allowed))
	seen := map[string]bool{}
	for _, item := range rawList {
		mObj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if arena, _ := mObj["arena"].(bool); arena {
			continue
		}
		id, _ := mObj["id"].(string)
		id = strings.TrimSpace(id)
		if id == "" || !allowed[id] || seen[id] {
			continue
		}
		seen[id] = true
		filtered = append(filtered, mObj)
	}
	// Ensure any allowed model missing from upstream cache is still present
	missing := make([]string, 0)
	for id := range allowed {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		for _, id := range missing {
			filtered = append(filtered, map[string]any{
				"id":              id,
				"name":            id,
				"object":          "model",
				"owned_by":        "openai",
				"connection_type": "external",
				"openai":          map[string]any{"id": id, "object": "model", "owned_by": "sub2api"},
			})
		}
	}
	payload["data"] = filtered
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(payload)
}

func (b *Bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r, accepted := b.gate(w, r)
	if !accepted {
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		defer current(r).read.clear()
	}
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go b.watch(ctx, cancel, current(r))
		r = r.WithContext(ctx)
	}

	switch {
	case r.URL.Path == "/sub2api/health":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
		return
	case r.URL.Path == "/sub2api/sso/exchange":
		b.handleSSOExchange(w, r)
		return
	case r.URL.Path == "/sub2api/groups":
		b.handleGroupsList(w, r)
		return
	case r.URL.Path == "/sub2api/model-groups":
		b.handleModelGroups(w, r)
		return
	case r.URL.Path == "/sub2api/model-group":
		b.handleModelGroupSelect(w, r)
		return
	case r.URL.Path == "/sub2api/group":
		b.handleGroupSelect(w, r)
		return
	case r.URL.Path == "/sub2api/sso/logout":
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return
		}
		if sess, ok := b.verifySession(r); ok {
			// A delayed offline logout can only clear the session it was queued for.
			// Never trust this non-authorizing reference without the signed browser cookie.
			rec, found, matched := b.takeLogout(sess.Device, r.Header.Get("X-Chat-Logout-Ref"))
			if !matched {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if found {
				_, status, err := b.sub2Request(r.Context(), "POST", "/api/v1/auth/webchat/logout", rec.BearerToken, nil)
				if err != nil || status != 204 && status != 401 {
					w.Header().Set("X-Chat-Logout", "local-only")
				}
			}
		}

		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    "",
			Path:     b.basePath,
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   -1,
		})
		w.WriteHeader(204)
		return
	case (r.URL.Path == "/api/models" || r.URL.Path == "/api/models/base") && r.Method == http.MethodGet:
		b.handleFilteredOWUIModels(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/media/v1/"):
		b.handleMedia(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/v1/"):
		b.handleV1Proxy(w, r)
		return
	case r.URL.Path == "/sub2api/sso/loader.js":
		b.handleLoaderJS(w, r)
		return
	case r.URL.Path == "/static/custom.css":
		b.handleCustomCSS(w, r)
		return
	}

	if isBrowserPageNav(r) {
		if _, ok := b.verifySession(r); !ok {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(ssoHandoffHTML))
			return
		}
	}

	b.owuiProxy.ServeHTTP(w, r)
}

const ssoHandoffHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>正在连接 AI 对话工作台...</title>
<style>
  :root { color-scheme: light dark; }
  body { margin:0; min-height:100vh; display:grid; place-items:center; font-family:system-ui,-apple-system,sans-serif; background:#f8fafc; color:#0f172a; }
  @media (prefers-color-scheme: dark) { body { background:#0f172a; color:#f1f5f9; } }
  .box { text-align:center; padding:28px 32px; border-radius:16px; background:rgba(148,163,184,.08); max-width:360px; }
  .spin { width:28px; height:28px; margin:0 auto 14px; border:3px solid rgba(148,163,184,.3); border-top-color:currentColor; border-radius:50%; animation:s .8s linear infinite; }
  @keyframes s { to { transform:rotate(360deg); } }
  .msg { font-size:14px; opacity:.85; }
  .btn { display:none; margin-top:14px; padding:8px 16px; border-radius:999px; background:#0f172a; color:#fff; text-decoration:none; font-size:13px; }
  @media (prefers-color-scheme: dark) { .btn { background:#f8fafc; color:#0f172a; } }
</style>
</head>
<body>
<div class="box">
  <div class="spin" id="spin"></div>
  <div class="msg" id="msg">正在同步主站登录状态...</div>
  <a class="btn" id="loginBtn" href="/login?redirect=%2Fchat%2F">前往主站登录</a>
</div>
<script src="/chat/sub2api/sso/loader.js"></script>
</body>
</html>`

//go:embed loader.js
var embeddedLoader []byte

const mainWindowCustomCSS = `
/* Main chat window +2px font boost */
#chat-container,
#messages-container,
#messages-container .chat-user,
#messages-container .chat-assistant,
#messages-container .markdown-prose,
#messages-container .markdown-prose p,
#messages-container .markdown-prose li {
  font-size: 1.0625rem !important;
  line-height: 1.65 !important;
}
#chat-input,
#chat-input p,
#chat-input-container textarea,
#chat-input-container .ProseMirror,
#chat-input-container .tiptap {
  font-size: 1.0625rem !important;
  line-height: 1.55 !important;
}
#model-selector-0-button,
[id^="model-selector-"],
#chat-container .model-name,
#chat-container .placeholder-suggestions,
#chat-container button[aria-label*="model" i] {
  font-size: 1rem !important;
}
#sub2-group-select option {
  background: #ffffff;
  color: #111827;
}
.dark #sub2-group-select option {
  background: #171717;
  color: #f3f4f6;
}
`

func main() {
	b, err := newBridge()
	if err != nil {
		log.Fatalf("init bridge: %v", err)
	}
	addr := envOr("LISTEN_ADDR", ":3081")
	srv := &http.Server{
		Addr:              addr,
		Handler:           b,
		ReadHeaderTimeout: 15 * time.Second,
	}
	log.Printf("sub2api-webchat-bridge listening on %s (base=%s, openwebui=%s, sub2api=%s)", addr, b.basePath, b.openwebuiURL, b.sub2apiURL)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}
