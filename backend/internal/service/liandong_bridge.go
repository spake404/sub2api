package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/coupon"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// The server never opens a shop URL. The assistant supplies an inventory
// heartbeat and polls for one scoped job at a time. User identity stays here.
type LiandongHeartbeat struct {
	Channel string      `json:"channel"`
	Faces   []int       `json:"faces"`
	Prices  map[int]int `json:"prices,omitempty"`
	FeeRate *int        `json:"fee_rate,omitempty"`
	Ready   bool        `json:"ready"`
}
type liandongPresence struct {
	until   time.Time
	faces   []int
	prices  map[int]int
	feeRate int
}
type LiandongTask struct {
	Channel     string `json:"channel"`
	ID          string `json:"id"`
	Lease       string `json:"lease"`
	Action      string `json:"action"`
	Goods       string `json:"goods"`
	Face        int    `json:"face"`
	OrigFen     int    `json:"orig_fen,omitempty"`
	DiscountFen int    `json:"discount_fen,omitempty"`
	Fen         int    `json:"fen"`
	Trade       string `json:"trade"`
	Cancel      bool   `json:"cancel,omitempty"`
}
type LiandongReceipt struct {
	Channel  string `json:"channel"`
	NativeQR string `json:"native_qr,omitempty"`
	Paid     bool   `json:"paid"`
	Refunded *bool  `json:"refunded"`
	ID       string `json:"id"`
	Lease    string `json:"lease"`
	Goods    string `json:"goods"`
	Fen      int    `json:"fen"`
	Trade    string `json:"trade"`
	State    string `json:"state"`
	Card     string `json:"card,omitempty"`
	Quantity int    `json:"quantity"`
}

const ldNative = "WeixinNative"

var ldQR = regexp.MustCompile(`^weixin://wxpay/bizpayurl[?]pr=[a-zA-Z0-9_-]{4,180}$`)
var errLDOffline = infraerrors.ServiceUnavailable("LIANDONG_OFFLINE", "Recharge assistant unavailable")
var errLDInvalid = infraerrors.Conflict("LIANDONG_MISMATCH", "Order or receipt mismatch")
var errLDWaiting = infraerrors.Conflict("LIANDONG_WAITING", "Order pending confirmation. Retry the same amount.")

func ldID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func ldGoods(face int) string {
	for k, n := range liandongFaces {
		if n == face {
			return k
		}
	}
	return ""
}
func ldValidFen(face, fen int) bool {
	return face > 0 && fen >= face*20 && fen <= face*110
}
func ldValidPayFen(face, fen int) bool {
	return face > 0 && fen >= 1 && fen <= face*110
}

type ldOrderQuote struct {
	origFen       int
	discountFen   int
	payFen        int
	creditedCents int
	bonusCents    int
	couponBonus   float64
	inputAmount   float64
	principalCNY  float64
}

func (s *CatfkService) quoteLiandongOrder(ctx context.Context, uid int64, face, origFen, feeRate int, couponID int64) (ldOrderQuote, error) {
	var q ldOrderQuote
	q.origFen = origFen
	cfg := s.liandongPaymentConfig(ctx, float64(feeRate))
	q.inputAmount = float64(face) / cfg.BalanceRechargeMultiplier
	bq := quoteRechargeBonus(cfg, q.inputAmount, "CNY")
	_, expectedShopPay, err := calculateCreateOrderPayAmountForOrderType(bq.PayBase, float64(feeRate), "CNY", payment.OrderTypeBalance, 0)
	if err != nil {
		return q, errLDInvalid
	}
	expectedOrigFen := int(math.Round(expectedShopPay * 100))
	q.principalCNY = paymentPrincipalBeforeFee(bq.PayBase, 0)
	if origFen != expectedOrigFen {
		q.principalCNY = paymentPrincipalBeforeFee(float64(origFen)/100, float64(feeRate))
		if couponID > 0 {
			return q, infraerrors.Conflict("COUPON_QUOTE_CHANGED", "商品金额正在同步，请稍后重试")
		}
		q.payFen = origFen
		q.creditedCents = face * 100
		if origFen < face*100 {
			q.bonusCents = face*100 - origFen
		}
		return q, nil
	}
	if couponID <= 0 {
		q.payFen = origFen
		q.creditedCents = int(math.Round(bq.Credited * 100))
		q.bonusCents = int(math.Round(bq.Bonus * 100))
		return q, nil
	}
	if feeRate != 0 {
		return q, coupon.ErrInvalid
	}
	c, err := coupon.ReadOwned(ctx, s.redeem.entClient, couponID, uid, false)
	if err != nil {
		return q, err
	}
	cq, err := couponRechargeQuote(c, cfg, q.inputAmount, "CNY")
	if err != nil {
		return q, err
	}
	targetPayFen := int(math.Round(cq.PayAmount * 100))
	q.discountFen = origFen - targetPayFen
	q.payFen = targetPayFen
	q.principalCNY = paymentPrincipalBeforeFee(cq.PayBase, 0)
	if q.discountFen < 0 || !ldValidPayFen(face, q.payFen) {
		return q, coupon.ErrInvalid
	}
	q.creditedCents = int(math.Round(cq.Credited * 100))
	q.bonusCents = int(math.Round(cq.BonusAmount * 100))
	q.couponBonus = cq.CouponBonus
	return q, nil
}

