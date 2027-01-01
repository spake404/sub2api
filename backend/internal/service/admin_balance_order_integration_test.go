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
	"github.com/Wei-Shaw/sub2api/internal/payment"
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
	t.Run("跨来源", func(t *testing.T) { testBalanceCrossSource(t, c, db) })
	t.Run("交替入账", func(t *testing.T) { testAlternatingCredits(t, c, db) })
	t.Run("双池", func(t *testing.T) { testBalancePoolBoundaries(t, c, db) })
	t.Run("支付退款", func(t *testing.T) { testBalancePaymentRefund(t, c, db) })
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

type crossSourceCase struct {
	old, current  int64
	amounts       []int64
	first, final  int64
	changeBetween bool
}

func testBalanceCrossSource(t *testing.T, c *dbent.Client, db *sql.DB) {
	for _, tc := range []crossSourceCase{
		{10, 20, []int64{9}, 0, 0, false},
		{10, 20, []int64{19}, 2, 2, false},
		{10, 15, []int64{14, 1}, 1, 1, false},
		{20, 10, []int64{9, 1}, 0, 0, false},
		{10, 20, []int64{14, 5}, 1, 2, false},
		{10, 20, []int64{19, 1}, 1, 2, true},
		{20, 10, []int64{9, 1}, 0, 1, true},
	} {
		for _, source := range []string{"redeem", "payment"} {
			for _, delayed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%d到%d/%v/笔间改门槛%t/延迟%t", source, tc.old, tc.current, tc.amounts, tc.changeBetween, delayed), func(t *testing.T) {
					tc.check(t, newLotteryFixture(t, c, db), source, delayed)
				})
			}
		}
	}
}

func (tc crossSourceCase) check(t *testing.T, f lotteryFixture, source string, delayed bool) {
	ctx := context.Background()
	db := f.db
	p := f.pool(t, "cumulative", float64(tc.old), "text", -1)
	paid := f.pool(t, "cumulative", 1, "text", -1)
	defer func() {
		_, err := db.Exec("UPDATE lottery_pools SET grant_enabled=false WHERE id IN ($1,$2)", p.ID, paid.ID)
		require.NoError(t, err)
	}()
	_, err := f.s.SavePool(ctx, paid.ID, service.LotteryPoolInput{Name: paid.Name, Mode: paid.Mode, Threshold: 1, GrantEnabled: true, DrawEnabled: true, CreditBasis: service.LotteryPaidPrincipalCNY})
	require.NoError(t, err)
	key := func(i int) context.Context {
		return service.WithAdminBalanceOperation(ctx, "cross", fmt.Sprintf("%d-%d", f.uid, i))
	}
	changeAt := len(tc.amounts) - 1
	if tc.changeBetween {
		changeAt = 0
	}
	for i, amount := range tc.amounts {
		require.PanicsWithValue(t, "after balance commit", func() {
			_, _ = balanceTestAdmin(f, true).UpdateUserBalance(key(i), f.uid, float64(amount), "add", "cross")
		})
		if i == changeAt {
			_, err = f.s.SavePool(ctx, p.ID, service.LotteryPoolInput{Name: p.Name, Mode: p.Mode, Threshold: float64(tc.current), GrantEnabled: true, DrawEnabled: true})
			require.NoError(t, err)
		}
	}
	admin := balanceTestAdmin(f, false)
	replay := func(i int) {
		_, err := admin.UpdateUserBalance(key(i), f.uid, 999, "add", "retry")
		require.NoError(t, err)
	}
	account := func(total, available int64) {
		t.Helper()
		var gotTotal, gotAvailable int64
		require.NoError(t, db.QueryRow("SELECT total_units,earned-used FROM lottery_accounts WHERE pool_id=$1 AND user_id=$2", p.ID, f.uid).Scan(&gotTotal, &gotAvailable))
		require.Equal(t, total*100_000_000, gotTotal)
		require.Equal(t, available, gotAvailable)
	}
	if delayed {
		creditCrossSource(t, f, source, 0, 1)
		account(1, 0)
	}
	var sum, earned int64
	for i, amount := range tc.amounts {
		replay(i)
		sum += amount
		if !delayed {
			threshold := tc.old
			if i > changeAt {
				threshold = tc.current
			}
			earned += sum/threshold - (sum-amount)/threshold
			account(sum, earned)
		} else if i == 0 {
			account(sum+1, tc.first)
		} else {
			account(sum+1, tc.final)
		}
	}
	if !delayed {
		creditCrossSource(t, f, source, 0, 1)
	}
	replay(0)
	account(sum+1, tc.final)
	var count, matched, paidRows, paidPayments int
	require.NoError(t, db.QueryRow(`SELECT count(*),count(o.id) FROM lottery_contributions l
 LEFT JOIN admin_balance_post_ops o ON l.source_type='admin' AND o.user_id=l.user_id AND o.op_type='lottery_recharge'
 AND o.adjustment_id::text=l.source_id AND o.occurred_at=l.created_at AND o.status='succeeded' AND o.attempts=1
 WHERE l.pool_id=$1 AND l.user_id=$2`, p.ID, f.uid).Scan(&count, &matched))
	require.Equal(t, len(tc.amounts)+1, count)
	require.Equal(t, len(tc.amounts), matched)
	require.NoError(t, db.QueryRow(`SELECT count(*),count(*) FILTER (WHERE source_type='payment' AND net_units=100000000)
 FROM lottery_contributions WHERE pool_id=$1 AND user_id=$2`, paid.ID, f.uid).Scan(&paidRows, &paidPayments))
	require.Equal(t, paidPayments, paidRows)
	require.Equal(t, map[string]int{"redeem": 0, "payment": 1}[source], paidRows)
}

