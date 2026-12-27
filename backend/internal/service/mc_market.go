package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type MCMarketService struct {
	db    *sql.DB
	cache interface {
		InvalidateUserBalance(context.Context, int64) error
	}
}

func NewMCMarketService(db *sql.DB, cache *BillingCacheService) *MCMarketService {
	s := &MCMarketService{db: db}
	if cache != nil {
		s.cache = cache
	}
	return s
}

type MCMarketError struct {
	Status        int
	Code, Message string
	Details       map[string]any
}

func (e *MCMarketError) Error() string { return e.Message }
func marketError(status int, code, message string) *MCMarketError {
	return &MCMarketError{Status: status, Code: code, Message: message}
}

type MCSettlement struct {
	IdempotencyKey   string            `json:"idempotency_key"`
	WorkID           string            `json:"work_id"`
	WorkName         string            `json:"work_name"`
	WorkVersion      int64             `json:"work_version"`
	WorkKind         string            `json:"work_kind"`
	SellerUserID     int64             `json:"seller_user_id"`
	BuyerUserID      int64             `json:"buyer_user_id"`
	IsDerivative     bool              `json:"is_derivative"`
	RootAuthorUserID int64             `json:"root_author_user_id"`
	MultiRootAuthors []json.RawMessage `json:"multi_root_authors"`
	RoyaltyPending   bool              `json:"royalty_split_pending_confirmation"`
	Currency         string            `json:"currency"`
	ListPriceUnits   int64             `json:"list_price_units"`
	PaidPriceUnits   int64             `json:"paid_price_units"`
	LineageSnapshot  json.RawMessage   `json:"lineage_snapshot"`
}

type MCRoyaltyRecipient struct {
	UserID               int64  `json:"user_id"`
	ShareNumerator       int    `json:"share_numerator"`
	ShareDenominator     int    `json:"share_denominator"`
	ShareUnits           int64  `json:"share_units"`
	ShareUSD             string `json:"share_usd"`
	MergedIntoSeller     bool   `json:"merged_into_seller"`
	LedgerID             int64  `json:"ledger_id"`
	RefundLedgerID       int64  `json:"refund_ledger_id"`
	ClawbackDeficitUnits int64  `json:"clawback_deficit_units"`
}

type MCMarketSplit struct {
	RootAuthorCount             int                  `json:"root_author_count"`
	SameActorRoyaltyMergedUnits int64                `json:"same_actor_royalty_merged_units"`
	RoundingRemainderUnits      int64                `json:"rounding_remainder_units"`
	RoyaltyRecipients           []MCRoyaltyRecipient `json:"royalty_recipients"`
	SameActor                   bool                 `json:"same_actor_as_root_author"`
	Mode                        string               `json:"split_mode"`
	SellerBPS                   int                  `json:"seller_share_bps"`
	RootBPS                     int                  `json:"root_author_share_bps"`
	PlatformBPS                 int                  `json:"platform_fee_bps"`
	Rounding                    string               `json:"rounding_mode"`
	SellerNet                   int64                `json:"seller_net_units"`
	RootNet                     int64                `json:"root_author_net_units"`
	PlatformFee                 int64                `json:"platform_fee_units"`
}

