package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAccountPerformancePauseDurationValidation(t *testing.T) {
	for _, minutes := range []int{0, 1, 5, 1440} {
		require.NoError(t, (PerformanceConfig{PauseMinutes: minutes}).Validate())
	}
	for _, minutes := range []int{-1, 1441} {
		require.Error(t, (PerformanceConfig{PauseMinutes: minutes}).Validate())
	}
}

func TestAccountPerformanceSnapshotOwnsRecoveryTimes(t *testing.T) {
	now := time.Now()
	resume := now.Add(5 * time.Minute)
	metric := &AccountPerformance{ResumeAt: &resume, StatisticsSince: &now}
	copy := cloneAccountPerformance(metric)
	*copy.ResumeAt = resume.Add(time.Hour)
	*copy.StatisticsSince = now.Add(time.Hour)
	require.Equal(t, resume, *metric.ResumeAt)
	require.Equal(t, now, *metric.StatisticsSince)
}