func creditCrossSource(t *testing.T, f lotteryFixture, source string, sequence int, units int64) {
	t.Helper()
	ctx := context.Background()
	codes := repository.NewRedeemCodeRepository(f.c)
	redeem := service.ProvideRedeemService(codes, f.users, f.subs, nil, nil, f.c, nil, nil, f.s)
	ref := fmt.Sprintf("cross-%d-%d", f.uid, sequence)
	amount := float64(units)
	if source == "redeem" {
		code := &service.RedeemCode{Code: ref, Type: service.RedeemTypeBalance, Value: amount, Status: service.StatusUnused}
		require.NoError(t, codes.Create(ctx, code))
		_, err := redeem.Redeem(ctx, f.uid, code.Code)
		require.NoError(t, err)
		return
	}
	payments := service.ProvidePaymentService(f.c, payment.NewRegistry(), nil, redeem, f.subs, nil, f.users, nil, nil, nil, f.s)
	order, err := f.c.PaymentOrder.Create().SetUserID(f.uid).SetUserEmail("cross@test.invalid").SetUserName("Test").
		SetAmount(amount).SetPayAmount(amount).SetProviderSnapshot(map[string]any{"paid_principal_cny": fmt.Sprint(units)}).
		SetRechargeCode(ref).SetOutTradeNo(ref).SetPaymentType("alipay").SetPaymentTradeNo("").
		SetStatus(service.OrderStatusPaid).SetOrderType(payment.OrderTypeBalance).
		SetClientIP("127.0.0.1").SetSrcHost("localhost").SetExpiresAt(time.Now().Add(time.Hour)).Save(ctx)
	require.NoError(t, err)
	require.NoError(t, payments.ExecuteBalanceFulfillment(ctx, order.ID))
	require.NoError(t, payments.ExecuteBalanceFulfillment(ctx, order.ID))
}

type alternatingCase struct {
	name                                      string
	threshold, history, first, external, last int64
	// 每项均为该步结束时的可用次数。
	ordered, delayed [4]int64
}

func testAlternatingCredits(t *testing.T, c *dbent.Client, db *sql.DB) {
	for _, source := range []string{"redeem", "payment"} {
		for _, tc := range []alternatingCase{
			{"门槛10", 10, 0, 9, 1, 1, [4]int64{0, 1, 1, 1}, [4]int64{0, 0, 1, 1}},
			{"门槛20", 20, 0, 9, 1, 1, [4]int64{}, [4]int64{}},
			{"累计17", 10, 0, 6, 4, 6, [4]int64{0, 1, 1, 1}, [4]int64{0, 1, 1, 1}},
			{"累计21", 10, 0, 6, 4, 10, [4]int64{0, 1, 1, 2}, [4]int64{0, 1, 1, 2}},
			{"旧门槛锚点", 10, 5, 6, 4, 6, [4]int64{2, 2, 2, 3}, [4]int64{1, 2, 2, 3}},
		} {
			for _, delayed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/延迟%t", source, tc.name, delayed), func(t *testing.T) {
					tc.check(t, newLotteryFixture(t, c, db), source, delayed)
				})
			}
		}
	}
}

