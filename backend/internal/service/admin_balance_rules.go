package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/lotterypool"
	"github.com/Wei-Shaw/sub2api/ent/setting"
	"github.com/Wei-Shaw/sub2api/internal/service/adminbalance"
)

const (
	balanceLottery = "lottery_recharge"
	balanceReverse = "invite_rebate_reverse"
	balanceAccrue  = "invite_rebate_accrue"
)

type balanceRules struct {
	Version int                  `json:"version"`
	Pools   []*dbent.LotteryPool `json:"pools,omitempty"`
	Inviter int64                `json:"inviter,omitempty"`
	Rate    float64              `json:"rate_percent,omitempty"`
	Enabled bool                 `json:"enabled,omitempty"`
	Freeze  int                  `json:"freeze_hours,omitempty"`
	Cap     float64              `json:"cap,omitempty"`
	Days    int                  `json:"duration_days,omitempty"`
}

// 一次读取配置，沿用 SettingService 的缺省值、解析和边界钳制。
type balanceSettings struct {
	SettingRepository
	values map[string]string
}

func (v balanceSettings) GetValue(_ context.Context, key string) (string, error) {
	val, ok := v.values[key]
	if !ok {
		return "", errors.New("missing setting")
	}
	return val, nil
}

func (s *adminServiceImpl) enqueueBalanceEffects(ctx context.Context, r *RedeemCode, operation string, amount float64) error {
	c := dbent.TxFromContext(ctx).Client()
	op := adminbalance.PostOp{Key: r.Code, AdjustmentID: r.ID, UserID: *r.UsedBy, Operation: operation, Amount: amount, Delta: r.Value, Notes: r.Notes, OccurredAt: *r.UsedAt}
	enqueue := func(kind string, rules balanceRules) error {
		rules.Version = 1
		data, err := json.Marshal(rules)
		if err != nil {
			return err
		}
		op.Type, op.Snapshot = kind, data
		return adminbalance.Enqueue(ctx, op)
	}
	if r.Value > 0 && s.lottery != nil && ctx.Value(ctxSkipLotteryRecharge{}) == nil {
		enabled, err := lotteryEnabled(ctx, c, false)
		if err != nil {
			return err
		}
		if enabled {
			pools, err := c.LotteryPool.Query().Where(lotterypool.DeletedAtIsNil(), lotterypool.GrantEnabledEQ(true), lotterypool.CreditBasisNEQ(LotteryPaidPrincipalCNY)).
				Select(lotterypool.FieldID, lotterypool.FieldMode, lotterypool.FieldCreditBasis, lotterypool.FieldThresholdUnits, lotterypool.FieldGrantEnabled, lotterypool.FieldGrantStartsAt, lotterypool.FieldGrantEndsAt).
				Order(dbent.Asc(lotterypool.FieldID)).All(ctx)
			if err != nil {
				return err
			}
			rules := balanceRules{}
			for _, p := range pools {
				if poolGrantWindowActive(p, op.OccurredAt) {
					rules.Pools = append(rules.Pools, p)
				}
			}
			if len(rules.Pools) > 0 {
				if err = enqueue(balanceLottery, rules); err != nil {
					return err
				}
			}
		}
	}
	skip, _ := ctx.Value(skipAffiliateReversalKey{}).(bool)
	accrue := operation == "add" && s.settingService != nil
	affiliate, _ := s.affiliateService.(*AffiliateService)
	if affiliate == nil || amount <= 0 || (!accrue && (operation != "subtract" || skip)) {
		return nil
	}
	rules, err := snapshotAffiliateRules(ctx, c, op, accrue)
	if err != nil || rules.Inviter == 0 {
		return err
	}
	if !accrue {
		return enqueue(balanceReverse, rules)
	}
	if !rules.Enabled || rules.Rate <= 0 {
		return nil
	}
	return enqueue(balanceAccrue, rules)
}

