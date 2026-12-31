package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"
)

const deviceHeader = "X-Webchat-Device"

type authCtx struct{}
type clientCtx struct{}
type browserInfo struct{ ua, addr string }

func clientInfo(r *http.Request) browserInfo {
	// Only an upstream trusted reverse proxy may set the canonical client address.
	ips := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	return browserInfo{r.UserAgent(), strings.TrimSpace(ips[len(ips)-1])}
}
func randomID() string { var x [32]byte; rand.Read(x[:]); return hex.EncodeToString(x[:]) }
func (b *Bridge) get(id string) (UserRecord, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	rec, ok := b.users[id]
	rec.ModelGroups = maps.Clone(rec.ModelGroups)
	return rec, ok && id != "" && rec.Until > time.Now().Unix()
}
func (b *Bridge) forget(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.users[id].read.clear()
	delete(b.users, id)
}
func (b *Bridge) saveSelection(rec UserRecord, model string, groupID int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	old, ok := b.users[rec.Device]
	if !ok || old.Callback != rec.Callback || old.BearerToken != rec.BearerToken {
		return false
	}
	old.read.clear()
	// Merge just this choice with any other POST that finished after validation.
	if model == "" {
		old.SelectedGroupID = groupID
	} else {
		if old.ModelGroups == nil {
			old.ModelGroups = make(map[string]int64)
		}
		old.ModelGroups[model] = groupID
	}
	b.users[rec.Device] = old
	return true
}
func current(r *http.Request) UserRecord { v, _ := r.Context().Value(authCtx{}).(UserRecord); return v }
func (b *Bridge) authority(ctx context.Context, rec UserRecord, withGroups bool) (UserRecord, int) {
	ctx = context.WithValue(ctx, clientCtx{}, rec.Client)
	raw, code, err := b.sub2Request(ctx, "GET", "/api/v1/auth/webchat/session", rec.BearerToken, nil)
	if code == 429 {
		return rec, 429
	}
	if err != nil || code >= 500 {
		return rec, 503
	}
	if code == 403 {
		return rec, 403
	}
	if code != 200 {
		return rec, 401
	}
	var p struct {
		Data struct {
			ID          int64
			Email, Role string
		}
	}
	if json.Unmarshal(raw, &p) != nil || p.Data.ID != rec.UserID || !strings.EqualFold(p.Data.Email, rec.Email) || (rec.Role == "admin") != strings.EqualFold(p.Data.Role, "admin") {
		return rec, 401
	}
	if withGroups {
		groups, status := b.fetchAvailableGroups(ctx, rec.BearerToken)
		if status != 200 {
			return rec, status
		}
		// Immutable for this authority snapshot, including coalesced device reads.
		rec.rates = make(map[int64]float64, len(groups))
		// Preserve explicit selections so a revoked group returns 403.
		rec.groups = groups
		rec.AllGroupIDs = nil
		rec.Images = false
		for _, g := range groups {
			if g.ID > 0 && g.Status == "active" {
				rec.rates[g.ID] = *g.EffectiveRate
				rec.AllGroupIDs = append(rec.AllGroupIDs, g.ID)
				if g.ID == 53 && g.Images {
					rec.Images = true
				}
			}
		}
	}
	return rec, 200
}
func (b *Bridge) matchWeb(r *http.Request, rec UserRecord) int {
	u := *b.openwebuiURL
	u.Path = "/api/v1/auths/"
	req, err := http.NewRequestWithContext(r.Context(), "GET", u.String(), nil)
	if err != nil {
		return 503
	}
	req.Header.Set("Authorization", r.Header.Get("Authorization"))
	if cookie, e := r.Cookie("token"); e == nil {
		req.AddCookie(cookie)
	}
	req.Header.Set("X-Sub2-User-Email", rec.Email)
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return 503
	}
	defer resp.Body.Close()
	var p struct{ Email, ID string }
	if resp.StatusCode >= 500 {
		return 503
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&p) != nil || p.ID == "" || !strings.EqualFold(p.Email, rec.Email) {
		return 401
	}
	return 200
}
func (b *Bridge) gate(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	p := r.URL.Path
	ctx := context.WithValue(r.Context(), clientCtx{}, clientInfo(r))
	r = r.WithContext(ctx)
	id := r.Header.Get(deviceHeader)
	r.Header.Del(deviceHeader)
	for _, k := range []string{"Email", "Name", "Role"} {
		r.Header.Del("X-Sub2-User-" + k)
	}
	if p == "/sub2api/sso/exchange" || p == "/sub2api/sso/loader.js" || p == "/sub2api/health" || p == "/sub2api/sso/logout" || strings.HasPrefix(p, "/_app/") || strings.HasPrefix(p, "/static/") || p == "/favicon.ico" || p == "/manifest.json" {
		return r, true
	}
	var rec UserRecord
	var ok bool
	cb := strings.HasPrefix(p, "/media/v1/") || strings.HasPrefix(p, "/v1/")
	if cb {
		if id != "" {
			b.mu.RLock()
			for _, v := range b.users {
				if v.Callback == id {
					rec = v
					ok = true
					break
				}
			}
			b.mu.RUnlock()
		}
		if ok {
			rec, ok = b.get(rec.Device)
		}
		ok = ok && strings.EqualFold(rec.Email, r.Header.Get("X-OpenWebUI-User-Email"))
	} else if sess, valid := b.verifySession(r); valid {
		rec, ok = b.get(sess.Device)
		ok = ok && rec.Email == sess.Email
		rec.Client = clientInfo(r)
	}
	code := 401
	if ok {
		readOnly := (r.Method == "GET" || r.Method == "HEAD") && !strings.HasPrefix(p, "/ws/") && p != "/sub2api/sso/logout"
		rec, code = b.checked(ctx, rec, cb || strings.HasPrefix(p, "/sub2api/") || strings.HasPrefix(p, "/api/models"), readOnly)
		if !readOnly {
			defer rec.read.clear()
		}
	}
	if code != 200 {
		if !cb && code == 401 && isBrowserPageNav(r) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			io.WriteString(w, ssoHandoffHTML)
		} else {
			http.Error(w, http.StatusText(code), code)
		}
		return r, false
	}
	r = r.WithContext(context.WithValue(context.WithValue(ctx, authCtx{}, rec), clientCtx{}, rec.Client))
	if cb {
		return r, true
	}
	if strings.HasPrefix(p, "/sub2api/") {
		r.Header.Set("Authorization", "Bearer "+rec.BearerToken)
		return r, true
	}
	if (strings.HasPrefix(p, "/ws/") || strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/openai/") || strings.HasPrefix(p, "/ollama/")) && p != "/api/config" && p != "/api/version" && p != "/api/v1/auths/signin" && p != "/api/v1/auths/signout" {
		if result := b.matchWeb(r, rec); result != 200 {
			http.Error(w, http.StatusText(result), result)
			return r, false
		}
	}
	r.Header.Set(deviceHeader, rec.Callback)
	return r, true
}
func (b *Bridge) watch(ctx context.Context, cancel context.CancelFunc, rec UserRecord) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now, ok := b.get(rec.Device)
			if !ok {
				cancel()
				return
			}
			if _, status := b.validate(ctx, now, false); status != 200 {
				cancel()
				return
			}
		}
	}
}

func (b *Bridge) takeLogout(id, expected string) (UserRecord, bool, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.users[id]
	if expected != "" && ok && rec.LogoutRef != expected {
		return UserRecord{}, false, false
	}
	if ok {
		rec.read.clear()
		delete(b.users, id)
	}
	return rec, ok, true
}
