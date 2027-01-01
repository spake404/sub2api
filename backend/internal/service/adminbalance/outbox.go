package adminbalance

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
)

type PostOp struct {
	ID, AdjustmentID, UserID    int64
	Key, Type, Operation, Notes string
	Amount, Delta               float64
	OccurredAt, NextRetryAt     time.Time
	Snapshot                    []byte
	Status, LastError           string
	Attempts, MaxAttempts       int
}

func Enqueue(ctx context.Context, op PostOp) error {
	_, err := dbent.TxFromContext(ctx).Client().ExecContext(ctx, `INSERT INTO admin_balance_post_ops
 (operation_key, adjustment_id, user_id, op_type, operation, amount, delta, notes, occurred_at, rule_snapshot)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb)`, op.Key, op.AdjustmentID, op.UserID, op.Type, op.Operation, op.Amount, op.Delta, op.Notes, op.OccurredAt, string(op.Snapshot))
	return err
}

const selectOps = `SELECT id,operation_key,adjustment_id,user_id,op_type,operation,amount,delta,notes,
 occurred_at,rule_snapshot,status,attempts,max_attempts,next_retry_at,last_error FROM admin_balance_post_ops `

func query(ctx context.Context, c *dbent.Client, clause string, args ...any) ([]PostOp, error) {
	rows, err := c.QueryContext(ctx, selectOps+clause, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ops []PostOp
	for rows.Next() {
		var op PostOp
		if err := rows.Scan(&op.ID, &op.Key, &op.AdjustmentID, &op.UserID, &op.Type, &op.Operation, &op.Amount, &op.Delta, &op.Notes,
			&op.OccurredAt, &op.Snapshot, &op.Status, &op.Attempts, &op.MaxAttempts, &op.NextRetryAt, &op.LastError); err != nil {
			return nil, err
		}
		ops = append(ops, op)
	}
	return ops, rows.Err()
}

func List(ctx context.Context, c *dbent.Client, status string, after int64, limit int) ([]PostOp, error) {
	if status != "pending" && status != "failed" {
		return nil, errors.New("expected pending or failed")
	}
	return query(ctx, c, "WHERE status=$1 AND id>$2 ORDER BY id LIMIT $3", status, after, max(1, min(limit, 200)))
}

func Requeue(ctx context.Context, c *dbent.Client, id int64) (bool, error) {
	res, err := c.ExecContext(ctx, `UPDATE admin_balance_post_ops SET status='pending',attempts=0,
 next_retry_at=NOW(),updated_at=NOW(),last_error='' WHERE id=$1 AND status IN ('pending','failed')`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// 累计抽奖按业务时间串行，不允许跳过被锁、退避或失败的前序，否则跨门槛会多发。
// 退款可乱序执行。跨充值和退款则必须等前序完成，否则会漏扣或误扣后来的充值。
const eligible = ` WHERE status='pending'
 AND (op_type<>'lottery_recharge' OR NOT EXISTS (
 SELECT 1 FROM admin_balance_post_ops prior WHERE prior.user_id=admin_balance_post_ops.user_id
 AND prior.op_type='lottery_recharge' AND prior.status IN ('pending','failed')
 AND (prior.occurred_at,prior.id)<(admin_balance_post_ops.occurred_at,admin_balance_post_ops.id)))
 AND (op_type='lottery_recharge' OR NOT EXISTS (
 SELECT 1 FROM admin_balance_post_ops prior WHERE prior.user_id=admin_balance_post_ops.user_id
 AND prior.id<admin_balance_post_ops.id AND prior.status<>'succeeded' AND prior.op_type<>'lottery_recharge'
 AND (prior.op_type='invite_rebate_accrue' OR admin_balance_post_ops.op_type='invite_rebate_accrue'))) `

// RunOne 同键快速路径每行只试一次。后台遵守退避，单事务只占用一条待办。
func RunOne(ctx context.Context, c *dbent.Client, key string, after int64, apply func(context.Context, PostOp) error) (int64, error) {
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	tx, err := c.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	client := tx.Client()
	var ops []PostOp
	if key == "" {
		ops, err = query(ctx, client, eligible+`AND next_retry_at<=NOW() ORDER BY next_retry_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`)
	} else {
		ops, err = query(ctx, client, eligible+`AND operation_key=$1 AND id>$2 ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED`, key, after)
	}
	if err != nil || len(ops) == 0 {
		return 0, err
	}
	op := ops[0]
	// 已选中行后，即使父请求超时也要保留真实 ID。条件写避免覆盖并发推进或人工重排。
	recoverFailure := func(cause error) (int64, error) {
		_ = tx.Rollback()
		recovery, stop := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
		defer stop()
		return op.ID, errors.Join(cause, markFailure(recovery, c, op, cause))
	}
	// PostgreSQL 语句失败会中止事务。保留行锁，回滚副作用后再登记失败。
	for _, stmt := range []string{"SET LOCAL lock_timeout='750ms'", "SET LOCAL statement_timeout='1500ms'", "SAVEPOINT effect"} {
		if _, err = client.ExecContext(ctx, stmt); err != nil {
			return recoverFailure(err)
		}
	}
	effectErr := apply(dbent.NewTxContext(ctx, tx), op)
	if effectErr == nil {
		var result sql.Result
		result, effectErr = client.ExecContext(ctx, `UPDATE admin_balance_post_ops SET status='succeeded',attempts=attempts+1,
 completed_at=NOW(),updated_at=NOW(),last_error='' WHERE id=$1`, op.ID)
		if effectErr == nil {
			n, e := result.RowsAffected()
			if e != nil {
				effectErr = e
			} else if n != 1 {
				effectErr = errors.New("balance post-op status not updated")
			}
		}
	}
	if effectErr != nil {
		if _, err = client.ExecContext(ctx, "ROLLBACK TO SAVEPOINT effect"); err != nil {
			return recoverFailure(effectErr)
		}
		if err = markFailure(ctx, client, op, effectErr); err != nil {
			return recoverFailure(errors.Join(effectErr, err))
		}
	}
	if err = tx.Commit(); err != nil {
		return recoverFailure(errors.Join(effectErr, err))
	}
	return op.ID, effectErr
}

func markFailure(ctx context.Context, c *dbent.Client, op PostOp, cause error) error {
	result, err := c.ExecContext(ctx, `UPDATE admin_balance_post_ops SET attempts=attempts+1,
 status=CASE WHEN attempts+1>=max_attempts THEN 'failed' ELSE 'pending' END,
 next_retry_at=clock_timestamp()+interval '1 second' * power(2,least(attempts,10)),
 updated_at=NOW(),last_error=left($2,1024) WHERE id=$1 AND status='pending' AND attempts=$3 AND next_retry_at=$4`, op.ID, cause.Error(), op.Attempts, op.NextRetryAt)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	// 触发器跳过更新或待办丢失不能当作并发成功。
	current, err := query(ctx, c, "WHERE id=$1", op.ID)
	if err != nil {
		return err
	}
	if len(current) == 1 {
		row := current[0]
		if row.Status != "pending" || row.Attempts != op.Attempts || !row.NextRetryAt.Equal(op.NextRetryAt) {
			return errors.New("待办已由其他处理器推进或重排，跳过旧轮次失败记账")
		}
	}
	return errors.New("待办失败记账未更新目标行")
}

type affiliateTime struct{}

func AffiliateTime(ctx context.Context) any { return ctx.Value(affiliateTime{}) }

func ClaimAffiliate(ctx context.Context, op PostOp) (context.Context, bool, error) {
	tx := dbent.TxFromContext(ctx)
	if tx == nil {
		return ctx, false, errors.New("affiliate receipt requires transaction")
	}
	res, err := tx.Client().ExecContext(ctx, `INSERT INTO admin_balance_affiliate_receipts(operation_key,adjustment_id,occurred_at)
 VALUES ($1,$2,$3) ON CONFLICT(operation_key) DO NOTHING`, op.Key, op.AdjustmentID, op.OccurredAt)
	if err != nil {
		return ctx, false, err
	}
	n, err := res.RowsAffected()
	return context.WithValue(ctx, affiliateTime{}, op.OccurredAt), n == 1, err
}
