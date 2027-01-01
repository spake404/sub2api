package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/lotterypool"
	"github.com/Wei-Shaw/sub2api/internal/service/adminbalance"
)

type adminBalanceOperationKey struct{}

// Persist the operation identity with the adjustment so a process restart
// between balance commit and HTTP response cannot credit the same request twice.
func WithAdminBalanceOperation(ctx context.Context, actor, key string) context.Context {
	if key == "" {
		return ctx
	}
	hash := sha256.Sum256([]byte(actor + ":" + key))
	return context.WithValue(ctx, adminBalanceOperationKey{}, "ADM-"+base64.RawURLEncoding.EncodeToString(hash[:21]))
}

// 重放只使用已提交的记录标识，忽略重试请求中的金额和操作类型。
func (s *adminServiceImpl) afterAdminBalance(ctx context.Context, uid int64, record *RedeemCode) {
	s.invalidateBalance(ctx, uid)
	s.processBalanceOps(ctx, record.Code, 3)
}

func (s *adminServiceImpl) invalidateBalance(ctx context.Context, uid int64) {
	if s.lottery != nil {
		s.lottery.invalidateAwardCaches(ctx, uid, &LotteryPrizeView{Kind: "balance"})
		return
	}
	if s.authCacheInvalidator != nil {
		s.authCacheInvalidator.InvalidateAuthCacheByUserID(ctx, uid)
	}
	if s.billingCacheService != nil {
		_ = s.billingCacheService.InvalidateUserBalance(ctx, uid)
	}
}

// AdminBalancePostOps 仅供内部运维和生命周期使用，不扩大 HTTP 管理接口。
type AdminBalancePostOps interface {
	ListBalancePostOps(context.Context, string, int64, int) ([]adminbalance.PostOp, error)
	RequeueBalancePostOp(context.Context, int64) (bool, error)
	ProcessBalancePostOps(context.Context, int) int
}

func (s *adminServiceImpl) ListBalancePostOps(ctx context.Context, status string, after int64, limit int) ([]adminbalance.PostOp, error) {
	return adminbalance.List(ctx, s.entClient, status, after, limit)
}

func (s *adminServiceImpl) RequeueBalancePostOp(ctx context.Context, id int64) (bool, error) {
	return adminbalance.Requeue(ctx, s.entClient, id)
}

func (s *adminServiceImpl) ProcessBalancePostOps(ctx context.Context, limit int) int {
	return s.processBalanceOps(ctx, "", min(limit, 50))
}

func (s *adminServiceImpl) processBalanceOps(ctx context.Context, key string, limit int) int {
	var after int64
	var count int
	for count < limit && ctx.Err() == nil {
		var uid int64
		id, err := adminbalance.RunOne(ctx, s.entClient, key, after, func(txCtx context.Context, op adminbalance.PostOp) error {
			uid = op.UserID
			if op.Type == balanceLottery {
				txCtx = context.WithValue(txCtx, rechargeOpIDKey{}, op.ID)
			}
			return s.applyBalanceEffect(txCtx, op)
		})
		if err != nil {
			slog.Warn("管理员调账补偿失败", "id", id, "err", err)
		}
		if id == 0 {
			break
		}
		if key == "" {
			s.invalidateBalance(ctx, uid)
		}
		after = id
		count++
	}
	return count
}

