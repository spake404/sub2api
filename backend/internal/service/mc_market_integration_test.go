//go:build integration

package service_test

import (
	"context"
	"errors"
	"sync"

	"database/sql"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"fmt"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/migrations"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// 只接受本机二进制目录，始终新建临时集群，不接受外部数据库连接串。
func mcTestDB(t *testing.T) *sql.DB {
	t.Helper()
	bin := os.Getenv("MC_MARKET_PG_BIN")
	if bin == "" {
		t.Skip("请设置 MC_MARKET_PG_BIN 指向本地 PostgreSQL 的 bin 目录")
	}
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	run := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command(filepath.Join(bin, name), args...)
		capture := filepath.Join(dir, name+".log")
		file, err := os.Create(capture)
		require.NoError(t, err)
		cmd.Stdout, cmd.Stderr = file, file
		err = cmd.Run()
		file.Close()
		out, _ := os.ReadFile(capture)
		if err != nil {
			log, _ := os.ReadFile(filepath.Join(dir, "postgres.log"))
			t.Fatalf("%s: %v %s %s", name, err, out, log)
		}
	}
	run("initdb", "-D", data, "-U", "mc_test", "--no-locale", "-E", "UTF8", "-A", "trust")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	run("pg_ctl", "-D", data, "-l", filepath.Join(dir, "postgres.log"), "-o", fmt.Sprintf("-h 127.0.0.1 -p %d -F", port), "-w", "start")
	t.Cleanup(func() { run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop") })
	db, err := sql.Open("postgres", fmt.Sprintf("host=127.0.0.1 port=%d user=mc_test dbname=postgres sslmode=disable", port))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	require.NoError(t, repository.CheckMigrations(ctx, db))
	migration, err := migrations.FS.ReadFile("460_mc_market_settlement.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	t.Logf("临时集群 127.0.0.1:%d 全量迁移、校验和、460 重入通过", port)
	return db
}

func TestMCMarketPostgres(t *testing.T) {
	db := mcTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db.SetMaxOpenConns(16)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	number := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		require.NoError(t, db.QueryRowContext(ctx, query, args...).Scan(&n))
		return n
	}
	balance := func(uid int64) int64 { return number("SELECT (balance*100000000)::bigint FROM users WHERE id=$1", uid) }
	exec(`INSERT INTO users(id,email,password_hash,role,balance,total_recharged)
 SELECT i,'mc'||i||'@test.invalid','-',CASE WHEN i=1 THEN 'admin' ELSE 'user' END,
 CASE WHEN i IN (3,4) THEN 0 ELSE 10 END,7 FROM generate_series(1,15) i`)
	cache := &mcCacheSpy{ids: map[int64]int{}}
	billing := service.NewBillingCacheService(cache, nil, nil, nil, nil, nil, &config.Config{}, nil)
	defer billing.Stop()
	svc := service.NewMCMarketService(db, billing)
	r := service.MCSettlement{WorkID: "work-1", WorkKind: "model", WorkName: "多代作品", WorkVersion: 4, BuyerUserID: 2, SellerUserID: 3, RootAuthorUserID: 4, IsDerivative: true,
		Currency: "USD", ListPriceUnits: 500000000, PaidPriceUnits: 500000000, LineageSnapshot: []byte(`{"a":1,"b":2}`)}

	// 所有请求同时过闸，不能只靠单一连接串行执行。
	race := func(n int, fn func(int) error) []error {
		var wg sync.WaitGroup
		start := make(chan struct{})
		errs := make([]error, n)
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = fn(i)
			}()
		}
		close(start)
		wg.Wait()
		return errs
	}
	results := make([]*service.MCMarketResult, 48)
	for _, err := range race(len(results), func(i int) error {
		req := r
		req.IdempotencyKey = fmt.Sprintf("race-%d", i%12)
		res, err := svc.Settle(ctx, req)
		results[i] = res
		return err
	}) {
		require.NoError(t, err)
	}
	fresh, replayed, owned := 0, 0, 0
	for _, res := range results {
		switch {
		case res.Replayed:
			replayed++
		case res.AlreadyOwned:
			owned++
		default:
			fresh++
		}
	}
	require.Equal(t, map[int64]int{2: 1, 3: 1, 4: 1}, cache.ids)
	require.Equal(t, 1, fresh)
	require.Equal(t, 3, replayed)
	require.Equal(t, 44, owned)
	require.EqualValues(t, 500000000, balance(2))
	require.EqualValues(t, 400000000, balance(3))
	require.EqualValues(t, 50000000, balance(4))
	require.EqualValues(t, 4, number("SELECT count(*) FROM mc_balance_ledger"))
	require.Zero(t, number("SELECT sum(amount_units) FROM mc_balance_ledger"))
	o := results[0].Order
	t.Logf("48 并发请求，成交 %d、幂等重放 %d、已持有 %d，四笔流水净额为零", fresh, replayed, owned)
	r.IdempotencyKey = o.IdempotencyKey
	r.LineageSnapshot = []byte(`{"b":2, "a":1}`)
	replay, err := svc.Settle(ctx, r)
	require.NoError(t, err)
	require.True(t, replay.Replayed)
	conflict := r
	conflict.WorkVersion++
	_, err = svc.Settle(ctx, conflict)
	require.Equal(t, "IDEMPOTENCY_CONFLICT", err.(*service.MCMarketError).Code)
	entries, err := svc.Entitlements(ctx, 2)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, o.ID, entries[0].ID)
	require.Equal(t, o.BuyerUserID, entries[0].BuyerUserID)
	require.Equal(t, o.SellerUserID, entries[0].SellerUserID)
	require.Equal(t, o.IdempotencyKey, entries[0].IdempotencyKey)
	require.Equal(t, "completed", entries[0].Status)
	require.False(t, entries[0].CreatedAt.IsZero())
	require.Equal(t, entries[0].PurchasedAt, entries[0].CreatedAt)
	report, err := svc.GetCreatorSummary(ctx, 4, service.MCOrderFilter{Role: "root_author"})
	require.NoError(t, err)
	require.EqualValues(t, 50000000, report.Summary.Remaining)
	require.Equal(t, "0.50000000", report.Summary.RemainingUSD)
	require.Equal(t, "0.50000000", replay.RootBalanceUSD)
	require.Len(t, report.Ledger, 1)
	require.Len(t, report.Works, 1)
	require.Zero(t, report.Orders[0].BuyerUserID)
	orders, err := svc.Orders(ctx, service.MCOrderFilter{Query: "多代", Status: "completed", RootID: 4, BuyerID: 2, SellerID: 3}, 0, false)
	require.NoError(t, err)
	require.Len(t, orders.Ledger, 4)
	// 先模拟待扣费与已支用的收入，拒绝默认扣回，强制冲销后留存双方缺口。
	exec("INSERT INTO billing_balance_pending VALUES(3,0,1,1)")
	exec("UPDATE users SET balance=0.1 WHERE id=4")
	refund := service.MCRefund{IdempotencyKey: "refund-1", ActorUserID: 1, Reason: "隔离退款测试"}
	badActor := refund
	badActor.ActorUserID = 2
	badActor.ForceClawback = true
	_, err = svc.RefundOrder(ctx, o.ID, badActor)
	var problem *service.MCMarketError
	require.ErrorAs(t, err, &problem)
	require.Equal(t, "ADMIN_REQUIRED", problem.Code)
	_, err = svc.RefundOrder(ctx, o.ID, refund)
	require.ErrorAs(t, err, &problem)
	require.Equal(t, 409, problem.Status)
	require.EqualValues(t, 100000000, problem.Details["seller_clawback_deficit_units"])
	require.EqualValues(t, 40000000, problem.Details["root_author_clawback_deficit_units"])
	require.EqualValues(t, 4, number("SELECT count(*) FROM mc_balance_ledger"))
	refund.ForceClawback = true
	for _, err := range race(8, func(i int) error { _, err := svc.RefundOrder(ctx, o.ID, refund); return err }) {
		require.NoError(t, err)
	}
	require.EqualValues(t, 1000000000, balance(2))
	require.Zero(t, balance(3))
	require.EqualValues(t, -40000000, balance(4))
	require.EqualValues(t, 4, number(`SELECT count(*) FROM mc_balance_ledger a JOIN mc_balance_ledger b
 ON a.id=b.reversed_ledger_id AND a.amount_units=-b.amount_units AND a.order_id=b.order_id`))
	refunded, err := svc.RefundOrder(ctx, o.ID, refund)
	require.NoError(t, err)
	edited := refund
	edited.Reason = "变更原因"
	_, err = svc.RefundOrder(ctx, o.ID, edited)
	require.ErrorAs(t, err, &problem)
	require.Equal(t, "IDEMPOTENCY_CONFLICT", problem.Code)
	require.True(t, refunded.Replayed)
	require.Equal(t, map[int64]int{2: 2, 3: 2, 4: 2}, cache.ids)
	require.EqualValues(t, 40000000, refunded.Order.RootDeficit)
	require.EqualValues(t, 100000000, refunded.Order.SellerDeficit)
	require.EqualValues(t, -40000000, refunded.RootBalance)
	entries, err = svc.Entitlements(ctx, 2)
	require.NoError(t, err)
	require.Empty(t, entries)
	report, err = svc.GetUserReconciliation(ctx, 4, service.MCOrderFilter{})
	require.NoError(t, err)
	require.Zero(t, report.Summary.Net)
	require.EqualValues(t, 50000000, report.Summary.RoyaltyReversals)
	require.Len(t, report.Ledger, 2)
	t.Log("八路并发退款只冲销一次，原流水及缺口逐笔核对通过")
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	admin := service.NewAdminService(nil, nil, nil, nil, nil, nil, repository.NewRedeemCodeRepository(client), nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	exec(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at) VALUES('test-credit','balance',7,'used',3,now())`)
	history, total, recharged, err := admin.GetUserBalanceHistory(ctx, 3, 1, 10, "")
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, history, 3)
	require.EqualValues(t, 7, recharged)
	history, total, _, err = admin.GetUserBalanceHistory(ctx, 3, 1, 10, "model_sale_refund_reversal")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.EqualValues(t, -400000000, history[0].MCMarket.AmountUnits)
	require.Equal(t, o.SellerLedgerID, *history[0].MCMarket.Reversed)
	t.Log("余额历史融合和按类型检索通过，充值统计未计入售模收入")
	r.IdempotencyKey = "repurchase"
	_, err = svc.Settle(ctx, r)
	require.NoError(t, err)
	// 同人角色去重，另一个作品争用同一份余额。
	merged := r
	merged.BuyerUserID, merged.SellerUserID, merged.RootAuthorUserID = 5, 6, 6
	merged.ListPriceUnits, merged.PaidPriceUnits = 1000000000, 1000000000
	accepted := 0
	for _, err := range race(16, func(i int) error {
		req := merged
		req.IdempotencyKey = fmt.Sprintf("merged-%d", i)
		req.WorkID = req.IdempotencyKey
		_, err := svc.Settle(ctx, req)
		return err
	}) {
		if err == nil {
			accepted++
			continue
		}
		require.ErrorAs(t, err, &problem)
		require.Equal(t, 402, problem.Status)
	}
	require.Equal(t, 1, accepted)
	require.Zero(t, balance(5))
	require.EqualValues(t, 1900000000, balance(6))
	require.EqualValues(t, 1, number("SELECT count(*) FROM mc_balance_ledger WHERE user_id=6"))
	require.EqualValues(t, 1, number("SELECT count(*) FROM mc_market_orders WHERE seller_user_id=6 AND same_actor_as_root_author AND root_author_ledger_id IS NULL"))
	mergedOrder := number("SELECT id FROM mc_market_orders WHERE seller_user_id=6")
	_, err = svc.RefundOrder(ctx, mergedOrder, service.MCRefund{IdempotencyKey: "merged-refund", ActorUserID: 1, Reason: "合并入账冲销"})
	require.NoError(t, err)
	require.EqualValues(t, 1000000000, balance(6))
	require.EqualValues(t, 1000000000, balance(5))
	// 强制模拟买方已扣、写入收款流水时失败，整个事务必须回滚。
	exec("ALTER TABLE mc_balance_ledger ADD CHECK(user_id<>8)")
	broken := merged
	broken.BuyerUserID, broken.SellerUserID, broken.RootAuthorUserID = 7, 8, 0
	broken.IsDerivative = false
	for _, err := range race(6, func(i int) error {
		req := broken
		req.IdempotencyKey = fmt.Sprintf("fail-%d", i)
		_, err := svc.Settle(ctx, req)
		return err
	}) {
		require.Error(t, err)
		require.False(t, errors.As(err, &problem))
	}
	require.EqualValues(t, 1000000000, balance(7))
	require.EqualValues(t, 1000000000, balance(8))
	require.Zero(t, number("SELECT count(*) FROM mc_market_orders WHERE buyer_user_id=7"))
	require.Zero(t, number("SELECT count(*) FROM mc_balance_ledger WHERE user_id=7"))
	require.Zero(t, number("SELECT count(*) FROM users WHERE total_recharged<>7 AND id BETWEEN 1 AND 15"))
	_, err = db.Exec("UPDATE mc_balance_ledger SET note='篡改'")
	require.Error(t, err)
	_, err = db.Exec("DELETE FROM mc_balance_ledger")
	require.Error(t, err)
	require.Zero(t, cache.ids[7])
	require.Zero(t, cache.ids[8])
	require.Equal(t, 2, cache.ids[6])
	rootBuyer := r
	rootBuyer.IdempotencyKey = "root-buyer"
	rootBuyer.BuyerUserID, rootBuyer.SellerUserID, rootBuyer.RootAuthorUserID = 12, 13, 12
	first, err := svc.Settle(ctx, rootBuyer)
	require.NoError(t, err)
	again, err := svc.Settle(ctx, rootBuyer)
	require.NoError(t, err)
	require.True(t, again.Replayed)
	require.EqualValues(t, 550000000, first.BuyerBalance)
	require.Equal(t, first.BuyerBalance, again.BuyerBalance)
	require.Equal(t, first.RootBalance, again.RootBalance)
	require.Equal(t, 1, cache.ids[12])
	require.Equal(t, 1, cache.ids[13])
	t.Run("赠金与待扣", func(t *testing.T) { testMCGiftSources(t, ctx, db, svc) })
	t.Log("16 路不同作品争用仅 1 单成功，同人合并退款无双扣，6 路注入故障全回滚，追加约束及累计充值通过")
}

type mcCacheSpy struct {
	service.BillingCache
	mu  sync.Mutex
	ids map[int64]int
}

func (s *mcCacheSpy) InvalidateUserBalance(ctx context.Context, uid int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids[uid]++
	return ctx.Err()
}

func testMCGiftSources(t *testing.T, ctx context.Context, db *sql.DB, svc *service.MCMarketService) {
	_, err := db.ExecContext(ctx, `INSERT INTO promo_codes(id,code,bonus_amount) VALUES(11,'mc',1);
 INSERT INTO promo_code_usages(user_id,promo_code_id,bonus_amount) VALUES(9,11,1);
 INSERT INTO lottery_pools(id,name,mode,threshold_units) VALUES(11,'mc','single',1);
 INSERT INTO lottery_prizes(id,pool_id,name,kind,weight) VALUES(11,11,'mc','balance',1);
 INSERT INTO lottery_draws(pool_id,user_id,prize_id,request_key,prize_snapshot) VALUES
 (11,9,11,'draw','{"kind":"balance","amount":1}'),(11,9,11,'other','{"kind":"text","amount":10}');
 INSERT INTO qq_bot_lottery_draws(id,request_key,app_id,member_id,group_id,user_id,prize_name,amount,config_snapshot,recharge_total,earned,remaining,result_text)
 VALUES(11,'draw','app','member','group',9,'mc',1,'{}',0,1,0,'mc');
 INSERT INTO qq_bot_rewards(id,reward_key,app_id,member_id,group_id,user_id,kind,amount) VALUES
 (11,'lottery:11','app','member','group',9,'lottery',1),(12,'checkin:1','app','member','group',9,'checkin',1);
 INSERT INTO redeem_codes(code,type,value,status,used_by,used_at,notes) VALUES
 ('QQ1','admin_balance',1,'used',9,now(),'QQ lottery reward #11: mc'),
 ('QQ2','admin_balance',1,'used',9,now(),'QQ checkin reward #12'),
 ('mc-gift','balance',1,'used',9,now(),'活动赠金'),
 ('mc-type','gift',1,'used',9,now(),null),
 ('mc-paid','balance',100,'used',9,now(),'正常充值');
 INSERT INTO auto_credit_ledger(user_id,epoch,trigger_identity,amount,balance_before,balance_after) VALUES(9,1,'mc',1,0,1);
 INSERT INTO payment_orders(user_id,amount,pay_amount,bonus_amount,status,expires_at,out_trade_no) VALUES(9,10,9,1,'COMPLETED',now(),'mc-gift');
 INSERT INTO billing_balance_pending VALUES(9,0,0.4,1),(9,1,0.6,1);
 INSERT INTO accounts(id,name,platform,type) VALUES(11,'mc','openai','apikey');
 INSERT INTO api_keys(id,user_id,key,name) VALUES(11,9,'mc-test','mc');
 INSERT INTO usage_logs(user_id,api_key_id,account_id,model,request_id,actual_cost) VALUES(9,11,11,'mc','mc',2);`)
	require.NoError(t, err)
	w, err := svc.WalletEligibility(ctx, 9)
	require.NoError(t, err)
	require.EqualValues(t, 800000000, w.Gifts)
	require.EqualValues(t, 300000000, w.API)
	require.EqualValues(t, 500000000, w.RemainingGift)
	require.EqualValues(t, 900000000, w.Usable)
	require.EqualValues(t, 400000000, w.Eligible)
	req := service.MCSettlement{IdempotencyKey: "gift", WorkID: "work-gift", WorkKind: "model", WorkName: "原创", WorkVersion: 1,
		BuyerUserID: 9, SellerUserID: 10, Currency: "USD", ListPriceUnits: 1000000000, PaidPriceUnits: 400000001}
	_, err = svc.Settle(ctx, req)
	var problem *service.MCMarketError
	require.ErrorAs(t, err, &problem)
	require.Equal(t, 403, problem.Status)
	req.PaidPriceUnits = w.Usable + 1
	_, err = svc.Settle(ctx, req)
	require.ErrorAs(t, err, &problem)
	require.Equal(t, 402, problem.Status)
	req.PaidPriceUnits = w.Eligible
	res, err := svc.Settle(ctx, req)
	require.NoError(t, err)
	require.EqualValues(t, 360000000, res.Order.SellerNet)
	require.EqualValues(t, 40000000, res.Order.PlatformFee)
	require.Zero(t, res.Order.RootLedgerID)
	require.EqualValues(t, 600000000, res.BuyerBalance)
	_, err = db.ExecContext(ctx, "ALTER TABLE lottery_draws RENAME TO mc_test_hidden_draws")
	require.NoError(t, err)
	w, err = svc.WalletEligibility(ctx, 9)
	require.NoError(t, err)
	require.EqualValues(t, 700000000, w.Gifts)
	t.Log("八项赠金与授信各计一次，含待扣后可购 4 USD，超 1 单位拒绝，缺活动表可读")
}
