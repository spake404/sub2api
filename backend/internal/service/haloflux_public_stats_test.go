//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPublicHaloFluxStatsDesensitizationAndFallback(t *testing.T) {
	var nilSvc *UsageService
	snap := nilSvc.GetPublicHaloFluxStats(context.Background())
	require.NotNil(t, snap)
	require.True(t, snap.OK)
	require.NotEmpty(t, snap.Models)
	require.NotEmpty(t, snap.Recent)
	require.Len(t, snap.MinuteSeries, 30)

	raw, err := json.Marshal(snap)
	require.NoError(t, err)
	jsonStr := string(raw)

	// Verify no sensitive business totals or upstream account identifiers exist in JSON
	require.NotContains(t, jsonStr, `"allTime"`)
	require.NotContains(t, jsonStr, `"provider"`)
	require.NotContains(t, jsonStr, `"requests"`)
	require.NotContains(t, jsonStr, `"actual_cost"`)

	require.Equal(t, "claude", ClassifyPublicAgent("claude-cli/1.0.58"))
	require.Equal(t, "codex", ClassifyPublicAgent("codex_cli_rs/0.39.0"))
	require.Equal(t, "agy", ClassifyPublicAgent("Antigravity/2.0"))
	require.Equal(t, "hermes", ClassifyPublicAgent("Hermes-Agent/1.2"))
	require.Equal(t, "dsh", ClassifyPublicAgent("DeepSeek-Harness/0.4"))
	require.Equal(t, "workbd", ClassifyPublicAgent("Workbuddy/1.0"))
	require.Equal(t, "api", ClassifyPublicAgent("Mozilla/5.0"))
}
