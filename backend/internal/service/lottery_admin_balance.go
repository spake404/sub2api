package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"math"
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

// 全局已发包含重放上界之后的流水，否则跨段累计已发的次数会在前段重复补发。
func (p rechargePool) ticketDelta(ctx context.Context, c *dbent.Client, a *dbent.LotteryAccount, units int64, at time.Time) (int64, error) {
	delta, err := lotteryTicketDelta(p.rule.Mode, p.rule.ThresholdUnits, a.TotalUnits, 0, units)
	opID, _ := ctx.Value(rechargeOpIDKey{}).(int64)
	if err != nil || p.rule.Mode != "cumulative" || opID == 0 {
		return delta, err
	}
	rows, err := c.QueryContext(ctx, rechargeReplaySQL, p.rule.ID, a.UserID, at, opID, units, p.rule.ThresholdUnits, p.currentThreshold)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var replay rechargeReplay
	for rows.Next() {
		var event rechargeEvent
		if err := rows.Scan(&replay.acc, &replay.target, &replay.earned, &replay.endThreshold,
			&event.units, &event.admin, &event.threshold); err != nil {
			return 0, err
		}
		replay.events = append(replay.events, event)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return replay.delta()
}

// 用户锁串行化写入，账本 ID 反映实际落地次序。后发生的外部贡献先落账，
// 说明该管理员操作必须重放。更早的历史沿用实发值，避免现行门槛改写历史。
// 退款按独立负数事件回放，故充值取原始本金，不能再用已扣退款的净额。
// 上界和历史锚点共用快照归属条件。其他池的待办不能截断本池的重放区间。
// 不物化整份用户历史，使后续待办查询仍能使用按用户、时间和 ID 排序的部分索引。
const rechargeReplaySQL = `WITH pool_ops AS NOT MATERIALIZED (
 SELECT id,occurred_at,status,operation_key,adjustment_id,rule_snapshot
 FROM admin_balance_post_ops
 WHERE user_id=$2 AND op_type='lottery_recharge'
 AND rule_snapshot->'pools' @> jsonb_build_array(jsonb_build_object('id',$1::bigint))
), next_op AS (
 SELECT occurred_at, rule_snapshot FROM pool_ops
 WHERE status IN ('pending','failed')
 AND (occurred_at,id)>($3::timestamptz,$4::bigint)
 ORDER BY occurred_at,id LIMIT 1
), history AS (
 SELECT CASE WHEN l.action='refund' THEN l.created_at ELSE c.created_at END AS event_at,
        CASE WHEN l.action='refund' THEN l.id ELSE c.id END AS seq,
        l.amount_units AS units,l.ticket_delta AS tickets,c.source_type='admin' AS admin,
        o.rule_snapshot,
        MAX(c.created_at) FILTER (WHERE c.source_type<>'admin' AND l.action='recharge')
          OVER (ORDER BY l.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS overtaken_at
 FROM lottery_ledger l JOIN lottery_contributions c USING(pool_id,user_id,source_type,source_id)
 LEFT JOIN redeem_codes r ON r.id=CASE WHEN c.source_type='admin' AND c.source_id ~ '^[0-9]{1,19}$' THEN c.source_id::bigint END
 LEFT JOIN pool_ops o ON o.operation_key=r.code AND o.adjustment_id::text=c.source_id
 WHERE l.pool_id=$1 AND l.user_id=$2 AND l.action IN ('recharge','refund')
), bounds AS (
 SELECT LEAST($3,MIN(event_at) FILTER (WHERE admin AND rule_snapshot IS NOT NULL AND overtaken_at>event_at)) AS start_at,
        COALESCE((SELECT occurred_at FROM next_op),'infinity'::timestamptz) AS end_at,
        COALESCE((SELECT (pool->>'threshold_units')::bigint FROM next_op
                  CROSS JOIN LATERAL jsonb_array_elements(rule_snapshot->'pools') pool
                  WHERE (pool->>'id')::bigint=$1 LIMIT 1),$7::bigint) AS end_threshold,
        COALESCE(SUM(tickets),0)::bigint AS earned
 FROM history
), baseline AS (
 SELECT COALESCE(SUM(units),0)::bigint AS acc,COALESCE(SUM(tickets),0)::bigint AS target
 FROM history,bounds WHERE event_at<start_at
), events AS (
 SELECT h.event_at,h.seq,h.units,h.admin,
        COALESCE((SELECT (pool->>'threshold_units')::bigint
                  FROM jsonb_array_elements(h.rule_snapshot->'pools') pool
                  WHERE (pool->>'id')::bigint=$1 LIMIT 1),0) AS threshold
 FROM history h CROSS JOIN bounds b
 WHERE h.event_at BETWEEN b.start_at AND b.end_at
 UNION ALL SELECT $3,9223372036854775807,$5::bigint,true,$6::bigint
)
SELECT acc,target,earned,end_threshold,units,admin,threshold
FROM events,bounds,baseline ORDER BY event_at,seq`

type rechargeEvent struct {
	units     int64
	admin     bool
	threshold int64
}
type rechargeReplay struct {
	acc, target, earned, endThreshold int64
	events                            []rechargeEvent
}

func (r rechargeReplay) delta() (int64, error) {
	if len(r.events) == 0 {
		return 0, errors.New("missing lottery replay events")
	}
	// 反向传递下一条管理员快照的门槛，最后一段使用上界快照或当前门槛。
	threshold := r.endThreshold
	for i := len(r.events) - 1; i >= 0; i-- {
		event := &r.events[i]
		if event.admin {
			threshold = event.threshold
		} else {
			event.threshold = threshold
		}
	}
	for _, event := range r.events {
		// 延迟入账会改变退款前的累计余数，原流水的扣次不能直接沿用。
		if event.threshold <= 0 || r.acc < 0 || event.units > math.MaxInt64-r.acc {
			return 0, errors.New("invalid lottery accounting state")
		}
		nextAcc := r.acc + event.units
		if nextAcc < 0 {
			nextAcc = 0
		}
		tickets := nextAcc/event.threshold - r.acc/event.threshold
		if tickets > 0 && r.target > math.MaxInt64-tickets {
			return 0, errors.New("lottery ticket overflow")
		}
		r.target += tickets
		if r.target < 0 {
			r.target = 0
		}
		r.acc = nextAcc
	}
	if r.target <= r.earned {
		return 0, nil
	}
	if r.earned < 0 && r.target > math.MaxInt64+r.earned {
		return 0, errors.New("lottery ticket delta overflow")
	}
	return r.target - r.earned, nil
}
