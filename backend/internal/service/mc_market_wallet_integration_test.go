//go:build integration

package service_test

import (
	"context"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"fmt"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// 复用仅接受本地二进制的新集群夹具，禁止连接已有数据库。
func TestMCWalletPrincipalPostgres(t *testing.T) {
	db := mcTestDB(t)
	db.SetMaxOpenConns(16)
	ctx := context.Background()
	svc := service.NewMCMarketService(db, nil)
	store := repository.NewUserRepository(nil, db).(service.GiftStore)
	const unit int64 = 100000000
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
	exec(`INSERT INTO users(id,email,password_hash,role,balance,total_recharged)
 SELECT i,'paid'||i||'@test.invalid','-',CASE WHEN i=1 THEN 'admin' ELSE 'user' END,0,999
 FROM generate_series(1,20) i`)
	check := func(id, balance, eligible int64) service.MCWallet {
		t.Helper()
		w, err := svc.WalletEligibility(ctx, id)
		require.NoError(t, err)
		t.Logf("用户 %d 总额 %s 实付净额 %d 实付承担消费 %d 商城净支出 %d 可购 %s 差额 %s", id, w.TotalBalance, w.Principal/unit, w.PrincipalAPI/unit, w.MarketSpend/unit, w.PurchasableBalance, w.RestrictedBalance)
		require.Equal(t, balance*unit, w.Balance)
		require.Equal(t, eligible*unit, w.Eligible)
		require.Equal(t, w.EligibleUSD, w.PurchasableBalance)
		require.Equal(t, w.BalanceUSD, w.TotalBalance)
		require.Equal(t, balance, number("SELECT balance::bigint FROM users WHERE id=$1", id))
		return w
	}
	paid := func(id, amount, pay, bonus int64, currency string) {
		exec(`INSERT INTO payment_orders(user_id,amount,pay_amount,bonus_amount,status,expires_at,out_trade_no,paid_at,completed_at,provider_snapshot)
 VALUES($1,$2,$3,$4,'COMPLETED',now(),$5,now(),now(),jsonb_build_object('currency',$6::text))`, id, amount, pay, bonus, uuid.NewString(), currency)
		exec("UPDATE users SET balance=balance+$2 WHERE id=$1", id, amount)
	}
	grant := func(id int64, amount string, hours int) {
		replay, err := store.IssueGifts(ctx, 1, service.GiftInput{Batch: uuid.NewString(), IDs: []int64{id}, Kind: "gift", Label: uuid.NewString(), Amount: amount, Hours: hours, Permanent: hours == 0, Confirm: true})
		require.NoError(t, err)
		require.False(t, replay)
	}
	debit := func(id, cost int64) {
		exec(`INSERT INTO usage_billing_quotes(request_id,api_key_id,request_fingerprint,quoted_actual_cost,canonical_actual_cost,debited_user_id,wallet_debit)
 VALUES($1,1,'a',999,999,$2,$3)`, uuid.NewString(), id, cost)
		exec("UPDATE users SET balance=balance-$2 WHERE id=$1", id, cost)
	}
	order := func(id, price int64, key string) service.MCSettlement {
		return service.MCSettlement{BuyerUserID: id, SellerUserID: 2, WorkID: key, WorkKind: "model", WorkName: "测试", WorkVersion: 1, IdempotencyKey: key, Currency: "USD", ListPriceUnits: price * unit, PaidPriceUnits: price * unit}
	}
	paid(3, 70, 70, 0, "USD")
	exec("UPDATE users SET balance=balance+80 WHERE id=3")
	exec(`INSERT INTO payment_orders(user_id,amount,pay_amount,status,expires_at,out_trade_no) VALUES(3,80,80,'PAID',now(),'not-fulfilled')`)
	check(3, 150, 70)
	check(4, 0, 0)
	grant(4, "60", 0)
	grant(4, "40", 1)
	check(4, 100, 0)
	_, err := svc.Settle(ctx, order(4, 1, "gift"))
	var denied *service.MCMarketError
	require.ErrorAs(t, err, &denied)
	require.Equal(t, "GIFT_BALANCE_RESTRICTED", denied.Code)
	require.Zero(t, number("SELECT count(*) FROM mc_market_orders"))
	paid(5, 120, 100, 20, "USD")
	check(5, 120, 100)
	debit(5, 15)
	check(5, 105, 100)
	debit(5, 15)
	check(5, 90, 90)
	grant(5, "20", 0)
	check(5, 110, 90)
	exec("INSERT INTO billing_balance_pending VALUES(5,0,25,1)")
	check(5, 110, 85)
	exec("DELETE FROM billing_balance_pending WHERE user_id=5")
	debit(5, 25)
	check(5, 85, 85)
	paid(6, 100, 90, 10, "CNY")
	check(6, 100, 90)
	paid(7, 100, 100, 0, "USD")
	exec("UPDATE payment_orders SET status='PARTIALLY_REFUNDED',refund_amount=40,refund_at=now() WHERE user_id=7")
	exec("UPDATE users SET balance=balance-40 WHERE id=7")
	check(7, 60, 60)
	req := order(7, 30, "refund")
	res, err := svc.Settle(ctx, req)
	require.NoError(t, err)
	check(7, 30, 30)
	check(2, 27, 0)
	refund := service.MCRefund{IdempotencyKey: "reverse", ActorUserID: 1, Reason: "原路退回"}
	for i := 0; i < 2; i++ {
		r, err := svc.RefundOrder(ctx, res.Order.ID, refund)
		require.NoError(t, err)
		require.Equal(t, i > 0, r.Replayed)
		check(7, 60, 60)
	}
	require.EqualValues(t, 3, number("SELECT count(DISTINCT reversed_ledger_id) FROM mc_balance_ledger"))
	require.Zero(t, number("SELECT sum(amount_units) FROM mc_balance_ledger WHERE user_id=2"))
	exec("UPDATE payment_orders SET status='REFUNDED',refund_amount=100 WHERE user_id=7")
	exec("UPDATE users SET balance=0 WHERE id=7")
	grant(7, "100", 0)
	check(7, 100, 0)
	paid(8, 100, 100, 0, "USD")
	grant(8, "50", 1)
	check(8, 150, 100)
	exec(`UPDATE balance_gifts SET issued_at=issued_at-interval '2 hours',expires_at=expires_at-interval '2 hours' WHERE user_id=8`)
	require.NoError(t, store.CloseGift(ctx, number("SELECT id FROM balance_gifts WHERE user_id=8")))
	check(8, 100, 100)
	require.EqualValues(t, 50, number("SELECT reclaimed::bigint FROM balance_gifts WHERE user_id=8"))
	paid(9, 30, 30, 0, "USD")
	grant(9, "100", 0)
	var winner string
	for i, e := range mcRace(16, func(i int) error {
		_, e := svc.Settle(ctx, order(9, 30, fmt.Sprintf("race-%d", i)))
		return e
	}) {
		if e == nil {
			require.Empty(t, winner)
			winner = fmt.Sprintf("race-%d", i)
			continue
		}
		require.ErrorAs(t, e, &denied)
		require.Equal(t, "GIFT_BALANCE_RESTRICTED", denied.Code)
	}
	require.NotEmpty(t, winner)
	for _, e := range mcRace(8, func(i int) error {
		r, e := svc.Settle(ctx, order(9, 30, winner))
		if e == nil && !r.Replayed {
			return fmt.Errorf("重放导致新结算")
		}
		return e
	}) {
		require.NoError(t, e)
	}
	check(9, 100, 0)
	check(2, 27, 0)
	require.EqualValues(t, 1, number("SELECT count(*) FROM mc_market_orders WHERE buyer_user_id=9"))
	require.EqualValues(t, 3, number("SELECT count(*) FROM mc_balance_ledger l JOIN mc_market_orders o ON l.order_id=o.id WHERE buyer_user_id=9"))
	exec(`INSERT INTO settings(key,value) VALUES('billing_settlement','{"billing_settlement_currency":"CNY","billing_usd_to_cny_rate":7}') ON CONFLICT(key) DO UPDATE SET value=excluded.value`)
	paid(10, 10, 70, 0, "CNY")
	debit(10, 2)
	require.Equal(t, "USD", check(10, 8, 8).Currency)
	_, err = svc.Settle(ctx, order(10, 8, "cross"))
	require.NoError(t, err)
	check(10, 0, 0)
	// 旧消费不能扣减后来的第一笔实付。
	exec("UPDATE users SET balance=40 WHERE id=11")
	debit(11, 40)
	paid(11, 50, 50, 0, "USD")
	check(11, 50, 50)
	// 扣款已按条入队，条目与分片计数只算一次。限时赠金先承担有效期内的部分。
	paid(12, 100, 100, 0, "USD")
	grant(12, "50", 1)
	exec(`INSERT INTO billing_balance_pending VALUES(12,1,20,1);
 INSERT INTO billing_balance_settlements(request_id,api_key_id,request_fingerprint,user_id,amount_usd)
 VALUES('queue',12,'b',12,20)`)
	check(12, 150, 100)
	exec("DELETE FROM billing_balance_pending WHERE user_id=12; DELETE FROM billing_balance_settlements WHERE user_id=12")
	debit(12, 20)
	check(12, 130, 100)
	exec(`UPDATE balance_gifts SET issued_at=issued_at-interval '2 hours',expires_at=expires_at-interval '2 hours' WHERE user_id=12;
 UPDATE usage_billing_quotes SET created_at=created_at-interval '2 hours' WHERE debited_user_id=12`)
	require.NoError(t, store.CloseGift(ctx, number("SELECT id FROM balance_gifts WHERE user_id=12")))
	require.EqualValues(t, 30, number("SELECT reclaimed::bigint FROM balance_gifts WHERE user_id=12"))
	check(12, 100, 100)
	// 比例退款与网关手续费不重复进入本金。
	paid(13, 120, 103, 20, "USD")
	exec("UPDATE payment_orders SET fee_rate=3,status='PARTIALLY_REFUNDED',refund_amount=60,refund_at=now() WHERE user_id=13")
	exec("UPDATE users SET balance=60 WHERE id=13")
	check(13, 60, 50)
	exec("UPDATE users SET balance=50,frozen_balance=10 WHERE id=13")
	exec("INSERT INTO batch_image_money_holds(batch_id,api_key_id,user_id,hold_amount,state) VALUES('frozen',13,13,10,'held')")
	check(13, 50, 40)

	// 五类历史跨页合并，普通加款沿用旧累计口径，独立赠金不改变累计。
	exec(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at) VALUES('manual','admin_balance',1,'used',9,now());
 INSERT INTO user_affiliate_ledger(user_id,action,amount) VALUES(9,'transfer',2);
 INSERT INTO auto_credit_ledger(user_id,epoch,trigger_identity,amount,balance_before,balance_after) VALUES(9,1,'history',3,103,106);
 UPDATE users SET balance=106 WHERE id=9`)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	admin := service.NewAdminService(nil, repository.NewUserRepository(client, db), nil, nil, nil, nil, repository.NewRedeemCodeRepository(client), nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	var all []service.RedeemCode
	for page := 1; page <= 3; page++ {
		rows, total, charged, e := admin.GetUserBalanceHistory(ctx, 9, page, 2, "")
		require.NoError(t, e)
		require.EqualValues(t, 5, total)
		require.EqualValues(t, 1, charged)
		all = append(all, rows...)
	}
	require.Len(t, all, 5)
	for i := 1; i < len(all); i++ {
		require.False(t, all[i].UsedAt.After(*all[i-1].UsedAt))
	}
	for _, kind := range []string{"model_purchase_debit", "gift", "admin_balance", "affiliate_balance", "auto_credit"} {
		rows, total, charged, e := admin.GetUserBalanceHistory(ctx, 9, 1, 2, kind)
		require.NoError(t, e)
		require.EqualValues(t, 1, total)
		require.EqualValues(t, 1, charged)
		require.Len(t, rows, 1)
		require.Equal(t, kind, rows[0].Type)
	}
}
