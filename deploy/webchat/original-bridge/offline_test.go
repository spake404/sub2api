package main

import (
	"testing"
	"time"
)

func TestConditionalLogout(t *testing.T) {
	b := &Bridge{users: map[string]UserRecord{"test": {Until: time.Now().Unix() + 60, LogoutRef: "new"}}}
	if _, _, matched := b.takeLogout("test", "old"); matched {
		t.Fatal("stale logout applied")
	}
	if _, ok := b.get("test"); !ok {
		t.Fatal("new session lost")
	}
	if _, found, matched := b.takeLogout("test", "new"); !found || !matched {
		t.Fatal("expected conditional logout")
	}
	if _, ok := b.get("test"); ok {
		t.Fatal("device still present")
	}
}