func cancelLiandongPaymentOrderTx(ctx context.Context, client *dbent.Client, paymentOrderID int64) error {
	if paymentOrderID <= 0 {
		return nil
	}
	if order, err := client.PaymentOrder.Get(ctx, paymentOrderID); err == nil && orderHasCoupon(order) {
		if err := releaseOrderCoupon(ctx, client, paymentOrderID); err != nil {
			return err
		}
	}
	_, err := client.PaymentOrder.Update().
		Where(paymentorder.IDEQ(paymentOrderID), paymentorder.StatusEQ(OrderStatusPending)).
		SetStatus(OrderStatusCancelled).
		Save(ctx)
	return err
}

func (s *CatfkService) closeQueuedLiandongTasks(ctx context.Context, query string, args ...any) error {
	db := s.redeem.entClient
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	type pair struct {
		id   string
		poID int64
	}
	var targets []pair
	for rows.Next() {
		var item pair
		if rows.Scan(&item.id, &item.poID) == nil {
			targets = append(targets, item)
		}
	}
	rows.Close()
	for _, item := range targets {
		tx, e := db.Tx(ctx)
		if e != nil {
			return e
		}
		txCtx := dbent.NewTxContext(ctx, tx)
		res, e := tx.Client().ExecContext(txCtx, `UPDATE liandong_tasks SET phase='closed' WHERE id=$1 AND phase='queued'`, item.id)
		if e != nil {
			_ = tx.Rollback()
			return e
		}
		if n, _ := res.RowsAffected(); n == 1 && item.poID > 0 {
			if e = cancelLiandongPaymentOrderTx(txCtx, tx.Client(), item.poID); e != nil {
				_ = tx.Rollback()
				return e
			}
		}
		if e = tx.Commit(); e != nil {
			return e
		}
	}
	return nil
}

