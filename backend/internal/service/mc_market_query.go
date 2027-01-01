package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

type MCOrderFilter struct {
	Page, PageSize              int
	Role, WorkID, Status, Query string
	BuyerID, SellerID, RootID   int64
	reconciliationUser          int64
}

type MCPagination struct {
	Page  int   `json:"page"`
	Size  int   `json:"page_size"`
	Total int64 `json:"total"`
}

type MCOrderPage struct {
	Orders     []*MCMarketOrder  `json:"orders"`
	Pagination MCPagination      `json:"pagination"`
	Ledger     []json.RawMessage `json:"ledger"`
}

func (f MCOrderFilter) clause(creator int64) (string, []any, error) {
	if f.Status != "" && f.Status != "completed" && f.Status != "refunded" {
		return "", nil, marketError(400, "INVALID_STATUS", "无效的订单状态")
	}
	args := []any{}
	parts := []string{"TRUE"}
	add := func(cond string, arg any) {
		args = append(args, arg)
		parts = append(parts, fmt.Sprintf(cond, len(args)))
	}
	const rootFilter = "EXISTS (SELECT 1 FROM mc_market_order_royalties rr WHERE rr.order_id=o.id AND rr.user_id=$%[1]d)"
	if f.reconciliationUser > 0 {
		add("(buyer_user_id=$%[1]d OR seller_user_id=$%[1]d OR "+rootFilter+")", f.reconciliationUser)
	}
	if creator > 0 {
		switch f.Role {
		case "", "all":
			add("(seller_user_id=$%[1]d OR "+rootFilter+")", creator)
		case "seller":
			add("seller_user_id=$%d", creator)
		case "root_author":
			add(rootFilter, creator)
		default:
			return "", nil, marketError(400, "INVALID_ROLE", "无效的创作者角色")
		}
	}
	if f.Status != "" {
		add("status=$%d", f.Status)
	}
	if f.WorkID != "" {
		add("work_id=$%d", f.WorkID)
	}
	if f.BuyerID > 0 {
		add("buyer_user_id=$%d", f.BuyerID)
	}
	if f.SellerID > 0 {
		add("seller_user_id=$%d", f.SellerID)
	}
	if f.RootID > 0 {
		add(rootFilter, f.RootID)
	}
	if f.Query != "" {
		add("concat_ws(' ',order_no,work_id,work_name) ILIKE $%d", "%"+f.Query+"%")
	}
	return strings.Join(parts, " AND "), args, nil
}

