package main

import (
	"context"
	"maps"
	"net/http"
	"sync"
	"time"
)

const readLifetime = 2 * time.Second

// Owned by exactly one exchanged device and replaced on every exchange.
// Outstanding reads can finish but can never populate a replacement generation.
type readState struct {
	mu sync.Mutex

	last [2]*readFlight
}
type readFlight struct {
	client browserInfo
	until  time.Time
	ready  chan struct{}
	record UserRecord
	status int
}

func (s *readState) clear() {
	if s == nil {
		return
	}
	s.mu.Lock()

	s.last = [2]*readFlight{}
	s.mu.Unlock()
}
func (b *Bridge) readOnce(ctx context.Context, rec UserRecord, groups bool) (UserRecord, int) {
	s := rec.read
	if s == nil {
		return b.authority(ctx, rec, groups)
	}
	index := 0
	if groups {
		index = 1
	}
	s.mu.Lock()
	f := s.last[index]
	if f != nil && f.client == rec.Client && (f.until.IsZero() || time.Now().Before(f.until)) {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return rec, 503
		case <-f.ready:
		}
		v := f.record
		v.ModelGroups = maps.Clone(v.ModelGroups)
		return v, f.status
	}
	f = &readFlight{client: rec.Client, ready: make(chan struct{})}
	s.last[index] = f
	s.mu.Unlock()
	// Cancellation by a speculative browser load must not poison other waiters.
	query, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	v, status := b.authority(query, rec, groups)
	s.mu.Lock()
	f.record = v
	f.record.read = nil
	f.record.ModelGroups = maps.Clone(v.ModelGroups)
	f.status = status
	f.until = time.Now().Add(readLifetime)
	if status != 200 && s.last[index] == f {
		s.last[index] = nil
	}
	close(f.ready)
	s.mu.Unlock()
	return v, status
}
func (b *Bridge) checked(ctx context.Context, rec UserRecord, groups, readOnly bool) (UserRecord, int) {
	client := rec.Client
	for pass := 0; pass < 2; pass++ {
		var result UserRecord
		var status int
		if readOnly {
			result, status = b.readOnce(ctx, rec, groups)
		} else {
			rec.read.clear()
			result, status = b.authority(ctx, rec, groups)
			rec.read.clear()
		}
		fresh, ok := b.get(rec.Device)
		if !ok || fresh.Callback != rec.Callback || fresh.UserID != rec.UserID {
			return rec, 401
		}
		if fresh.BearerToken != rec.BearerToken {
			rec = fresh
			rec.Client = client
			readOnly = false
			continue
		}
		if status != 200 {
			fresh.read.clear()
		}
		result.read = fresh.read
		return result, status
	}
	return rec, http.StatusConflict
}
func (b *Bridge) validate(ctx context.Context, rec UserRecord, groups bool) (UserRecord, int) {
	return b.checked(ctx, rec, groups, false)
}
