//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/lotteryaccount"
	"github.com/Wei-Shaw/sub2api/ent/lotteryledger"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestLotteryPromoPostgres(t *testing.T) {
	dsn := os.Getenv("LOTTERY_TEST_DSN")
	if dsn == "" {
		t.Skip("需提供隔离抽奖测试库")
	}
	require.Contains(t, dsn, "sub2api_lottery_test")
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(24)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	c := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	start, err := time.Parse(time.RFC3339, "2027-01-01T00:00:00+08:00")
	require.NoError(t, err)
	end := start.Add(24 * time.Hour)
	paidPool := func(t *testing.T, f lotteryFixture) *service.LotteryPoolView {
		p := f.pool(t, "cumulative", 50, "balance", -1)
		v, e := f.s.SavePool(ctx, p.ID, service.LotteryPoolInput{Name: p.Name, Mode: p.Mode, Threshold: 50, GrantEnabled: true, DrawEnabled: true, CreditBasis: service.LotteryPaidPrincipalCNY, GrantStartsAt: &start, GrantEndsAt: &end})
		require.NoError(t, e)
		return v
	}
	account := func(t *testing.T, pid, uid int64) *dbent.LotteryAccount {
		a, e := c.LotteryAccount.Query().Where(lotteryaccount.PoolIDEQ(pid), lotteryaccount.UserIDEQ(uid)).Only(ctx)
		require.NoError(t, e)
		return a
	}
	t.Run("本金跨期补单重复回调及退款", func(t *testing.T) {
		f := newLotteryFixture(t, c, db)
		p := paidPool(t, f)
		old := f.pool(t, "cumulative", 50, "text", -1)
		for _, src := range []string{"admin", "redeem", "rebate", "draw", "signup", "manual", "subscription", "payment"} {
			f.recharge(t, src, fmt.Sprint(f.uid, "-excluded"), 100)
		}
		payment := func(id int64, amount, principal float64, at time.Time) {
			tx, e := c.Tx(ctx)
			require.NoError(t, e)
			defer tx.Rollback()
			require.NoError(t, f.s.RecordPaymentOrderTx(dbent.NewTxContext(ctx, tx), f.uid, id, amount, principal, at))
			require.NoError(t, tx.Commit())
		}
		id := time.Now().UnixNano()
		payment(id, 56, 45, start.Add(-time.Second))
		payment(id+1, 56, 45, end)
		payment(id+2, 56, 0, start)
		require.Zero(t, f.view(t, p.ID).Available)
		payment(id+3, 56, 45, start)
		payment(id+3, 56, 45, start)
		require.Equal(t, 45.0, f.view(t, p.ID).Progress)
		payment(id+4, 5, 5, start)
		require.EqualValues(t, 1, f.view(t, p.ID).Available)
		payment(id+5, 1200, 1000, end.Add(-time.Second))
		require.EqualValues(t, 21, f.view(t, p.ID).Available)
		oldBefore := account(t, old.ID, f.uid).TotalUnits
		past := time.Now().Add(-time.Hour)
		change := service.LotteryPoolInput{Name: p.Name, Mode: p.Mode, Threshold: 50, GrantEnabled: true, DrawEnabled: true, GrantEndsAt: &past}
		_, e := f.s.SavePool(ctx, p.ID, change)
		require.Equal(t, "LOTTERY_RULE_LOCKED", infraerrors.Reason(e))
		change.CreditBasis = service.LotteryPaidPrincipalCNY
		admin, e := f.s.SavePool(ctx, p.ID, change)
		require.NoError(t, e)
		require.True(t, admin.GrantEnabled)
		require.Nil(t, admin.GrantStartsAt)
		require.False(t, f.view(t, p.ID).GrantEnabled)
		_, e = f.s.Draw(ctx, f.uid, p.ID, "after-cutoff")
		require.NoError(t, e)
		refund := func(oid int64, total, refunded float64) {
			tx, e := c.Tx(ctx)
			require.NoError(t, e)
			defer tx.Rollback()
			require.NoError(t, f.s.RefundPaymentOrderTx(dbent.NewTxContext(ctx, tx), f.uid, oid, total, refunded))
			require.NoError(t, tx.Commit())
		}
		for _, n := range []float64{600, 600, 300} {
			refund(id+5, 1200, n)
		}
		require.EqualValues(t, 10, f.view(t, p.ID).Available)
		require.Equal(t, oldBefore-600*100000000, account(t, old.ID, f.uid).TotalUnits)
		refund(id+5, 1200, 1200)
		refund(id+5, 1200, 1200)
		refund(id+3, 56, 28)
		require.Equal(t, 27.5, f.view(t, p.ID).Progress)
		require.EqualValues(t, 1, f.view(t, p.ID).Debt)
		refund(id+3, 56, 56)
		refund(id+4, 5, 5)
		require.Zero(t, account(t, p.ID, f.uid).TotalUnits)
	})
	t.Run("并发抽奖与整次迁移", func(t *testing.T) {
		f := newLotteryFixture(t, c, db)
		old := f.pool(t, "cumulative", 50, "balance", -1)
		dst := paidPool(t, f)
		id := time.Now().UnixNano()
		f.recharge(t, "payment", fmt.Sprint(id), 1045)
		in := service.LotteryMigrateInput{FromPoolID: old.ID, ToPoolID: dst.ID, MigrationKey: fmt.Sprint("race-", id), DryRun: true}
		preview, e := f.s.MigrateRemainingTickets(ctx, in)
		require.NoError(t, e)
		require.EqualValues(t, 20, preview.Tickets)
		require.True(t, f.view(t, old.ID).DrawEnabled)
		require.Zero(t, f.view(t, dst.ID).Available)
		in.DryRun = false
		// 首笔抽奖已锁池但尚未提交，再启动迁移，强制覆盖等待行锁后重读余额的路径。
		firstDraw := make(chan struct{})
		var started sync.Once
		c.LotteryDraw.Use(func(next dbent.Mutator) dbent.Mutator {
			return dbent.MutateFunc(func(ctx context.Context, m dbent.Mutation) (dbent.Value, error) {
				started.Do(func() { close(firstDraw) })
				return next.Mutate(ctx, m)
			})
		})
		gate := make(chan struct{})
		errs := make(chan error, 16)
		var wg sync.WaitGroup
		for i := range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-gate
				_, e := f.s.Draw(ctx, f.uid, old.ID, fmt.Sprint("draw-", i))
				errs <- e
			}()
		}
		close(gate)
		select {
		case <-firstDraw:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		res, e := f.s.MigrateRemainingTickets(ctx, in)
		require.NoError(t, e)
		wg.Wait()
		close(errs)
		var drawn int64
		for e := range errs {
			if e == nil {
				drawn++
			} else {
				require.Equal(t, "LOTTERY_PAUSED", infraerrors.Reason(e), "%v", e)
			}
		}
		require.Positive(t, drawn)
		require.EqualValues(t, 20, drawn+res.Tickets)
		t.Logf("初始 20，旧池已抽 %d，迁入 %d，双花 0，漏转 0，死锁 0", drawn, res.Tickets)
		again, e := f.s.MigrateRemainingTickets(ctx, in)
		require.NoError(t, e)
		require.True(t, again.AlreadyExecuted)
		require.Equal(t, res.Tickets, again.Tickets)
		require.EqualValues(t, 20, account(t, old.ID, f.uid).Used)
		require.Equal(t, 45.0, f.view(t, old.ID).Progress)
		require.Zero(t, account(t, dst.ID, f.uid).TotalUnits)
		require.Equal(t, res.Tickets, f.view(t, dst.ID).Available)
		require.False(t, f.view(t, old.ID).GrantEnabled)
		require.False(t, f.view(t, old.ID).DrawEnabled)
		_, e = f.s.Draw(ctx, f.uid, dst.ID, "new-draw")
		require.NoError(t, e)
		u, e := c.User.Get(ctx, f.uid)
		require.NoError(t, e)
		require.Equal(t, float64(drawn+1)*5, u.Balance)
		_, e = f.s.RollbackMigratedTickets(ctx, service.LotteryMigrateRollbackInput{FromPoolID: old.ID, ToPoolID: dst.ID, MigrationKey: in.MigrationKey})
		require.Equal(t, "LOTTERY_MIGRATION_ALREADY_DRAWN", infraerrors.Reason(e))
		f.refund(t, id, 1045)
		require.EqualValues(t, 20, f.view(t, old.ID).Debt)
		require.Zero(t, account(t, old.ID, f.uid).Earned)
	})
	t.Run("逐户原子回退及空批次", func(t *testing.T) {
		f := newLotteryFixture(t, c, db)
		other := newLotteryFixture(t, c, db)
		old := f.pool(t, "cumulative", 50, "balance", -1)
		dst := paidPool(t, f)
		in := service.LotteryMigrateInput{FromPoolID: old.ID, ToPoolID: dst.ID, MigrationKey: strings.Repeat("迁", 64) + fmt.Sprint("undo-", old.ID)}
		f.recharge(t, "admin", fmt.Sprint("grant-", old.ID), 170)
		other.recharge(t, "admin", fmt.Sprint("grant-other-", old.ID), 60)
		r, e := f.s.MigrateRemainingTickets(ctx, in)
		require.NoError(t, e)
		require.EqualValues(t, 4, r.Tickets)
		require.Equal(t, 2, r.Users)
		undo := service.LotteryMigrateRollbackInput{FromPoolID: old.ID, ToPoolID: dst.ID, MigrationKey: in.MigrationKey, RestoreFromDraw: true, DryRun: true}
		_, e = f.s.RollbackMigratedTickets(ctx, undo)
		require.NoError(t, e)
		require.EqualValues(t, 3, f.view(t, dst.ID).Available)
		undo.DryRun = false
		_, e = f.s.RollbackMigratedTickets(ctx, undo)
		require.NoError(t, e)
		r, e = f.s.RollbackMigratedTickets(ctx, undo)
		require.NoError(t, e)
		require.True(t, r.AlreadyRolledBack)
		require.True(t, f.view(t, old.ID).DrawEnabled)
		require.False(t, f.view(t, old.ID).GrantEnabled)
		require.EqualValues(t, 3, f.view(t, old.ID).Available)
		require.Zero(t, f.view(t, dst.ID).Available)
		n, e := c.LotteryLedger.Query().Where(lotteryledger.SourceTypeEQ("migration"), lotteryledger.SourceIDEQ(in.MigrationKey)).Count(ctx)
		require.NoError(t, e)
		require.Equal(t, 8, n)
		_, e = f.s.MigrateRemainingTickets(ctx, in)
		require.Equal(t, "LOTTERY_MIGRATION_ROLLED_BACK", infraerrors.Reason(e))
		require.True(t, f.view(t, old.ID).DrawEnabled)
		in.MigrationKey += "-redo"
		undo.MigrationKey = in.MigrationKey
		_, e = f.s.MigrateRemainingTickets(ctx, in)
		require.NoError(t, e)
		_, e = f.s.Draw(ctx, other.uid, dst.ID, "second-user")
		require.NoError(t, e)
		_, e = f.s.RollbackMigratedTickets(ctx, undo)
		require.Equal(t, "LOTTERY_MIGRATION_ALREADY_DRAWN", infraerrors.Reason(e))
		require.EqualValues(t, 3, f.view(t, dst.ID).Available)
		require.Zero(t, f.view(t, old.ID).Available)
		in.MigrationKey += "-empty"
		r, e = f.s.MigrateRemainingTickets(ctx, in)
		require.NoError(t, e)
		require.Zero(t, r.Tickets)
		r, e = f.s.MigrateRemainingTickets(ctx, in)
		require.NoError(t, e)
		require.True(t, r.AlreadyExecuted)
	})
}
