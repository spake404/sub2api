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
			replay := rechargeReplay{acc: tc.total - tc.later, earned: tc.earned, endThreshold: tc.current,
				events: []rechargeEvent{{units: tc.units, admin: true, threshold: tc.snapshot}, {units: tc.later}}}
			delta, err := replay.delta()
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
			replay := rechargeReplay{endThreshold: tc.current, events: []rechargeEvent{{units: tc.first, admin: true, threshold: tc.old}}}
			if tc.second == 0 {
				replay.events = append(replay.events, rechargeEvent{units: 1})
			} else {
				replay.endThreshold = tc.secondThreshold
			}
			first, err := replay.delta()
			require.NoError(t, err)
			require.Equal(t, tc.intermediate, first)
			if tc.second > 0 {
				replay.earned = first
				replay.endThreshold = tc.current
				replay.events = append(replay.events, rechargeEvent{units: tc.second, admin: true, threshold: tc.secondThreshold}, rechargeEvent{units: 1})
				second, err := replay.delta()
				require.NoError(t, err)
				require.Equal(t, tc.final, first+second)
			}
		})
	}
}

func TestAdminBalanceAlternatingTicketDelta(t *testing.T) {
	for _, tc := range []struct {
		name                                                                        string
		first, external, last, threshold, base, prior, issued, wantFirst, wantFinal int64
	}{
		{"固定门槛", 9, 1, 1, 10, 0, 0, 0, 1, 1},
		{"变门槛", 9, 1, 1, 20, 0, 0, 0, 0, 0},
		{"后段已跨档", 6, 4, 6, 10, 0, 0, 1, 1, 1},
		{"后段还需补一次", 6, 4, 10, 10, 0, 0, 1, 1, 2},
		{"历史锚点", 6, 4, 6, 10, 5, 1, 2, 2, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replay := rechargeReplay{acc: tc.base, target: tc.prior, earned: tc.issued, endThreshold: tc.threshold,
				events: []rechargeEvent{{units: tc.first, admin: true, threshold: 10}, {units: tc.external}}}
			first, err := replay.delta()
			require.NoError(t, err)
			replay.earned += first
			require.Equal(t, tc.wantFirst, replay.earned)
			replay.events = append(replay.events, rechargeEvent{units: 1, admin: true, threshold: tc.threshold}, rechargeEvent{units: tc.last})
			second, err := replay.delta()
			require.NoError(t, err)
			require.Equal(t, tc.wantFinal, replay.earned+second)
		})
	}
}

func TestAdminBalanceReplayRefundAndThreshold(t *testing.T) {
	replay := rechargeReplay{earned: 0, endThreshold: 20, events: []rechargeEvent{
		{units: 9}, {units: 1, admin: true, threshold: 10}, {units: 10}, {units: -10},
	}}
	delta, err := replay.delta()
	require.NoError(t, err)
	require.EqualValues(t, 1, delta)
	replay.events[1].threshold = 0
	_, err = replay.delta()
	require.Error(t, err)
}

// 穷举两个管理员待办和两笔先落地的外部充值在门槛 10 下的所有余数。
// 历史已发与当前门槛可不同，不能把先发的外部次数当作独立于历史累计。
func TestAdminBalanceReplayAllRemainders(t *testing.T) {
	for base := int64(0); base < 10; base++ {
		for code := 0; code < 10000; code++ {
			a, b, c, d := int64(code/1000+1), int64(code/100%10+1), int64(code/10%10+1), int64(code%10+1)
			const historical int64 = 3
			replay := rechargeReplay{acc: base, target: historical, earned: historical + (base+b+d)/10, endThreshold: 10,
				events: []rechargeEvent{{units: a, admin: true, threshold: 10}, {units: b}}}
			first, err := replay.delta()
			want := historical + (base+a+b+c+d)/10
			if err != nil || first < 0 || replay.earned+first > want {
				t.Fatalf("历史余数 %d，金额 %v，首次补发 %d，最终应得 %d，错误 %v", base, []int64{a, b, c, d}, first, want, err)
			}
			replay.earned += first
			replay.events = append(replay.events, rechargeEvent{units: c, admin: true, threshold: 10}, rechargeEvent{units: d})
			second, err := replay.delta()
			if err != nil || second < 0 || replay.earned+second != want {
				t.Fatalf("历史余数 %d，金额 %v，实际 %d，最终应得 %d，错误 %v", base, []int64{a, b, c, d}, replay.earned+second, want, err)
			}
		}
	}
}

func TestAdminBalanceReplayCommittedLimit(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		first, payment, refund, earned, want int64
		future                               []int64
	}{
		{"后续正贡献不可预发", 8, 1, 0, 0, 0, []int64{1}},
		{"退款冲回前段次数", 8, 2, 2, 0, 0, []int64{1}},
		{"第二条后续待办使终态恰达门槛", 8, 2, 2, 0, 1, []int64{1, 1}},
		{"全局已发只扣一次", 18, 22, 12, 1, 2, []int64{1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replay := rechargeReplay{endThreshold: 10, earned: tc.earned, events: []rechargeEvent{
				{units: tc.first, admin: true, threshold: 10}, {units: tc.payment},
			}}
			for _, amount := range tc.future {
				replay.events = append(replay.events, rechargeEvent{units: amount, admin: true, future: true, threshold: 10})
			}
			if tc.refund > 0 {
				replay.events = append(replay.events, rechargeEvent{units: -tc.refund})
			}
			delta, err := replay.delta()
			require.NoError(t, err)
			require.Equal(t, tc.want, delta)
		})
	}
}
