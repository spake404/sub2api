package service

import (
	"context"
	"fmt"
)

type MCBalanceHistory struct {
	OrderID     int64  `json:"order_id"`
	LedgerID    int64  `json:"ledger_id"`
	OrderNo     string `json:"order_no"`
	AmountUnits int64  `json:"amount_units"`
	Amount      string `json:"amount_usd"`
	Before      string `json:"balance_before"`
	After       string `json:"balance_after"`
	Reversed    *int64 `json:"reversed_ledger_id"`
}

func isMCBalanceHistory(kind string) bool {
	switch kind {
	case "model_purchase_debit", "model_purchase_refund", "model_sale_income", "model_sale_refund_reversal", "model_royalty_income", "model_royalty_refund_reversal":
		return true
	}
	return false
}

func (s *adminServiceImpl) listMCBalanceHistory(ctx context.Context, uid int64, kind string, offset, limit int) ([]RedeemCode, int64, error) {
	if s == nil || s.entClient == nil || uid <= 0 || limit <= 0 {
		return nil, 0, nil
	}
	const filter = ` FROM mc_balance_ledger WHERE user_id=$1 AND ($2='' OR entry_type=$2)`
	counts, err := s.entClient.QueryContext(ctx, "SELECT COUNT(*)"+filter, uid, kind)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if counts.Next() {
		err = counts.Scan(&total)
	}
	if err == nil {
		err = counts.Err()
	}
	counts.Close()
	if err != nil || total <= int64(offset) {
		return nil, total, err
	}
	rows, err := s.entClient.QueryContext(ctx, `SELECT order_id,id,reference_order_no,amount_units,amount::text,balance_before::text,
 balance_after::text,reversed_ledger_id,entry_type,note,created_at`+filter+" ORDER BY created_at DESC,id DESC OFFSET $3 LIMIT $4", uid, kind, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []RedeemCode
	for rows.Next() {
		m := &MCBalanceHistory{}
		c := RedeemCode{Status: StatusUsed, UsedBy: &uid, MCMarket: m}
		if err := rows.Scan(&m.OrderID, &m.LedgerID, &m.OrderNo, &m.AmountUnits, &m.Amount, &m.Before, &m.After, &m.Reversed, &c.Type, &c.Notes, &c.CreatedAt); err != nil {
			return nil, 0, err
		}
		c.ID, c.Code, c.UsedAt = -m.LedgerID, fmt.Sprintf("MCM-%d", m.LedgerID), &c.CreatedAt
		// 旧兑换记录的展示字段，精确金额保留在独立明细中。
		c.Value = float64(m.AmountUnits) / 1e8
		out = append(out, c)
	}
	return out, total, rows.Err()
}
