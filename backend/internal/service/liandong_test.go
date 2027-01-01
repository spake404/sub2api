//go:build unit

package service

import (
	"context"
	"encoding/json"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
	"net/http"
	"os"
	"testing"
)

func TestLiandongCatalogLive(t *testing.T) {
	if os.Getenv("LD_READONLY_TEST") != "1" {
		t.Skip("opt in to public catalogue and quotes")
	}
	s := NewCatfkService(nil, nil).liandongService()
	shop, err := s.shop(t.Context())
	require.NoError(t, err)
	catalog, err := shop.liandongCatalog(t.Context(), "test")
	require.NoError(t, err)
	t.Log("available faces", catalog.Faces)
	require.NotEmpty(t, catalog.Faces)
	_, _, err = shop.liandongQuote(t.Context(), 1, "1.03")
	require.NoError(t, err)
}
func TestLiandongFailClosed(t *testing.T) {
	t.Setenv("LIANDONG_ADMIN_TEST", "false")
	s := NewCatfkService(nil, nil)
	_, err := s.LiandongProducts(t.Context())
	require.Error(t, err)
	_, err = s.LiandongCreate(t.Context(), 1, 1, "1.03")
	require.Error(t, err)
	shop, err := s.liandongService().shop(t.Context())
	require.NoError(t, err)
	shop.client.Transport = catfkTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "wzyp.cn", r.URL.Host)
		require.Equal(t, liandongURL, r.Referer())
		switch r.URL.Path {
		case "/shopApi/Shop/goodsList":
			return catfkFixtureResponse(200, `{"code":1,"data":{"list":[{"name":"API额度1$","goods_key":"1gnhd6","price":1,"extend":{"stock_count":3,"limit_count":1}},{"name":"API额度50$","goods_key":"ube62u","price":1,"extend":{"stock_count":3,"limit_count":1}}]}}`), nil
		case "/shopApi/Shop/getUserChannel":
			return catfkFixtureResponse(200, `{"code":1,"data":[{"id":1,"code":"AlipayPc","rate":3,"status":1}]}`), nil
		case "/shopApi/Shop/getGoodsPrice":
			return catfkFixtureResponse(200, `{"code":1,"data":{"original_amount":1,"total_amount":1.03}}`), nil
		}
		t.Fatal("unexpected endpoint")
		return nil, nil
	})
	ctx := context.Background()
	_, _, err = shop.liandongQuote(ctx, 50, "51.50")
	require.Error(t, err)
	_, _, err = shop.liandongQuote(ctx, 1, "1.00")
	require.Error(t, err)
	in, p, err := shop.liandongQuote(ctx, 1, "1.03")
	require.NoError(t, err)
	require.Equal(t, "1gnhd6", in.Key)
	require.Equal(t, 1, p["channel_id"])
}

// This opt-in probe never opens the cashier or submits payment. Only a local test DB is used.
func TestLiandongUnpaidPilot(t *testing.T) {
	if os.Getenv("LD_CREATE_ONE_UNPAID_ORDER") != "1" {
		t.Skip("requires explicit opt in")
	}
	s, uid := liandongTestService(t)
	calls := 0
	s.client.Transport = catfkTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/shopApi/Pay/order" {
			calls++
			require.Equal(t, 1, calls)
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	ctx := t.Context()
	p, err := s.LiandongCreate(ctx, uid, 1, "1.03")
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.True(t, p.PayURL == liandongOrigin+"/shopApi/Pay/payment?trade_no="+p.TradeNo)
	status, err := s.LiandongCheck(ctx, uid, p.TradeNo)
	require.NoError(t, err)
	require.Equal(t, "pending", status.Status)
	t.Log("verified unpaid; no cashier launched")
}

func liandongTestService(t *testing.T) (*CatfkService, int64) {
	t.Helper()
	t.Setenv("LIANDONG_ADMIN_TEST", "true")
	ctx := t.Context()
	client := newPaymentConfigServiceTestClient(t)
	m, err := os.ReadFile("../../migrations/431_catfk_orders.sql")
	require.NoError(t, err)
	_, err = client.ExecContext(ctx, string(m))
	require.NoError(t, err)
	// SQLite 夹具补齐 437 的收据列，数组沿用 Catfk 测试的文本表示。
	_, err = client.ExecContext(ctx, "ALTER TABLE catfk_orders ADD COLUMN receipt_redeem_ids TEXT NOT NULL DEFAULT '{}'")
	require.NoError(t, err)
	_, err = client.ExecContext(ctx, "ALTER TABLE catfk_orders ADD COLUMN receipt_paid_amount NUMERIC")
	require.NoError(t, err)
	u, err := client.User.Create().SetEmail("fixture@example.org").SetPasswordHash("fixture").SetBalance(0).Save(ctx)
	require.NoError(t, err)
	users := &mockUserRepo{getByIDUser: &User{ID: u.ID, Email: u.Email}}
	users.updateBalanceFn = func(ctx context.Context, id int64, amount float64) error {
		_, err := dbent.TxFromContext(ctx).Client().User.UpdateOneID(id).AddBalance(amount).Save(ctx)
		return err
	}
	codes := &paymentOrderLifecycleRedeemRepo{codesByCode: map[string]*RedeemCode{
		"valid": {ID: 1, Status: StatusUnused, Type: RedeemTypeBalance, Value: 1},
		"wrong": {ID: 2, Status: StatusUnused, Type: RedeemTypeBalance, Value: 50},
	}}
	settings := &paymentConfigSettingRepoStub{values: map[string]string{SettingPaymentEnabled: "true", SettingLiandongName: "备用充值"}}
	return NewCatfkService(&SettingService{settingRepo: settings}, NewRedeemService(codes, users, nil, nil, nil, client, nil, nil)), u.ID
}