func (s *CatfkService) AssistantCatalog(ctx context.Context, probe bool) (*LiandongCatalog, error) {
	name := "链动小铺（微信支付）"
	if !probe {
		var err error
		name, err = s.liandongSettings(ctx)
		if err != nil {
			return nil, err
		}
	}
	p := s.presence.Load()
	if p == nil || time.Now().After(p.until) {
		return nil, errLDOffline
	}
	prices := make(map[int]int, len(p.prices))
	for k, v := range p.prices {
		prices[k] = v
	}
	return &LiandongCatalog{Name: name, Channel: ldNative, Fee: p.feeRate, Faces: append([]int{}, p.faces...), Prices: prices}, nil
}
func (s *CatfkService) AssistantOrder(ctx context.Context, uid int64, face int, expected json.Number) (*CatfkPayment, error) {
	return s.AssistantOrderWithCoupon(ctx, uid, face, 0, expected)
}
func (s *CatfkService) AssistantOrderWithCoupon(ctx context.Context, uid int64, face int, couponID int64, expected json.Number) (*CatfkPayment, error) {
	goods := ldGoods(face)
	if uid <= 0 || goods == "" || couponID < 0 || !catfkCheckoutAmount.MatchString(expected.String()) {
		return nil, errLDInvalid
	}
	cat, err := s.AssistantCatalog(ctx, false)
	if err != nil {
		return nil, err
	}
	i := sort.SearchInts(cat.Faces, face)
	if i >= len(cat.Faces) || cat.Faces[i] != face {
		return nil, errLDOffline
	}
	origFen := cat.Prices[face]
	if !ldValidFen(face, origFen) {
		return nil, errLDInvalid
	}
	q, err := s.quoteLiandongOrder(ctx, uid, face, origFen, cat.Fee, couponID)
	if err != nil {
		return nil, err
	}
	if normalizeCatfkAmount(expected.String()) != normalizeCatfkAmount(liandongFormatFen(q.payFen).String()) {
		return nil, errLDInvalid
	}
	db := s.redeem.entClient
	rows, err := db.QueryContext(ctx, `SELECT id,goods_key,phase,COALESCE(pay_fen,0),COALESCE(coupon_id,0) FROM liandong_tasks WHERE user_id=$1 AND channel='WeixinNative' AND phase NOT IN ('redeemed','closed')`, uid)
	if err != nil {
		return nil, errLDOffline
	}
	var exID, exGoods, exPhase string
	var exPayFen int
	var exCouponID int64
	hasActive := rows.Next() && rows.Scan(&exID, &exGoods, &exPhase, &exPayFen, &exCouponID) == nil
	rows.Close()
	if hasActive {
		if exGoods != goods || exPayFen != q.payFen || exCouponID != couponID {
			if exPhase == "queued" {
				_ = s.closeQueuedLiandongTasks(ctx, `SELECT id,COALESCE(payment_order_id,0) FROM liandong_tasks WHERE id=$1 AND phase='queued'`, exID)
				hasActive = false
			} else {
				return nil, infraerrors.Conflict("LIANDONG_ACTIVE_ORDER", "您有一笔待处理的微信订单，请先完成支付或点击取消未付款订单")
			}
		}
	}
	now := time.Now().Unix()
	if !hasActive {
		id := ldID()
		tx, txErr := db.Tx(ctx)
		if txErr != nil {
			return nil, errLDOffline
		}
		txCtx := dbent.NewTxContext(ctx, tx)
		email, uname := "", ""
		if u, uErr := tx.User.Get(txCtx, uid); uErr == nil && u != nil {
			email, uname = u.Email, u.Username
		}
		snap := map[string]any{"currency": "CNY", "provider_key": "liandong", "paid_principal_cny": q.principalCNY}
		if couponID > 0 {
			snap["recharge_coupon_id"] = couponID
		}
		po, poErr := tx.PaymentOrder.Create().
			SetUserID(uid).
			SetUserEmail(email).
			SetUserName(uname).
			SetAmount(float64(q.creditedCents) / 100.0).
			SetPayAmount(float64(q.payFen) / 100.0).
			SetFeeRate(float64(cat.Fee)).
			SetBonusAmount(float64(q.bonusCents) / 100.0).
			SetRechargeCode("").
			SetOutTradeNo("ld_" + id).
			SetPaymentType("liandong_store_pilot").
			SetPaymentTradeNo("").
			SetOrderType(payment.OrderTypeBalance).
			SetProviderKey("liandong").
			SetProviderSnapshot(snap).
			SetStatus(OrderStatusPending).
			SetExpiresAt(time.Now().Add(30 * time.Minute)).
			SetClientIP("").
			SetSrcHost("spake404api.me").
			Save(txCtx)
		if poErr != nil {
			_ = tx.Rollback()
			return nil, errLDOffline
		}
		if couponID > 0 {
			nowTime := time.Now()
			claimRes, cErr := tx.Client().ExecContext(txCtx, `UPDATE user_recharge_coupons SET status='reserved',order_id=$2 WHERE id=$1 AND user_id=$3 AND status='available' AND expires_at>$4`, couponID, po.ID, uid, nowTime)
			if cErr != nil {
				_ = tx.Rollback()
				return nil, errLDOffline
			}
			if n, _ := claimRes.RowsAffected(); n != 1 {
				_ = tx.Rollback()
				return nil, coupon.ErrUnavailable
			}
			if _, cErr = tx.Client().ExecContext(txCtx, `INSERT INTO recharge_coupon_orders(order_id,coupon_id,user_id,original_amount,discount_amount,bonus_amount,currency,status) VALUES($1,$2,$3,$4,$5,$6,'CNY','reserved')`, po.ID, couponID, uid, q.inputAmount, float64(q.discountFen)/100.0, q.couponBonus); cErr != nil {
				_ = tx.Rollback()
				return nil, errLDOffline
			}
		}
		insRes, insErr := tx.Client().ExecContext(txCtx, `INSERT INTO liandong_tasks(id,user_id,goods_key,phase,created_sec,due_sec,channel,pay_fen,orig_fen,discount_fen,credited_cents,bonus_cents,coupon_id,payment_order_id) VALUES($1,$2,$3,'queued',$4,$5,'WeixinNative',$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`,
			id, uid, goods, now, now, q.payFen, q.origFen, q.discountFen, q.creditedCents, q.bonusCents, couponID, po.ID)
		if insErr != nil {
			_ = tx.Rollback()
			return nil, errLDOffline
		}
		if n, _ := insRes.RowsAffected(); n != 1 {
			_ = tx.Rollback()
		} else if err = tx.Commit(); err != nil {
			return nil, errLDOffline
		}
	}
	// A lost HTTP response must reuse the outstanding order, never create a second one.
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(180 * time.Millisecond)
	defer ticker.Stop()
	var pinned string
	for {
		rows, e := db.QueryContext(ctx, `SELECT id,goods_key,phase,COALESCE(trade_no,''),COALESCE(native_qr,''),COALESCE(pay_fen,0),COALESCE(coupon_id,0) FROM liandong_tasks WHERE user_id=$1 AND channel='WeixinNative' AND phase NOT IN ('redeemed','closed')`, uid)
		if e != nil {
			return nil, errLDOffline
		}
		var current, key, phase, trade, qr string
		var lockedFen int
		var lockedCoupon int64
		ok := rows.Next() && rows.Scan(&current, &key, &phase, &trade, &qr, &lockedFen, &lockedCoupon) == nil
		rows.Close()
		if lockedFen <= 0 {
			lockedFen = q.payFen
		}
		if !ok || key != goods || lockedFen != q.payFen || lockedCoupon != couponID || (pinned != "" && pinned != current) {
			return nil, errLDInvalid
		}
		pinned = current
		if phase == "paid" {
			return nil, errLDWaiting
		}
		if phase == "pending" && catfkTradePattern.MatchString(trade) && ldQR.MatchString(qr) {
			return &CatfkPayment{TradeNo: trade, Total: liandongFormatFen(lockedFen), QRCode: qr}, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, errLDWaiting
		case <-ticker.C:
		}
	}
}
func (s *CatfkService) AssistantCheck(ctx context.Context, uid int64, trade string) (*CatfkOrder, error) {
	if !catfkTradePattern.MatchString(trade) {
		return nil, errLDInvalid
	}
	rows, err := s.redeem.entClient.QueryContext(ctx, `SELECT phase,COALESCE(native_qr,'') FROM liandong_tasks WHERE user_id=$1 AND trade_no=$2 AND channel='WeixinNative'`, uid, trade)
	if err != nil {
		return nil, errLDOffline
	}
	var phase, qr string
	ok := rows.Next() && rows.Scan(&phase, &qr) == nil
	rows.Close()
	if !ok {
		return nil, errLDInvalid
	}
	if phase == "closed" {
		return &CatfkOrder{Status: "closed"}, nil
	}
	result, err := s.load(ctx, uid, liandongURL, trade)
	if err != nil {
		return nil, err
	}
	if phase == "pending" && result.Status == "pending" && ldQR.MatchString(qr) {
		result.NativeQR = qr
	}
	return result, nil
}
func (s *CatfkService) AssistantCancel(ctx context.Context, uid int64, trade string) (*CatfkOrder, error) {
	if uid <= 0 || !catfkTradePattern.MatchString(trade) {
		return nil, errLDInvalid
	}
	db := s.redeem.entClient
	_ = s.closeQueuedLiandongTasks(ctx, `SELECT id,COALESCE(payment_order_id,0) FROM liandong_tasks WHERE user_id=$1 AND channel='WeixinNative' AND phase='queued'`, uid)
	rows, err := db.QueryContext(ctx, `SELECT id,phase FROM liandong_tasks WHERE user_id=$1 AND trade_no=$2 AND channel='WeixinNative'`, uid, trade)
	if err != nil {
		return nil, errLDOffline
	}
	var id, phase string
	ok := rows.Next() && rows.Scan(&id, &phase) == nil
	rows.Close()
	if !ok {
		return nil, errLDInvalid
	}
	if phase == "closed" {
		return &CatfkOrder{Status: "closed"}, nil
	}
	if phase == "paid" || phase == "redeemed" {
		return s.AssistantCheck(ctx, uid, trade)
	}
	now := time.Now().Unix()
	if _, err = db.ExecContext(ctx, `UPDATE liandong_tasks SET cancel_req=TRUE,due_sec=$1 WHERE id=$2 AND phase='pending'`, now, id); err != nil {
		return nil, errLDOffline
	}
	deadline := time.NewTimer(9 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		order, e := s.AssistantCheck(ctx, uid, trade)
		if e != nil {
			return nil, e
		}
		if order.Status != "pending" {
			return order, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return order, nil
		case <-ticker.C:
		}
	}
}
func (s *CatfkService) AssistantPoll(ctx context.Context, h LiandongHeartbeat) (*LiandongTask, error) {
	if h.Channel != ldNative {
		return nil, errLDInvalid
	}
	p := &liandongPresence{prices: make(map[int]int)}
	if h.Ready {
		feeRate := 3
		if h.FeeRate != nil {
			if *h.FeeRate < 0 || *h.FeeRate > 10 {
				return nil, errLDInvalid
			}
			feeRate = *h.FeeRate
		} else if len(h.Prices) > 0 {
			feeRate = 0
		}
		p.feeRate = feeRate
		p.until = time.Now().Add(15 * time.Second)
		for _, face := range h.Faces {
			if ldGoods(face) == "" || len(p.faces) >= len(liandongFaces) {
				return nil, errLDInvalid
			}
			fen := face * (100 + feeRate)
			if len(h.Prices) > 0 {
				var ok bool
				fen, ok = h.Prices[face]
				if !ok || !ldValidFen(face, fen) {
					return nil, errLDInvalid
				}
			}
			p.prices[face] = fen
			p.faces = append(p.faces, face)
		}
		if len(h.Prices) > len(p.faces) {
			return nil, errLDInvalid
		}
		sort.Ints(p.faces)
	}
	s.presence.Store(p)
	db := s.redeem.entClient
	now := time.Now().Unix()
	canCreate := false
	if h.Ready && LiandongPilot() {
		_, e := s.liandongSettings(ctx)
		canCreate = e == nil
	}
	// Expire only jobs never handed to a worker. Uncertain creates require
	// lookup by the same id, never blind creation with a fresh reference.
	if err := s.closeQueuedLiandongTasks(ctx, `SELECT id,COALESCE(payment_order_id,0) FROM liandong_tasks WHERE phase='queued' AND created_sec<$1`, now-60); err != nil {
		return nil, errLDOffline
	}
	rows, err := db.QueryContext(ctx, `SELECT id,goods_key,phase,COALESCE(trade_no,''),COALESCE(cancel_req,FALSE),COALESCE(pay_fen,0),COALESCE(orig_fen,0),COALESCE(discount_fen,0),COALESCE(payment_order_id,0) FROM liandong_tasks WHERE channel='WeixinNative' AND phase NOT IN ('redeemed','closed') AND due_sec<=$1 AND (phase!='queued' OR $2) ORDER BY CASE WHEN phase='queued' OR COALESCE(cancel_req,FALSE) THEN 0 WHEN phase='paid' THEN 1 ELSE 2 END,due_sec,created_sec,id LIMIT 1`, now, canCreate)
	if err != nil {
		return nil, errLDOffline
	}
	var task LiandongTask
	var phase string
	var payFen, origFen, discountFen int
	var paymentOrderID int64
	if !rows.Next() {
		e := rows.Err()
		rows.Close()
		return nil, e
	}
	err = rows.Scan(&task.ID, &task.Goods, &phase, &task.Trade, &task.Cancel, &payFen, &origFen, &discountFen, &paymentOrderID)
	rows.Close()
	if err != nil {
		return nil, errLDOffline
	}
	task.Channel = ldNative
	task.Face = liandongFaces[task.Goods]
	if payFen <= 0 {
		payFen = task.Face * 103
	}
	if origFen <= 0 {
		origFen = payFen + discountFen
	}
	task.OrigFen = origFen
	task.DiscountFen = discountFen
	task.Fen = payFen
	if task.Face == 0 || !ldValidFen(task.Face, origFen) || discountFen < 0 || discountFen >= origFen || !ldValidPayFen(task.Face, task.Fen) {
		return nil, errLDInvalid
	}
	if phase == "paid" {
		if err := s.finishAssistantCredit(ctx, task.ID); err != nil {
			return nil, errLDOffline
		}
	}
	task.Action = "check"
	next := phase
	if phase == "queued" {
		i := sort.SearchInts(p.faces, task.Face)
		if i >= len(p.faces) || p.faces[i] != task.Face || p.prices[task.Face] != origFen {
			return nil, s.closeQueuedLiandongTasks(ctx, `SELECT id,COALESCE(payment_order_id,0) FROM liandong_tasks WHERE id=$1 AND phase='queued'`, task.ID)
		}
		task.Action = "create"
		next = "creating"
	} else if phase == "creating" {
		task.Action = "recover"
	}
	task.Lease = ldID()
	result, err := db.ExecContext(ctx, `UPDATE liandong_tasks SET lease=$1,due_sec=$2,phase=$3 WHERE id=$4 AND phase=$5 AND due_sec<=$6`, task.Lease, now+30, next, task.ID, phase, now)
	if err != nil {
		return nil, errLDOffline
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return nil, e
	}
	return &task, nil
}

