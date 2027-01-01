package service

import (
	"context"
	"database/sql"
	"math"
)

type MCWallet struct {
	TotalBalance       string `json:"total_balance"`
	PurchasableBalance string `json:"purchasable_balance"`
	RestrictedBalance  string `json:"non_purchasable_balance"`
	Principal          int64  `json:"verified_net_principal_units"`
	PrincipalAPI       int64  `json:"principal_api_spend_units"`
	MarketSpend        int64  `json:"net_market_spend_units"`
	Reserved           int64  `json:"reserved_principal_units"`
	OtherDebits        int64  `json:"other_debit_units"`
	Currency           string `json:"currency"`
	Balance            int64  `json:"balance_units"`
	Pending            int64  `json:"pending_spend_units"`
	Recharge           int64  `json:"total_recharged_units"`
	Gifts              int64  `json:"gift_inflow_units"`
	API                int64  `json:"total_api_spend_units"`
	Usable             int64  `json:"usable_balance_units"`
	RemainingGift      int64  `json:"remaining_gift_units"`
	Eligible           int64  `json:"eligible_balance_units"`
	EligibleUSD        string `json:"eligible_balance_usd"`
	UsableUSD          string `json:"usable_balance_usd"`
	BalanceUSD         string `json:"balance_usd"`
	PendingUSD         string `json:"pending_spend_usd"`
	RechargeUSD        string `json:"total_recharged_usd"`
	GiftsUSD           string `json:"gift_inflow_usd"`
	APIUSD             string `json:"total_api_spend_usd"`
	RemainingGiftUSD   string `json:"remaining_gift_usd"`
}

func (w *MCWallet) calculate() {
	w.Currency = "USD"
	// 负余额仍可查询，超出原子单位范围时不能绕回正余额。
	if w.Balance < math.MinInt64+w.Pending {
		w.Usable = math.MinInt64
	} else {
		w.Usable = w.Balance - w.Pending
	}
	if floor := mcPositive(w.Gifts - mcPositive(w.API)); floor > w.RemainingGift {
		w.RemainingGift = floor
	}
	w.Eligible = mcPositive(mcPositive(w.Usable) - w.RemainingGift)
	w.BalanceUSD = mcUSD(w.Balance)
	w.PendingUSD = mcUSD(w.Pending)
	w.RechargeUSD = mcUSD(w.Recharge)
	w.GiftsUSD = mcUSD(w.Gifts)
	w.APIUSD = mcUSD(w.API)
	w.RemainingGiftUSD = mcUSD(w.RemainingGift)
	w.EligibleUSD, w.UsableUSD = mcUSD(w.Eligible), mcUSD(w.Usable)
}

func (w MCWallet) canBuy(price int64) error {
	if w.Usable < price {
		return marketError(402, "INSUFFICIENT_BALANCE", "扣除待结算消费后可用余额不足")
	}
	if w.Eligible < price {
		return marketError(403, "GIFT_BALANCE_RESTRICTED", "商城可购实付本金不足，仅限本人成功充值的剩余本金")
	}
	return nil
}

func (s *MCMarketService) WalletEligibility(ctx context.Context, uid int64) (MCWallet, error) {
	return mcWallet(ctx, s.db, uid)
}

func mcWallet(ctx context.Context, q mcQueryer, uid int64) (MCWallet, error) {
	var w MCWallet
	var remaining int64
	err := q.QueryRowContext(ctx, mcWalletSQL, uid).Scan(&w.Balance, &w.Recharge, &w.Pending,
		&w.Gifts, &w.API, &w.Principal, &w.PrincipalAPI, &w.MarketSpend, &w.Reserved, &w.OtherDebits, &remaining)
	if err == sql.ErrNoRows {
		return w, marketError(404, "USER_NOT_FOUND", "用户不存在或已删除")
	}
	if err != nil {
		return w, err
	}
	w.applyPrincipal(remaining)
	return w, nil
}

