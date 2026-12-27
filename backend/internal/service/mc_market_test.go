//go:build unit

package service

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func testMCSettlement() MCSettlement {
	return MCSettlement{IdempotencyKey: "k", WorkID: "w", WorkName: "多代作品", WorkKind: "model", WorkVersion: 4,
		SellerUserID: 4, BuyerUserID: 5, Currency: "USD", ListPriceUnits: 100, PaidPriceUnits: 100,
		LineageSnapshot: json.RawMessage(`{"sources":[1,2,3]}`)}
}

func TestMCMarketEntitlementRecovery(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT id,buyer_user_id,seller_user_id,status,idempotency_key,work_id,order_no,created_at,paid_price_units,paid_price::text,currency FROM mc_market_orders WHERE buyer_user_id=\$1 AND status='completed' ORDER BY id DESC`).WithArgs(int64(2)).WillReturnRows(sqlmock.NewRows([]string{"id", "buyer_user_id", "seller_user_id", "status", "idempotency_key", "work_id", "order_no", "created_at", "paid_price_units", "paid_price", "currency"}).AddRow(7, 2, 3, "completed", "once", "work", "MCM-7", now, 500000000, "5.00000000", "USD"))
	rows, err := NewMCMarketService(db, nil).Entitlements(context.Background(), 2)
	require.NoError(t, err)
	data, err := json.Marshal(rows)
	require.NoError(t, err)
	require.JSONEq(t, `[{"id":7,"buyer_user_id":2,"seller_user_id":3,"status":"completed","idempotency_key":"once","work_id":"work","order_no":"MCM-7","created_at":"2026-12-28T00:00:00Z","purchased_at":"2026-12-28T00:00:00Z","paid_price_units":500000000,"paid_price_usd":"5.00000000","currency":"USD"}]`, string(data))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestMCMarketSplits(t *testing.T) {
	for _, tc := range []struct {
		mode                  string
		root, seller, royalty int64
	}{
		{"original_90_10", 0, 90, 0},
		{"derivative_80_10_10", 1, 80, 10},
		{"derivative_same_actor_merged_90_10", 4, 90, 0},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			r := testMCSettlement()
			r.IsDerivative, r.RootAuthorUserID = tc.root != 0, tc.root
			p, err := r.split()
			require.NoError(t, err)
			require.Equal(t, tc.mode, p.Mode)
			require.Equal(t, tc.seller, p.SellerNet)
			require.Equal(t, tc.royalty, p.RootNet)
			require.EqualValues(t, tc.seller*100, p.SellerBPS)
			require.EqualValues(t, tc.royalty*100, p.RootBPS)
			require.Equal(t, tc.root == 4, p.SameActor)
			for _, n := range []int64{1, 4, 5, 6, 9, 10, 15, 999999, 1000000, math.MaxInt64} {
				r.ListPriceUnits, r.PaidPriceUnits = n, n
				p, err = r.split()
				require.NoError(t, err)
				require.Equal(t, n, p.SellerNet+p.RootNet+p.PlatformFee)
				require.GreaterOrEqual(t, p.SellerNet, int64(0))
				expected := n / 10
				if n%10 >= 5 {
					expected++
				}
				require.Equal(t, expected, p.PlatformFee)
				if tc.royalty != 0 {
					require.Equal(t, p.PlatformFee, p.RootNet)
				} else {
					require.Zero(t, p.RootNet)
				}
			}
		})
	}
}

func TestMCMarketProhibited(t *testing.T) {
	for _, tc := range []struct {
		change func(*MCSettlement)
		code   string
		status int
	}{
		{func(r *MCSettlement) { r.MultiRootAuthors = []json.RawMessage{[]byte("1"), []byte("2")} }, "MULTI_ROOT_SPLIT_PENDING_CONFIRMATION", 409},
		{func(r *MCSettlement) { r.RoyaltyPending = true }, "MULTI_ROOT_SPLIT_PENDING_CONFIRMATION", 409},
		{func(r *MCSettlement) { r.BuyerUserID = r.SellerUserID }, "SELF_PURCHASE", 400},
		{func(r *MCSettlement) { r.IsDerivative = true }, "INVALID_SETTLEMENT", 400},
		{func(r *MCSettlement) { r.Currency = "CNY" }, "INVALID_SETTLEMENT", 400},
		{func(r *MCSettlement) { r.PaidPriceUnits = 0 }, "INVALID_SETTLEMENT", 400},
	} {
		r := testMCSettlement()
		tc.change(&r)
		_, err := r.split()
		var e *MCMarketError
		require.ErrorAs(t, err, &e)
		require.Equal(t, tc.code, e.Code)
		require.Equal(t, tc.status, e.Status)
	}
}

func TestMCMarketGiftEligibility(t *testing.T) {
	for _, tc := range []struct {
		pending, gift, api, price, eligible int64
		code                                string
	}{
		{2, 9, 4, 3, 3, ""}, {2, 9, 4, 4, 3, "GIFT_BALANCE_RESTRICTED"}, {2, 9, 4, 9, 3, "INSUFFICIENT_BALANCE"},
		{10, 0, 10, 1, 0, "INSUFFICIENT_BALANCE"}, {1, 1, 2, 9, 9, ""}, {0, 10, 0, 1, 0, "GIFT_BALANCE_RESTRICTED"},
	} {
		w := MCWallet{Balance: 10, Pending: tc.pending, Gifts: tc.gift, API: tc.api}
		w.calculate()
		require.Equal(t, tc.eligible, w.Eligible)
		err := w.canBuy(tc.price)
		if tc.code == "" {
			require.NoError(t, err)
		} else {
			require.Equal(t, tc.code, err.(*MCMarketError).Code)
		}
	}
}

func TestMCMarketRefundUsesOriginalEntries(t *testing.T) {
	r := testMCSettlement()
	r.IsDerivative = true
	r.RootAuthorUserID = 1
	p, err := r.split()
	require.NoError(t, err)
	o := &MCMarketOrder{ID: 10, OrderNo: "MCM-10", MCSettlement: r, MCMarketSplit: p, BuyerLedgerID: 11, SellerLedgerID: 12, RootLedgerID: 13, PlatformLedgerID: 14}
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectBegin()
	tx, err := db.Begin()
	require.NoError(t, err)
	balances := map[int64]int64{5: 0, 4: 80, 1: 10}
	for _, e := range []struct {
		uid, original, amount int64
		kind, reverse, bucket string
	}{
		{5, 11, -100, "model_purchase_debit", "model_purchase_refund", "eligible_balance"},
		{4, 12, 80, "model_sale_income", "model_sale_refund_reversal", "sale_income"},
		{0, 14, 10, "model_platform_fee", "model_platform_fee_reversal", "platform_fee"},
		{1, 13, 10, "model_royalty_income", "model_royalty_refund_reversal", "royalty_income"},
	} {
		mock.ExpectQuery("SELECT amount_units FROM mc_balance_ledger").WithArgs(e.original, o.ID, e.kind, e.uid, o.OrderNo).
			WillReturnRows(sqlmock.NewRows([]string{"amount_units"}).AddRow(e.amount))
		var before, after driver.Value
		if e.uid != 0 {
			next := balances[e.uid] - e.amount
			before, after = mcUSD(balances[e.uid]), mcUSD(next)
			mock.ExpectQuery("UPDATE users SET balance=").WithArgs(e.uid, -e.amount).WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(next))
		}
		mock.ExpectQuery("INSERT INTO mc_balance_ledger").WithArgs(o.ID, e.uid, e.reverse, e.bucket, -e.amount, before, after, e.original, o.OrderNo, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(e.original + 10))
	}
	require.NoError(t, postMCEntries(context.Background(), tx, o, balances, true))
	require.Equal(t, map[int64]int64{5: 100, 4: 0, 1: 0}, balances)
	mock.ExpectRollback()
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}
