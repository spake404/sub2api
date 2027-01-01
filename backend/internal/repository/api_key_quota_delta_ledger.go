package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const quotaDeltaBatchSize = 256

func enqueueAPIKeyQuotaDelta(ctx context.Context, tx *sql.Tx, keyID int64, delta float64, idempotencyKey, source string, epochs ...*int64) error {
	var epoch *int64
	if len(epochs) > 0 {
		epoch = epochs[0]
	}
	return writeQuotaDelta(ctx, tx, keyID, delta, idempotencyKey, source, epoch, "")
}

func writeQuotaDelta(ctx context.Context, tx *sql.Tx, keyID int64, delta float64, idempotencyKey, source string, epoch *int64, parent string) error {
	if keyID <= 0 || delta == 0 || idempotencyKey == "" || source == "" {
		return errors.New("invalid api key quota delta")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO api_key_quota_delta_ledger(api_key_id,delta,idempotency_key,source,quota_epoch,source_kind,source_ref,parent_ref)
 SELECT $1,$2::numeric,$3,$4,coalesce($5::bigint,k.quota_reset_epoch,0),$4,$3,$6
 FROM (VALUES(1)) seed(n) LEFT JOIN (SELECT quota_reset_epoch FROM api_keys WHERE id=$1 FOR NO KEY UPDATE) k ON true
 ON CONFLICT (api_key_id,idempotency_key) DO NOTHING`, keyID, delta, idempotencyKey, source, epoch, parent)
	if err == nil && syncQuotaSettlement() {
		_, err = consumeQuotaReceipts(ctx, tx, make(map[int64]string), `SELECT id,api_key_id,delta,quota_epoch FROM api_key_quota_delta_ledger
 WHERE api_key_id=$1 AND NOT applied AND status='pending' ORDER BY id`, keyID)
	}
	return err
}

func syncQuotaSettlement() bool { return os.Getenv("SUB2API_QUOTA_SETTLEMENT") == "sync" }

// Both modes run after the same usage request claim. A mode change cannot
// replay the charge. Video and regional receipts always retain their lineage.
func settleCommandQuota(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand, result *service.UsageBillingApplyResult) error {
	if cmd.CustomTaskHoldID != "" {
		var epoch int64
		if err := tx.QueryRowContext(ctx, "SELECT quota_epoch FROM custom_api_task_holds WHERE id=$1 AND api_key_id=$2", cmd.CustomTaskHoldID, cmd.APIKeyID).Scan(&epoch); err != nil {
			return err
		}
		copy := *cmd
		copy.QuotaEpoch = &epoch
		cmd = &copy
	}
	if syncQuotaSettlement() {
		err := tx.QueryRowContext(ctx, `UPDATE api_keys SET quota_used=quota_used+$1::numeric,
 status=CASE WHEN deleted_at IS NULL AND status='active' AND quota>0 AND quota_used+$1::numeric>=quota THEN 'quota_exhausted' ELSE status END,updated_at=now()
 WHERE id=$2 AND ($3::bigint IS NULL OR quota_reset_epoch=$3)
 RETURNING status='quota_exhausted'`, cmd.APIKeyQuotaCost, cmd.APIKeyID, cmd.QuotaEpoch).Scan(&result.APIKeyQuotaExhausted)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}

	return enqueueAPIKeyQuotaDelta(ctx, tx, cmd.APIKeyID, cmd.APIKeyQuotaCost,
		"usage:"+cmd.RequestID, "usage_billing", cmd.QuotaEpoch)
}

func (r *usageBillingRepository) FlushAPIKeyQuotaDeltas(ctx context.Context, auth service.APIKeyAuthCacheInvalidator) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var locked bool
	if err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock($1)`, int64(0x53554232514c444c)).Scan(&locked); err != nil || !locked {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `SET LOCAL lock_timeout='100ms'`); err != nil {
		return 0, err
	}
	flips := make(map[int64]string)
	n, err := consumeQuotaReceipts(ctx, tx, flips, `SELECT id,api_key_id,delta,quota_epoch FROM api_key_quota_delta_ledger
 WHERE applied=FALSE AND status='pending' ORDER BY id LIMIT $1`, quotaDeltaBatchSize)
	if err != nil || n == 0 {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	if len(flips) > 0 && auth != nil {
		finalize, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		for id, key := range flips {
			auth.InvalidateAuthCacheByKey(finalize, key)
			slog.Info("api key quota changed", "api_key_id", id, "source", "quota_delta_ledger")
		}
	}
	return n, nil
}

// A synchronous video refund may follow a hold from an earlier asynchronous
// deployment. Consume the original debit before the refund under the key lock.
func consumeQuotaReceipts(ctx context.Context, tx *sql.Tx, flips map[int64]string, query string, arg any) (int, error) {
	rows, err := tx.QueryContext(ctx, query, arg)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	type item struct {
		id, key, epoch int64
		delta          string
	}
	var items []item
	for rows.Next() {
		var x item
		if err = rows.Scan(&x.id, &x.key, &x.delta, &x.epoch); err != nil {
			return 0, err
		}
		items = append(items, x)
	}
	if err = rows.Err(); err != nil || len(items) == 0 {
		return 0, err
	}
	// Preserve debit-before-refund ordering within each key and acquire
	// multi-key batches in the same key order as the synchronous path.
	sort.SliceStable(items, func(i, j int) bool { return items[i].key < items[j].key })

	for _, x := range items {
		var key string
		var matched int64
		// Lock the key before the receipt, as reset and manual reconciliation do.
		// Recheck status after waiting. The advisory lock serializes peer flushers.
		if _, err = tx.ExecContext(ctx, "SELECT id FROM api_keys WHERE id=$1 FOR NO KEY UPDATE", x.key); err != nil {
			return 0, err
		}
		var pending bool
		if err = tx.QueryRowContext(ctx, "SELECT status='pending' FROM api_key_quota_delta_ledger WHERE id=$1 FOR UPDATE", x.id).Scan(&pending); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return 0, err
		}
		if !pending {
			continue
		}
		err = tx.QueryRowContext(ctx, `UPDATE api_keys k SET
			quota_used=GREATEST(0,k.quota_used+$1::numeric),
			status=CASE WHEN k.deleted_at IS NOT NULL THEN k.status WHEN k.status=$2::varchar AND k.quota>0 AND GREATEST(0,k.quota_used+$1::numeric)>=k.quota THEN $3::varchar
				WHEN k.status=$3::varchar AND (k.quota<=0 OR GREATEST(0,k.quota_used+$1::numeric)<k.quota) THEN $2::varchar ELSE k.status END,
			updated_at=NOW() WHERE k.id=$4 AND k.quota_reset_epoch=$5
			RETURNING k.id,k.key`, x.delta, service.StatusAPIKeyActive, service.StatusAPIKeyQuotaExhausted, x.key, x.epoch).Scan(&matched, &key)
		if errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM api_keys WHERE id=$1)`, x.key).Scan(&exists); err != nil {
				return 0, err
			}
			status, message := "orphaned_missing_key", "API key row does not exist"
			if exists {
				status, message = "discarded_stale_epoch", "quota reset epoch changed"
			}
			if _, err = tx.ExecContext(ctx, `UPDATE api_key_quota_delta_ledger SET status=$2,discard_reason=$2,error_message=$3,attempts=attempts+1,applied=$4,applied_at=CASE WHEN $4 THEN NOW() END WHERE id=$1`, x.id, status, message, exists); err != nil {
				return 0, err
			}
			continue
		}
		if err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE api_key_quota_delta_ledger SET status='applied',applied=TRUE,applied_at=NOW(),attempts=attempts+1 WHERE id=$1`, x.id); err != nil {
			return 0, err
		}
		if matched != x.key {
			return 0, errors.New("quota update returned unexpected key")
		}
		if key != "" {
			flips[matched] = key
		}
	}

	return len(items), nil
}