// A report can advance only its leased order. The card is passed directly
// to the redemption transaction, never written to the task or returned to UI.
func (s *CatfkService) AssistantReport(ctx context.Context, r LiandongReceipt) error {
	if r.Channel != ldNative {
		return errLDInvalid
	}
	if r.State == "pending" {
		if r.Paid || !ldQR.MatchString(r.NativeQR) {
			return errLDInvalid
		}
	} else if r.NativeQR != "" {
		return errLDInvalid
	}
	if (r.State == "paid" || r.State == "delivered") && (!r.Paid || r.Refunded == nil || *r.Refunded) {
		return errLDInvalid
	}
	if r.State == "closed" && r.Paid {
		return errLDInvalid
	}
	face := liandongFaces[r.Goods]
	if len(r.ID) != 32 || len(r.Lease) != 32 || face == 0 || !ldValidPayFen(face, r.Fen) || r.Quantity != 1 || !catfkTradePattern.MatchString(r.Trade) || len(r.Card) > 256 || ((r.State == "delivered") != (r.Card != "")) {
		return errLDInvalid
	}
	db := s.redeem.entClient
	tx, err := db.Tx(ctx)
	if err != nil {
		return errLDOffline
	}
	defer tx.Rollback()
	client := tx.Client()
	now := time.Now().Unix()
	nextDue := now + 3
	if r.State == "paid" || r.State == "delivered" {
		nextDue = now + 1
	}
	// Take the row lock and consume the lease in the same transaction as binding.
	result, err := client.ExecContext(ctx, `UPDATE liandong_tasks SET lease='',due_sec=$1 WHERE id=$2 AND lease=$3 AND channel='WeixinNative' AND goods_key=$4 AND due_sec>$5 AND phase IN ('creating','pending','paid')`, nextDue, r.ID, r.Lease, r.Goods, now)
	if err != nil {
		return errLDOffline
	}
	if count, e := result.RowsAffected(); e != nil || count != 1 {
		return errLDInvalid
	}
	rows, err := client.QueryContext(ctx, `SELECT user_id,phase,COALESCE(trade_no,''),COALESCE(pay_fen,0),COALESCE(credited_cents,0),COALESCE(bonus_cents,0),COALESCE(coupon_id,0),COALESCE(payment_order_id,0) FROM liandong_tasks WHERE id=$1`, r.ID)
	if err != nil {
		return errLDOffline
	}
	var uid int64
	var phase, trade string
	var expectedFen, creditedCents, bonusCents int
	var couponID, paymentOrderID int64
	found := rows.Next() && rows.Scan(&uid, &phase, &trade, &expectedFen, &creditedCents, &bonusCents, &couponID, &paymentOrderID) == nil
	rows.Close()
	if expectedFen <= 0 {
		expectedFen = face * 103
	}
	if !found || r.Fen != expectedFen {
		return errLDInvalid
	}
	if phase == "creating" {
		if trade != "" {
			return errLDInvalid
		}
		_, err = client.ExecContext(ctx, `INSERT INTO catfk_orders(trade_no,user_id,shop_url,goods_key,quantity,visitor_id) VALUES($1,$2,$3,$4,1,$5)`, r.Trade, uid, liandongURL, r.Goods, r.ID)
		if err != nil {
			return errLDInvalid
		}
	} else if trade != r.Trade {
		return errLDInvalid
	}
	next := r.State
	switch r.State {
	case "closed":
		if phase != "pending" && phase != "creating" {
			return errLDInvalid
		}
		if paymentOrderID > 0 {
			txCtx := dbent.NewTxContext(ctx, tx)
			if err = cancelLiandongPaymentOrderTx(txCtx, client, paymentOrderID); err != nil {
				return errLDOffline
			}
		}
	case "pending":
		if phase == "paid" {
			return errLDInvalid
		}
		if paymentOrderID > 0 {
			_, _ = client.PaymentOrder.Update().
				Where(paymentorder.IDEQ(paymentOrderID), paymentorder.StatusEQ(OrderStatusPending)).
				SetPaymentTradeNo(r.Trade).
				SetQrCode(r.NativeQR).
				Save(dbent.NewTxContext(ctx, tx))
		}
	case "paid", "delivered":
		next = "paid"
		_, err = client.ExecContext(ctx, `UPDATE catfk_orders SET status='paid' WHERE trade_no=$1 AND user_id=$2 AND shop_url=$3 AND goods_key=$4 AND status='pending'`, r.Trade, uid, liandongURL, r.Goods)
		if err != nil {
			return errLDOffline
		}
		if paymentOrderID > 0 {
			_, _ = client.PaymentOrder.Update().
				Where(paymentorder.IDEQ(paymentOrderID), paymentorder.StatusEQ(OrderStatusPending)).
				SetPaymentTradeNo(r.Trade).
				SetPaidAt(time.Now()).
				Save(dbent.NewTxContext(ctx, tx))
		}
	default:
		return errLDInvalid
	}
	_, err = client.ExecContext(ctx, `UPDATE liandong_tasks SET phase=$1,trade_no=$2,native_qr=NULLIF($4,'') WHERE id=$3`, next, r.Trade, r.ID, r.NativeQR)
	if err != nil {
		return errLDInvalid
	}
	if err = tx.Commit(); err != nil {
		return errLDOffline
	}
	if r.State != "delivered" {
		return nil
	}
	if err = s.liandongService().creditLiandongTask(ctx, r.ID, uid, r.Trade, r.Card, face, creditedCents, bonusCents, couponID, paymentOrderID); err != nil {
		return err
	}
	return s.finishAssistantCredit(ctx, r.ID)
}

