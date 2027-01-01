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

// 提交后即便关闭活动也按原窗口发放。仍锁定当前池，并拒绝向已改为实付的池写入。
func rechargePools(ctx context.Context, c *dbent.Client) ([]*dbent.LotteryPool, error) {
	q := c.LotteryPool.Query()
	rules, ok := ctx.Value(rechargeSnapshotKey{}).([]*dbent.LotteryPool)
	if !ok {
		enabled, err := lotteryEnabled(ctx, c, true)
		if err != nil || !enabled {
			return nil, err
		}
		pools, err := q.Where(lotterypool.DeletedAtIsNil(), lotterypool.GrantEnabledEQ(true)).Order(dbent.Asc(lotterypool.FieldID)).ForUpdate().All(ctx)
		if pools == nil && err == nil {
			pools = []*dbent.LotteryPool{}
		}
		return pools, err
	}
	if len(rules) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(rules))
	for _, r := range rules {
		ids = append(ids, r.ID)
	}
	live, err := q.Where(lotterypool.IDIn(ids...), lotterypool.DeletedAtIsNil()).Order(dbent.Asc(lotterypool.FieldID)).ForUpdate().All(ctx)
	if err != nil {
		return nil, err
	}
	if len(live) != len(rules) {
		return nil, errors.New("lottery pool missing")
	}
	for i, p := range live {
		if p.ID != rules[i].ID || p.CreditBasis == LotteryPaidPrincipalCNY || p.Mode != rules[i].Mode {
			return nil, errors.New("incompatible lottery pool")
		}
	}
	return rules, nil
}
