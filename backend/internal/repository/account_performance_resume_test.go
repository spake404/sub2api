package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAccountPerformanceTimedResume(t *testing.T) {
	for _, scenario := range []string{"early", "due", "overdue_disabled", "legacy", "audit_failure", "commit_failure"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			now := time.Now().UTC()
			resumeAt := now
			if scenario == "early" {
				resumeAt = now.Add(time.Minute)
			}
			if scenario == "overdue_disabled" {
				resumeAt = now.Add(-time.Hour)
			}
			var deadline any = resumeAt
			if scenario == "legacy" {
				deadline = nil
			}
			cfg := service.PerformanceConfig{Enabled: scenario != "overdue_disabled", PauseMinutes: 5}
			raw, err := json.Marshal(cfg)
			require.NoError(t, err)
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT id FROM accounts.*FOR SHARE").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
			mock.ExpectQuery("SELECT config,revision,paused,pause_generation,resume_at.*FOR UPDATE SKIP LOCKED").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"config", "revision", "paused", "generation", "resume_at"}).AddRow(string(raw), 4, true, 2, deadline))
			if scenario == "early" || scenario == "legacy" {
				mock.ExpectRollback()
			} else {
				mock.ExpectExec("UPDATE account_performance_monitors SET paused=false,paused_at=NULL,resume_at=NULL,statistics_since=\\$2,reason='',revision=revision\\+1").WithArgs(int64(7), now).WillReturnResult(sqlmock.NewResult(0, 1))
				audit := mock.ExpectExec("INSERT INTO account_performance_events").WithArgs(int64(7), "resume", int64(0), int64(5), int64(2), sqlmock.AnyArg())
				if scenario == "audit_failure" {
					audit.WillReturnError(errors.New("audit unavailable"))
					mock.ExpectRollback()
				} else {
					audit.WillReturnResult(sqlmock.NewResult(1, 1))
					commit := mock.ExpectCommit()
					if scenario == "commit_failure" {
						commit.WillReturnError(errors.New("commit failed"))
					}
				}
			}
			err = (&accountPerformanceRepository{db: db}).Evaluate(context.Background(), 7, now)
			if scenario == "audit_failure" || scenario == "commit_failure" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAccountPerformanceNewSampleCanPauseAgain(t *testing.T) {
	for _, count := range []int{1, 19, 20} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			now := time.Now().UTC()
			since := now.Add(-time.Minute)
			minimum := 10.0
			cfg := service.PerformanceConfig{Enabled: true, PauseMinutes: 5, TPS: service.PerformanceBounds{Min: &minimum}}
			raw, err := json.Marshal(cfg)
			require.NoError(t, err)
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT id FROM accounts.*FOR SHARE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
			mock.ExpectQuery("SELECT config,revision,paused,pause_generation,resume_at.*FOR UPDATE SKIP LOCKED").WillReturnRows(sqlmock.NewRows([]string{"config", "revision", "paused", "generation", "resume_at"}).AddRow(string(raw), 5, false, 2, nil))
			mock.ExpectQuery("SELECT value FROM settings").WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow("60"))
			mock.ExpectQuery("WITH usage").WillReturnRows(sqlmock.NewRows(performanceColumns).AddRow(7, 5, count, nil, 0, nil, 0, string(raw), 5, false, 2, nil, "", nil, 0, nil, since))
			if count < 20 {
				mock.ExpectRollback()
			} else {
				mock.ExpectExec("UPDATE account_performance_monitors SET paused=true.*resume_at=CASE").WithArgs(int64(7), now, "tps", 5).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("INSERT INTO account_performance_events").WithArgs(int64(7), "pause", int64(0), int64(5), int64(3), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			}
			require.NoError(t, (&accountPerformanceRepository{db: db}).Evaluate(context.Background(), 7, now))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAccountPerformanceDisplayRejectsPreviousCycle(t *testing.T) {
	_, client := displayRedis(t)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	now := time.Now().UTC()
	since := now.Add(-time.Second)
	cache := newAccountPerformanceDisplayCache(client, "resume", nil)
	cache.stopped = true
	defer cache.stop()
	seedDisplay(t, cache, performanceDisplayJob{7, 60}, now.Add(-2*time.Second))
	mock.ExpectQuery("SELECT value FROM settings").WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow("60"))
	mock.ExpectQuery("SELECT a.id,COALESCE").WillReturnRows(sqlmock.NewRows([]string{"id", "config", "revision", "paused", "generation", "at", "reason", "resume_at", "statistics_since"}).AddRow(7, `{"enabled":true,"pause_minutes":5}`, 5, false, 2, nil, "", nil, since))
	metrics, err := (&accountPerformanceRepository{db: db, display: cache}).Read(context.Background(), []int64{7}, now)
	require.NoError(t, err)
	require.Nil(t, metrics[7].AvgTPS)
	require.Equal(t, "pending", metrics[7].StatisticsStatus)
	require.Equal(t, since, *metrics[7].StatisticsSince)
	require.NoError(t, mock.ExpectationsWereMet())
}
