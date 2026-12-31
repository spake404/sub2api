package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T, handler http.HandlerFunc) *Bridge {
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	for k, v := range map[string]string{"DATA_DIR": t.TempDir(), "SUB2API_URL": srv.URL, "OPENWEBUI_URL": srv.URL, "DATABASE_HOST": ""} {
		t.Setenv(k, v)
	}
	b, err := newBridge()
	if err != nil {
		t.Fatal(err)
	}
	b.catalog = &ModelCatalog{loadedAt: time.Now(), groups: map[int64]*GroupCatalogEntry{}}
	for _, id := range []int64{53, 54} {
		b.catalog.groups[id] = &GroupCatalogEntry{ID: id, Name: "chat", Platform: "openai", Models: []string{"chat"}, ModelSet: map[string]bool{"chat": true}}
	}
	return b
}
func (b *Bridge) fake(id int64, device string) UserRecord {
	u := UserRecord{read: &readState{}, UserID: id, Device: device, Callback: "local-" + device, BearerToken: "a", Email: "fake@test", Until: time.Now().Unix() + 600, AllGroupIDs: []int64{53, 54}, SelectedGroupID: 53}
	b.mu.Lock()
	b.users[device] = u
	b.mu.Unlock()
	return u
}
func TestReadBudget(t *testing.T) {
	var calls, status atomic.Int32
	status.Store(200)
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(time.Millisecond * 5)
		w.WriteHeader(int(status.Load()))
		io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
	})
	a := b.fake(1, "A")
	other := b.fake(1, "B")
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, s := b.checked(ctx, a, false, true); s != 200 {
				t.Error(s)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	b.checked(ctx, other, false, true)
	if calls.Load() != 2 {
		t.Fatal("cross-device cache")
	}
	status.Store(429)
	if _, s := b.validate(ctx, a, false); s != 429 {
		t.Fatal(s)
	}
	status.Store(401)
	if _, s := b.checked(ctx, a, false, true); s != 401 {
		t.Fatal(s)
	}
	status.Store(200)
	b.checked(ctx, a, false, true)
	status.Store(401)
	time.Sleep(readLifetime + 10*time.Millisecond)
	if _, s := b.checked(ctx, a, false, true); s != 401 {
		t.Fatal("expired read accepted")
	}
	b.forget(other.Device)
	if _, s := b.checked(ctx, other, false, true); s != 401 {
		t.Fatal(s)
	}
	t.Log("64 concurrent GET => 1 authority call, separate device 2, forced 429 preserved, 2s expiry and logout rejected")
}
func TestReadRotation(t *testing.T) {
	var n atomic.Int32
	start, done := make(chan struct{}), make(chan struct{})
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			close(start)
			<-done
			w.WriteHeader(401)
			return
		}
		if r.Header.Get("Authorization") != "Bearer b" {
			t.Error("stale")
		}
		io.WriteString(w, `{"data":{"id":1,"email":"fake@test"}}`)
	})
	a := b.fake(1, "A")
	go func() {
		<-start
		next := a
		next.read = &readState{}
		next.BearerToken = "b"
		b.mu.Lock()
		b.users["A"] = next
		b.mu.Unlock()
		close(done)
	}()
	u, code := b.checked(context.Background(), a, false, true)
	if code != 200 || n.Load() != 2 || u.BearerToken != "b" {
		t.Fatal(code, n.Load())
	}
	t.Log("in-flight replacement rechecked exactly once")
}
func TestParallelSSE(t *testing.T) {
	release := make(chan struct{})
	started := make(chan string, 3)
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/webchat/session":
			id := 1
			if r.Header.Get("Authorization") == "Bearer c" {
				id = 65
			}
			fmt.Fprintf(w, `{"data":{"id":%d,"email":"fake@test"}}`, id)
		case "/api/v1/groups/available":
			io.WriteString(w, `{"data":[{"id":53,"status":"active","effective_rate_multiplier":1},{"id":54,"status":"active","effective_rate_multiplier":1}]}`)
		case "/api/v1/keys":
			if r.Method != "GET" {
				t.Error("unexpected key mutation")
			}
			io.WriteString(w, `{"data":{"items":[{"id":1,"key":"k53","name":"WebChat (Auto) [53]","status":"active","group_ids":[53]},{"id":2,"key":"k54","name":"WebChat (Auto) [54]","status":"active","group_ids":[54]}]}}`)
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: start\n\n")
			w.(http.Flusher).Flush()
			started <- r.Header.Get("Authorization")
			<-release
			io.WriteString(w, "data: end\n\n")
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(400)
		}
	})
	defer close(release)
	a, c := b.fake(1, "a"), b.fake(65, "c")
	c.BearerToken = "c"
	b.mu.Lock()
	b.users["c"] = c
	b.mu.Unlock()
	submit := func(u UserRecord, g int64) {
		u.SelectedGroupID = g
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"chat","stream":true}`))
		b.handleV1Proxy(httptest.NewRecorder(), r.WithContext(context.WithValue(r.Context(), authCtx{}, u)))
	}
	for _, v := range []struct {
		u UserRecord
		g int64
	}{{a, 53}, {c, 53}, {a, 54}} {
		go submit(v.u, v.g)
		select {
		case got := <-started:
			if got != fmt.Sprintf("Bearer k%d", v.g) {
				t.Fatal("group leak")
			}
		case <-time.After(4 * time.Second):
			t.Fatal("streaming lock")
		}
	}
	t.Log("3 simultaneous SSE responses held open, user IDs 1/65, group 53/54, no key mutation")
}
