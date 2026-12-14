package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Use the financial dialog's exact boundaries, including its database clock.
// Both checks and the aggregate share one REPEATABLE READ snapshot. If any
// complete bucket is unconverted we return ErrAccountUsageBuilding, so the
// list never needs the dialog's unconverted-bucket join against raw history.
const accountListBounds = financialWindowBounds + `
 SELECT lo, hi,
   EXISTS(SELECT 1 FROM account_usage_financial_pending WHERE bucket >= $1 AND bucket < hi)
   OR EXISTS(SELECT 1 FROM account_profit_legacy_buckets WHERE bucket >= lo AND bucket < hi)
 FROM bounds`

// Bind concrete ranges so the planner can use time and account statistics.
// The leading partial bucket ends at lo. The tail starts at max(lo, hi)
// even if the entire interval fits inside one partial bucket.
const accountListStatsSQL = `
 SELECT account_id,sum(requests),sum(tokens),sum(account_charge),sum(standard_charge),sum(user_charge)
 FROM (
   SELECT account_id,requests,tokens,account_charge,standard_charge,user_charge
   FROM account_usage_financial_rollups
   WHERE account_id=ANY($3::bigint[]) AND bucket >= $4 AND bucket < $5
   UNION ALL
   SELECT account_id,requests,tokens,account_charge,standard_charge,user_charge
   FROM account_usage_financial_events
   WHERE account_id=ANY($3::bigint[]) AND created_at >= $1 AND created_at < $4
   UNION ALL
   SELECT account_id,requests,tokens,account_charge,standard_charge,user_charge
   FROM account_usage_financial_events
   WHERE account_id=ANY($3::bigint[]) AND created_at >= GREATEST($4,$5) AND created_at < $2
 ) facts GROUP BY account_id`

// GetAccountListStatsBatch never falls back to a full raw-history scan. Use the
// same charges and disjoint bucket boundaries as the financial account dialog.
func (r *usageLogRepository) GetAccountListStatsBatch(ctx context.Context, ids []int64, from, until time.Time) (map[int64]*usagestats.AccountStats, error) {
	result := make(map[int64]*usagestats.AccountStats, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	if r.db == nil {
		return nil, fmt.Errorf("account statistics database unavailable")
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Even an empty legacy table can inflate estimates enough to pay for JIT
	// on each list refresh. Keep the opt-out local to this short transaction.
	if _, err = tx.ExecContext(ctx, `SET LOCAL statement_timeout='4000ms'; SET LOCAL work_mem='8MB'; SET LOCAL jit=off`); err != nil {
		return nil, err
	}
	var lo, hi time.Time
	var pending bool
	if err = tx.QueryRowContext(ctx, accountListBounds, from, until).Scan(&lo, &hi, &pending); err != nil {
		return nil, err
	}
	if pending {
		return nil, service.ErrAccountUsageBuilding
	}
	rows, err := tx.QueryContext(ctx, accountListStatsSQL, from, until, pq.Array(ids), lo, hi)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		v := &usagestats.AccountStats{}
		if err = rows.Scan(&id, &v.Requests, &v.Tokens, &v.Cost, &v.StandardCost, &v.UserCost); err != nil {
			_ = rows.Close()
			return nil, err
		}
		result[id] = v
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	// Only a completed query can establish a real zero.
	for _, id := range ids {
		if result[id] == nil {
			result[id] = &usagestats.AccountStats{}
		}
	}
	return result, nil
}
