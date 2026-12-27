package service

import (
	"context"
	"database/sql"
	"math"
	"strings"

	"github.com/lib/pq"
)

type MCWallet struct {
	Currency         string `json:"currency"`
	Balance          int64  `json:"balance_units"`
	Pending          int64  `json:"pending_spend_units"`
	Recharge         int64  `json:"total_recharged_units"`
	Gifts            int64  `json:"gift_inflow_units"`
	API              int64  `json:"total_api_spend_units"`
	Usable           int64  `json:"usable_balance_units"`
	RemainingGift    int64  `json:"remaining_gift_units"`
	Eligible         int64  `json:"eligible_balance_units"`
	EligibleUSD      string `json:"eligible_balance_usd"`
	UsableUSD        string `json:"usable_balance_usd"`
	BalanceUSD       string `json:"balance_usd"`
	PendingUSD       string `json:"pending_spend_usd"`
	RechargeUSD      string `json:"total_recharged_usd"`
	GiftsUSD         string `json:"gift_inflow_usd"`
	APIUSD           string `json:"total_api_spend_usd"`
	RemainingGiftUSD string `json:"remaining_gift_usd"`
}

func (w *MCWallet) calculate() {
	w.Currency = "USD"
	// 负余额仍可查询，超出原子单位范围时不能绕回正余额。
	if w.Balance < math.MinInt64+w.Pending {
		w.Usable = math.MinInt64
	} else {
		w.Usable = w.Balance - w.Pending
	}
	w.RemainingGift = mcPositive(w.Gifts - mcPositive(w.API))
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
		return marketError(403, "GIFT_BALANCE_RESTRICTED", "赠金及未结清授信不能用于购买模型")
	}
	return nil
}

func (s *MCMarketService) WalletEligibility(ctx context.Context, uid int64) (MCWallet, error) {
	return mcWallet(ctx, s.db, uid)
}

func mcWallet(ctx context.Context, q mcQueryer, uid int64) (MCWallet, error) {
	var w MCWallet
	// 只对活动表做可选探测。核心计费表缺失或查询失败时中止结算。
	names := []string{"promo_code_usages", "lottery_draws", "qq_bot_lottery_draws", "qq_bot_rewards", "redeem_codes", "auto_credit_ledger", "payment_orders"}
	var present pq.StringArray
	err := q.QueryRowContext(ctx, `SELECT ARRAY(SELECT n FROM unnest($1::text[]) n WHERE to_regclass(n) IS NOT NULL)`, pq.Array(names)).Scan(&present)
	if err != nil {
		return w, err
	}
	has := map[string]bool{}
	for _, n := range present {
		has[n] = true
	}
	gifts := []string{"0"}
	if has["payment_orders"] {
		// 充值和优惠券的免费部分已合并进订单，兑换码本金不能整笔视为赠金。
		gifts = append(gifts, `(SELECT coalesce(sum(bonus_amount),0) FROM payment_orders
         WHERE user_id=$1 AND order_type='balance' AND bonus_amount>0 AND status<>'REFUNDED'
         AND (status='COMPLETED' OR completed_at IS NOT NULL))`)
	}
	if has["promo_code_usages"] {
		gifts = append(gifts, `(SELECT coalesce(sum(bonus_amount),0) FROM promo_code_usages WHERE user_id=$1 AND bonus_amount>0)`)
	}
	if has["lottery_draws"] {
		gifts = append(gifts, `(SELECT coalesce(sum(coalesce((prize_snapshot->>'amount')::numeric,
    (prize_snapshot->>'amount_units')::numeric*0.00000001)),0)
    FROM lottery_draws WHERE user_id=$1 AND prize_snapshot->>'kind'='balance')`)
	}
	if has["qq_bot_lottery_draws"] {
		gifts = append(gifts, `(SELECT coalesce(sum(amount),0) FROM qq_bot_lottery_draws WHERE user_id=$1)`)
	}
	// QQ 抽奖同时写抽奖、奖励和兑换码三张表，统一以抽奖原记录为准。
	if has["qq_bot_rewards"] {
		filter := ""
		if has["qq_bot_lottery_draws"] {
			filter = ` AND (kind<>'lottery' OR NOT EXISTS (SELECT 1 FROM qq_bot_lottery_draws d
          WHERE d.user_id=$1 AND qq_bot_rewards.reward_key='lottery:'||d.id::text))`
		}
		gifts = append(gifts, `(SELECT coalesce(sum(amount),0) FROM qq_bot_rewards WHERE user_id=$1`+filter+")")
	}
	if has["redeem_codes"] {
		filter := ""
		if has["qq_bot_rewards"] {
			filter = ` AND NOT (code LIKE 'QQ%' AND coalesce(notes,'') ~ '^QQ [a-z_]+ reward #[0-9]+')`
		} else if has["qq_bot_lottery_draws"] {
			filter = ` AND NOT (code LIKE 'QQ%' AND coalesce(notes,'') ~ '^QQ lottery reward #[0-9]+')`
		}
		gifts = append(gifts, `(SELECT coalesce(sum(value),0) FROM redeem_codes WHERE used_by=$1 AND status='used' AND value>0
   AND type NOT IN ('subscription','concurrency','admin_concurrency')
   AND concat_ws(' ',type,notes) ~* '赠|活动|签到|抽奖|奖励|红包|福利|gift|bonus|check[_ -]?in|lottery|reward|promo|campaign|giveaway'`+filter+")")
	}
	if has["auto_credit_ledger"] {
		gifts = append(gifts, `(SELECT coalesce(sum(amount),0) FROM auto_credit_ledger WHERE user_id=$1 AND status='pending')`)
	}
	// 在同一语句快照中计算，先汇总十位小数的日志再向下取整至八位，避免多释放赠金。
	err = q.QueryRowContext(ctx, `SELECT (balance*100000000)::bigint,(total_recharged*100000000)::bigint,
  (pending*100000000)::bigint,ceil((`+strings.Join(gifts, " + ")+`)*100000000)::bigint,
  floor((coalesce((SELECT sum(actual_cost) FROM usage_logs WHERE user_id=$1),0)+pending)*100000000)::bigint
  FROM users CROSS JOIN (SELECT coalesce(sum(amount_usd),0) AS pending FROM billing_balance_pending WHERE user_id=$1) p
  WHERE users.id=$1 AND deleted_at IS NULL`, uid).Scan(&w.Balance, &w.Recharge, &w.Pending, &w.Gifts, &w.API)
	if err == sql.ErrNoRows {
		return w, marketError(404, "USER_NOT_FOUND", "用户不存在或已删除")
	}
	if err != nil {
		return w, err
	}
	w.calculate()
	return w, nil
}
func mcPositive(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}