func StartAPIKeyQuotaDeltaWorker(ctx context.Context, repo *usageBillingRepository, auth service.APIKeyAuthCacheInvalidator) {
	if repo == nil || repo.db == nil {
		return
	}
	run := func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		cleanup := time.NewTicker(time.Second)
		defer cleanup.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-cleanup.C:
				cycle, cancel := context.WithTimeout(ctx, time.Second)
				err := repo.cleanupQuotaDeltas(cycle)
				cancel()
				if err != nil && ctx.Err() == nil {
					slog.Warn("quota delta cleanup failed", "error_type", fmt.Sprintf("%T", err))
				}
			case <-ticker.C:
				cycle, cancel := context.WithTimeout(ctx, 4*time.Second)
				n, err := repo.FlushAPIKeyQuotaDeltas(cycle, auth)
				cancel()
				if err != nil {
					slog.Warn("api key quota delta flush failed", "error_type", fmt.Sprintf("%T", err))
				} else if n > 0 {
					slog.Info("api key quota deltas flushed", "count", n)
				}
			}
		}
	}
	if wg := service.QuotaWorkerGroup(ctx); wg != nil {
		wg.Add(1)
		go func() { defer wg.Done(); run() }()
		return
	}
	go run()
}

func (r *usageBillingRepository) StartQuotaDeltaWorker(ctx context.Context, auth service.APIKeyAuthCacheInvalidator) {
	StartAPIKeyQuotaDeltaWorker(ctx, r, auth)
}

const quotaDeltaRetentionDays = 90

func (r *usageBillingRepository) cleanupQuotaDeltas(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `WITH expired AS (
 DELETE FROM api_key_quota_reservations WHERE request_id IN (SELECT request_id FROM api_key_quota_reservations
 WHERE expires_at<now() ORDER BY expires_at LIMIT 2048 FOR UPDATE SKIP LOCKED))
 DELETE FROM api_key_quota_delta_ledger WHERE id IN (
        SELECT id FROM api_key_quota_delta_ledger WHERE source_kind NOT IN ('video_precharge','video_precharge_refund') AND applied AND applied_at < NOW() - $1::int * interval '1 day'
        ORDER BY applied_at,id LIMIT 2048 FOR UPDATE SKIP LOCKED)`, quotaDeltaRetentionDays)
	return err
}