func (s *CatfkService) creditLiandongTask(ctx context.Context, taskID string, uid int64, trade, card string, face, creditedCents, bonusCents int, couponID, paymentOrderID int64) error {
	card = strings.TrimSpace(card)
	if card == "" || face <= 0 {
		return errCatfkUpstream
	}
	if creditedCents <= 0 {
		creditedCents = face * 100
	}
	if bonusCents < 0 {
		bonusCents = 0
	}
	creditedAmount := math.Round(float64(creditedCents)) / 100.0
	bonusAmount := math.Round(float64(bonusCents)) / 100.0
	tx, err := s.redeem.entClient.Tx(ctx)
	if err != nil {
		return errCatfkUpstream
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	claimed, err := tx.Client().ExecContext(txCtx, `UPDATE catfk_orders SET status='redeemed', amount=$4, redeemed_at=CURRENT_TIMESTAMP WHERE trade_no=$1 AND user_id=$2 AND shop_url=$3 AND status='paid'`, trade, uid, liandongURL, creditedAmount)
	if err != nil {
		return errCatfkUpstream
	}
	count, err := claimed.RowsAffected()
	if err != nil {
		return errCatfkUpstream
	}
	if count == 0 {
		return nil
	}
	code, err := s.redeem.redeemRepo.GetByCode(txCtx, card)
	if err != nil || code == nil || !code.CanUse() || code.Type != RedeemTypeBalance || code.Value <= 0 || code.Value != float64(face) {
		return errCatfkUpstream
	}
	if err := s.redeem.redeemRepo.Use(txCtx, code.ID, uid); err != nil {
		return errCatfkUpstream
	}
	if err := s.redeem.userRepo.UpdateBalance(txCtx, uid, creditedAmount); err != nil {
		return errCatfkUpstream
	}
	now := time.Now()
	if extraBonus := math.Round((creditedAmount-code.Value)*100) / 100; extraBonus > 0 && len(taskID) >= 29 {
		if _, err := tx.RedeemCode.Create().
			SetCode("LDB" + taskID[:29]).
			SetType("admin_balance").
			SetValue(extraBonus).
			SetStatus(StatusUsed).
			SetUsedBy(uid).
			SetUsedAt(now).
			SetNotes(fmt.Sprintf("链动微信充值赠送 (%s)", trade)).
			Save(txCtx); err != nil {
			return errCatfkUpstream
		}
	}
	if paymentOrderID > 0 {
		order, e := tx.PaymentOrder.Get(txCtx, paymentOrderID)
		if e != nil || order.UserID != uid || order.OrderType != payment.OrderTypeBalance {
			return errCatfkUpstream
		}
		if err := s.redeem.lottery.RecordPaymentOrderTx(txCtx, uid, paymentOrderID, creditedAmount, PaymentOrderPaidPrincipalCNY(order), now); err != nil {
			return errCatfkUpstream
		}
		if couponID > 0 {
			usedRes, cErr := tx.Client().ExecContext(txCtx, `UPDATE user_recharge_coupons SET status='used',order_id=$2,used_at=$3 WHERE id=$1 AND user_id=$4 AND ((status='reserved' AND order_id=$2) OR (status='available' AND expires_at>$3))`, couponID, paymentOrderID, now, uid)
			if cErr != nil {
				return errCatfkUpstream
			}
			if n, _ := usedRes.RowsAffected(); n == 1 {
				if _, cErr = tx.Client().ExecContext(txCtx, `UPDATE recharge_coupon_orders SET status='used',used_at=$2 WHERE order_id=$1`, paymentOrderID, now); cErr != nil {
					return errCatfkUpstream
				}
			} else {
				if _, cErr = tx.Client().ExecContext(txCtx, `UPDATE recharge_coupon_orders SET status='conflict' WHERE order_id=$1`, paymentOrderID); cErr != nil {
					return errCatfkUpstream
				}
			}
		}
		if _, err := tx.PaymentOrder.UpdateOneID(paymentOrderID).
			SetStatus(OrderStatusCompleted).
			SetPaymentTradeNo(trade).
			SetRechargeCode(func() string {
				if code.Code != "" {
					return code.Code
				}
				return card
			}()).
			SetPaidAt(now).
			SetCompletedAt(now).
			Save(txCtx); err != nil {
			return errCatfkUpstream
		}
	} else if err := s.redeem.lottery.RecordRechargeTx(txCtx, uid, "redeem", fmt.Sprint(code.ID), creditedAmount); err != nil {
		return errCatfkUpstream
	}
	if _, err := tx.Client().ExecContext(txCtx, `UPDATE liandong_tasks SET phase='redeemed',lease='' WHERE id=$1`, taskID); err != nil {
		return errCatfkUpstream
	}
	if err := tx.Commit(); err != nil {
		return errCatfkUpstream
	}
	s.redeem.invalidateRedeemCaches(ctx, uid, code)
	principal := math.Round(math.Max(creditedAmount-bonusAmount, 0)*100) / 100
	if principal > 0 {
		s.redeem.tryAccrueAffiliateRebateForRedeem(ctx, uid, principal)
	}
	return nil
}

func (s *CatfkService) finishAssistantCredit(ctx context.Context, id string) error {
	_, err := s.redeem.entClient.ExecContext(ctx, `UPDATE liandong_tasks SET phase='redeemed',lease='' WHERE phase='paid' AND id=$1 AND EXISTS (SELECT 1 FROM catfk_orders o WHERE o.trade_no=liandong_tasks.trade_no AND o.user_id=liandong_tasks.user_id AND o.goods_key=liandong_tasks.goods_key AND o.shop_url=$2 AND o.status='redeemed')`, id, liandongURL)
	return err
}
