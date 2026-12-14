package service

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAIWebSocketIngressPersistenceAndCache(t *testing.T) {
	ctx := t.Context()
	repo := &panelRateLimitSettingRepo{}
	svc := NewSettingService(repo, nil)
	require.True(t, (*SettingService)(nil).IsOpenAIWebSocketIngressEnabled(ctx))
	require.True(t, NewSettingService(nil, nil).IsOpenAIWebSocketIngressEnabled(ctx))
	require.True(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	require.True(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	require.Equal(t, 1, repo.getValueCalls)
	require.Empty(t, repo.values)

	require.NoError(t, svc.SetOpenAIWebSocketIngressEnabled(ctx, false))
	require.False(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	require.Equal(t, 1, repo.getValueCalls)
	other := NewSettingService(repo, nil)
	require.False(t, other.IsOpenAIWebSocketIngressEnabled(ctx))
	require.NoError(t, svc.SetOpenAIWebSocketIngressEnabled(ctx, true))
	require.True(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	require.False(t, other.IsOpenAIWebSocketIngressEnabled(ctx))
	enabled, err := other.GetOpenAIWebSocketIngressEnabled(ctx)
	require.NoError(t, err)
	require.True(t, enabled, "admin GET bypasses the runtime cache")
	other.openAIWebSocketIngressCache.Store(&cachedOpenAIWebSocketIngress{enabled: false})
	require.True(t, other.IsOpenAIWebSocketIngressEnabled(ctx))
}

func TestOpenAIWebSocketIngressReadFailure(t *testing.T) {
	ctx := t.Context()
	repo := &panelRateLimitSettingRepo{getValueErr: errors.New("DB offline")}
	svc := NewSettingService(repo, nil)
	require.True(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	require.True(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	require.Equal(t, 1, repo.getValueCalls)
	svc.openAIWebSocketIngressCache.Store(&cachedOpenAIWebSocketIngress{enabled: false})
	require.False(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	require.LessOrEqual(t, time.Until(svc.openAIWebSocketIngressCache.Load().expires), gatewayForwardingErrorTTL)
	repo.getValueErr = nil
	repo.values = map[string]string{SettingKeyOpenAIWebSocketIngressEnabled: "invalid"}
	svc.openAIWebSocketIngressCache.Store(&cachedOpenAIWebSocketIngress{enabled: false})
	require.False(t, svc.IsOpenAIWebSocketIngressEnabled(ctx))
	_, err := svc.GetOpenAIWebSocketIngressEnabled(ctx)
	require.Error(t, err)
}

func TestOpenAIWebSocketIngressStaleReadCannotUndoSave(t *testing.T) {
	for _, readErr := range []error{nil, errors.New("DB offline")} {
		repo := &headerTimeoutBarrierRepo{started: make(chan struct{}), release: make(chan struct{}), readErr: readErr}
		repo.blockNext.Store(true)
		svc := NewSettingService(repo, nil)
		result := make(chan bool, 1)
		go func() { result <- svc.IsOpenAIWebSocketIngressEnabled(t.Context()) }()
		select {
		case <-repo.started:
		case <-time.After(2 * time.Second):
			t.Fatal("reader did not reach the snapshot barrier")
		}
		require.NoError(t, svc.SetOpenAIWebSocketIngressEnabled(t.Context(), false))
		saved := svc.openAIWebSocketIngressCache.Load()
		close(repo.release)
		select {
		case enabled := <-result:
			require.False(t, enabled)
		case <-time.After(2 * time.Second):
			t.Fatal("reader did not return after save")
		}
		require.Same(t, saved, svc.openAIWebSocketIngressCache.Load())
	}
}
