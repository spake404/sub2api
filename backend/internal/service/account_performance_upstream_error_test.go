package service

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/poolguard"
	"github.com/Wei-Shaw/sub2api/internal/pkg/upstreamstats"
	"github.com/stretchr/testify/require"
)

func TestAccountPerformanceUpstreamErrorValidationAndLegacyConfig(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name   string
		bounds PerformanceBounds
		valid  bool
	}{
		{"unset", PerformanceBounds{}, true},
		{"full_range", PerformanceBounds{Min: ptr(0), Max: ptr(100)}, true},
		{"equal", PerformanceBounds{Min: ptr(25), Max: ptr(25)}, true},
		{"negative", PerformanceBounds{Min: ptr(-1)}, false},
		{"above_100", PerformanceBounds{Max: ptr(100.01)}, false},
		{"inverted", PerformanceBounds{Min: ptr(25), Max: ptr(20)}, false},
		{"nan", PerformanceBounds{Max: ptr(math.NaN())}, false},
		{"positive_infinity", PerformanceBounds{Min: ptr(math.Inf(1))}, false},
		{"negative_infinity", PerformanceBounds{Min: ptr(math.Inf(-1))}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := PerformanceConfig{Enabled: true, UpstreamError: tc.bounds}
			if tc.valid {
				require.NoError(t, cfg.Validate())
			} else {
				require.Error(t, cfg.Validate())
			}
		})
	}
	var legacy PerformanceConfig
	require.NoError(t, json.Unmarshal([]byte(`{"enabled":true,"tps":{"min":10}}`), &legacy))
	require.Nil(t, legacy.UpstreamError.Min)
	require.Nil(t, legacy.UpstreamError.Max)
	require.NoError(t, legacy.Validate())
	p := 100.0
	m := AccountPerformance{Config: legacy, UpstreamError: upstreamstats.Evidence{Total: 1, Failures: 1, Percent: &p}}
	require.Empty(t, m.Breaches(), "legacy configuration must not implicitly enable an error-rate threshold")
}

func TestAccountPerformanceUpstreamErrorBreaches(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name     string
		bounds   PerformanceBounds
		evidence upstreamstats.Evidence
		breach   bool
	}{
		{"missing_samples", PerformanceBounds{Min: ptr(10)}, upstreamstats.Evidence{}, false},
		{"percent_without_samples", PerformanceBounds{Max: ptr(20)}, upstreamstats.Evidence{Percent: ptr(100)}, false},
		{"samples_without_percent", PerformanceBounds{Min: ptr(10)}, upstreamstats.Evidence{Total: 1}, false},
		{"observed_zero_below_min", PerformanceBounds{Min: ptr(10)}, upstreamstats.Evidence{Total: 3, Percent: ptr(0)}, true},
		{"zero_equals_min", PerformanceBounds{Min: ptr(0)}, upstreamstats.Evidence{Total: 3, Percent: ptr(0)}, false},
		{"at_max", PerformanceBounds{Max: ptr(25)}, upstreamstats.Evidence{Total: 4, Failures: 1, Percent: ptr(25)}, false},
		{"above_max", PerformanceBounds{Max: ptr(20)}, upstreamstats.Evidence{Total: 4, Failures: 1, Percent: ptr(25)}, true},
		{"partial_window", PerformanceBounds{Max: ptr(20)}, upstreamstats.Evidence{Total: 2, Failures: 2, Percent: ptr(100), WindowComplete: false}, true},
		{"negative", PerformanceBounds{Min: ptr(10)}, upstreamstats.Evidence{Total: 2, Percent: ptr(-1)}, false},
		{"above_100", PerformanceBounds{Max: ptr(20)}, upstreamstats.Evidence{Total: 2, Percent: ptr(101)}, false},
		{"nan", PerformanceBounds{Max: ptr(20)}, upstreamstats.Evidence{Total: 2, Percent: ptr(math.NaN())}, false},
		{"infinity", PerformanceBounds{Max: ptr(20)}, upstreamstats.Evidence{Total: 2, Percent: ptr(math.Inf(1))}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := AccountPerformance{Config: PerformanceConfig{Enabled: true, MinSamples: 2, UpstreamError: tc.bounds}, UpstreamError: tc.evidence}
			if tc.breach {
				require.Equal(t, []string{"upstream_error"}, m.Breaches())
			} else {
				require.Empty(t, m.Breaches())
			}
		})
	}
}

func TestPerformanceIndependentSampleFloors(t *testing.T) {
	limit, high := 10.0, 100.0
	bounds := PerformanceBounds{Max: &limit}
	for _, mode := range []string{"local", "observe", "active"} {
		t.Run(mode, func(t *testing.T) {
			cfg := PerformanceConfig{Enabled: true, TPS: bounds, TTFT: bounds, UpstreamError: bounds, Degradation: bounds}
			if mode != "local" {
				cfg.SharedGuard = &PerformanceGuard{Mode: mode, WindowMinutes: 5, MinSamples: 20}
			}
			require.EqualValues(t, 20, cfg.MinimumSamples())
			for _, floor := range []int64{20, 5, 50} {
				if floor != 20 {
					if cfg.SharedGuard != nil {
						cfg.SharedGuard.MinSamples = floor
					} else {
						cfg.MinSamples = floor
					}
				}
				require.NoError(t, cfg.Validate())
				m := AccountPerformance{Config: cfg, AvgTPS: &high, AvgTTFTMs: &high, TTFTSamples: 1, TPSSamples: int(floor - 1), UpstreamError: upstreamstats.Evidence{Total: floor - 1, Percent: &high, Failures: floor - 1}, SharedError: &poolguard.Evidence{Ready: true, Total: floor - 1, Failures: floor - 1}}
				require.Empty(t, m.Breaches())
				m.DegradationPercent = &high
				m.QualitySamples = 1
				require.Equal(t, []string{"degradation"}, m.Breaches())
				m.DegradationPercent = nil
				if mode == "active" {
					m.SharedError.Total++
					m.SharedError.Failures++
				} else {
					m.UpstreamError.Total++
					m.UpstreamError.Failures++
				}
				require.Equal(t, []string{"upstream_error"}, m.Breaches())
				m.TTFTSamples = int(floor - 1)
				m.TPSSamples = int(floor)
				require.Equal(t, []string{"tps", "upstream_error"}, m.Breaches())
				m.TTFTSamples++
				require.Equal(t, []string{"tps", "ttft", "upstream_error"}, m.Breaches())
				m.AvgTTFTMs = &limit
				m.AvgTPS = nil
				require.Equal(t, []string{"upstream_error"}, m.Breaches())
			}
		})
	}
	for _, n := range []int64{-1, 1, 10001} {
		require.Error(t, (PerformanceConfig{MinSamples: n}).Validate())
	}
	require.Error(t, (PerformanceConfig{MinSamples: 5, SharedGuard: &PerformanceGuard{Mode: "active", WindowMinutes: 5, MinSamples: 20}}).Validate())
}
