//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"
)

func bridgeFixture(t *testing.T) (*CatfkService, int64) {
	s, uid := liandongTestService(t)
	m, err := os.ReadFile("../../migrations/436_liandong_assistant.sql")
	require.NoError(t, err)
	_, err = s.redeem.entClient.ExecContext(t.Context(), string(m))
	require.NoError(t, err)
	m, err = os.ReadFile("../../migrations/437_liandong_wechat.sql")
	require.NoError(t, err)
	_, err = s.redeem.entClient.ExecContext(t.Context(), string(m))
	require.NoError(t, err)
	m, err = os.ReadFile("../../migrations/438_liandong_cancel.sql")
	require.NoError(t, err)
	_, err = s.redeem.entClient.ExecContext(t.Context(), string(m))
	require.NoError(t, err)
	m, err = os.ReadFile("../../migrations/439_liandong_pay_fen.sql")
	require.NoError(t, err)
	_, err = s.redeem.entClient.ExecContext(t.Context(), string(m))
	require.NoError(t, err)
	m, err = os.ReadFile("../../migrations/440_liandong_activity_coupons.sql")
	require.NoError(t, err)
	_, err = s.redeem.entClient.ExecContext(t.Context(), string(m))
	require.NoError(t, err)
	s.client.Transport = catfkTransport(func(*http.Request) (*http.Response, error) {
		t.Error("server must not call the shop")
		return nil, errLDOffline
	})
	return s, uid
}

var testBeat = LiandongHeartbeat{Channel: ldNative, Ready: true, Faces: []int{1, 5, 50}}

func pollTask(t *testing.T, s *CatfkService) *LiandongTask {
	t.Helper()
	var job *LiandongTask
	require.Eventually(t, func() bool {
		var err error
		job, err = s.AssistantPoll(t.Context(), testBeat)
		return err == nil && job != nil
	}, 2*time.Second, 20*time.Millisecond)
	return job
}
func nextCheck(t *testing.T, s *CatfkService) {
	_, err := s.redeem.entClient.ExecContext(t.Context(), "UPDATE liandong_tasks SET due_sec=0")
	require.NoError(t, err)
}
func receipt(j *LiandongTask, trade, state, card string) LiandongReceipt {
	qr := ""
	if state == "pending" {
		qr = "weixin://wxpay/bizpayurl?pr=fixtureQR"
	}
	refunded := false
	return LiandongReceipt{Channel: ldNative, NativeQR: qr, Paid: state == "paid" || state == "delivered", Refunded: &refunded, ID: j.ID, Lease: j.Lease, Goods: j.Goods, Fen: j.Fen, Trade: trade, State: state, Quantity: 1, Card: card}
}

type orderReply struct {
	p *CatfkPayment
	e error
}

