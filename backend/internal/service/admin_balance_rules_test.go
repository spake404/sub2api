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

func TestAdminBalanceCrossSourceTicketDelta(t *testing.T) {
	for _, tc := range []struct {
		name                                                 string
		snapshot, current, total, units, later, earned, want int64
	}{
		{"不跨档", 10, 20, 1, 9, 1, 0, 0},
		{"补齐后续跨档", 10, 20, 1, 19, 1, 0, 2},
		{"后续已发次数不重发", 10, 20, 21, 19, 21, 1, 2},
		{"扣除旧累计已获次数", 10, 20, 20, 1, 1, 1, 0},
		{"后续实际未发", 10, 20, 20, 1, 1, 0, 1},
		{"无后续贡献", 10, 20, 9, 1, 0, 0, 1},
		{"差额不倒扣", 20, 10, 10, 1, 1, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			interval := rechargeInterval{before: tc.total - tc.later, units: tc.later, earned: tc.earned, threshold: tc.current}
			delta, err := interval.ticketDelta(tc.snapshot, tc.units)
			require.NoError(t, err)
			require.Equal(t, tc.want, delta)
		})
	}
}

func TestAdminBalanceBacklogTicketDelta(t *testing.T) {
	for _, tc := range []struct {
		name                                                              string
		old, secondThreshold, current, first, second, intermediate, final int64
	}{
		{"九加一", 10, 10, 20, 9, 0, 0, 0},
		{"十九加一", 10, 10, 20, 19, 0, 2, 2},
		{"提高门槛", 10, 10, 15, 14, 1, 1, 1},
		{"降低门槛", 20, 20, 10, 9, 1, 0, 0},
		{"末笔补齐", 10, 10, 20, 14, 5, 1, 2},
		{"两笔之间提高门槛", 10, 20, 20, 19, 1, 1, 2},
		{"两笔之间降低门槛", 20, 10, 10, 9, 1, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			firstInterval := rechargeInterval{units: 1, threshold: tc.current}
			if tc.second > 0 {
				firstInterval = rechargeInterval{threshold: tc.secondThreshold}
			}
			first, err := firstInterval.ticketDelta(tc.old, tc.first)
			require.NoError(t, err)
			require.Equal(t, tc.intermediate, first)
			if tc.second > 0 {
				secondInterval := rechargeInterval{before: tc.first, units: 1, threshold: tc.current}
				second, err := secondInterval.ticketDelta(tc.secondThreshold, tc.second)
				require.NoError(t, err)
				require.Equal(t, tc.final, first+second)
			}
		})
	}
}

func TestAdminBalanceAlternatingTicketDelta(t *testing.T) {
	for _, threshold := range []int64{10, 20} {
		first, err := (rechargeInterval{units: 1, threshold: threshold}).ticketDelta(10, 9)
		require.NoError(t, err)
		require.Equal(t, int64(10)/threshold, first)
		second, err := (rechargeInterval{before: 10, units: 1, threshold: threshold}).ticketDelta(threshold, 1)
		require.NoError(t, err)
		require.Zero(t, second)
	}
}
