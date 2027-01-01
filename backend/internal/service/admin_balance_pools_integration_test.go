//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type poolBoundaryCase struct {
	source          string
	delayed         bool
	pauseCount      int
	failFirstPaused bool
	nextBoth        bool
}

func testBalancePoolBoundaries(t *testing.T, c *dbent.Client, db *sql.DB) {
	for _, source := range []string{"redeem", "payment"} {
		for _, tc := range []poolBoundaryCase{
			{source: source, pauseCount: 1},
			{source: source, pauseCount: 1, delayed: true},
			{source: source, pauseCount: 2, delayed: true, failFirstPaused: true},
			{source: source, pauseCount: 2, delayed: true, nextBoth: true},
		} {
			t.Run(fmt.Sprintf("%s/延迟%t/B独占%d笔/后续双池%t", source, tc.delayed, tc.pauseCount, tc.nextBoth), func(t *testing.T) {
				tc.check(t, newLotteryFixture(t, c, db))
			})
		}
	}
}

func (tc poolBoundaryCase) check(t *testing.T, f lotteryFixture) {
	ctx := context.Background()
	a := f.pool(t, "cumulative", 10, "text", -1)
	b := f.pool(t, "cumulative", 10, "text", -1)
	setGrant := func(p *service.LotteryPoolView, enabled bool) {
		t.Helper()
		_, err := f.s.SavePool(ctx, p.ID, service.LotteryPoolInput{Name: p.Name, Mode: p.Mode, Threshold: 10, GrantEnabled: enabled, DrawEnabled: true})
		require.NoError(t, err)
	}
	defer setGrant(a, false)
	defer setGrant(b, false)
	admin := balanceTestAdmin(f, false)
	interrupted := balanceTestAdmin(f, true)
	worker := admin.(service.AdminBalancePostOps)
	key := func(i int) context.Context {
		return service.WithAdminBalanceOperation(ctx, "pools", fmt.Sprintf("%d-%d", f.uid, i))
	}
	replay := func(i int) {
		t.Helper()
		_, err := admin.UpdateUserBalance(key(i), f.uid, 999, "add", "retry")
		require.NoError(t, err)
	}
	add := func(i int, amount float64, both bool) int64 {
		t.Helper()
		note := fmt.Sprintf("pools-%d", i)
		require.PanicsWithValue(t, "after balance commit", func() {
			_, _ = interrupted.UpdateUserBalance(key(i), f.uid, amount, "add", note)
		})
		var id int64
		var hasA, hasB bool
		require.NoError(t, f.db.QueryRow(`SELECT id,
 rule_snapshot->'pools' @> jsonb_build_array(jsonb_build_object('id',$3::bigint)),
 rule_snapshot->'pools' @> jsonb_build_array(jsonb_build_object('id',$4::bigint))
 FROM admin_balance_post_ops WHERE user_id=$1 AND notes=$2 AND op_type='lottery_recharge'`, f.uid, note, a.ID, b.ID).Scan(&id, &hasA, &hasB))
		require.Equal(t, both, hasA)
		require.True(t, hasB)
		if !tc.delayed {
			replay(i)
		}
		return id
	}
	check := func(poolID, total, available int64) {
		t.Helper()
		var gotTotal, gotAvailable, ledger int64
		require.NoError(t, f.db.QueryRow(`SELECT total_units,earned-used,
 (SELECT SUM(ticket_delta) FROM lottery_ledger WHERE user_id=$1 AND pool_id=$2)
 FROM lottery_accounts WHERE user_id=$1 AND pool_id=$2`, f.uid, poolID).Scan(&gotTotal, &gotAvailable, &ledger))
		require.Equal(t, total*100_000_000, gotTotal)
		require.Equal(t, available, gotAvailable)
		require.Equal(t, available, ledger)
	}

	add(0, 9, true)
	setGrant(a, false)
	var failedID int64
	for i := 1; i <= tc.pauseCount; i++ {
		id := add(i, 1, false)
		if i == 1 && tc.failFirstPaused {
			failedID = id
			_, err := f.db.Exec("UPDATE admin_balance_post_ops SET status='failed',attempts=max_attempts WHERE id=$1", id)
			require.NoError(t, err)
		}
	}
	setGrant(a, true)
	last := tc.pauseCount
	if tc.nextBoth {
		last++
		add(last, 1, true)
	}
	creditCrossSource(t, f, tc.source, 1, 1)
	if tc.delayed {
		check(a.ID, 1, 0)
		check(b.ID, 1, 0)
		replay(0)
		// B 的下一条始终相关。A 只在确有下一条双池待办时才应暂缓补发。
		var firstA int64 = 1
		if tc.nextBoth {
			firstA = 0
		}
		check(a.ID, 10, firstA)
		check(b.ID, 10, 0)
		if failedID != 0 {
			ok, err := worker.RequeueBalancePostOp(ctx, failedID)
			require.NoError(t, err)
			require.True(t, ok)
		}
		for i := 1; i <= last; i++ {
			replay(i)
		}
	}
	totalA := int64(10)
	if tc.nextBoth {
		totalA++
	}
	check(a.ID, totalA, 1)
	check(b.ID, 10+int64(last), 1)
	replay(0)
	replay(last)
	check(a.ID, totalA, 1)
	check(b.ID, 10+int64(last), 1)
	var balance float64
	var done int
	require.NoError(t, f.db.QueryRow(`SELECT balance,
 (SELECT count(*) FROM admin_balance_post_ops WHERE user_id=$1 AND status='succeeded' AND attempts=1)
 FROM users WHERE id=$1`, f.uid).Scan(&balance, &done))
	require.EqualValues(t, 10+last, balance)
	require.Equal(t, 1+last, done)
}