// 直接按十进制解析，避免经过浮点数丢失大整数用户编号。
func (r MCSettlement) rootIDs() ([]int64, error) {
	ids := make([]int64, 0, len(r.MultiRootAuthors)+1)
	if r.RootAuthorUserID > 0 {
		ids = append(ids, r.RootAuthorUserID)
	}
	for _, raw := range r.MultiRootAuthors {
		value := strings.TrimSpace(string(raw))
		if strings.HasPrefix(value, "{") {
			var obj struct {
				UserID json.RawMessage `json:"user_id"`
			}
			if err := json.Unmarshal(raw, &obj); err != nil {
				return nil, err
			}
			value = string(obj.UserID)
		}
		if strings.HasPrefix(value, `"`) {
			if err := json.Unmarshal([]byte(value), &value); err != nil {
				return nil, err
			}
		}
		id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return nil, err
		}
		if id > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (r MCSettlement) split() (MCMarketSplit, error) {
	var p MCMarketSplit
	if r.BuyerUserID == r.SellerUserID {
		return p, marketError(400, "SELF_PURCHASE", "不能购买自己的作品")
	}
	if r.BuyerUserID <= 0 || r.SellerUserID <= 0 ||
		strings.TrimSpace(r.WorkID) == "" || strings.TrimSpace(r.WorkName) == "" || strings.TrimSpace(r.WorkKind) == "" ||
		r.WorkVersion < 1 || r.Currency != "USD" || r.PaidPriceUnits < 1 || r.PaidPriceUnits > r.ListPriceUnits ||
		!validMCKey(r.IdempotencyKey) || len(r.WorkID) > 256 || len(r.WorkName) > 1024 || len(r.WorkKind) > 64 {
		return p, marketError(400, "INVALID_SETTLEMENT", "作品、参与方、幂等键或美元价格无效")
	}
	// 先除后舍入，与百分之十的半入公式等价，避免大额乘法溢出。
	fee := r.PaidPriceUnits/10 + (r.PaidPriceUnits%10+5)/10
	p = MCMarketSplit{Mode: "original_90_10", SellerBPS: 9000, PlatformBPS: 1000, PlatformFee: fee, SellerNet: r.PaidPriceUnits - fee,
		Rounding: "half_up_1e8_equal_floor_seller_remainder", RoyaltyRecipients: []MCRoyaltyRecipient{}}
	if !r.IsDerivative {
		return p, nil
	}
	ids, err := r.rootIDs()
	if err != nil {
		return MCMarketSplit{}, marketError(400, "INVALID_SETTLEMENT", "原作者编号格式无效")
	}
	if len(ids) == 0 {
		return p, nil
	}
	p.RootAuthorCount = len(ids)
	pool := min(fee, p.SellerNet)
	each := pool / int64(len(ids))
	shareUSD := mcUSD(each)
	p.RoyaltyRecipients = make([]MCRoyaltyRecipient, 0, len(ids))
	p.RoundingRemainderUnits = pool % int64(len(ids))
	for _, id := range ids {
		merged := id == r.SellerUserID
		if merged {
			p.SameActor = true
			p.SameActorRoyaltyMergedUnits = each
		} else {
			p.RootNet += each
		}
		p.RoyaltyRecipients = append(p.RoyaltyRecipients, MCRoyaltyRecipient{
			UserID: id, ShareNumerator: 1, ShareDenominator: len(ids),
			ShareUnits: each, ShareUSD: shareUSD, MergedIntoSeller: merged,
		})
	}
	// 只扣外部原作实际分得的金额，同人份额和整数平分余数均留在售模收入中。
	p.SellerNet -= p.RootNet
	p.SellerBPS, p.RootBPS = 8000, 1000
	switch {
	case len(ids) == 1 && p.SameActor:
		p.Mode = "derivative_same_actor_merged_90_10"
		p.SellerBPS, p.RootBPS = 9000, 0
	case len(ids) == 1:
		p.Mode = "derivative_80_10_10"
	case p.SameActor:
		p.Mode = "derivative_multi_root_same_actor_merged"
	default:
		p.Mode = "derivative_multi_root_equal_80_10_10"
	}
	return p, nil
}

func validMCKey(k string) bool {
	return len(k) <= 256 && strings.TrimSpace(k) != "" && k == strings.TrimSpace(k)
}
func mcUSD(n int64) string { return decimal.New(n, -8).StringFixed(8) }

type MCMarketOrder struct {
	MCSettlement
	MCMarketSplit
	SameActorRoyaltyMergedUSD string     `json:"same_actor_royalty_merged_usd"`
	RoundingRemainderUSD      string     `json:"rounding_remainder_usd"`
	ID                        int64      `json:"id"`
	OrderNo                   string     `json:"order_no"`
	Status                    string     `json:"status"`
	BuyerLedgerID             int64      `json:"buyer_ledger_id"`
	SellerLedgerID            int64      `json:"seller_ledger_id"`
	RootLedgerID              int64      `json:"root_author_ledger_id,omitempty"`
	PlatformLedgerID          int64      `json:"platform_ledger_id"`
	ListUSD                   string     `json:"list_price_usd"`
	PaidUSD                   string     `json:"paid_price_usd"`
	SellerUSD                 string     `json:"seller_net_usd"`
	RootUSD                   string     `json:"root_author_net_usd"`
	PlatformUSD               string     `json:"platform_fee_usd"`
	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 time.Time  `json:"updated_at"`
	RefundKey                 string     `json:"refund_idempotency_key,omitempty"`
	RefundReason              string     `json:"refund_reason,omitempty"`
	RefundedAt                *time.Time `json:"refunded_at,omitempty"`
	RefundBy                  int64      `json:"refund_by,omitempty"`
	ForceClawback             bool       `json:"force_clawback"`
	SellerDeficit             int64      `json:"seller_clawback_deficit_units"`
	RootDeficit               int64      `json:"root_author_clawback_deficit_units"`
}

type MCMarketResult struct {
	Order            *MCMarketOrder `json:"order"`
	Replayed         bool           `json:"replayed"`
	AlreadyOwned     bool           `json:"already_owned"`
	BuyerBalance     int64          `json:"buyer_balance_after_units"`
	SellerBalance    int64          `json:"seller_balance_after_units"`
	RootBalance      int64          `json:"root_author_balance_after_units"`
	BuyerBalanceUSD  string         `json:"buyer_balance_after_usd"`
	SellerBalanceUSD string         `json:"seller_balance_after_usd"`
	RootBalanceUSD   string         `json:"root_author_balance_after_usd"`
}

func (r *MCMarketResult) formatBalances() {
	r.BuyerBalanceUSD = mcUSD(r.BuyerBalance)
	r.SellerBalanceUSD = mcUSD(r.SellerBalance)
	r.RootBalanceUSD = mcUSD(r.RootBalance)
}

func decodeMCOrder(raw []byte) (*MCMarketOrder, error) {
	var o MCMarketOrder
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, err
	}
	o.ListUSD, o.PaidUSD = mcUSD(o.ListPriceUnits), mcUSD(o.PaidPriceUnits)
	o.SellerUSD, o.RootUSD, o.PlatformUSD = mcUSD(o.SellerNet), mcUSD(o.RootNet), mcUSD(o.PlatformFee)
	o.SameActorRoyaltyMergedUSD = mcUSD(o.SameActorRoyaltyMergedUnits)
	o.RoundingRemainderUSD = mcUSD(o.RoundingRemainderUnits)
	for i := range o.RoyaltyRecipients {
		recipient := &o.RoyaltyRecipients[i]
		recipient.ShareUSD = mcUSD(recipient.ShareUnits)
	}
	return &o, nil
}

type mcQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 单笔和分页共用相同订单快照，按原作者编号稳定排序，避免逐单查询。
const mcOrderSelect = `SELECT to_jsonb(o) || jsonb_build_object('royalty_recipients', COALESCE(
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY r.user_id) FROM mc_market_order_royalties r WHERE r.order_id=o.id),
 '[]'::jsonb)) FROM mc_market_orders o WHERE `

// 条件只取自本包中的固定查询，外部值均使用绑定参数。
func mcOrder(ctx context.Context, q mcQueryer, where string, args ...any) (*MCMarketOrder, error) {
	var raw []byte
	err := q.QueryRowContext(ctx, mcOrderSelect+where, args...).Scan(&raw)
	if err != nil {
		return nil, err
	}
	return decodeMCOrder(raw)
}

func (s *MCMarketService) Lookup(ctx context.Context, key string, buyer int64, work string) (*MCMarketOrder, error) {
	if key != "" {
		return mcOrder(ctx, s.db, "idempotency_key=$1", key)
	}
	if buyer <= 0 || work == "" {
		return nil, marketError(400, "INVALID_LOOKUP", "请提供幂等键或买家与作品编号")
	}
	return mcOrder(ctx, s.db, "buyer_user_id=$1 AND work_id=$2 AND status='completed'", buyer, work)
}

