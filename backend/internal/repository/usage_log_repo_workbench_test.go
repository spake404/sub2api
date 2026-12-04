//go:build unit

package repository

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

const workbenchHistoryQueryPattern = `SELECT COUNT\(\*\).*FROM usage_logs WHERE user_id = \$1 AND created_at < \$2`

func TestUserWorkbenchStatsReadsTodayOnHistoryCacheHit(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	const userID = int64(41)
	today := timezone.Today()

	mock.ExpectQuery(workbenchHistoryQueryPattern).WithArgs(userID, today).
		WillReturnRows(sqlmock.NewRows([]string{"requests", "tokens"}).AddRow(10, 100))
	const todayQuery = `SELECT COUNT\(\*\).*FROM usage_logs WHERE user_id = \$1 AND created_at >= \$2`
	todayCols := []string{"requests", "tokens", "cost", "actual_cost"}
	mock.ExpectQuery(todayQuery).WithArgs(userID, today).
		WillReturnRows(sqlmock.NewRows(todayCols).AddRow(2, 15, 0.5, 0.3))
	mock.ExpectQuery(todayQuery).WithArgs(userID, today).
		WillReturnRows(sqlmock.NewRows(todayCols).AddRow(3, 23, 0.75, 0.4))

	first, err := repo.GetUserWorkbenchStats(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, &usagestats.UserWorkbenchStats{
		TotalRequests: 12, TotalTokens: 115, TodayTokens: 15, TodayCost: 0.5, TodayActualCost: 0.3,
	}, first)
	second, err := repo.GetUserWorkbenchStats(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, &usagestats.UserWorkbenchStats{
		TotalRequests: 13, TotalTokens: 123, TodayTokens: 23, TodayCost: 0.75, TodayActualCost: 0.4,
	}, second)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserWorkbenchHistoryScopesCacheByUserAndDay(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	ctx := context.Background()
	today := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	tomorrow := today.AddDate(0, 0, 1)
	transientErr := errors.New("database error")
	mock.ExpectQuery(workbenchHistoryQueryPattern).WithArgs(int64(41), today).WillReturnError(transientErr)
	for _, tt := range []struct {
		userID int64
		day    time.Time
		count  int64
	}{
		{41, today, 10},
		{42, today, 0},
		{41, tomorrow, 20},
	} {
		mock.ExpectQuery(workbenchHistoryQueryPattern).WithArgs(tt.userID, tt.day).
			WillReturnRows(sqlmock.NewRows([]string{"requests", "tokens"}).AddRow(tt.count, tt.count*10))
	}

	_, err := repo.getWorkbenchHistory(ctx, 41, today)
	require.ErrorIs(t, err, transientErr)
	for _, count := range []int64{10, 10} {
		totals, err := repo.getWorkbenchHistory(ctx, 41, today)
		require.NoError(t, err)
		require.Equal(t, workbenchUsageTotals{requests: count, tokens: count * 10}, totals)
	}
	otherUser, err := repo.getWorkbenchHistory(ctx, 42, today)
	require.NoError(t, err)
	require.Empty(t, otherUser)
	nextDay, err := repo.getWorkbenchHistory(ctx, 41, tomorrow)
	require.NoError(t, err)
	require.Equal(t, workbenchUsageTotals{requests: 20, tokens: 200}, nextDay)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestWorkbenchHistoryCacheCapacityAndExpiry(t *testing.T) {
	var cache workbenchHistoryCache
	now := time.Now()
	cache.set("expired", workbenchHistoryEntry{expiresAt: now.Add(-time.Second)})
	_, hit := cache.get("expired")
	require.False(t, hit)
	require.Empty(t, cache.entries)

	for i := 0; i <= workbenchHistoryMaxEntries; i++ {
		cache.set(strconv.Itoa(i), workbenchHistoryEntry{expiresAt: now.Add(time.Minute + time.Duration(i)*time.Second)})
	}
	require.Len(t, cache.entries, workbenchHistoryMaxEntries)
	_, hit = cache.get("0")
	require.False(t, hit)
	_, hit = cache.get(strconv.Itoa(workbenchHistoryMaxEntries))
	require.True(t, hit)
}