// calculate 只计算余额侧上限。每个资金来源独立封顶，不能用后来的赠金填补前期本金消耗。
func (w *MCWallet) applyPrincipal(remaining int64) {
	w.RemainingGift = remaining
	w.calculate()
	paid := w.Principal
	for _, debit := range []int64{w.PrincipalAPI, w.MarketSpend, w.Reserved, w.OtherDebits} {
		paid = mcPositive(paid - debit)
	}
	w.Eligible = min(w.Eligible, paid)
	w.EligibleUSD = mcUSD(w.Eligible)
	w.TotalBalance, w.PurchasableBalance = w.BalanceUSD, w.EligibleUSD
	w.RestrictedBalance = mcUSD(mcPositive(w.Balance) - w.Eligible)
}

func mcPositive(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

// 订单 amount 和 bonus_amount 已按建单倍率落为钱包单位。券减包含在 bonus_amount，
// 手续费仅进网关 pay_amount。退款按到账额比例冲减两部分，不能用当前汇率重算旧单。
// 全部来源共享一个语句快照。限时赠金只吸收有效期内的个人钱包实扣，永久赠金按
// 时间累计；累计缺口的历史最大值就是无法由当时赠金覆盖的消费，后发赠金不能回填。
const mcWalletSQL = `
WITH orders AS (
 SELECT completed_at AS at_time, amount, bonus_amount,
 CASE WHEN status='REFUNDED' THEN 0
      WHEN status='PARTIALLY_REFUNDED' THEN greatest(0,amount-greatest(0,refund_amount))
      ELSE amount END AS kept
 FROM payment_orders WHERE user_id=$1 AND order_type='balance'
 AND paid_at IS NOT NULL AND completed_at IS NOT NULL AND pay_amount>0 AND pay_amount<'Infinity' AND amount>0 AND amount<'Infinity'
 AND bonus_amount BETWEEN 0 AND amount
 AND status IN ('COMPLETED','REFUNDED','PARTIALLY_REFUNDED','REFUND_FAILED')
), paid AS (
 SELECT at_time, kept, trunc((amount-bonus_amount)*kept/amount,8) AS principal FROM orders
), pending AS (
 SELECT coalesce(sum(amount_usd),0) AS amount FROM billing_balance_pending WHERE user_id=$1
), queued AS (
 SELECT coalesce(l.created_at,q.created_at,b.created_at) AS at_time,b.amount_usd AS cost
 FROM billing_balance_settlements b
 LEFT JOIN usage_billing_quotes q USING(api_key_id,request_id)
 LEFT JOIN LATERAL (SELECT min(created_at) AS created_at FROM usage_logs
   WHERE user_id=$1 AND api_key_id=b.api_key_id AND request_id=b.request_id) l ON true
 WHERE b.user_id=$1 AND q.wallet_debit IS NULL
), wallet_debits AS (
 SELECT coalesce(l.created_at,q.created_at) AS at_time,q.wallet_debit AS cost
 FROM usage_billing_quotes q LEFT JOIN LATERAL (
   SELECT min(created_at) AS created_at FROM usage_logs
   WHERE user_id=$1 AND api_key_id=q.api_key_id AND request_id=q.request_id
 ) l ON true
 WHERE q.debited_user_id=$1 AND q.debited_team_id IS NULL AND q.wallet_debit>0
 UNION ALL SELECT at_time,cost FROM queued
), timed AS (
 SELECT d.at_time,d.cost,g.id,g.amount,
 sum(d.cost) OVER (PARTITION BY g.id ORDER BY d.at_time ROWS UNBOUNDED PRECEDING) AS running
 FROM wallet_debits d LEFT JOIN balance_gifts g ON g.user_id=$1
 AND d.at_time>=g.issued_at AND d.at_time<g.expires_at
), costs AS (
 SELECT at_time,cost,least(cost,greatest(0,amount+cost-running)) AS covered FROM timed
 UNION ALL
 SELECT l.created_at,round(l.actual_cost,8),0 FROM usage_logs l
 WHERE l.user_id=$1 AND l.billing_type=0 AND l.subscription_id IS NULL AND l.actual_cost>0
 AND l.created_at<(SELECT applied_at FROM schema_migrations WHERE filename='385_usage_wallet_debit_evidence.sql')
 AND NOT EXISTS (SELECT 1 FROM usage_billing_quotes q WHERE q.api_key_id=l.api_key_id
 AND q.request_id=l.request_id AND q.wallet_debit IS NOT NULL)
 UNION ALL SELECT 'infinity',greatest(0,amount-coalesce((SELECT sum(cost) FROM queued),0)),0 FROM pending
), credits AS (
 SELECT at_time,kept-principal AS amount FROM paid
 UNION ALL SELECT issued_at,amount FROM balance_gifts WHERE user_id=$1 AND hours=0
 UNION ALL SELECT used_at,bonus_amount FROM promo_code_usages WHERE user_id=$1 AND bonus_amount>0
 UNION ALL SELECT created_at,amount FROM user_affiliate_ledger WHERE user_id=$1 AND action='transfer' AND amount>0
 UNION ALL SELECT created_at,coalesce((prize_snapshot->>'amount')::numeric,
 (prize_snapshot->>'amount_units')::numeric*0.00000001) FROM lottery_draws
 WHERE user_id=$1 AND prize_snapshot->>'kind'='balance'
 UNION ALL SELECT created_at,amount FROM qq_bot_rewards WHERE user_id=$1
 UNION ALL SELECT created_at,amount FROM auto_credit_ledger WHERE user_id=$1
 UNION ALL SELECT used_at,value FROM redeem_codes r WHERE used_by=$1 AND status='used'
 AND type IN ('balance','admin_balance','gift') AND value>0 AND used_at IS NOT NULL
 AND NOT (code LIKE 'QQ%' AND coalesce(notes,'') ~ '^QQ [a-z_]+ reward #[0-9]+')
 AND NOT EXISTS (SELECT 1 FROM payment_orders p WHERE p.recharge_code=r.code AND p.user_id=$1)
), flows AS (
 SELECT at_time,cost-covered AS delta,0 AS funding FROM costs
 UNION ALL SELECT at_time,-amount,0 FROM credits
 UNION ALL SELECT at_time,0,principal FROM paid
), deficits AS (
 SELECT sum(delta) OVER (ORDER BY at_time) AS shortage,
 sum(funding) OVER (ORDER BY at_time) AS funded FROM flows
), totals AS (
 SELECT coalesce((SELECT sum(principal) FROM paid),0) AS principal,
 greatest(0,(SELECT max(shortage) FROM deficits)) AS uncovered,
 greatest(0,(SELECT max(shortage-funded) FROM deficits)) AS unfunded,
 coalesce((SELECT sum(amount) FROM credits),0) AS permanent,
 coalesce((SELECT sum(amount-coalesce(reclaimed,0)) FROM balance_gifts WHERE user_id=$1 AND hours>0),0) AS timed,
 coalesce((SELECT sum(cost) FROM costs),0) AS api,
 coalesce((SELECT sum(paid_price_units) FROM mc_market_orders WHERE buyer_user_id=$1 AND status='completed'),0) AS purchases,
 coalesce((SELECT sum(-value) FROM redeem_codes WHERE used_by=$1 AND status='used' AND type IN ('balance','admin_balance') AND value<0),0) AS deductions,
 coalesce((SELECT sum(CASE state WHEN 'held' THEN hold_amount ELSE actual_amount END)
 FROM batch_image_money_holds WHERE user_id=$1 AND team_id IS NULL AND state IN ('held','captured')),0) AS reserved
)
SELECT (u.balance*1e8)::bigint,(u.total_recharged*1e8)::bigint,ceil(greatest(p.amount,(SELECT sum(cost) FROM queued))*1e8)::bigint,
 ceil((t.permanent+t.timed)*1e8)::bigint,ceil(t.api*1e8)::bigint,
 floor(t.principal*1e8)::bigint,ceil((t.uncovered-t.unfunded)*1e8)::bigint,t.purchases::bigint,
 ceil(t.reserved*1e8)::bigint,ceil(t.deductions*1e8)::bigint,
 ceil(greatest(0,t.permanent+t.timed-t.api+t.uncovered)*1e8)::bigint
 FROM users u CROSS JOIN totals t CROSS JOIN pending p WHERE u.id=$1 AND u.deleted_at IS NULL`