func lockMCUsers(ctx context.Context, tx *sql.Tx, r MCSettlement, recipients []MCRoyaltyRecipient, refundActor int64) (map[int64]int64, error) {
	ids := []int64{r.BuyerUserID, r.SellerUserID}
	for _, recipient := range recipients {
		ids = append(ids, recipient.UserID)
	}
	actorParticipates := slices.Contains(ids, refundActor)
	// 操作员也可能是交易参与者，统一锁序，避免审计外键额外逆序锁行。
	if refundActor > 0 {
		ids = append(ids, refundActor)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	rows, err := tx.QueryContext(ctx, `SELECT id, (balance*100000000)::bigint FROM users
 WHERE id = ANY($1) AND deleted_at IS NULL ORDER BY id ASC FOR UPDATE`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	balances := make(map[int64]int64, len(ids))
	for rows.Next() {
		var id, units int64
		if err = rows.Scan(&id, &units); err != nil {
			return nil, err
		}
		balances[id] = units
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(balances) != len(ids) {
		return nil, marketError(404, "USER_NOT_FOUND", "参与结算的用户不存在或已删除")
	}
	if refundActor > 0 {
		var authorized bool
		if err := tx.QueryRowContext(ctx, "SELECT role='admin' AND status='active' FROM users WHERE id=$1", refundActor).Scan(&authorized); err != nil {
			return nil, err
		}
		if !authorized {
			return nil, marketError(403, "ADMIN_REQUIRED", "退款操作员必须是有效管理员")
		}
		if !actorParticipates {
			delete(balances, refundActor)
		}
	}
	return balances, nil
}

func (s *MCMarketService) finish(ctx context.Context, tx *sql.Tx, id int64, balances map[int64]int64) (*MCMarketResult, error) {
	o, err := mcOrder(ctx, tx, "id=$1", id)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if s.cache != nil {
		for uid := range balances {
			cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			// 已提交的交易不能因缓存故障再扣款，失效失败由计费缓存服务记录。
			_ = s.cache.InvalidateUserBalance(cacheCtx, uid)
			cancel()
		}
	}
	result := &MCMarketResult{Order: o, BuyerBalance: balances[o.BuyerUserID], SellerBalance: balances[o.SellerUserID], RootBalance: balances[o.RootAuthorUserID]}
	result.formatBalances()
	return result, nil
}

// 对相同幂等键跨买家串行化，唯一索引继续兜底。参数中的对象按 JSONB 比较，忽略键顺序。
func lockMCKey(ctx context.Context, tx *sql.Tx, key string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 460))", key)
	return err
}

func mcConflict() error {
	return marketError(409, "IDEMPOTENCY_CONFLICT", "该幂等键已用于其他请求")
}

func (s *MCMarketService) Settle(ctx context.Context, r MCSettlement) (*MCMarketResult, error) {
	p, err := r.split()
	if err != nil {
		return nil, err
	}
	// 保留已指定的兼容字段，只有多来源数组时以最小编号补齐。原始数组单独参加幂等比对。
	if r.RootAuthorUserID <= 0 || (!r.IsDerivative && r.RootAuthorUserID != r.SellerUserID) {
		r.RootAuthorUserID = 0
		if p.RootAuthorCount > 0 {
			r.RootAuthorUserID = p.RoyaltyRecipients[0].UserID
		}
	}
	if len(r.LineageSnapshot) == 0 {
		r.LineageSnapshot = json.RawMessage("{}")
	}
	if r.MultiRootAuthors == nil {
		r.MultiRootAuthors = []json.RawMessage{}
	}
	roots, err := json.Marshal(r.MultiRootAuthors)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = lockMCKey(ctx, tx, "mc:buy:"+r.IdempotencyKey); err != nil {
		return nil, err
	}
	o, err := mcOrder(ctx, tx, "idempotency_key=$1", r.IdempotencyKey)
	if err == nil {
		var same bool
		err = tx.QueryRowContext(ctx, `SELECT (work_id,work_name,work_version,work_kind,seller_user_id,buyer_user_id,
   is_derivative,coalesce(root_author_user_id,0),currency,list_price_units,paid_price_units,lineage_snapshot,multi_root_authors)
   = ($2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb) FROM mc_market_orders WHERE id=$1`,
			o.ID, r.WorkID, r.WorkName, r.WorkVersion, r.WorkKind, r.SellerUserID, r.BuyerUserID, r.IsDerivative, r.RootAuthorUserID,
			r.Currency, r.ListPriceUnits, r.PaidPriceUnits, string(r.LineageSnapshot), string(roots)).Scan(&same)
		if err != nil {
			return nil, err
		}
		if !same {
			return nil, mcConflict()
		}
		return mcPreviousResult(ctx, tx, o, true, false)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	balances, err := lockMCUsers(ctx, tx, r, p.RoyaltyRecipients, 0)
	if err != nil {
		return nil, err
	}
	o, err = mcOrder(ctx, tx, "buyer_user_id=$1 AND work_id=$2 AND status='completed'", r.BuyerUserID, r.WorkID)
	if err == nil {
		return mcPreviousResult(ctx, tx, o, false, false)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	wallet, err := mcWallet(ctx, tx, r.BuyerUserID)
	if err != nil {
		return nil, err
	}
	if err = wallet.canBuy(r.PaidPriceUnits); err != nil {
		return nil, err
	}
	o = &MCMarketOrder{MCSettlement: r, MCMarketSplit: p, OrderNo: "MCM-" + uuid.NewString()}
	err = tx.QueryRowContext(ctx, `INSERT INTO mc_market_orders
 (order_no,idempotency_key,work_id,work_name,work_version,work_kind,seller_user_id,buyer_user_id,is_derivative,
 root_author_user_id,same_actor_as_root_author,split_mode,currency,list_price_units,paid_price_units,seller_share_bps,
 root_author_share_bps,platform_fee_bps,rounding_mode,seller_net_units,root_author_net_units,platform_fee_units,lineage_snapshot,multi_root_authors,
 root_author_count,same_actor_royalty_merged_units,rounding_remainder_units)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10::bigint,0),$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23::jsonb,$24::jsonb,$25,$26,$27)
 RETURNING id`, o.OrderNo, r.IdempotencyKey, r.WorkID, r.WorkName, r.WorkVersion, r.WorkKind, r.SellerUserID, r.BuyerUserID, r.IsDerivative,
		r.RootAuthorUserID, p.SameActor, p.Mode, r.Currency, r.ListPriceUnits, r.PaidPriceUnits, p.SellerBPS, p.RootBPS, p.PlatformBPS, p.Rounding,
		p.SellerNet, p.RootNet, p.PlatformFee, string(r.LineageSnapshot), string(roots), p.RootAuthorCount, p.SameActorRoyaltyMergedUnits, p.RoundingRemainderUnits).Scan(&o.ID)
	if err != nil {
		return nil, err
	}
	if err = postMCEntries(ctx, tx, o, balances, false); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE mc_market_orders SET buyer_ledger_id=$2,seller_ledger_id=$3,root_author_ledger_id=NULLIF($4::bigint,0),
 platform_ledger_id=$5 WHERE id=$1`, o.ID, o.BuyerLedgerID, o.SellerLedgerID, o.RootLedgerID, o.PlatformLedgerID)
	if err != nil {
		return nil, err
	}
	return s.finish(ctx, tx, o.ID, balances)
}

func mcPreviousResult(ctx context.Context, tx *sql.Tx, o *MCMarketOrder, replayed, refund bool) (*MCMarketResult, error) {
	result := &MCMarketResult{Order: o, Replayed: replayed, AlreadyOwned: !replayed}
	// 重放返回当时的余额，不因后续消费改变。
	column := "id"
	if refund {
		column = "reversed_ledger_id"
	}
	buyerLedgerID := o.BuyerLedgerID
	// 买家可能是任意一位外部原作者，最终余额取最后入账的原作凭证。
	for _, recipient := range o.RoyaltyRecipients {
		if recipient.UserID == o.BuyerUserID {
			buyerLedgerID = recipient.LedgerID
		}
	}
	err := tx.QueryRowContext(ctx, `SELECT (b.balance_after*100000000)::bigint,(s.balance_after*100000000)::bigint,
 COALESCE((r.balance_after*100000000)::bigint,0)
 FROM mc_balance_ledger b JOIN mc_balance_ledger s ON s.`+column+`=$2 LEFT JOIN mc_balance_ledger r ON r.`+column+`=$3
 WHERE b.`+column+`=$1`, buyerLedgerID, o.SellerLedgerID, o.RootLedgerID).Scan(&result.BuyerBalance, &result.SellerBalance, &result.RootBalance)
	if o.RootAuthorUserID == o.SellerUserID {
		result.RootBalance = result.SellerBalance
	}
	result.formatBalances()
	return result, err
}
