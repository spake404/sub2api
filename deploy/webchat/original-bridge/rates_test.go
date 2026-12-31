package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func rateRequest(t *testing.T, b *Bridge, u UserRecord, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	token, err := b.signSession(SessionPayload{Device: u.Device, Email: u.Email, Exp: time.Now().Unix() + 600})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	r.Header.Set(deviceHeader, u.Callback)
	r.Header.Set("X-OpenWebUI-User-Email", u.Email)
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	return w
}

func TestPersonalizedRoute(t *testing.T) {
	for _, rate := range []float64{0, 0.2} {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/auth/webchat/session":
					io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
				case "/api/v1/groups/available":
					fmt.Fprintf(w, `{"data":[{"id":53,"status":"active","effective_rate_multiplier":0.5},{"id":54,"status":"active","effective_rate_multiplier":%g}]}`, rate)
				case "/api/v1/keys":
					io.WriteString(w, `{"data":{"items":[{"id":1,"key":"k53","name":"WebChat (Auto) [53]","status":"active","group_ids":[53]},{"id":2,"key":"k54","name":"WebChat (Auto) [54]","status":"active","group_ids":[54]}]}}`)
				case "/v1/chat/completions":
					io.WriteString(w, r.Header.Get("Authorization"))
				case "/api/v1/model-plaza":
					t.Error("extra plaza request")
					w.WriteHeader(503)
				default:
					http.NotFound(w, r)
				}
			})
			u := b.fake(1, "A")
			u.SelectedGroupID = 0
			b.saveSelection(u, "", 0)
			for id, g := range b.catalog.groups {
				g.RateMultiplier = float64(id-52) / 2
				g.Models = append(g.Models, "other")
				g.ModelSet["other"] = true
			}
			w := rateRequest(t, b, u, "GET", "/sub2api/model-groups", "")
			var result struct{ Models map[string][]ModelGroupOption }
			if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Models["chat"]) != 2 || result.Models["chat"][0].ID != 54 || result.Models["chat"][0].RateMultiplier != rate {
				t.Errorf("display %s", w.Body)
			}
			chat := func(model, want string) {
				w := rateRequest(t, b, u, "POST", "/v1/chat/completions", `{"model":"`+model+`"}`)
				if w.Code != 200 || w.Body.String() != "Bearer "+want {
					t.Errorf("%s want %s got %d %s", model, want, w.Code, w.Body)
				}
			}
			chat("chat", "k54")
			for _, tc := range []struct{ id, status int }{{53, 200}, {99, 403}} {
				w = rateRequest(t, b, u, "POST", "/sub2api/model-group", fmt.Sprintf(`{"model":"chat","group_id":%d}`, tc.id))
				if w.Code != tc.status {
					t.Error(w.Code)
				}
			}
			chat("chat", "k53")
			chat("other", "k54")
		})
	}
}

func TestPersonalizedRouteFailure(t *testing.T) {
	for _, status := range []int{200, 401, 403, 429, 503} {
		b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/auth/webchat/session" {
				io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
				return
			}
			w.WriteHeader(status)
			io.WriteString(w, `{"data":[{"id":53,"status":"active"}]}`)
		})
		u := b.fake(1, "A")
		want := status
		if status == 200 {
			want = 503
		}
		for _, p := range []string{"/sub2api/model-groups", "/v1/chat/completions"} {
			method := "GET"
			if p == "/v1/chat/completions" {
				method = "POST"
			}
			w := rateRequest(t, b, u, method, p, `{"model":"chat"}`)
			if w.Code != want {
				t.Errorf("%s authority %d want %d got %d", p, status, want, w.Code)
			}
		}
	}
}

func TestWebChatMediaPersonalizedAndStale(t *testing.T) {
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/webchat/session":
			io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
		case "/api/v1/groups/available":
			io.WriteString(w, `{"data":[{"id":53,"status":"active","effective_rate_multiplier":0.5},{"id":54,"status":"active","effective_rate_multiplier":0}]}`)
		case "/api/v1/keys":
			io.WriteString(w, `{"data":{"items":[{"key":"free","name":"WebChat Media (54)","status":"active","group_ids":[54]}]}}`)
		case "/v1/images/generations":
			io.WriteString(w, r.Header.Get("Authorization"))
		default:
			http.NotFound(w, r)
		}
	})
	b.mediaToken = "media"
	u := b.fake(1, "A")
	for id, g := range b.catalog.groups {
		g.RateMultiplier = float64(id-52) / 2
		g.MediaModels = map[string]string{"image": "image"}
	}
	r := httptest.NewRequest("POST", "/media/v1/images/generations", strings.NewReader(`{"model":"image"}`))
	r.Header.Set(deviceHeader, u.Callback)
	r.Header.Set("X-OpenWebUI-User-Email", u.Email)
	r.Header.Set("Authorization", "Bearer media")
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "Bearer free" {
		t.Errorf("media %d %s", w.Code, w.Body)
	}
	b.catalog.loadedAt = time.Now().Add(-time.Hour)
	if w := rateRequest(t, b, u, "GET", "/sub2api/model-groups", ""); w.Code != 503 {
		t.Errorf("stale catalog returned %d", w.Code)
	}
}

