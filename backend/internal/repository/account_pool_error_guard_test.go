package repository

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/poolguard"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestPoolGuardSharedPerformance(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	defer client.Close()
	guard := newAccountPoolErrorGuard(db, client, "test", nil)
	monitor := &accountPerformanceRepository{poolGuard: newAccountPoolErrorGuard(db, client, "test", nil)}
	mock.ExpectQuery("SELECT CASE WHEN a.type").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"raw", "state", "config", "revision", "generation"}).AddRow("{}", "{}", `{"enabled":true,"shared_guard":{"mode":"active","window_minutes":5,"min_samples":20}}`, 2, 1))
	limit := 30.0
	metrics := service.AccountPerformance{AccountID: 7, Revision: 2, PauseGeneration: 1, Config: service.PerformanceConfig{Enabled: true, SharedGuard: &service.PerformanceGuard{Mode: "active", WindowMinutes: 5, MinSamples: 20}, UpstreamError: service.PerformanceBounds{Max: &limit}}}
	for index := 0; index < 21; index++ {
		done := guard.begin(ctx, 7)
		require.NotNil(t, done)
		done(poolguard.Outcome{Known: true, Failed: index < 6 || index == 20})
		done(poolguard.Outcome{Known: true, Failed: true})
		if index == 0 || index == 19 {
			monitor.sharedEvidence(ctx, &metrics)
			require.Empty(t, metrics.Breaches())
		}
	}
	guard.begin(ctx, 7)(poolguard.Outcome{})
	monitor.sharedEvidence(ctx, &metrics)
	require.EqualValues(t, 21, metrics.SharedError.Total)
	require.EqualValues(t, 1, metrics.SharedError.Excluded)
	require.Equal(t, []string{"upstream_error"}, metrics.Breaches())
	metrics.SharedError.Total = 20
	require.Equal(t, []string{"upstream_error"}, metrics.Breaches())
	metrics.SharedError.Ready = false
	require.Empty(t, metrics.Breaches())
	metrics.Config.SharedGuard.Mode = "observe"
	monitor.sharedEvidence(ctx, &metrics)
	require.Empty(t, metrics.Breaches())
	metrics.Revision++
	metrics.PauseGeneration++
	monitor.sharedEvidence(ctx, &metrics)
	require.Zero(t, metrics.SharedError.Total)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPoolGuardPauseRejectsStaleConfigurationOrRecovery(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	g := &accountPoolErrorGuard{db: db, cache: map[int64]poolGuardAccount{}}
	a := poolGuardAccount{policy: poolguard.Policy{Enabled: true, Threshold: 90, WindowMinutes: 5, MinSamples: 20}, raw: `{"enabled":true}`, state: `{"generation":"old"}`}
	mock.ExpectBegin()
	// An account disabled, reconfigured, or recovered since the attempt began
	// cannot be closed by that attempt. No outbox or audit is emitted.
	mock.ExpectExec(regexp.QuoteMeta("UPDATE accounts SET status='error'")).WithArgs(int64(7), sqlmock.AnyArg(), sqlmock.AnyArg(), a.raw, a.state).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	require.NoError(t, g.pause(context.Background(), 7, a, poolguard.Evidence{Ready: true, Total: 20, Failures: 18}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPoolGuardAuditFailureRollsBackState(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	g := &accountPoolErrorGuard{db: db, cache: map[int64]poolGuardAccount{}}
	a := poolGuardAccount{policy: poolguard.Policy{Enabled: true, Threshold: 90, WindowMinutes: 5, MinSamples: 20}, raw: `{"enabled":true}`, state: `{}`}
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE accounts SET status='error'").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO scheduler_outbox").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO account_auto_config_events").WillReturnError(context.DeadlineExceeded)
	mock.ExpectRollback()
	require.Error(t, g.pause(context.Background(), 7, a, poolguard.Evidence{Ready: true, Total: 20, Failures: 18}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPoolGuardTransportCloseDoesNotBecomeCallerCancellation(t *testing.T) {
	caller, cancelCaller := context.WithCancel(context.Background())
	defer cancelCaller()
	inner, cancelInner := context.WithCancel(context.WithValue(caller, poolGuardContextKey{}, poolGuardRequest{caller: caller}))
	req, _ := http.NewRequestWithContext(inner, http.MethodPost, "https://upstream.invalid/v1/messages", nil)
	resp := &http.Response{StatusCode: 503, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{}}`))}
	var got poolguard.Outcome
	observePoolGuard(req, resp, nil, func(o poolguard.Outcome) { got = o })
	cancelInner() // transport closes its own attempt context before closing Body
	require.NoError(t, resp.Body.Close())
	require.Equal(t, poolguard.Outcome{Known: true, Failed: true}, got)
	require.Empty(t, poolGuardProtocol(&http.Request{URL: &url.URL{Path: "/v1/responses/compact"}}))
}