func submitAsync(ctx context.Context, s *CatfkService, uid int64) chan orderReply {
	result := make(chan orderReply, 1)
	go func() { p, e := s.AssistantOrder(ctx, uid, 1, json.Number("1.03")); result <- orderReply{p, e} }()
	return result
}
func TestLiandongBridge(t *testing.T) {
	s, uid := bridgeFixture(t)
	ctx := t.Context()
	_, err := s.AssistantOrder(ctx, uid, 1, "1.03")
	require.ErrorIs(t, err, errLDOffline)
	_, err = s.AssistantPoll(ctx, testBeat)
	require.NoError(t, err)
	_, err = s.AssistantOrder(ctx, uid, 1, "1.04")
	require.Error(t, err)
	_, err = s.AssistantOrder(ctx, uid, 100, "103")
	require.Error(t, err)
	first := submitAsync(ctx, s, uid)
	job := pollTask(t, s)
	require.Equal(t, "create", job.Action)
	second := submitAsync(ctx, s, uid)
	_, err = s.AssistantOrder(ctx, uid, 5, "5.15")
	require.Error(t, err)
	stale := receipt(job, "tradeA", "pending", "")
	nextCheck(t, s)
	recovered := pollTask(t, s)
	require.Equal(t, "recover", recovered.Action)
	require.Equal(t, job.ID, recovered.ID)
	require.Error(t, s.AssistantReport(ctx, stale))
	ack := receipt(recovered, "tradeA", "pending", "")
	badQR := ack
	badQR.NativeQR = "https://example.invalid/"
	require.Error(t, s.AssistantReport(ctx, badQR))
	badQR = ack
	badQR.Channel = "AlipayPc"
	require.Error(t, s.AssistantReport(ctx, badQR))
	bad := ack
	bad.Fen = 100
	require.Error(t, s.AssistantReport(ctx, bad))
	require.NoError(t, s.AssistantReport(ctx, ack))
	require.Error(t, s.AssistantReport(ctx, ack))
	for _, ch := range []chan orderReply{first, second} {
		got := <-ch
		require.NoError(t, got.e)
		require.Empty(t, got.p.PayURL)
		require.Equal(t, "weixin://wxpay/bizpayurl?pr=fixtureQR", got.p.QRCode)
	}
	_, err = s.AssistantCheck(ctx, uid+1, "tradeA")
	require.Error(t, err)
	t.Setenv("LIANDONG_ADMIN_TEST", "false")
	_, err = s.AssistantOrder(ctx, uid, 1, "1.03")
	require.Error(t, err)
	nextCheck(t, s)
	check := pollTask(t, s)
	require.Equal(t, "check", check.Action)
	require.Error(t, s.AssistantReport(ctx, receipt(check, "tradeB", "delivered", "valid")))
	require.Error(t, s.AssistantReport(ctx, receipt(check, "tradeA", "delivered", "wrong")))
	result, err := s.AssistantCheck(ctx, uid, "tradeA")
	require.NoError(t, err)
	require.Equal(t, "paid", result.Status)
	nextCheck(t, s)
	check = pollTask(t, s)
	require.Error(t, s.AssistantReport(ctx, receipt(check, "tradeA", "closed", "")))
	done := receipt(check, "tradeA", "delivered", "valid")
	noProof := done
	noProof.Paid = false
	require.Error(t, s.AssistantReport(ctx, noProof))
	refunded := true
	noProof = done
	noProof.Refunded = &refunded
	require.Error(t, s.AssistantReport(ctx, noProof))
	require.NoError(t, s.AssistantReport(ctx, done))
	require.Error(t, s.AssistantReport(ctx, done))
	result, err = s.AssistantCheck(ctx, uid, "tradeA")
	require.NoError(t, err)
	require.Equal(t, "redeemed", result.Status)
	u, err := s.redeem.entClient.User.Get(ctx, uid)
	require.NoError(t, err)
	require.Equal(t, 1.0, u.Balance)
	_, err = s.redeem.entClient.ExecContext(ctx, "UPDATE liandong_tasks SET phase='paid',due_sec=0")
	require.NoError(t, err)
	again, err := s.AssistantPoll(ctx, testBeat)
	require.NoError(t, err)
	require.Nil(t, again)
}
func TestLiandongTwoOwners(t *testing.T) {
	s, uid := bridgeFixture(t)
	ctx := t.Context()
	bob, err := s.redeem.entClient.User.Create().SetEmail("bob@example.org").SetPasswordHash("test").Save(ctx)
	require.NoError(t, err)
	_, err = s.AssistantPoll(ctx, testBeat)
	require.NoError(t, err)
	first := submitAsync(ctx, s, uid)
	a := pollTask(t, s)
	second := submitAsync(ctx, s, bob.ID)
	b := pollTask(t, s)
	require.NotEqual(t, a.ID, b.ID)
	require.NoError(t, s.AssistantReport(ctx, receipt(b, "tradeB", "pending", "")))
	require.Error(t, s.AssistantReport(ctx, receipt(a, "tradeB", "pending", "")))
	require.NoError(t, s.AssistantReport(ctx, receipt(a, "tradeA", "pending", "")))
	require.Equal(t, "tradeA", (<-first).p.TradeNo)
	require.Equal(t, "tradeB", (<-second).p.TradeNo)
	_, err = s.AssistantCheck(ctx, bob.ID, "tradeA")
	require.Error(t, err)
}

