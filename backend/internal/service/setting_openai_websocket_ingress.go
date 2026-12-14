package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type cachedOpenAIWebSocketIngress struct {
	enabled bool
	expires time.Time
}

// GetOpenAIWebSocketIngressEnabled reads the persisted value for the admin API.
func (s *SettingService) GetOpenAIWebSocketIngressEnabled(ctx context.Context) (bool, error) {
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyOpenAIWebSocketIngressEnabled)
	if errors.Is(err, ErrSettingNotFound) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("get OpenAI WebSocket ingress setting: %w", err)
	}
	switch strings.TrimSpace(raw) {
	case "", "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, errors.New("invalid OpenAI WebSocket ingress setting")
	}
}

// SetOpenAIWebSocketIngressEnabled publishes successful writes in DB order.
func (s *SettingService) SetOpenAIWebSocketIngressEnabled(ctx context.Context, enabled bool) error {
	s.openAIWebSocketIngressMu.Lock()
	defer s.openAIWebSocketIngressMu.Unlock()
	if err := s.settingRepo.Set(ctx, SettingKeyOpenAIWebSocketIngressEnabled, strconv.FormatBool(enabled)); err != nil {
		return err
	}
	s.openAIWebSocketIngressCache.Store(&cachedOpenAIWebSocketIngress{enabled, time.Now().Add(gatewayForwardingCacheTTL)})
	return nil
}

// IsOpenAIWebSocketIngressEnabled keeps the last known value on read errors.
// With no prior value, preserve the original enabled behavior.
func (s *SettingService) IsOpenAIWebSocketIngressEnabled(ctx context.Context) bool {
	if s == nil || s.settingRepo == nil {
		return true
	}
	cache := &s.openAIWebSocketIngressCache
	if current := cache.Load(); current != nil && time.Now().Before(current.expires) {
		return current.enabled
	}
	s.openAIWebSocketIngressSF.Do(SettingKeyOpenAIWebSocketIngressEnabled, func() (any, error) {
		prior := cache.Load()
		if prior != nil && time.Now().Before(prior.expires) {
			return nil, nil
		}
		dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gatewayForwardingDBTimeout)
		defer cancel()
		enabled, err := s.GetOpenAIWebSocketIngressEnabled(dbCtx)
		ttl := gatewayForwardingCacheTTL
		if err != nil {
			enabled = prior == nil || prior.enabled
			ttl = gatewayForwardingErrorTTL
		}
		// A PUT during this read replaces the pointer and wins over the old snapshot.
		cache.CompareAndSwap(prior, &cachedOpenAIWebSocketIngress{enabled, time.Now().Add(ttl)})
		return nil, nil
	})
	return cache.Load().enabled
}