func snapshotAffiliateRules(ctx context.Context, c *dbent.Client, op adminbalance.PostOp, accrue bool) (balanceRules, error) {
	var rules balanceRules
	rows, err := c.QueryContext(ctx, `SELECT a.inviter_id,a.created_at,b.aff_rebate_rate_percent
 FROM user_affiliates a JOIN user_affiliates b ON b.user_id=a.inviter_id WHERE a.user_id=$1`, op.UserID)
	if err != nil {
		return rules, err
	}
	defer rows.Close()
	if !rows.Next() {
		return rules, rows.Err()
	}
	var created time.Time
	var rate *float64
	if err = rows.Scan(&rules.Inviter, &created, &rate); err != nil {
		return rules, err
	}
	if err = rows.Close(); err != nil {
		return rules, err
	}
	settings, err := c.Setting.Query().Where(setting.KeyIn(SettingKeyAffiliateEnabled, SettingKeyAffiliateAdminRechargeEnabled,
		SettingKeyAffiliateRebateRate, SettingKeyAffiliateRebateDurationDays, SettingKeyAffiliateRebateFreezeHours, SettingKeyAffiliateRebatePerInviteeCap)).All(ctx)
	if err != nil {
		return rules, err
	}
	values := balanceSettings{values: map[string]string{}}
	for _, v := range settings {
		values.values[v.Key] = v.Value
	}
	ss := NewSettingService(values, nil)
	affiliate := AffiliateService{settingService: ss}
	rules.Rate = affiliate.resolveRebateRatePercent(ctx, &AffiliateSummary{AffRebateRatePercent: rate})
	if accrue {
		rules.Days = ss.GetAffiliateRebateDurationDays(ctx)
		rules.Freeze = ss.GetAffiliateRebateFreezeHours(ctx)
		rules.Cap = ss.GetAffiliateRebatePerInviteeCap(ctx)
		rules.Enabled = ss.IsAffiliateEnabled(ctx) && ss.IsAffiliateAdminRechargeEnabled(ctx) && (rules.Days == 0 || !op.OccurredAt.After(created.AddDate(0, 0, rules.Days)))
	}
	return rules, nil
}

func (s *adminServiceImpl) applyBalanceEffect(ctx context.Context, op adminbalance.PostOp) error {
	var rules balanceRules
	if err := json.Unmarshal(op.Snapshot, &rules); err != nil {
		return err
	}
	if rules.Version != 1 || op.OccurredAt.IsZero() || op.Key == "" || op.AdjustmentID <= 0 || op.UserID <= 0 {
		return errors.New("invalid balance rule snapshot")
	}
	if op.Type == balanceLottery {
		if s.lottery == nil || len(rules.Pools) == 0 || !isPositiveFinite(op.Delta) {
			return errors.New("missing lottery service or rules")
		}
		for _, pool := range rules.Pools {
			if pool == nil || pool.ID <= 0 || pool.CreditBasis == LotteryPaidPrincipalCNY || !poolGrantWindowActive(pool, op.OccurredAt) {
				return errors.New("invalid lottery snapshot")
			}
		}
		// 同键请求的临时跳过标志不能覆盖原始决策。
		ctx = context.WithValue(ctx, rechargeSnapshotKey{}, rules.Pools)
		return s.lottery.RecordRechargeAtTx(ctx, op.UserID, "admin", fmt.Sprint(op.AdjustmentID), op.Delta, op.OccurredAt)
	}
	affiliate, _ := s.affiliateService.(*AffiliateService)
	return affiliate.applyAdminRebateTx(ctx, op, rules)
}

func (s *AffiliateService) applyAdminRebateTx(ctx context.Context, op adminbalance.PostOp, rules balanceRules) error {
	if s == nil || s.repo == nil || rules.Inviter <= 0 || !isPositiveFinite(op.Amount) {
		return errors.New("missing affiliate service or inviter")
	}
	ctx, claimed, err := adminbalance.ClaimAffiliate(ctx, op)
	if err != nil || !claimed {
		return err
	}
	// 固定归属，防止延迟执行时把旧退款记到新邀请人名下。
	rows, err := dbent.TxFromContext(ctx).Client().QueryContext(ctx, `SELECT 1 FROM user_affiliates WHERE user_id=$1 AND inviter_id=$2 FOR SHARE`, op.UserID, rules.Inviter)
	if err != nil {
		return err
	}
	found := rows.Next()
	if err = rows.Close(); err != nil {
		return err
	}
	if !found {
		return errors.New("affiliate attribution changed")
	}
	if op.Type == balanceReverse {
		_, err = s.repo.ReverseAccruals(ctx, op.UserID, nil, func(_ *AffiliateSummary, a []AffiliateReversibleAccrual) []AffiliateReversal {
			return planRefundReversal(a, op.Amount, rules.Rate)
		})
		return err
	}
	if op.Type != balanceAccrue || !rules.Enabled {
		return errors.New("invalid rebate operation")
	}
	if _, err = s.repo.ThawFrozenQuota(ctx, rules.Inviter); err != nil {
		return err
	}
	rebate := roundTo(op.Amount*(rules.Rate/100), 8)
	if rules.Cap > 0 {
		total, err := s.repo.GetAccruedRebateFromInvitee(ctx, rules.Inviter, op.UserID)
		if err != nil {
			return err
		}
		rebate = min(rebate, roundTo(rules.Cap-total, 8))
	}
	if rebate <= 0 {
		return nil
	}
	freeze := rules.Freeze
	if !op.OccurredAt.Add(time.Duration(freeze) * time.Hour).After(time.Now()) {
		freeze = 0
	}
	applied, err := s.repo.AccrueQuota(ctx, rules.Inviter, op.UserID, rebate, op.Amount, freeze, nil)
	if err == nil && !applied {
		return errors.New("affiliate profile missing")
	}
	return err
}
