//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func balanceTestAdmin(f lotteryFixture, interrupt bool) service.AdminService {
	codes := repository.NewRedeemCodeRepository(f.c)
	if interrupt {
		codes = interruptAudit{codes}
	}
	affiliate := service.NewAffiliateService(repository.NewAffiliateRepository(f.c, f.db), nil, nil, nil)
	return service.ProvideAdminService(nil, f.users, nil, nil, nil, nil, codes, nil, nil, nil, nil, nil, nil, f.c, nil, f.subs, repository.NewUserSubscriptionRepository(f.c), nil, nil, affiliate, nil, nil, nil, f.s, nil, nil)
}

func testBalanceLotteryOrder(t *testing.T, c *dbent.Client, db *sql.DB) {
	ctx := context.Background()
	for _, mode := range []string{"顺序", "倒序", "并发"} {
		t.Run(mode, func(t *testing.T) {
			f := newLotteryFixture(t, c, db)
			p := f.pool(t, "cumulative", 10, "text", -1)
			key := func(name string) context.Context {
				return service.WithAdminBalanceOperation(ctx, "order", fmt.Sprint(f.uid, name))
			}
			crash := func(name string, amount float64) {
				require.PanicsWithValue(t, "after balance commit", func() { _, _ = balanceTestAdmin(f, true).UpdateUserBalance(key(name), f.uid, amount, "add", name) })
			}
			crash("A", 9)
			_, err := f.s.SavePool(ctx, p.ID, service.LotteryPoolInput{Name: p.Name, Mode: p.Mode, Threshold: 20, GrantEnabled: true, DrawEnabled: true})
			require.NoError(t, err)
			crash("B", 1)
			admin := balanceTestAdmin(f, false)
			worker := admin.(service.AdminBalancePostOps)
			retry := func(name string, amount float64) {
				_, err := admin.UpdateUserBalance(key(name), f.uid, amount, "add", name)
				require.NoError(t, err)
			}
			if mode == "倒序" {
				retry("B", 1)
				retry("A", 9)
				worker.ProcessBalancePostOps(ctx, 2)
			} else if mode == "并发" {
				// 等时按 id 排序。A 被其他实例锁定或进入 failed 时，B 均不可越过。
				_, err = db.Exec("UPDATE admin_balance_post_ops SET occurred_at=NOW() WHERE user_id=$1", f.uid)
				require.NoError(t, err)
				tx, err := db.Begin()
				require.NoError(t, err)
				defer tx.Rollback()
				var id int64
				require.NoError(t, tx.QueryRow("SELECT id FROM admin_balance_post_ops WHERE user_id=$1 AND notes='A' FOR UPDATE", f.uid).Scan(&id))
				compete := func() {
					var wg sync.WaitGroup
					start := make(chan struct{})
					for range 8 {
						w := balanceTestAdmin(f, false).(service.AdminBalancePostOps)
						wg.Add(1)
						go func() { defer wg.Done(); <-start; w.ProcessBalancePostOps(ctx, 2) }()
					}
					close(start)
					wg.Wait()
				}
				compete()
				_, err = tx.Exec("UPDATE admin_balance_post_ops SET status='failed' WHERE id=$1", id)
				require.NoError(t, err)
				require.NoError(t, tx.Commit())
				retry("B", 1)
				var attempts int
				require.NoError(t, db.QueryRow("SELECT attempts FROM admin_balance_post_ops WHERE user_id=$1 AND notes='B'", f.uid).Scan(&attempts))
				require.Zero(t, attempts)
				ok, err := worker.RequeueBalancePostOp(ctx, id)
				require.NoError(t, err)
				require.True(t, ok)
				compete()
			} else {
				retry("A", 9)
				retry("B", 1)
			}
			var earned, total, done int64
			require.NoError(t, db.QueryRow("SELECT earned,total_units FROM lottery_accounts WHERE pool_id=$1 AND user_id=$2", p.ID, f.uid).Scan(&earned, &total))
			require.Zero(t, earned)
			require.EqualValues(t, 1_000_000_000, total)
			require.NoError(t, db.QueryRow("SELECT count(*) FROM admin_balance_post_ops WHERE user_id=$1 AND status='succeeded' AND attempts=1", f.uid).Scan(&done))
			require.EqualValues(t, 2, done)
		})
	}
}

