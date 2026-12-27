package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type mcPosting struct {
	uid, amount                   int64
	entry, reversal, bucket, note string
	originalID                    *int64
}

func postMCEntries(ctx context.Context, tx *sql.Tx, o *MCMarketOrder, balances map[int64]int64, refund bool) error {
	saleNote := "售模收入"
	if o.SameActor {
		saleNote = "售模收入（已合并本人原作份额）"
	}
	entries := []mcPosting{
		{o.BuyerUserID, -o.PaidPriceUnits, "model_purchase_debit", "model_purchase_refund", "eligible_balance", "购模支出", &o.BuyerLedgerID},
		{o.SellerUserID, o.SellerNet, "model_sale_income", "model_sale_refund_reversal", "sale_income", saleNote, &o.SellerLedgerID},
		{0, o.PlatformFee, "model_platform_fee", "model_platform_fee_reversal", "platform_fee", "平台服务费", &o.PlatformLedgerID},
	}
	for i := range o.RoyaltyRecipients {
		recipient := &o.RoyaltyRecipients[i]
		if !recipient.MergedIntoSeller {
			entries = append(entries, mcPosting{recipient.UserID, recipient.ShareUnits, "model_royalty_income", "model_royalty_refund_reversal", "royalty_income", "最初原作者分成", &recipient.LedgerID})
		}
	}

	for _, e := range entries {
		var reversed, before, after any
		if refund {
			// 必须匹配同订单、同用户、同角色的不可变原流水，按当时实付额逐笔反向记账。
			var original int64
			err := tx.QueryRowContext(ctx, `SELECT amount_units FROM mc_balance_ledger WHERE id=$1 AND order_id=$2
    AND entry_type=$3 AND user_id IS NOT DISTINCT FROM NULLIF($4::bigint,0) AND reference_order_no=$5`,
				*e.originalID, o.ID, e.entry, e.uid, o.OrderNo).Scan(&original)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && original != e.amount) {
				return fmt.Errorf("订单 %d 的原始流水不一致", o.ID)
			}
			if err != nil {
				return err
			}
			e.amount, e.entry, e.note, reversed = -original, e.reversal, "退款冲销 · "+e.note, *e.originalID
		}
		if e.uid != 0 {
			before = mcUSD(balances[e.uid])
			var next int64
			err := tx.QueryRowContext(ctx, `UPDATE users SET balance=balance+$2::bigint*0.00000001,updated_at=now()
    WHERE id=$1 AND deleted_at IS NULL RETURNING (balance*100000000)::bigint`, e.uid, e.amount).Scan(&next)
			if err != nil {
				return err
			}
			balances[e.uid] = next
			after = mcUSD(next)
		}
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO mc_balance_ledger
   (order_id,user_id,entry_type,source_bucket,amount_units,balance_before,balance_after,reversed_ledger_id,reference_order_no,note)
   VALUES ($1,NULLIF($2::bigint,0),$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			o.ID, e.uid, e.entry, e.bucket, e.amount, before, after, reversed, o.OrderNo, e.note).Scan(&id)
		if err != nil {
			return err
		}
		if !refund {
			*e.originalID = id
		}
	}
	for i := range o.RoyaltyRecipients {
		recipient := &o.RoyaltyRecipients[i]
		if !refund {
			if recipient.MergedIntoSeller {
				recipient.LedgerID = o.SellerLedgerID
			} else if recipient.UserID == o.RootAuthorUserID {
				o.RootLedgerID = recipient.LedgerID
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO mc_market_order_royalties
    (order_id,user_id,share_denominator,share_units,share_amount,merged_into_seller,ledger_id)
    VALUES ($1,$2,$3,$4::bigint,$4::bigint*0.00000001,$5,$6)`,
				o.ID, recipient.UserID, recipient.ShareDenominator, recipient.ShareUnits, recipient.MergedIntoSeller, recipient.LedgerID)
			if err != nil {
				return err
			}
			continue
		}
		err := tx.QueryRowContext(ctx, `UPDATE mc_market_order_royalties r
 SET refund_ledger_id=l.id,clawback_deficit_units=$4 FROM mc_balance_ledger l
 WHERE r.order_id=$1 AND r.user_id=$2 AND r.ledger_id=$3 AND r.refund_ledger_id IS NULL
 AND l.reversed_ledger_id=r.ledger_id AND l.order_id=r.order_id AND l.user_id=r.user_id
 RETURNING r.refund_ledger_id`, o.ID, recipient.UserID, recipient.LedgerID, recipient.ClawbackDeficitUnits).Scan(&recipient.RefundLedgerID)
		if err != nil {
			return err
		}
	}
	return nil
}

type MCRefund struct {
	IdempotencyKey string `json:"idempotency_key"`
	Reason         string `json:"reason"`
	ActorUserID    int64  `json:"actor_user_id"`
	ForceClawback  bool   `json:"force_clawback"`
}

func (s *MCMarketService) RefundOrder(ctx context.Context, id int64, r MCRefund) (*MCMarketResult, error) {
	if id < 1 || r.ActorUserID < 1 || !validMCKey(r.IdempotencyKey) || strings.TrimSpace(r.Reason) == "" || len(r.Reason) > 4096 {
		return nil, marketError(400, "INVALID_REFUND", "请提供有效的订单、幂等键、管理员与退款原因")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = lockMCKey(ctx, tx, "mc:refund:"+r.IdempotencyKey); err != nil {
		return nil, err
	}
	prev, err := mcOrder(ctx, tx, "refund_idempotency_key=$1", r.IdempotencyKey)
	if err == nil {
		if prev.ID != id || prev.RefundReason != r.Reason || prev.RefundBy != r.ActorUserID || prev.ForceClawback != r.ForceClawback {
			return nil, mcConflict()
		}
		return mcPreviousResult(ctx, tx, prev, true, true)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	o, err := mcOrder(ctx, tx, "id=$1 FOR UPDATE", id)
	if err != nil {
		return nil, err
	}
	if o.Status != "completed" {
		return nil, marketError(409, "ALREADY_REFUNDED", "订单已退款")
	}
	balances, err := lockMCUsers(ctx, tx, o.MCSettlement, o.RoyaltyRecipients, r.ActorUserID)
	if err != nil {
		return nil, err
	}

	o.SellerDeficit, err = mcDeficit(ctx, tx, o.SellerUserID, o.SellerNet, balances)
	if err != nil {
		return nil, err
	}
	if o.RootAuthorCount != len(o.RoyaltyRecipients) {
		return nil, fmt.Errorf("订单 %d 的原作者明细不完整", o.ID)
	}
	deficits := []map[string]int64{}
	var total int64
	for i := range o.RoyaltyRecipients {
		recipient := &o.RoyaltyRecipients[i]
		if recipient.MergedIntoSeller {
			if recipient.UserID != o.SellerUserID || recipient.LedgerID != o.SellerLedgerID {
				return nil, fmt.Errorf("订单 %d 的合并凭证不一致", o.ID)
			}
			continue
		}
		total += recipient.ShareUnits
		deficit, err := mcDeficit(ctx, tx, recipient.UserID, recipient.ShareUnits, balances)
		if err != nil {
			return nil, err
		}
		recipient.ClawbackDeficitUnits = deficit
		o.RootDeficit += deficit
		deficits = append(deficits, map[string]int64{"user_id": recipient.UserID, "clawback_deficit_units": deficit})
	}
	if total != o.RootNet {
		return nil, fmt.Errorf("订单 %d 的原作份额不一致", o.ID)
	}
	if !r.ForceClawback && (o.SellerDeficit > 0 || o.RootDeficit > 0) {
		e := marketError(409, "CLAWBACK_DEFICIT", fmt.Sprintf("卖家缺口 %s USD，原作者缺口 %s USD，需管理员明确强制扣回", mcUSD(o.SellerDeficit), mcUSD(o.RootDeficit)))
		e.Details = map[string]any{"seller_clawback_deficit_units": o.SellerDeficit, "root_author_clawback_deficit_units": o.RootDeficit, "recipient_clawback_deficits": deficits}
		return nil, e
	}
	if err = postMCEntries(ctx, tx, o, balances, true); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE mc_market_orders SET status='refunded',refund_idempotency_key=$2,refund_reason=$3,
  refunded_at=now(),refund_by=$4,force_clawback=$5,seller_clawback_deficit_units=$6,
  root_author_clawback_deficit_units=$7,updated_at=now() WHERE id=$1`,
		id, r.IdempotencyKey, r.Reason, r.ActorUserID, r.ForceClawback, o.SellerDeficit, o.RootDeficit)
	if err != nil {
		return nil, err
	}
	return s.finish(ctx, tx, id, balances)
}

func mcDeficit(ctx context.Context, tx *sql.Tx, uid, amount int64, balances map[int64]int64) (int64, error) {
	if amount == 0 {
		return 0, nil
	}
	var available int64
	err := tx.QueryRowContext(ctx, `SELECT greatest(0, $2::bigint - coalesce(sum(amount_usd),0)*100000000)::bigint
  FROM billing_balance_pending WHERE user_id=$1`, uid, balances[uid]).Scan(&available)
	return mcPositive(amount - available), err
}