// Cross-process contract test. No outbound Internet or real shop adapter.
func TestLiandongAssistantProcess(t *testing.T) {
	if os.Getenv("LD_BRIDGE_TEST") != "1" {
		t.Skip("opt in to local Python integration")
	}
	s, uid := bridgeFixture(t)
	key := ldID() + ldID()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/liandong-assistant/poll", func(w http.ResponseWriter, r *http.Request) {
		var h LiandongHeartbeat
		if r.Header.Get("Authorization") != "Bearer "+key || json.NewDecoder(r.Body).Decode(&h) != nil {
			w.WriteHeader(403)
			return
		}
		task, err := s.AssistantPoll(r.Context(), h)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"task": task})
	})
	mux.HandleFunc("/api/v1/liandong-assistant/report", func(w http.ResponseWriter, r *http.Request) {
		var report LiandongReceipt
		if r.Header.Get("Authorization") != "Bearer "+key || json.NewDecoder(r.Body).Decode(&report) != nil {
			w.WriteHeader(403)
			return
		}
		if err := s.AssistantReport(r.Context(), report); err != nil {
			w.WriteHeader(409)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"accepted": true})
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 16*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python", "-B", "../../../tools/liandong/check_bridge.py")
	cmd.Env = append(os.Environ(), "LD_FIXTURE_ORIGIN="+server.URL, "LD_FIXTURE_TOKEN="+key)
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	require.Eventually(t, func() bool { return s.presence.Load() != nil }, 4*time.Second, 20*time.Millisecond)
	pay, err := s.AssistantOrder(ctx, uid, 1, "1.03")
	require.NoError(t, err)
	require.Equal(t, "weixin://wxpay/bizpayurl?pr=fixtureQR", pay.QRCode)
	require.Equal(t, "fixture-bridge", pay.TradeNo)
	require.NoError(t, <-done)
	order, err := s.AssistantCheck(ctx, uid, pay.TradeNo)
	require.NoError(t, err)
	require.Equal(t, "redeemed", order.Status)
	require.Equal(t, 1.0, order.Amount)
}

func TestLiandongRecoveryAfterBuyerPaid(t *testing.T) {
	s, uid := bridgeFixture(t)
	ctx := t.Context()
	_, err := s.AssistantPoll(ctx, testBeat)
	require.NoError(t, err)
	submitted := submitAsync(ctx, s, uid)
	original := pollTask(t, s)
	nextCheck(t, s)
	recovered := pollTask(t, s)
	require.Equal(t, "recover", recovered.Action)
	require.Equal(t, original.ID, recovered.ID)
	require.NoError(t, s.AssistantReport(ctx, receipt(recovered, "foundPaid", "delivered", "valid")))
	got := <-submitted
	require.Nil(t, got.p, "do not issue a cashier after discovering payment")
	require.Error(t, got.e)
	credited, err := s.AssistantCheck(ctx, uid, "foundPaid")
	require.NoError(t, err)
	require.Equal(t, "redeemed", credited.Status)
	require.Equal(t, 1.0, credited.Amount)
	require.Error(t, s.AssistantReport(ctx, receipt(original, "foundPaid", "pending", "")))
}

func TestLiandongCancelUnpaidViaWorker(t *testing.T) {
	s, uid := bridgeFixture(t)
	ctx := t.Context()
	_, err := s.AssistantPoll(ctx, testBeat)
	require.NoError(t, err)
	sub := submitAsync(ctx, s, uid)
	job := pollTask(t, s)
	require.NoError(t, s.AssistantReport(ctx, receipt(job, "tradeCancel", "pending", "")))
	got := <-sub
	require.NoError(t, got.e)
	cancelled := make(chan *CatfkOrder, 1)
	go func() {
		o, e := s.AssistantCancel(ctx, uid, "tradeCancel")
		require.NoError(t, e)
		cancelled <- o
	}()
	check := pollTask(t, s)
	require.True(t, check.Cancel)
	require.NoError(t, s.AssistantReport(ctx, receipt(check, "tradeCancel", "closed", "")))
	out := <-cancelled
	require.Equal(t, "closed", out.Status)
}

func TestLiandongActivityDiscountedQuoteAndZeroFee(t *testing.T) {
	s, uid := bridgeFixture(t)
	ctx := t.Context()
	zero := 0
	beat := LiandongHeartbeat{
		Channel: ldNative,
		Ready:   true,
		Faces:   []int{1, 50},
		Prices:  map[int]int{1: 100, 50: 4464},
		FeeRate: &zero,
	}
	_, err := s.AssistantPoll(ctx, beat)
	require.NoError(t, err)
	cat, err := s.AssistantCatalog(ctx, false)
	require.NoError(t, err)
	require.Equal(t, 0, cat.Fee)
	require.Equal(t, 4464, cat.Prices[50])
	_, err = s.AssistantOrder(ctx, uid, 50, json.Number("51.50"))
	require.Error(t, err)
	reply := make(chan orderReply, 1)
	go func() {
		p, e := s.AssistantOrder(ctx, uid, 50, json.Number("44.64"))
		reply <- orderReply{p, e}
	}()
	var job *LiandongTask
	require.Eventually(t, func() bool {
		var e error
		job, e = s.AssistantPoll(ctx, beat)
		return e == nil && job != nil
	}, 2*time.Second, 20*time.Millisecond)
	require.Equal(t, 50, job.Face)
	require.Equal(t, 4464, job.Fen)
	require.NoError(t, s.AssistantReport(ctx, receipt(job, "tradeAct50", "pending", "")))
	got := <-reply
	require.NoError(t, got.e)
	require.Equal(t, json.Number("44.64"), got.p.Total)
	nextCheck(t, s)
	chk, err := s.AssistantPoll(ctx, beat)
	require.NoError(t, err)
	require.Equal(t, 4464, chk.Fen)
	require.NoError(t, s.AssistantReport(ctx, receipt(chk, "tradeAct50", "delivered", "wrong")))
	done, err := s.AssistantCheck(ctx, uid, "tradeAct50")
	require.NoError(t, err)
	require.Equal(t, "redeemed", done.Status)
	require.Equal(t, 50.0, done.Amount)
}

