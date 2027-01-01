//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service/adminbalance"
	"github.com/stretchr/testify/require"
)

func TestAdminBalanceSnapshotGuard(t *testing.T) {
	now := time.Now().UTC()
	start, end := now.Add(-time.Hour), now.Add(time.Hour)
	svc := adminServiceImpl{lottery: &LotteryService{}}
	for _, tc := range []struct {
		name    string
		version int
		pool    *dbent.LotteryPool
		at      time.Time
		want    string
	}{
		{"未知版本", 2, nil, now, "invalid balance rule snapshot"},
		{"损坏的池", 1, nil, now, "invalid lottery snapshot"},
		{"实付池", 1, &dbent.LotteryPool{ID: 3, GrantEnabled: true, CreditBasis: LotteryPaidPrincipalCNY}, now, "invalid lottery snapshot"},
		{"活动之前", 1, &dbent.LotteryPool{ID: 3, GrantEnabled: true, GrantStartsAt: &start}, start.Add(-time.Second), "invalid lottery snapshot"},
		{"结束边界", 1, &dbent.LotteryPool{ID: 3, GrantEnabled: true, GrantEndsAt: &end}, end, "invalid lottery snapshot"},
		{"开始边界进入事务检查", 1, &dbent.LotteryPool{ID: 3, GrantEnabled: true, GrantStartsAt: &start}, start, "requires a transaction"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(balanceRules{Version: tc.version, Pools: []*dbent.LotteryPool{tc.pool}})
			require.NoError(t, err)
			op := adminbalance.PostOp{Key: "test", UserID: 1, AdjustmentID: 2, Type: balanceLottery, Delta: 10, OccurredAt: tc.at, Snapshot: data}
			err = svc.applyBalanceEffect(contextSkipLotteryRecharge(context.Background()), op)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestAdminBalanceReversalConservation(t *testing.T) {
	for _, refunds := range [][]float64{{20, 30, 50}, {50, 30, 20}, {150, 20, 30}, {10, 10, 10, 10, 10, 10, 10, 10, 10, 10}} {
		a := AffiliateReversibleAccrual{LedgerID: 5, Amount: 3, Remaining: 3}
		var total float64
		for _, refund := range refunds {
			for _, entry := range planRefundReversal([]AffiliateReversibleAccrual{a}, refund, 3) {
				require.LessOrEqual(t, entry.Amount, a.Remaining)
				a.Remaining = roundTo(a.Remaining-entry.Amount, 8)
				total += entry.Amount
			}
		}
		require.Zero(t, a.Remaining)
		require.InDelta(t, 3, total, 1e-8)
	}
}