func TestLiandongLifecycle(t *testing.T) {
	s, uid := liandongTestService(t)
	ctx := t.Context()
	paid, card := false, "wrong"
	calls := 0
	var visitor string
	s.client.Transport = catfkTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "wzyp.cn", r.URL.Host)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		var result string
		switch r.URL.Path {
		case "/shopApi/Shop/goodsList":
			result = `{"code":1,"data":{"list":[{"name":"API额度1$","goods_key":"1gnhd6","price":1,"extend":{"stock_count":2,"limit_count":1}}]}}`
		case "/shopApi/Shop/getUserChannel":
			result = `{"code":1,"data":[{"id":1,"code":"AlipayPc","rate":3,"status":1}]}`
		case "/shopApi/Shop/getGoodsPrice":
			result = `{"code":1,"data":{"original_amount":1,"total_amount":1.03}}`
		case "/shopApi/Pay/order":
			calls++
			visitor = r.Header.Get("Visitorid")
			require.NotEmpty(t, visitor)
			require.Equal(t, float64(1), body["channel_id"])
			require.NotContains(t, body["contact"], "@")
			result = `{"code":1,"data":{"trade_no":"testLD","total_amount":1.03,"payurl":"https://wzyp.cn/shopApi/Pay/payment?trade_no=testLD"}}`
		case "/shopApi/Pay/query":
			require.Equal(t, visitor, r.Header.Get("Visitorid"))
			result = `{"code":0}`
			if paid {
				result = `{"code":1}`
			}
		case "/shopApi/Order/info":
			require.Equal(t, visitor, r.Header.Get("Visitorid"))
			result = `{"code":1,"data":{"status":1,"trade_no":"testLD","goods":{"goods_key":"1gnhd6"},"response":{"cards":["` + card + `"]}}}`
		default:
			t.Fatal("Unexpected request")
		}
		return catfkFixtureResponse(200, result), nil
	})
	c, err := s.LiandongProducts(ctx)
	require.NoError(t, err)
	require.Equal(t, "备用充值", c.Name)
	p, err := s.LiandongCreate(ctx, uid, 1, "1.03")
	require.NoError(t, err)
	require.Equal(t, "testLD", p.TradeNo)
	t.Setenv("LIANDONG_ADMIN_TEST", "false")
	_, err = s.LiandongCreate(ctx, uid, 1, "1.03")
	require.Error(t, err)
	_, err = s.LiandongCheck(ctx, uid+1, p.TradeNo)
	require.Error(t, err)
	o, err := s.LiandongCheck(ctx, uid, p.TradeNo)
	require.NoError(t, err)
	require.Equal(t, "pending", o.Status)
	paid = true
	_, err = s.LiandongCheck(ctx, uid, p.TradeNo)
	require.Error(t, err)
	u, err := s.redeem.entClient.User.Get(ctx, uid)
	require.NoError(t, err)
	require.Zero(t, u.Balance)
	card = "valid"
	require.NoError(t, s.liandongService().reconcile(ctx))
	for range 2 {
		o, err = s.LiandongCheck(ctx, uid, p.TradeNo)
		require.NoError(t, err)
		require.Equal(t, "redeemed", o.Status)
		require.Equal(t, float64(1), o.Amount)
	}
	u, err = s.redeem.entClient.User.Get(ctx, uid)
	require.NoError(t, err)
	require.Equal(t, float64(1), u.Balance)
	require.Equal(t, 1, calls)
}

func TestLiandongRejectInteractiveVerification(t *testing.T) {
	s := NewCatfkService(nil, nil)
	s.client.Transport = catfkTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/shopApi/Shop/goodsList", r.URL.Path)
		return catfkFixtureResponse(200, "<html>Aliyun CAPTCHA</html>"), nil
	})
	_, err := s.LiandongProbe(t.Context())
	require.ErrorContains(t, err, "LIANDONG_CHALLENGE")
}

func TestLiandongRejectedCashiersNeverEnterRecovery(t *testing.T) {
	s, uid := liandongTestService(t)
	ctx := t.Context()
	ld := s.liandongService()
	shop, err := ld.shop(ctx)
	require.NoError(t, err)
	input := CatfkPurchase{Key: "1gnhd6", Quantity: 1, ExpectedTotal: "1.03"}
	p := CatfkPayment{TradeNo: "fixture", PayURL: liandongOrigin + "/shopApi/Pay/payment?trade_no=fixture", Total: "1.03"}
	for _, change := range []func(*CatfkPayment){
		func(p *CatfkPayment) { p.Total = "1.00" },
		func(p *CatfkPayment) { p.Total = "" },
		func(p *CatfkPayment) { p.PayURL += "&other=1" },
		func(p *CatfkPayment) { p.PayURL = "https://example.org/checkout" },
		func(p *CatfkPayment) { p.TradeNo = "another" },
	} {
		bad := p
		change(&bad)
		_, err = ld.acceptLiandongPayment(ctx, uid, shop, input, bad)
		require.Error(t, err)
		_, err = ld.load(ctx, uid, liandongURL, bad.TradeNo)
		require.ErrorIs(t, err, infraerrors.NotFound("CATFK_ORDER_NOT_FOUND", "Order not found"))
	}
	_, err = ld.acceptLiandongPayment(ctx, uid, shop, input, p)
	require.NoError(t, err)
	other, err := ld.shop(ctx)
	require.NoError(t, err)
	_, err = ld.acceptLiandongPayment(ctx, uid, other, input, p)
	require.Error(t, err)
}