func testBalancePaymentRefund(t *testing.T, c *dbent.Client, db *sql.DB) {
	for _, tc := range []struct {
		name                           string
		first, payment, second, refund float64
		total, earned                  int64
	}{
		{"全额", 9, 1, 0, 1, 900_000_000, 0},
		{"部分退至门槛以下", 9, 2, 0, 1.5, 950_000_000, 0},
		{"部分退至门槛", 9, 2, 0, 1, 1_000_000_000, 1},
		{"晚退后不足门槛", 8, 2, 1, 2, 900_000_000, 0},
		{"晚退后恰达门槛", 9, 2, 1, 2, 1_000_000_000, 1},
		{"晚退后超过门槛", 10, 2, 1, 2, 1_100_000_000, 1},
	} {
		for _, delayed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/延迟%t", tc.name, delayed), func(t *testing.T) {
				f := newLotteryFixture(t, c, db)
				p := f.pool(t, "cumulative", 10, "text", -1)
				defer func() {
					_, err := db.Exec("UPDATE lottery_pools SET grant_enabled=false WHERE id=$1", p.ID)
					require.NoError(t, err)
				}()
				apply := func(index int, amount float64, interrupt bool) {
					t.Helper()
					ctx := service.WithAdminBalanceOperation(context.Background(), "refund", fmt.Sprintf("%d-%d", f.uid, index))
					run := func() {
						_, err := balanceTestAdmin(f, interrupt).UpdateUserBalance(ctx, f.uid, amount, "add", "refund")
						require.NoError(t, err)
					}
					if interrupt {
						require.PanicsWithValue(t, "after balance commit", run)
					} else {
						run()
					}
				}
				apply(1, tc.first, delayed)
				f.recharge(t, "payment", fmt.Sprint(f.uid), tc.payment)
				if tc.second > 0 {
					apply(2, tc.second, delayed)
				}
				f.refund(t, f.uid, tc.refund)
				if delayed {
					apply(1, tc.first, false)
					if tc.second > 0 {
						var prefix int64
						require.NoError(t, db.QueryRow("SELECT earned FROM lottery_accounts WHERE pool_id=$1 AND user_id=$2", p.ID, f.uid).Scan(&prefix))
						require.Equal(t, tc.earned, prefix)
						apply(2, tc.second, false)
					}
				}
				var total, earned int64
				require.NoError(t, db.QueryRow("SELECT total_units,earned FROM lottery_accounts WHERE pool_id=$1 AND user_id=$2", p.ID, f.uid).Scan(&total, &earned))
				require.Equal(t, tc.total, total)
				require.Equal(t, tc.earned, earned)
			})
		}
	}
}
