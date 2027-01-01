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

type rechargeInterval struct {
	before, units, earned, threshold int64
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

// 已锁定用户、奖池和账户。管理员待办依业务时间结算，各自只负责本笔到下一笔之间的外部贡献。
func (p rechargePool) ticketDelta(ctx context.Context, c *dbent.Client, a *dbent.LotteryAccount, units int64, at time.Time) (int64, error) {
	delta, err := lotteryTicketDelta(p.rule.Mode, p.rule.ThresholdUnits, a.TotalUnits, 0, units)
	opID, _ := ctx.Value(rechargeOpIDKey{}).(int64)
	if err != nil || p.rule.Mode != "cumulative" || a.TotalUnits == 0 || opID == 0 {
		return delta, err
	}

	// 右端点包含同一时刻已落地的外部贡献。下一笔即使不含当前池也划定边界，此时沿用实时门槛。
	// 净额和流水分开聚合，避免多次退款导致本金重复累加。
	rows, err := c.QueryContext(ctx, `WITH next_op AS (
 SELECT occurred_at,rule_snapshot FROM admin_balance_post_ops
 WHERE user_id=$2 AND op_type='lottery_recharge' AND status IN ('pending','failed')
 AND (occurred_at,id)>($3::timestamptz,$4::bigint)
 ORDER BY occurred_at,id LIMIT 1
 ), segment AS (
 SELECT source_type,source_id,net_units FROM lottery_contributions
 WHERE pool_id=$1 AND user_id=$2 AND source_type<>'admin'
 AND created_at>$3 AND created_at<=COALESCE((SELECT occurred_at FROM next_op),'infinity'::timestamptz)
 )
 SELECT (SELECT GREATEST(0,COALESCE(SUM(net_units),0))::bigint FROM lottery_contributions
         WHERE pool_id=$1 AND user_id=$2 AND created_at<=$3),
        (SELECT COALESCE(SUM(net_units),0)::bigint FROM segment),
        (SELECT COALESCE(SUM(l.ticket_delta),0)::bigint FROM lottery_ledger l
         JOIN segment USING(source_type,source_id)
         WHERE l.pool_id=$1 AND l.user_id=$2 AND l.action IN ('recharge','refund')),
        COALESCE((SELECT (pool->>'threshold_units')::bigint FROM next_op
                  CROSS JOIN LATERAL jsonb_array_elements(rule_snapshot->'pools') pool
                  WHERE (pool->>'id')::bigint=$1 LIMIT 1),$5::bigint)`,
		p.rule.ID, a.UserID, at, opID, p.currentThreshold)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, err
		}
		return 0, errors.New("missing lottery contribution interval")
	}
	var interval rechargeInterval
	if err := rows.Scan(&interval.before, &interval.units, &interval.earned, &interval.threshold); err != nil {
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	return interval.ticketDelta(p.rule.ThresholdUnits, units)
}

// 区间之外的贡献不能改变本笔的累计起点。区间内只补与账本已发净次数的差额。
func (r rechargeInterval) ticketDelta(snapshot, units int64) (int64, error) {
	atOccurred, err := lotteryTicketDelta("cumulative", snapshot, r.before, 0, units)
	if err != nil {
		return 0, err
	}
	with, err := lotteryTicketDelta("cumulative", r.threshold, r.before+units, 0, r.units)
	if err != nil {
		return 0, err
	}
	delta := atOccurred + (with - r.earned)
	if delta < 0 {
		return 0, nil
	}
	return delta, nil
}
