//go:build unit

package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMCMarketInternalSecret(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("MC_MARKET_INTERNAL_SECRET", "internal-test")
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, "internal-test", cfg.MCMarketInternalSecret)
}
