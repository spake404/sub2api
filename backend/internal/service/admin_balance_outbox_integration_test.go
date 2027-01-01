//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// 在实际 COMMIT 返回之后、调用方有机会执行快速路径之前中断。
type interruptAudit struct{ service.RedeemCodeRepository }

func (a interruptAudit) Create(ctx context.Context, r *service.RedeemCode) error {
	if err := a.RedeemCodeRepository.Create(ctx, r); err != nil {
		return err
	}
	dbent.TxFromContext(ctx).OnCommit(func(next dbent.Committer) dbent.Committer {
		return dbent.CommitFunc(func(ctx context.Context, tx *dbent.Tx) error {
			if err := next.Commit(ctx, tx); err != nil {
				return err
			}
			panic("after balance commit")
		})
	})
	return nil
}

func TestAdminBalanceOutboxPostgres(t *testing.T) {
	dsn := os.Getenv("LOTTERY_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	require.Contains(t, dsn, "sub2api_lottery_test")
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	c := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Run("业务时序", func(t *testing.T) { testBalanceLotteryOrder(t, c, db) })
	t.Run("父超时", func(t *testing.T) { testBalanceTimeout(t, c, db) })
	t.Run("原子性与恢复", func(t *testing.T) { testBalanceRecovery(t, c, db) })
}

func testBalanceRecovery(t *testing.T, c *dbent.Client, db *sql.DB) {
	ctx := context.Background()
	var err error
	f := newLotteryFixture(t, c, db)
	old := f.pool(t, "cumulative", 10, "text", -1)
	paid := f.pool(t, "cumulative", 10, "text", -1)
	exec := func(q string, args ...any) { t.Helper(); _, e := db.Exec(q, args...); require.NoError(t, e) }
	number := func(q string, args ...any) float64 {
		t.Helper()
		var v float64
		require.NoError(t, db.QueryRow(q, args...).Scan(&v))
		return v
	}
	exec("UPDATE lottery_pools SET credit_basis='paid_principal_cny' WHERE id=$1", paid.ID)
	exec("UPDATE lottery_pools SET grant_ends_at=NOW()+interval '1 hour' WHERE id=$1", old.ID)
	inviter := f.newInvitee(t).uid
	repo := repository.NewAffiliateRepository(c, db)
	bound, err := repo.BindInviter(ctx, f.uid, inviter)
	require.NoError(t, err)
	require.True(t, bound)
	settings := repository.NewSettingRepository(c)
	ss := service.NewSettingService(settings, nil)
	keys := map[string]string{service.SettingKeyAffiliateEnabled: "true", service.SettingKeyAffiliateAdminRechargeEnabled: "true",
		service.SettingKeyAffiliateRebateRate: "10", service.SettingKeyAffiliateRebateFreezeHours: "0", service.SettingKeyAffiliateRebatePerInviteeCap: "0"}
	for k, v := range keys {
		before, e := settings.GetValue(ctx, k)
		defer func() {
			if e != nil {
				_ = settings.Delete(ctx, k)
			} else {
				_ = settings.Set(ctx, k, before)
			}
		}()
		require.NoError(t, settings.Set(ctx, k, v))
	}
	affiliate := service.NewAffiliateService(repo, ss, nil, nil)
	newAdmin := func(a service.RedeemCodeRepository) service.AdminService {
		return service.ProvideAdminService(nil, f.users, nil, nil, nil, nil, a, nil, nil, nil, nil, nil, nil, c, ss, f.subs, repository.NewUserSubscriptionRepository(c), nil, nil, affiliate, nil, nil, nil, f.s, nil, nil)
	}
	codes := repository.NewRedeemCodeRepository(c)
	admin := newAdmin(codes)
	worker := admin.(service.AdminBalancePostOps)
	key := func(name string) context.Context {
		return service.WithAdminBalanceOperation(ctx, "test", fmt.Sprint(f.uid, name))
	}
	crash := func(name, operation string, amount float64) {
		t.Helper()
		require.PanicsWithValue(t, "after balance commit", func() {
			_, _ = newAdmin(interruptAudit{codes}).UpdateUserBalance(key(name), f.uid, amount, operation, name)
		})
	}
	balance := func() float64 { return number("SELECT balance FROM users WHERE id=$1", f.uid) }
	quota := func() float64 { return number("SELECT aff_quota FROM user_affiliates WHERE user_id=$1", inviter) }
	count := func(status string) float64 {
		return number("SELECT count(*) FROM admin_balance_post_ops WHERE user_id=$1 AND status=$2", f.uid, status)
	}
	fault := func(condition string) {
		exec(fmt.Sprintf(`CREATE OR REPLACE FUNCTION b1_fail_effect() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN IF NEW.user_id=%d AND (%s) THEN RAISE EXCEPTION 'injected failure'; END IF; RETURN NEW; END; $$`, f.uid, condition))
	}
	fault("NEW.notes='rollback' AND NEW.op_type='invite_rebate_accrue'")
	exec("CREATE TRIGGER b1_fault BEFORE INSERT OR UPDATE ON admin_balance_post_ops FOR EACH ROW EXECUTE FUNCTION b1_fail_effect()")
	defer exec("DROP TRIGGER b1_fault ON admin_balance_post_ops; DROP FUNCTION b1_fail_effect()")
	_, err = admin.UpdateUserBalance(key("rollback"), f.uid, 100, "add", "rollback")
	require.ErrorContains(t, err, "injected failure")
	require.Zero(t, balance())
	require.Zero(t, number("SELECT count(*) FROM redeem_codes WHERE used_by=$1", f.uid))
	require.Zero(t, count("pending"))

	crash("restart", "add", 100)
	require.EqualValues(t, 100, balance())
	require.EqualValues(t, 2, count("pending"))
	require.Zero(t, quota())
	require.EqualValues(t, 2, number(`SELECT count(*) FROM admin_balance_post_ops o JOIN redeem_codes r ON r.id=o.adjustment_id
 WHERE o.user_id=$1 AND o.operation_key=r.code AND o.occurred_at=r.used_at AND o.rule_snapshot->>'version'='1'`, f.uid))
	exec("UPDATE lottery_pools SET grant_enabled=false,grant_ends_at=NOW(),threshold_units=threshold_units*2 WHERE id=$1", old.ID)
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateRebateRate, "1"))
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateEnabled, "false"))
	// 返佣已经写入但成功标记失败，回滚流水及收据，保留抽奖成功状态。
	fault("NEW.status='succeeded' AND NEW.op_type='invite_rebate_accrue'")
	stop := service.StartAdminBalancePostOpsWorker(ctx, newAdmin(codes))
	defer stop()
	require.Eventually(t, func() bool {
		return number("SELECT count(*) FROM admin_balance_post_ops WHERE user_id=$1 AND attempts=1", f.uid) == 2
	}, 5*time.Second, 20*time.Millisecond)
	stop()
	require.EqualValues(t, 1, count("succeeded"))
	require.Zero(t, quota())
	require.Zero(t, number("SELECT count(*) FROM user_affiliate_ledger WHERE source_user_id=$1", f.uid))
	require.EqualValues(t, 10, number("SELECT earned FROM lottery_accounts WHERE pool_id=$1 AND user_id=$2", old.ID, f.uid))
	require.Zero(t, number("SELECT count(*) FROM lottery_accounts WHERE pool_id=$1 AND user_id=$2", paid.ID, f.uid))
	pending, err := worker.ListBalancePostOps(ctx, "pending", 0, 200)
	require.NoError(t, err)
	require.NotEmpty(t, pending)
	var id int64
	for _, item := range pending {
		if item.UserID == f.uid {
			id = item.ID
			require.Contains(t, item.LastError, "injected failure")
			require.Equal(t, 1, item.Attempts)
			require.True(t, item.NextRetryAt.After(item.OccurredAt))
		}
	}
	require.Positive(t, id)
	exec("UPDATE admin_balance_post_ops SET next_retry_at=NOW()+interval '1 day' WHERE id=$1", id)
	require.Zero(t, worker.ProcessBalancePostOps(ctx, 10))
	fault("false")
	for range 2 {
		_, err = admin.UpdateUserBalance(key("restart"), f.uid, 999, "add", "replay")
		require.NoError(t, err)
	}
	require.EqualValues(t, 100, balance())
	require.EqualValues(t, 10, quota())
	require.EqualValues(t, 2, count("succeeded"))
	require.EqualValues(t, 1, number(`SELECT count(*) FROM lottery_contributions c JOIN admin_balance_post_ops o ON c.source_id=o.adjustment_id::text
 WHERE c.pool_id=$1 AND c.source_type='admin' AND o.op_type='lottery_recharge' AND o.attempts=1 AND o.user_id=$2`, old.ID, f.uid))
	require.EqualValues(t, 1, number(`SELECT count(*) FROM user_affiliate_ledger l JOIN admin_balance_post_ops o ON l.created_at=o.occurred_at
 WHERE l.source_user_id=$1 AND o.id=$2 AND o.attempts=2`, f.uid, id))

	crash("failed", "subtract", 20)
	exec("UPDATE admin_balance_post_ops SET max_attempts=1 WHERE user_id=$1 AND notes='failed'", f.uid)
	fault("NEW.status='succeeded' AND NEW.notes='failed'")
	require.Equal(t, 1, worker.ProcessBalancePostOps(ctx, 10))
	require.EqualValues(t, 10, quota())
	failed, err := worker.ListBalancePostOps(ctx, "failed", 0, 200)
	require.NoError(t, err)
	require.NotEmpty(t, failed)
	var failedID int64
	for _, item := range failed {
		if item.UserID == f.uid {
			failedID = item.ID
			require.Equal(t, 1, item.Attempts)
			require.Contains(t, item.LastError, "injected failure")
		}
	}
	require.Positive(t, failedID)
	fault("false")
	ok, err := worker.RequeueBalancePostOp(ctx, failedID)
	require.NoError(t, err)
	require.True(t, ok)
	require.Zero(t, number("SELECT attempts FROM admin_balance_post_ops WHERE id=$1", failedID))
	// 后来的退款先执行，超过剩余返佣的部分不能再扣。
	exec("UPDATE admin_balance_post_ops SET next_retry_at=NOW()+interval '1 hour' WHERE id=$1", failedID)
	_, err = f.users.AdjustBalance(ctx, f.uid, 100)
	require.NoError(t, err)
	for i := range 12 {
		crash(fmt.Sprint("refund", i), "subtract", 10)
	}
	var wg sync.WaitGroup
	for range 8 {
		w := newAdmin(codes).(service.AdminBalancePostOps)
		wg.Add(1)
		go func() { defer wg.Done(); w.ProcessBalancePostOps(ctx, 32) }()
	}
	wg.Wait()
	require.EqualValues(t, 1, count("pending"))
	require.Zero(t, quota())
	_, err = admin.UpdateUserBalance(key("failed"), f.uid, 20, "subtract", "retry")
	require.NoError(t, err)
	require.EqualValues(t, 60, balance())
	require.Zero(t, quota())
	require.EqualValues(t, 15, count("succeeded"))
	require.EqualValues(t, 14, number(`SELECT count(*) FROM admin_balance_affiliate_receipts a JOIN admin_balance_post_ops o USING(operation_key)
 WHERE o.user_id=$1 AND o.op_type<>'lottery_recharge' AND o.completed_at IS NOT NULL AND o.last_error=''`, f.uid))
	require.EqualValues(t, -10, number("SELECT sum(amount) FROM user_affiliate_ledger WHERE source_user_id=$1 AND action='reverse'", f.uid))
	ok, err = worker.RequeueBalancePostOp(ctx, failedID)
	require.NoError(t, err)
	require.False(t, ok)

	// 前一笔充值延迟，退款不能在对应的返佣产生前标记为成功。
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateEnabled, "true"))
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateRebateRate, "10"))
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateRebateFreezeHours, "24"))
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateRebatePerInviteeCap, "5"))
	crash("frozen", "add", 100)
	exec("UPDATE admin_balance_post_ops SET next_retry_at=NOW()+interval '1 day' WHERE notes='frozen' AND user_id=$1 AND op_type='invite_rebate_accrue'", f.uid)
	_, err = admin.UpdateUserBalance(key("depends"), f.uid, 20, "subtract", "depends")
	require.NoError(t, err)
	require.EqualValues(t, 1, number("SELECT count(*) FROM admin_balance_post_ops WHERE notes='depends' AND user_id=$1 AND status='pending'", f.uid))
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateRebateFreezeHours, "0"))
	require.NoError(t, settings.Set(ctx, service.SettingKeyAffiliateRebatePerInviteeCap, "0"))
	_, err = admin.UpdateUserBalance(key("frozen"), f.uid, 100, "add", "frozen")
	require.NoError(t, err)
	require.EqualValues(t, 1, number(`SELECT count(*) FROM user_affiliate_ledger l JOIN admin_balance_post_ops o ON o.occurred_at=l.created_at
 WHERE o.user_id=$1 AND o.op_type='invite_rebate_accrue' AND o.notes='frozen' AND l.source_user_id=$1 AND l.amount=5 AND l.frozen_until=o.occurred_at+interval '24 hours'`, f.uid))
	worker.ProcessBalancePostOps(ctx, 32)
	frozen := func() float64 {
		return number("SELECT aff_frozen_quota FROM user_affiliates WHERE user_id=$1", inviter)
	}
	require.EqualValues(t, 4, frozen())
	// 模拟跨路径再次投递同一键，收据独立保护返佣。
	exec("UPDATE admin_balance_post_ops SET status='pending',completed_at=NULL,next_retry_at=NOW() WHERE user_id=$1 AND notes='depends'", f.uid)
	require.Equal(t, 1, worker.ProcessBalancePostOps(ctx, 1))
	require.EqualValues(t, 4, frozen())
	require.Zero(t, count("pending"))
	require.Zero(t, count("failed"))
}
