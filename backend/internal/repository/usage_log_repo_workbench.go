package repository

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"golang.org/x/sync/singleflight"
)

const (
	workbenchHistoryTTL         = 30 * time.Second
	workbenchHistoryMaxEntries  = 512
	workbenchHistoryLoadTimeout = 5 * time.Second
	workbenchTokenSum           = `COALESCE(SUM(input_tokens), 0) + COALESCE(SUM(output_tokens), 0)
		+ COALESCE(SUM(cache_creation_tokens), 0) + COALESCE(SUM(cache_read_tokens), 0)`
)

type workbenchUsageTotals struct {
	requests int64
	tokens   int64
}

type workbenchHistoryEntry struct {
	totals    workbenchUsageTotals
	expiresAt time.Time
}

type workbenchHistoryCache struct {
	mu      sync.Mutex
	entries map[string]workbenchHistoryEntry
	flight  singleflight.Group
}

func (c *workbenchHistoryCache) get(key string) (workbenchUsageTotals, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if ok && time.Now().Before(entry.expiresAt) {
		return entry.totals, true
	}
	delete(c.entries, key)
	return workbenchUsageTotals{}, false
}

func (c *workbenchHistoryCache) set(key string, entry workbenchHistoryEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]workbenchHistoryEntry)
	}
	if _, replacing := c.entries[key]; !replacing && len(c.entries) >= workbenchHistoryMaxEntries {
		var oldestKey string
		var oldest time.Time
		for k, v := range c.entries {
			if oldest.IsZero() || v.expiresAt.Before(oldest) {
				oldestKey, oldest = k, v.expiresAt
			}
		}
		delete(c.entries, oldestKey)
	}
	c.entries[key] = entry
}

func (r *usageLogRepository) GetUserWorkbenchStats(ctx context.Context, userID int64) (*usagestats.UserWorkbenchStats, error) {
	today := timezone.Today()
	history, err := r.getWorkbenchHistory(ctx, userID, today)
	if err != nil {
		return nil, err
	}

	stats := &usagestats.UserWorkbenchStats{}
	var todayRequests int64
	const query = `
		SELECT COUNT(*), ` + workbenchTokenSum + `,
			COALESCE(SUM(total_cost), 0), COALESCE(SUM(actual_cost), 0)
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2
	`
	if err := scanSingleRow(ctx, r.sql, query, []any{userID, today}, &todayRequests, &stats.TodayTokens, &stats.TodayCost, &stats.TodayActualCost); err != nil {
		return nil, err
	}
	stats.TotalRequests = history.requests + todayRequests
	stats.TotalTokens = history.tokens + stats.TodayTokens
	return stats, nil
}

func (r *usageLogRepository) getWorkbenchHistory(ctx context.Context, userID int64, today time.Time) (workbenchUsageTotals, error) {
	load := func(ctx context.Context) (workbenchUsageTotals, error) {
		var totals workbenchUsageTotals
		const query = `
			SELECT COUNT(*), ` + workbenchTokenSum + `
			FROM usage_logs
			WHERE user_id = $1 AND created_at < $2
		`
		err := scanSingleRow(ctx, r.sql, query, []any{userID, today}, &totals.requests, &totals.tokens)
		return totals, err
	}
	// Transaction-scoped repositories must read their own snapshot.
	if r.db == nil {
		return load(ctx)
	}

	if err := ctx.Err(); err != nil {
		return workbenchUsageTotals{}, err
	}
	key := strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(today.Unix(), 10)
	cache := &r.workbenchHistory
	if totals, ok := cache.get(key); ok {
		return totals, nil
	}
	result := cache.flight.DoChan(key, func() (any, error) {
		if totals, ok := cache.get(key); ok {
			return totals, nil
		}
		// A caller may leave while other requests are waiting for the same query.
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), workbenchHistoryLoadTimeout)
		defer cancel()
		expiresAt := time.Now().Add(workbenchHistoryTTL)
		totals, err := load(loadCtx)
		if err == nil {
			cache.set(key, workbenchHistoryEntry{totals: totals, expiresAt: expiresAt})
		}
		return totals, err
	})
	select {
	case <-ctx.Done():
		return workbenchUsageTotals{}, ctx.Err()
	case loaded := <-result:
		if loaded.Err != nil {
			return workbenchUsageTotals{}, loaded.Err
		}
		return loaded.Val.(workbenchUsageTotals), nil
	}
}