func TestLiandongBonusModeExtraCreditCouponSyncAndPaymentOrders(t *testing.T) {
	s, uid := bridgeFixture(t)
	ctx := t.Context()
	db := s.redeem.entClient
	_, err := db.ExecContext(ctx, `
		CREATE TABLE user_recharge_coupons (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			template_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			snapshot TEXT NOT NULL,
			source TEXT NOT NULL,
			source_key TEXT NOT NULL UNIQUE,
			status TEXT NOT NULL DEFAULT 'available',
			order_id INTEGER,
			expires_at DATETIME NOT NULL,
			used_at DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE recharge_coupon_orders (
			order_id INTEGER PRIMARY KEY,
			coupon_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			original_amount REAL NOT NULL,
			discount_amount REAL NOT NULL DEFAULT 0,
			bonus_amount REAL NOT NULL DEFAULT 0,
			currency TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'reserved',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			used_at DATETIME
		);
	`)
	require.NoError(t, err)

	stub := s.settings.settingRepo.(*paymentConfigSettingRepoStub)
	stub.values[SettingBalanceRechargeMult] = "1"
	stub.values[SettingRechargeBonusMode] = "bonus"
	stub.values[SettingRechargeBonusTiers] = `[{"min_amount":20,"bonus_percent":10},{"min_amount":50,"bonus_percent":12},{"min_amount":100,"bonus_percent":13}]`

	// 1. In bonus mode, shop product targets stay at nominal face (5000 fen = ¥50.00, not discounted).
	targets := s.AssistantTargets(ctx)
	require.Equal(t, 5000, targets["ube62u"])
	require.Equal(t, 10000, targets["1zwblc"])
	require.Equal(t, 20000, targets["c3m0iv"])
	require.Equal(t, 50000, targets["h99tlh"])
	require.Equal(t, 100000, targets["bkpse6"])

	// Insert an available stackable ¥5 off ¥50 site coupon for uid.
	snap := `{"id":1,"name":"五元Token优惠券","kind":"fixed","currency":"CNY","min_amount":50,"value":5,"max_discount":5,"valid_days":7,"stackable":true,"enabled":true}`
	_, err = db.ExecContext(ctx, `INSERT INTO user_recharge_coupons(id,template_id,user_id,snapshot,source,source_key,status,expires_at) VALUES(11,1,$1,$2,'lottery','k1','available',$3)`,
		uid, snap, time.Now().Add(24*time.Hour))
	require.NoError(t, err)

	zero := 0
	beat := LiandongHeartbeat{
		Channel: ldNative,
		Ready:   true,
		Faces:   []int{1, 5, 10, 30, 50, 100, 200, 500, 1000},
		Prices:  map[int]int{1: 100, 5: 500, 10: 1000, 30: 3000, 50: 5000, 100: 10000, 200: 20000, 500: 50000, 1000: 100000},
		FeeRate: &zero,
	}
	_, err = s.AssistantPoll(ctx, beat)
	require.NoError(t, err)

	// 2. Place a $50 order using coupon #11 (pay ¥45.00), then cancel unpaid -> coupon returns to 'available' and payment_orders is CANCELLED.
	reply1 := make(chan orderReply, 1)
	go func() {
		p, e := s.AssistantOrderWithCoupon(ctx, uid, 50, 11, json.Number("45.00"))
		reply1 <- orderReply{p, e}
	}()
	var job1 *LiandongTask
	require.Eventually(t, func() bool {
		var e error
		job1, e = s.AssistantPoll(ctx, beat)
		return e == nil && job1 != nil
	}, 2*time.Second, 20*time.Millisecond)
	require.Equal(t, 5000, job1.OrigFen)
	require.Equal(t, 500, job1.DiscountFen)
	require.Equal(t, 4500, job1.Fen)
	require.NoError(t, s.AssistantReport(ctx, receipt(job1, "tradeCpCancel", "pending", "")))
	got1 := <-reply1
	require.NoError(t, got1.e)
	require.Equal(t, json.Number("45.00"), got1.p.Total)

	var cpStatus string
	rows, err := db.QueryContext(ctx, `SELECT status FROM user_recharge_coupons WHERE id=11`)
	require.NoError(t, err)
	require.True(t, rows.Next())
	require.NoError(t, rows.Scan(&cpStatus))
	rows.Close()
	require.Equal(t, "reserved", cpStatus)

	cancelled := make(chan *CatfkOrder, 1)
	go func() {
		o, e := s.AssistantCancel(ctx, uid, "tradeCpCancel")
		require.NoError(t, e)
		cancelled <- o
	}()
	var chkCancel *LiandongTask
	require.Eventually(t, func() bool {
		var e error
		chkCancel, e = s.AssistantPoll(ctx, beat)
		return e == nil && chkCancel != nil
	}, 2*time.Second, 20*time.Millisecond)
	require.True(t, chkCancel.Cancel)
	require.NoError(t, s.AssistantReport(ctx, receipt(chkCancel, "tradeCpCancel", "closed", "")))
	require.Equal(t, "closed", (<-cancelled).Status)

	rows, err = db.QueryContext(ctx, `SELECT status FROM user_recharge_coupons WHERE id=11`)
	require.NoError(t, err)
	require.True(t, rows.Next())
	require.NoError(t, rows.Scan(&cpStatus))
	rows.Close()
	require.Equal(t, "available", cpStatus)

	// 3. Re-order $50 with released coupon #11 (pay ¥45.00) and deliver $50 card -> credits $56.00 ($50 + $6 extra bonus!), consumes coupon, completes payment_orders.
	reply2 := make(chan orderReply, 1)
	go func() {
		p, e := s.AssistantOrderWithCoupon(ctx, uid, 50, 11, json.Number("45.00"))
		reply2 <- orderReply{p, e}
	}()
	var job2 *LiandongTask
	require.Eventually(t, func() bool {
		var e error
		job2, e = s.AssistantPoll(ctx, beat)
		return e == nil && job2 != nil
	}, 2*time.Second, 20*time.Millisecond)
	require.NoError(t, s.AssistantReport(ctx, receipt(job2, "tradeCpPaid", "pending", "")))
	require.NoError(t, (<-reply2).e)
	nextCheck(t, s)
	chkPaid, err := s.AssistantPoll(ctx, beat)
	require.NoError(t, err)
	require.NoError(t, s.AssistantReport(ctx, receipt(chkPaid, "tradeCpPaid", "delivered", "wrong")))

	done, err := s.AssistantCheck(ctx, uid, "tradeCpPaid")
	require.NoError(t, err)
	require.Equal(t, "redeemed", done.Status)
	require.Equal(t, 56.0, done.Amount)

	u, err := db.User.Get(ctx, uid)
	require.NoError(t, err)
	require.Equal(t, 56.0, u.Balance)

	rows, err = db.QueryContext(ctx, `SELECT status FROM user_recharge_coupons WHERE id=11`)
	require.NoError(t, err)
	require.True(t, rows.Next())
	require.NoError(t, rows.Scan(&cpStatus))
	rows.Close()
	require.Equal(t, "used", cpStatus)

	orders, err := db.PaymentOrder.Query().All(ctx)
	require.NoError(t, err)
	require.Len(t, orders, 2)
	var completed *dbent.PaymentOrder
	for _, po := range orders {
		if po.Status == OrderStatusCompleted {
			completed = po
		} else {
			require.Equal(t, OrderStatusCancelled, po.Status)
		}
	}
	require.NotNil(t, completed)
	require.Equal(t, 56.0, completed.Amount)
	require.Equal(t, 45.0, completed.PayAmount)
	require.Equal(t, 45.0, completed.ProviderSnapshot["paid_principal_cny"])
	require.Equal(t, 45.0, PaymentOrderPaidPrincipalCNY(completed))
	require.Equal(t, 11.0, completed.BonusAmount)
	require.Equal(t, "wrong", completed.RechargeCode)
	require.Equal(t, "tradeCpPaid", completed.PaymentTradeNo)
}
