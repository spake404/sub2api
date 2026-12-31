package main

import (
	"context"
	"io"
	"net/http"
	"testing"
)

// Exercise the lookup after the cross-instance lock has been acquired.
// A rejected creation must not be retried under a different group or key.
func TestKeyCreationStatus(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/keys" {
					t.Errorf("unexpected endpoint %s", r.URL.Path)
					w.WriteHeader(404)
					return
				}
				switch r.Method {
				case "GET":
					io.WriteString(w, `{"data":{"items":[]}}`)
				case "POST":
					w.WriteHeader(code)
				default:
					t.Errorf("unexpected method %s", r.Method)
					w.WriteHeader(405)
				}
			})
			user := b.fake(1, "fixture")
			id, key, status := b.findChatKey(context.Background(), user, 53, true)
			if status != code || id != 0 || key != "" {
				t.Fatalf("unexpected chat status %d", status)
			}
			_, err := b.findMediaKey(context.Background(), user, 53, true, true)
			if err == nil {
				t.Fatal("failed media key creation reported success")
			}
			if code == 403 && err != authDenied || code == 429 && err != errPanelLimit {
				t.Errorf("wrong media error for status %d", code)
			}
		})
	}
}
