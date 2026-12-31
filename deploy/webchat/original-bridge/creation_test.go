package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Use independent database pools, as separate replicas do. The key API is a
// loopback fixture. The only SQL executed by the bridges is the advisory lock.
func TestPostgresKeyCreation(t *testing.T) {
	dsn := os.Getenv("CHAT_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set CHAT_TEST_PG_DSN to a disposable PostgreSQL database")
	}
	for _, media := range []bool{false, true} {
		name := "chat"
		if media {
			name = "media"
		}
		t.Run(name, func(t *testing.T) {
			var creates, lookups atomic.Int32
			var mu sync.Mutex
			items := []map[string]any{}
			barrier := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/auth/webchat/session":
					fmt.Fprint(w, `{"data":{"id":7,"email":"fixture@example.invalid"}}`)
				case "/api/v1/groups/available":
					fmt.Fprint(w, `{"data":[{"id":53,"status":"active","effective_rate_multiplier":1,"allow_image_generation":true},{"id":54,"status":"active","effective_rate_multiplier":1}]}`)
				case "/api/v1/keys":
					if r.Method == "GET" {
						if n := lookups.Add(1); n <= 2 {
							if n == 2 {
								close(barrier)
							}
							select {
							case <-barrier:
							case <-r.Context().Done():
								return
							}
							fmt.Fprint(w, `{"data":{"items":[]}}`)
							return
						}
						mu.Lock()
						defer mu.Unlock()
						_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"items": items}})
						return
					}
					if r.Method != "POST" {
						w.WriteHeader(405)
						return
					}
					var k map[string]any
					if json.NewDecoder(r.Body).Decode(&k) != nil {
						w.WriteHeader(400)
						return
					}
					if creates.Add(1) > 1 {
						w.WriteHeader(403)
						return
					}
					k["id"] = 1
					k["key"] = "fixture"
					k["status"] = "active"
					mu.Lock()
					items = append(items, k)
					mu.Unlock()
					_ = json.NewEncoder(w).Encode(map[string]any{"data": k})
				default:
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			var replicas [2]*Bridge
			for i := range replicas {
				db, err := sql.Open("postgres", dsn)
				if err != nil {
					t.Fatal("open test database")
				}
				defer db.Close()
				if db.PingContext(ctx) != nil {
					t.Fatal("cannot reach test database")
				}
				rec := UserRecord{Device: "device", UserID: 7, Email: "fixture@example.invalid", Until: time.Now().Unix() + 60}
				replicas[i] = &Bridge{sub2apiURL: srv.URL, httpClient: srv.Client(), catalog: &ModelCatalog{db: db}, users: map[string]UserRecord{"device": rec}, keyName: "fixture"}
			}
			var wg sync.WaitGroup
			for _, b := range replicas {
				wg.Add(1)
				go func(b *Bridge) {
					defer wg.Done()
					user, _ := b.get("device")
					if media {
						key, err := b.mediaKey(ctx, user, 53, true)
						if err != nil || key != "fixture" {
							t.Error("media creation did not converge")
						}
					} else {
						id, key, code := b.chatKey(ctx, user, 53)
						if code != 200 || id != 1 || key != "fixture" {
							t.Errorf("chat status %d", code)
						}
					}
				}(b)
			}
			wg.Wait()
			if creates.Load() != 1 {
				t.Fatalf("got %d creations", creates.Load())
			}
			if !media {
				rec, _ := replicas[0].get("device")
				if _, _, status := replicas[0].chatKey(ctx, rec, 54); status != 403 {
					t.Fatalf("quota status %d", status)
				}
			}
		})
	}
}