func testBalanceTimeout(t *testing.T, c *dbent.Client, db *sql.DB) {
	ctx := context.Background()
	f := newLotteryFixture(t, c, db)
	inviter := f.newInvitee(t).uid
	repo := repository.NewAffiliateRepository(c, db)
	bound, err := repo.BindInviter(ctx, f.uid, inviter)
	require.NoError(t, err)
	require.True(t, bound)
	_, err = f.users.AdjustBalance(ctx, f.uid, 100)
	require.NoError(t, err)
	applied, err := repo.AccrueQuota(ctx, inviter, f.uid, 10, 100, 0, nil)
	require.NoError(t, err)
	require.True(t, applied)
	key := service.WithAdminBalanceOperation(ctx, "timeout", fmt.Sprint(f.uid))
	require.PanicsWithValue(t, "after balance commit", func() { _, _ = balanceTestAdmin(f, true).UpdateUserBalance(key, f.uid, 10, "subtract", "timeout") })
	var id int64
	require.NoError(t, db.QueryRow("UPDATE admin_balance_post_ops SET max_attempts=2 WHERE user_id=$1 RETURNING id", f.uid).Scan(&id))
	_, err = db.Exec(`CREATE FUNCTION b1_delay_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN PERFORM pg_sleep(1); RETURN NEW; END; $$;
 CREATE TRIGGER b1_delay BEFORE INSERT ON admin_balance_affiliate_receipts FOR EACH ROW EXECUTE FUNCTION b1_delay_receipt()`)
	require.NoError(t, err)
	drop := func() {
		_, e := db.Exec("DROP TRIGGER IF EXISTS b1_delay ON admin_balance_affiliate_receipts; DROP FUNCTION IF EXISTS b1_delay_receipt()")
		require.NoError(t, e)
	}
	defer drop()
	admin := balanceTestAdmin(f, false)
	worker := admin.(service.AdminBalancePostOps)
	for i, want := range []string{"pending", "failed"} {
		if i > 0 {
			_, err = db.Exec("UPDATE admin_balance_post_ops SET next_retry_at=NOW() WHERE id=$1", id)
			require.NoError(t, err)
		}
		short, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		processed := worker.ProcessBalancePostOps(short, 1)
		cancel()
		var attempts int
		var status, last string
		var delayed bool
		require.NoError(t, db.QueryRow("SELECT attempts,status,last_error,next_retry_at>updated_at FROM admin_balance_post_ops WHERE id=$1", id).Scan(&attempts, &status, &last, &delayed))
		t.Logf("id=%d attempts=%d status=%s last_error=%q", id, attempts, status, last)
		require.Equal(t, i+1, attempts)
		require.Equal(t, 1, processed)
		require.Equal(t, want, status)
		require.NotEmpty(t, last)
		require.True(t, delayed)
	}
	drop()
	ok, err := worker.RequeueBalancePostOp(ctx, id)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, 1, worker.ProcessBalancePostOps(ctx, 1))
	_, err = admin.UpdateUserBalance(key, f.uid, 10, "subtract", "retry")
	require.NoError(t, err)
	var balance, quota float64
	var reversals, receipts int
	require.NoError(t, db.QueryRow(`SELECT u.balance,a.aff_quota,
 (SELECT count(*) FROM user_affiliate_ledger WHERE source_user_id=u.id AND action='reverse'),
 (SELECT count(*) FROM admin_balance_affiliate_receipts WHERE adjustment_id=o.adjustment_id)
 FROM users u JOIN admin_balance_post_ops o ON o.user_id=u.id JOIN user_affiliates a ON a.user_id=$2
 WHERE o.id=$1 AND o.status='succeeded' AND o.attempts=1 AND o.last_error=''`, id, inviter).Scan(&balance, &quota, &reversals, &receipts))
	require.EqualValues(t, 90, balance)
	require.EqualValues(t, 9, quota)
	require.Equal(t, 1, reversals)
	require.Equal(t, 1, receipts)
}