func StartAdminBalancePostOpsWorker(parent context.Context, admin AdminService) func() {
	svc, ok := admin.(AdminBalancePostOps)
	if !ok {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			batch, end := context.WithTimeout(ctx, 15*time.Second)
			svc.ProcessBalancePostOps(batch, 32)
			end()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}

type rechargeSnapshotKey struct{}
type rechargeOpIDKey struct{}

type laterContributions struct {
	units, earned int64
	backlog       bool
}

type rechargePool struct {
	rule             *dbent.LotteryPool
	currentThreshold int64
}

// 提交后即便关闭活动也按原窗口发放。仍锁定当前池，并拒绝向已改为实付的池写入。
func rechargePools(ctx context.Context, c *dbent.Client) ([]rechargePool, error) {
	q := c.LotteryPool.Query()
	rules, snapshot := ctx.Value(rechargeSnapshotKey{}).([]*dbent.LotteryPool)
	if !snapshot {
		enabled, err := lotteryEnabled(ctx, c, true)
		if err != nil || !enabled {
			return nil, err
		}
		q.Where(lotterypool.GrantEnabledEQ(true))
	} else {
		if len(rules) == 0 {
			return nil, nil
		}
		ids := make([]int64, 0, len(rules))
		for _, r := range rules {
			ids = append(ids, r.ID)
		}
		q.Where(lotterypool.IDIn(ids...))
	}
	live, err := q.Where(lotterypool.DeletedAtIsNil()).Order(dbent.Asc(lotterypool.FieldID)).ForUpdate().All(ctx)
	if err != nil {
		return nil, err
	}
	if !snapshot {
		rules = live
	}
	if len(live) != len(rules) {
		return nil, errors.New("lottery pool missing")
	}
	pools := make([]rechargePool, len(live))
	for i, p := range live {
		if snapshot && (p.ID != rules[i].ID || p.CreditBasis == LotteryPaidPrincipalCNY || p.Mode != rules[i].Mode) {
			return nil, errors.New("incompatible lottery pool")
		}
		pools[i] = rechargePool{rule: rules[i], currentThreshold: p.ThresholdUnits}
	}
	return pools, nil
}

// 调用方已按用户、奖池、账户加锁。仅跨门槛的延迟累计需要拆出先落地的后续净贡献。
func (p rechargePool) ticketDelta(ctx context.Context, c *dbent.Client, a *dbent.LotteryAccount, units int64, at time.Time) (int64, error) {
	delta, err := lotteryTicketDelta(p.rule.Mode, p.rule.ThresholdUnits, a.TotalUnits, 0, units)
	if err != nil || p.rule.Mode != "cumulative" || p.rule.ThresholdUnits == p.currentThreshold || a.TotalUnits == 0 {
		return delta, err
	}
	opID, _ := ctx.Value(rechargeOpIDKey{}).(int64)
	// 先独立汇总净额，避免一次充值对应多次退款时重复累计。只等待同池且发生在后续贡献之前的待办。
	rows, err := c.QueryContext(ctx, `WITH later AS (
 SELECT source_type,source_id,net_units,created_at FROM lottery_contributions
 WHERE pool_id=$1 AND user_id=$2 AND created_at>$3 AND net_units>0
 )
 SELECT LEAST($4::numeric,COALESCE(SUM(net_units),0))::bigint,
 (SELECT COALESCE(SUM(l.ticket_delta),0)::bigint FROM lottery_ledger l
 JOIN later USING(source_type,source_id)
 WHERE l.pool_id=$1 AND l.user_id=$2 AND l.action IN ('recharge','refund')),
 EXISTS (SELECT 1 FROM admin_balance_post_ops o
 WHERE o.user_id=$2 AND o.op_type='lottery_recharge' AND o.status IN ('pending','failed')
 AND (o.occurred_at,o.id)>($3,$5::bigint) AND o.occurred_at<(SELECT MAX(created_at) FROM later)
 AND o.rule_snapshot->'pools' @> jsonb_build_array(jsonb_build_object('id',$1::bigint)))
 FROM later`, p.rule.ID, a.UserID, at, a.TotalUnits, opID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, err
		}
		return 0, errors.New("missing lottery contribution total")
	}
	var later laterContributions
	if err := rows.Scan(&later.units, &later.earned, &later.backlog); err != nil {
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if later.units == 0 {
		return delta, nil
	}
	return backfillTicketDelta(p.rule.ThresholdUnits, p.currentThreshold, a.TotalUnits, units, later)
}

// 先计算原时点应得次数，再补后续贡献因累计起点变化而产生的差额。累计本金只加本笔一次。
func backfillTicketDelta(snapshot, current, total, units int64, later laterContributions) (int64, error) {
	before := total - later.units
	atOccurred, err := lotteryTicketDelta("cumulative", snapshot, before, 0, units)
	// 中间步骤只发本笔，避免暂时多发的次数在下笔到达前已被消费。
	if err != nil || later.backlog {
		return atOccurred, err
	}
	with, err := lotteryTicketDelta("cumulative", current, before+units, 0, later.units)
	if err != nil {
		return 0, err
	}
	delta := atOccurred + (with - later.earned)
	if delta < 0 {
		return 0, nil
	}
	return delta, nil
}