func (tc alternatingCase) check(t *testing.T, f lotteryFixture, source string, delayed bool) {
	ctx := context.Background()
	initial := int64(10)
	if tc.history > 0 {
		initial = 5
	}
	p := f.pool(t, "cumulative", float64(initial), "text", -1)
	defer func() {
		_, err := f.db.Exec("UPDATE lottery_pools SET grant_enabled=false WHERE id=$1", p.ID)
		require.NoError(t, err)
	}()
	admin := balanceTestAdmin(f, false)
	key := func(i int) context.Context {
		return service.WithAdminBalanceOperation(ctx, "alternating", fmt.Sprintf("%d-%d", f.uid, i))
	}
	crash := func(i int, amount float64) {
		t.Helper()
		require.PanicsWithValue(t, "after balance commit", func() {
			_, _ = balanceTestAdmin(f, true).UpdateUserBalance(key(i), f.uid, amount, "add", "alternating")
		})
	}
	replay := func(i int) {
		t.Helper()
		_, err := admin.UpdateUserBalance(key(i), f.uid, 999, "add", "retry")
		require.NoError(t, err)
	}
	check := func(total, available int64) {
		t.Helper()
		var gotTotal, gotAvailable int64
		require.NoError(t, f.db.QueryRow("SELECT total_units,earned-used FROM lottery_accounts WHERE pool_id=$1 AND user_id=$2", p.ID, f.uid).Scan(&gotTotal, &gotAvailable))
		require.Equal(t, total*100_000_000, gotTotal)
		require.Equal(t, available, gotAvailable)
	}
	count := int64(4)
	if tc.history > 0 {
		creditCrossSource(t, f, source, 0, tc.history)
		check(5, 1)
		count++
		// 已参与的池禁止通过 SavePool 改门槛，此处仅构造历史切换后的隔离库状态。
		_, err := f.db.Exec("UPDATE lottery_pools SET threshold_units=$2 WHERE id=$1", p.ID, tc.threshold*100_000_000)
		require.NoError(t, err)
	}
	crash(1, float64(tc.first))
	if tc.threshold != 10 {
		_, err := f.s.SavePool(ctx, p.ID, service.LotteryPoolInput{Name: p.Name, Mode: p.Mode, Threshold: float64(tc.threshold), GrantEnabled: true, DrawEnabled: true})
		require.NoError(t, err)
	}
	total := tc.history
	step := func(amount, want int64) { t.Helper(); total += amount; check(total, want) }
	if !delayed {
		replay(1)
		step(tc.first, tc.ordered[0])
	}
	creditCrossSource(t, f, source, 1, tc.external)
	if delayed {
		step(tc.external, tc.delayed[0])
	} else {
		step(tc.external, tc.ordered[1])
	}
	crash(2, 1)
	if !delayed {
		replay(2)
		step(1, tc.ordered[2])
	}
	creditCrossSource(t, f, source, 2, tc.last)
	if delayed {
		step(tc.last, tc.delayed[1])
		replay(1)
		step(tc.first, tc.delayed[2])
		replay(2)
		step(1, tc.delayed[3])
	} else {
		step(tc.last, tc.ordered[3])
	}
	replay(1)
	replay(2)
	want := tc.ordered[3]
	check(total, want)
	var done, contributions, tickets int64
	var balance float64
	require.NoError(t, f.db.QueryRow(`SELECT balance,
 (SELECT count(*) FROM admin_balance_post_ops WHERE user_id=$1 AND status='succeeded' AND attempts=1),
 (SELECT count(*) FROM lottery_contributions WHERE user_id=$1 AND pool_id=$2),
 (SELECT sum(ticket_delta) FROM lottery_ledger WHERE user_id=$1 AND pool_id=$2)
 FROM users WHERE id=$1`, f.uid, p.ID).Scan(&balance, &done, &contributions, &tickets))
	require.EqualValues(t, total, balance)
	require.EqualValues(t, 2, done)
	require.EqualValues(t, count, contributions)
	require.Equal(t, want, tickets)
}