func mcPage(ctx context.Context, tx *sql.Tx, f MCOrderFilter, creator, viewer int64) (*MCOrderPage, error) {
	where, args, err := f.clause(creator)
	if err != nil {
		return nil, err
	}
	if f.PageSize < 1 || f.PageSize > 1000 {
		f.PageSize = 20
	}
	if f.Page < 1 {
		f.Page = 1
	}
	page := &MCOrderPage{Pagination: MCPagination{Page: f.Page, Size: f.PageSize}, Orders: []*MCMarketOrder{}, Ledger: []json.RawMessage{}}
	err = tx.QueryRowContext(ctx, "SELECT count(*) FROM mc_market_orders o WHERE "+where, args...).Scan(&page.Pagination.Total)
	if err != nil {
		return nil, err
	}
	if page.Pagination.Total == 0 || int64(f.Page-1) > (page.Pagination.Total-1)/int64(f.PageSize) {
		return page, nil
	}
	query := fmt.Sprintf(mcOrderSelect+"%s ORDER BY id DESC LIMIT $%d OFFSET $%d", where, len(args)+1, len(args)+2)
	rows, err := tx.QueryContext(ctx, query, append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		o, err := decodeMCOrder(raw)
		if err != nil {
			return nil, err
		}
		if viewer > 0 && f.reconciliationUser == 0 {
			// 用户投影不下发内部溯源快照、幂等键或其他用户的账本标识。
			o.IdempotencyKey, o.RefundKey, o.RefundReason, o.RefundBy = "", "", "", 0
			o.LineageSnapshot, o.MultiRootAuthors = nil, nil
			if o.BuyerUserID != viewer {
				o.BuyerUserID, o.BuyerLedgerID = 0, 0
			}
			if o.SellerUserID != viewer {
				o.SellerLedgerID, o.SellerDeficit = 0, 0
			}
			o.RootLedgerID, o.RootDeficit = 0, 0
			for i := range o.RoyaltyRecipients {
				recipient := &o.RoyaltyRecipients[i]
				if recipient.UserID != viewer {
					recipient.LedgerID, recipient.RefundLedgerID, recipient.ClawbackDeficitUnits = 0, 0, 0
				} else if !recipient.MergedIntoSeller {
					o.RootDeficit = recipient.ClawbackDeficitUnits
					if o.RootAuthorUserID == viewer {
						o.RootLedgerID = recipient.LedgerID
					}
				}
			}
			o.PlatformLedgerID = 0
		}
		ids = append(ids, o.ID)
		page.Orders = append(page.Orders, o)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// 分页以订单为单位，退款与原流水始终在同一页。
	entries, err := tx.QueryContext(ctx, `SELECT to_jsonb(l) || jsonb_build_object('amount_usd',amount::text,
 'balance_before',balance_before::text,'balance_after',balance_after::text)
 FROM mc_balance_ledger l WHERE order_id=ANY($1) AND ($2::bigint=0 OR user_id=$2) ORDER BY id DESC`, pq.Array(ids), viewer)
	if err != nil {
		return nil, err
	}
	defer entries.Close()
	for entries.Next() {
		var raw []byte
		if err = entries.Scan(&raw); err != nil {
			return nil, err
		}
		page.Ledger = append(page.Ledger, raw)
	}
	return page, entries.Err()
}

func (s *MCMarketService) Orders(ctx context.Context, f MCOrderFilter, viewer int64, creator bool) (*MCOrderPage, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var author int64
	if viewer > 0 {
		if creator {
			author = viewer
		} else {
			f.BuyerID = viewer
		}
	}
	return mcPage(ctx, tx, f, author, viewer)
}

type MCEntitlement struct {
	ID             int64     `json:"id"`
	BuyerUserID    int64     `json:"buyer_user_id"`
	SellerUserID   int64     `json:"seller_user_id"`
	Status         string    `json:"status"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
	WorkID         string    `json:"work_id"`
	OrderNo        string    `json:"order_no"`
	PurchasedAt    time.Time `json:"purchased_at"`
	Paid           int64     `json:"paid_price_units"`
	PaidUSD        string    `json:"paid_price_usd"`
	Currency       string    `json:"currency"`
}

func (s *MCMarketService) Entitlements(ctx context.Context, uid int64) ([]MCEntitlement, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,buyer_user_id,seller_user_id,status,idempotency_key,work_id,order_no,created_at,paid_price_units,paid_price::text,currency
 FROM mc_market_orders WHERE buyer_user_id=$1 AND status='completed' ORDER BY id DESC`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MCEntitlement{}
	for rows.Next() {
		var e MCEntitlement
		if err = rows.Scan(&e.ID, &e.BuyerUserID, &e.SellerUserID, &e.Status, &e.IdempotencyKey, &e.WorkID, &e.OrderNo, &e.CreatedAt, &e.Paid, &e.PaidUSD, &e.Currency); err != nil {
			return nil, err
		}
		e.PurchasedAt = e.CreatedAt
		out = append(out, e)
	}
	return out, rows.Err()
}

type MCCreatorSummary struct {
	MCWallet
	Gross               int64  `json:"gross_sales_units"`
	Sales               int64  `json:"seller_sale_income_units"`
	Royalties           int64  `json:"root_royalty_income_units"`
	Income              int64  `json:"total_creator_income_units"`
	Fees                int64  `json:"platform_fee_units"`
	Reversals           int64  `json:"refund_reversals_units"`
	SaleReversals       int64  `json:"seller_refund_reversals_units"`
	RoyaltyReversals    int64  `json:"royalty_refund_reversals_units"`
	Net                 int64  `json:"net_creator_income_after_refunds_units"`
	Purchases           int64  `json:"total_model_purchase_spend_units"`
	CurrentUsable       int64  `json:"current_usable_balance_units"`
	Remaining           int64  `json:"reconcilable_creator_remaining_units"`
	Basis               string `json:"reconciliation_basis"`
	GrossUSD            string `json:"gross_sales_usd"`
	SalesUSD            string `json:"seller_sale_income_usd"`
	RoyaltiesUSD        string `json:"root_royalty_income_usd"`
	IncomeUSD           string `json:"total_creator_income_usd"`
	FeesUSD             string `json:"platform_fee_usd"`
	ReversalsUSD        string `json:"refund_reversals_usd"`
	SaleReversalsUSD    string `json:"seller_refund_reversals_usd"`
	RoyaltyReversalsUSD string `json:"royalty_refund_reversals_usd"`
	NetUSD              string `json:"net_creator_income_after_refunds_usd"`
	PurchasesUSD        string `json:"total_model_purchase_spend_usd"`
	CurrentUsableUSD    string `json:"current_usable_balance_usd"`
	RemainingUSD        string `json:"reconcilable_creator_remaining_usd"`
}

type MCCreatorReport struct {
	*MCOrderPage
	Summary MCCreatorSummary  `json:"summary"`
	Works   []json.RawMessage `json:"works"`
}

func (s *MCMarketService) GetCreatorSummary(ctx context.Context, uid int64, f MCOrderFilter) (*MCCreatorReport, error) {
	return s.report(ctx, uid, f, false)
}

func (s *MCMarketService) GetUserReconciliation(ctx context.Context, uid int64, f MCOrderFilter) (*MCCreatorReport, error) {
	return s.report(ctx, uid, MCOrderFilter{Page: f.Page, PageSize: f.PageSize}, true)
}

func (s *MCMarketService) report(ctx context.Context, uid int64, f MCOrderFilter, admin bool) (*MCCreatorReport, error) {
	if uid <= 0 {
		return nil, marketError(400, "INVALID_USER", "用户编号无效")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result := &MCCreatorReport{Works: []json.RawMessage{}}
	m := &result.Summary
	m.MCWallet, err = mcWallet(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	// 汇总不受列表翻页或筛选影响。合并入账的同人作品只记一次售模收入。
	err = tx.QueryRowContext(ctx, `SELECT coalesce(sum(paid_price_units),0),coalesce(sum(platform_fee_units),0),
 coalesce(sum(seller_net_units) FILTER(WHERE seller_user_id=$1),0),
 coalesce(sum(r.share_units),0),
 coalesce(sum(seller_net_units) FILTER(WHERE seller_user_id=$1 AND status='refunded'),0),
 coalesce(sum(r.share_units) FILTER(WHERE status='refunded'),0),
 (SELECT coalesce(sum(paid_price_units),0) FROM mc_market_orders WHERE buyer_user_id=$1 AND status='completed')
 FROM mc_market_orders o LEFT JOIN mc_market_order_royalties r
 ON r.order_id=o.id AND r.user_id=$1 AND NOT r.merged_into_seller
 WHERE seller_user_id=$1 OR r.user_id IS NOT NULL`, uid).
		Scan(&m.Gross, &m.Fees, &m.Sales, &m.Royalties, &m.SaleReversals, &m.RoyaltyReversals, &m.Purchases)
	if err != nil {
		return nil, err
	}
	m.Income = m.Sales + m.Royalties
	m.Reversals = m.SaleReversals + m.RoyaltyReversals
	m.Net = m.Income - m.Reversals
	m.CurrentUsable = mcPositive(m.Usable)
	m.Remaining = min(mcPositive(m.CurrentUsable-m.RemainingGift), mcPositive(mcPositive(m.Net-m.Purchases)-mcPositive(m.API-m.Gifts)))
	m.GrossUSD = mcUSD(m.Gross)
	m.SalesUSD = mcUSD(m.Sales)
	m.RoyaltiesUSD = mcUSD(m.Royalties)
	m.IncomeUSD = mcUSD(m.Income)
	m.FeesUSD = mcUSD(m.Fees)
	m.ReversalsUSD = mcUSD(m.Reversals)
	m.SaleReversalsUSD = mcUSD(m.SaleReversals)
	m.RoyaltyReversalsUSD = mcUSD(m.RoyaltyReversals)
	m.NetUSD = mcUSD(m.Net)
	m.PurchasesUSD = mcUSD(m.Purchases)
	m.CurrentUsableUSD = mcUSD(m.CurrentUsable)
	m.RemainingUSD = mcUSD(m.Remaining)
	m.Basis = "全量历史，筛选只影响明细。售模和原作分成各减原流水冲正，按净收入优先承担未退款购模支出、赠金抵扣后 API 消费（含待结算），最低为零。再以当前可用余额扣除剩余赠金为上限。创作收入不可购模，商城可购本金单独核算。本结果为保守核算依据，暂不支持提现。"
	if admin {
		detail := f
		detail.reconciliationUser = uid
		result.MCOrderPage, err = mcPage(ctx, tx, detail, 0, uid)
	} else {
		result.MCOrderPage, err = mcPage(ctx, tx, f, uid, uid)
	}
	if err != nil {
		return nil, err
	}
	where, args, err := f.clause(uid)
	if err != nil {
		return nil, err
	}

	// 每个作品的最近成交信息和该用户分角色历史收入。
	query := fmt.Sprintf(`SELECT to_jsonb(w) || jsonb_build_object('currency','USD',
 'list_price_usd',(list_price_units*0.00000001)::text,
 'gross_sales_usd',(gross_sales_units*0.00000001)::text,
 'seller_sale_income_usd',(seller_sale_income_units*0.00000001)::text,
 'root_royalty_income_usd',(root_royalty_income_units*0.00000001)::text,
 'refund_reversals_usd',(refund_reversals_units*0.00000001)::text) FROM (
 SELECT work_id,(array_agg(work_name ORDER BY o.id DESC))[1] work_name,
 (array_agg(list_price_units ORDER BY o.id DESC))[1] list_price_units,
 count(*) order_count,sum(paid_price_units) gross_sales_units,
 sum(CASE WHEN seller_user_id=$%[1]d THEN seller_net_units ELSE 0 END) seller_sale_income_units,
 coalesce(sum(r.share_units),0) root_royalty_income_units,
 sum(CASE WHEN status='completed' THEN 0 WHEN seller_user_id=$%[1]d THEN seller_net_units ELSE r.share_units END) refund_reversals_units
 FROM mc_market_orders o LEFT JOIN mc_market_order_royalties r
 ON r.order_id=o.id AND r.user_id=$%[1]d AND NOT r.merged_into_seller
 WHERE %[2]s GROUP BY work_id ORDER BY max(o.id) DESC) w`, len(args)+1, where)
	rows, err := tx.QueryContext(ctx, query, append(args, uid)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		result.Works = append(result.Works, raw)
	}
	return result, rows.Err()
}
