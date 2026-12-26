//go:build unit

package service

import (
	"github.com/stretchr/testify/require"
	"testing"
)

// Offline feasibility experiment only. Merchant rows are synthetic, never
// accepted from a browser. A trusted source and a pre-bound trade are assumed.
func TestLiandongMerchantMatchingExperiment(t *testing.T) {
	s, alice := liandongTestService(t)
	ld := s.liandongService()
	ctx := t.Context()
	db := s.redeem.entClient
	bob, err := db.User.Create().SetEmail("second@example.org").SetPasswordHash("fixture").SetBalance(0).Save(ctx)
	require.NoError(t, err)
	codes := s.redeem.redeemRepo.(*paymentOrderLifecycleRedeemRepo)
	codes.codesByCode["second50"] = &RedeemCode{ID: 3, Status: StatusUnused, Type: RedeemTypeBalance, Value: 50}
	type binding struct {
		user  int64
		trade string
	}
	bindings := map[string]binding{"LD-fixture-A": {alice, "tradeA"}, "LD-fixture-B": {bob.ID, "tradeB"}}
	for _, b := range bindings {
		_, err = db.ExecContext(ctx, `INSERT INTO catfk_orders (trade_no,user_id,shop_url,goods_key,quantity,visitor_id) VALUES ($1,$2,$3,'ube62u',1,'fixture')`, b.trade, b.user, liandongURL)
		require.NoError(t, err)
	}
	type row struct {
		contact, trade, goods, card string
		paid, delivered             bool
	}
	apply := func(r row) bool {
		b, ok := bindings[r.contact]
		if !ok || b.trade != r.trade || !r.paid || !r.delivered || r.card == "" {
			return false
		}
		o, err := ld.load(ctx, b.user, liandongURL, r.trade)
		if err != nil || o.Status == "redeemed" || o.goodsKey != r.goods || o.quantity != 1 {
			return false
		}
		_, err = db.ExecContext(ctx, `UPDATE catfk_orders SET status='paid' WHERE trade_no=$1 AND user_id=$2 AND shop_url=$3 AND status='pending'`, b.trade, b.user, liandongURL)
		require.NoError(t, err)
		return ld.creditExpected(ctx, b.user, liandongURL, b.trade, []string{r.card}, liandongFaces[o.goodsKey]) == nil
	}
	balance := func(id int64) float64 { u, err := db.User.Get(ctx, id); require.NoError(t, err); return u.Balance }
	a := row{"LD-fixture-A", "tradeA", "ube62u", "wrong", true, true} // fixture "wrong" has face 50
	b := row{"LD-fixture-B", "tradeB", "ube62u", "second50", true, true}
	for _, mutate := range []func(*row){
		func(x *row) { x.contact = "" }, func(x *row) { x.contact = "LD-typo" }, func(x *row) { x.contact = b.contact },
		func(x *row) { x.trade = "" }, func(x *row) { x.paid = false }, func(x *row) { x.delivered = false },
		func(x *row) { x.goods = "1gnhd6" }, func(x *row) { x.card = "valid" }, // face 1
	} {
		x := a
		mutate(&x)
		require.False(t, apply(x))
	}
	require.Zero(t, balance(alice))
	require.Zero(t, balance(bob.ID))
	require.True(t, apply(b))
	require.Zero(t, balance(alice))
	require.Equal(t, 50.0, balance(bob.ID))
	require.False(t, apply(b))
	x := a
	x.card = b.card
	require.False(t, apply(x))
	require.True(t, apply(a))
	require.False(t, apply(a))
	require.Equal(t, 50.0, balance(alice))
	require.Equal(t, 50.0, balance(bob.ID))
}