func TestWebChatCatalogFailureBlocksSelection(t *testing.T) {
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/webchat/session" {
			io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
			return
		}
		io.WriteString(w, `{"data":[{"id":53,"status":"active","effective_rate_multiplier":0.5}]}`)
	})
	b.catalog.loadedAt = time.Now().Add(-time.Hour)
	u := b.fake(1, "A")
	for _, p := range []string{"/sub2api/model-group", "/sub2api/group", "/sub2api/groups", "/v1/models"} {
		method := "GET"
		if strings.HasSuffix(p, "group") {
			method = "POST"
		}
		w := rateRequest(t, b, u, method, p, `{"model":"chat","group_id":53}`)
		if w.Code != 503 {
			t.Errorf("%s got %d", p, w.Code)
		}
	}
}

func TestWebChatDefaultKeyCreation(t *testing.T) {
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/webchat/session":
			io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
		case "/api/v1/groups/available":
			if r.URL.Query().Get("include_rates") != "1" {
				t.Error("rates not requested")
			}
			io.WriteString(w, `{"data":[{"id":53,"status":"active","effective_rate_multiplier":0.5},{"id":54,"status":"active","effective_rate_multiplier":0}]}`)
		case "/api/v1/keys":
			if r.URL.Query().Get("search") == "WebChat (Auto) [54]" && r.Method == "GET" {
				io.WriteString(w, `{"data":{"items":[]}}`)
				return
			}
			var body struct {
				Name   string
				Groups []int64 `json:"group_ids"`
			}
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body.Name != "WebChat (Auto) [54]" || len(body.Groups) != 1 || body.Groups[0] != 54 {
				t.Error("wrong key creation group")
			}
			io.WriteString(w, `{"data":{"id":2,"name":"WebChat (Auto) [54]","group_ids":[54],"status":"active","key":"k54"}}`)
		default:
			t.Error("unexpected request")
		}
	})
	u := b.fake(1, "A")
	u.SelectedGroupID = 0
	b.saveSelection(u, "", 0)
	w := rateRequest(t, b, u, "GET", "/sub2api/model-groups", "")
	var result struct{ Models map[string][]ModelGroupOption }
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Models["chat"]) != 2 {
		t.Fatal(w.Body)
	}
	// Exercise the actual POST after the cross-instance lock, as in TestKeyCreationStatus.
	_, key, status := b.findChatKey(t.Context(), u, result.Models["chat"][0].ID, true)
	if status != 200 || key != "k54" {
		t.Fatal(status, key)
	}
}

func TestWebChatRevokedChoice(t *testing.T) {
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/webchat/session":
			io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
		case "/api/v1/groups/available":
			io.WriteString(w, `{"data":[]}`)
		default:
			t.Error("unauthorized key request")
		}
	})
	u := b.fake(1, "A")
	w := rateRequest(t, b, u, "GET", "/v1/models", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), `"chat"`) {
		t.Errorf("revoked catalog: %s", w.Body)
	}
	w = rateRequest(t, b, u, "POST", "/v1/chat/completions", `{"model":"chat"}`)
	if w.Code != 403 {
		t.Errorf("revoked post %d", w.Code)
	}
}

func TestWebChatRateChangeDuringValidation(t *testing.T) {
	var reads atomic.Int32
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/webchat/session":
			io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
		case "/api/v1/groups/available":
			rate := 0.2
			if reads.Add(1) > 2 {
				rate = 1
			}
			fmt.Fprintf(w, `{"data":[{"id":53,"status":"active","effective_rate_multiplier":0.5},{"id":54,"status":"active","effective_rate_multiplier":%g}]}`, rate)
		default:
			t.Error("unexpected key request after price change")
		}
	})
	u := b.fake(1, "A")
	u.SelectedGroupID = 0
	b.saveSelection(u, "", 0)
	for range 2 {
		w := rateRequest(t, b, u, "GET", "/sub2api/model-groups", "")
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	if reads.Load() != 1 {
		t.Fatal("group reads not coalesced", reads.Load())
	}
	w := rateRequest(t, b, u, "POST", "/v1/chat/completions", `{"model":"chat"}`)
	if w.Code != 503 || reads.Load() != 3 {
		t.Fatal(w.Code, reads.Load())
	}
}

func TestConcurrentModelSelectionsMerge(t *testing.T) {
	b := fixture(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected request") })
	u := b.fake(1, "A")
	token, err := b.signSession(SessionPayload{Device: u.Device, Email: u.Email, Exp: time.Now().Unix() + 600})
	if err != nil {
		t.Fatal(err)
	}
	// Both POSTs passed the authority check before either one saved its choice.
	for _, model := range []string{"chat", "other"} {
		b.catalog.groups[54].ModelSet[model] = true
		r := httptest.NewRequest("POST", "/sub2api/model-group", strings.NewReader(fmt.Sprintf(`{"model":%q,"group_id":54}`, model)))
		r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
		w := httptest.NewRecorder()
		b.handleModelGroupSelect(w, r.WithContext(context.WithValue(r.Context(), authCtx{}, u)))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	saved, _ := b.get(u.Device)
	if saved.ModelGroups["chat"] != 54 || saved.ModelGroups["other"] != 54 || saved.SelectedGroupID != 53 {
		t.Fatal(saved.ModelGroups, saved.SelectedGroupID)
	}
}
