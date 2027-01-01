package qqbot

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	checkinDisabled = "签到活动未开启。"
	checkinAlready  = "今日已签到。"
)

var ErrWebCheckinAccount = errors.New("账户不可用")

type WebCheckinUnavailable struct{ Reason string }

func (e *WebCheckinUnavailable) Error() string { return e.Reason }

type checkinSettlement struct {
	couponGranted bool
	already       bool
	amount        float64
	streak        int
	bonus         bool
	milestoneText string
}

func lockCheckinConfig(ctx context.Context, tx *sql.Tx, c Config) (CheckinConfig, error) {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, checkinConfigLock); err != nil {
		return CheckinConfig{}, err
	}
	return loadCheckinConfig(ctx, tx, c.CheckinReward)
}

func checkinKey(uid int64, date string) string {
	return fmt.Sprintf("checkin:%d:%s", uid, date)
}

func todayCheckin(ctx context.Context, tx *sql.Tx, appID, memberID string, uid int64, date string) (float64, bool, error) {
	var amount float64
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN user_id=$3 THEN amount ELSE 0 END FROM qq_bot_rewards WHERE kind='checkin' AND (
 reward_key=$5 OR ((created_at AT TIME ZONE 'Asia/Shanghai')::date=$4::date
 AND (user_id=$3 OR (app_id=$1 AND member_id=NULLIF($2,'')))))
 ORDER BY (user_id=$3) DESC, created_at DESC, id DESC LIMIT 1`, appID, memberID, uid, date, checkinKey(uid, date)).Scan(&amount)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return amount, err == nil, err
}

func checkinIneligibleReason(ctx context.Context, tx *sql.Tx, cfg CheckinConfig, uid int64, lockSources bool) (string, error) {
	if !cfg.Enabled {
		return checkinDisabled, nil
	}
	if !cfg.enabled() {
		return "", nil
	}
	eligibility, err := cfg.eligibility(ctx, tx, uid, lockSources)
	if err != nil {
		return "", err
	}
	if !cfg.satisfied(eligibility) {
		return cfg.failure("签到", eligibility), nil
	}
	return "", nil
}

func settleDailyCheckin(ctx context.Context, tx *sql.Tx, c Config, cfg CheckinConfig, job Job, uid int64, sourceMember string, at time.Time) (checkinSettlement, error) {
	var result checkinSettlement
	date := day(at)
	amount, already, err := todayCheckin(ctx, tx, c.AppID, job.MemberID, uid, date)
	if err != nil || already {
		return checkinSettlement{already: already, amount: amount}, err
	}
	reason, err := checkinIneligibleReason(ctx, tx, cfg, uid, true)
	if err != nil {
		return result, err
	}
	if reason != "" {
		return result, &WebCheckinUnavailable{Reason: reason}
	}
	result.amount, err = randomCheckinAmount(cfg)
	if err != nil {
		return result, err
	}
	key := checkinKey(uid, date)
	err = creditQQReward(ctx, tx, c, job, uid, key, "checkin", 0, sourceMember, result.amount, at)
	if errors.Is(err, sql.ErrNoRows) {
		result.already = true
		err = tx.QueryRowContext(ctx, `SELECT CASE WHEN user_id=$2 THEN amount ELSE 0 END FROM qq_bot_rewards WHERE reward_key=$1`, key, uid).Scan(&result.amount)
		return result, err
	}
	if err != nil {
		return result, err
	}
	if cfg.CouponQuantity > 0 {
		result.couponGranted, err = grantActivityReward(ctx, tx, c, job, uid, key+":coupon", "checkin", "日常活动优惠券", GrowthReward{Type: "coupon", CouponTemplateID: cfg.CouponTemplateID, Quantity: cfg.CouponQuantity}, at)
		if err != nil {
			return result, err
		}
	}
	result.streak, result.bonus, err = grantStreak(ctx, tx, c, job, uid, at, cfg.streakReward(), cfg.streakDays())
	if err != nil {
		return result, err
	}
	result.milestoneText, _, _, err = settleCheckinMilestones(ctx, tx, c, job, uid, cfg, at)
	if err != nil {
		return result, err
	}
	cfg.Milestones = nil
	_, _, _, err = settleGrowthForUser(ctx, tx, c, job, uid, cfg, at)
	return result, err
}

func creditQQReward(ctx context.Context, tx *sql.Tx, c Config, job Job, uid int64, key, kind string, sourceUser int64, sourceMember string, amount float64, at time.Time) error {
	if err := checkRewardBudget(ctx, tx, c, amount, at); err != nil {
		return err
	}
	var rewardID int64
	err := tx.QueryRowContext(ctx, `INSERT INTO qq_bot_rewards(reward_key,app_id,group_id,member_id,user_id,kind,source_user_id,source_member_id,amount,created_at) VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,0),$8,$9,$10) ON CONFLICT(reward_key) DO NOTHING RETURNING id`, key, c.AppID, job.GroupID, job.MemberID, uid, kind, sourceUser, sourceMember, amount, at).Scan(&rewardID)
	if err != nil {
		return err
	}
	updated, err := tx.ExecContext(ctx, `UPDATE users SET balance=balance+$1,updated_at=NOW() WHERE id=$2 AND status='active' AND deleted_at IS NULL`, amount, uid)
	if err != nil {
		return err
	}
	count, err := updated.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrWebCheckinAccount
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO redeem_codes(code,type,value,status,used_by,used_at,notes) VALUES($1,'admin_balance',$2,'used',$3,NOW(),$4)`, "QQ"+randomID(), amount, uid, fmt.Sprintf("QQ %s reward #%d", kind, rewardID))
	return err
}

func (s *Service) rewardQQCheckin(ctx context.Context, tx *sql.Tx, c Config, job Job) (string, error) {
	cfg, err := lockCheckinConfig(ctx, tx, c)
	if err != nil {
		return "", err
	}
	if !cfg.Enabled {
		return checkinDisabled, nil
	}
	var uid int64
	err = tx.QueryRowContext(ctx, `SELECT b.user_id FROM qq_bot_bindings b JOIN users u ON u.id=b.user_id WHERE b.app_id=$1 AND b.member_id=$2 AND u.status='active' AND u.deleted_at IS NULL FOR SHARE OF b`, c.AppID, job.MemberID).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		return bindFirst(c), nil
	}
	if err != nil {
		return "", err
	}
	at := time.Now().Truncate(time.Microsecond)
	result, err := settleDailyCheckin(ctx, tx, c, cfg, job, uid, "", at)
	var unavailable *WebCheckinUnavailable
	if errors.As(err, &unavailable) || errors.Is(err, ErrRewardBudget) {
		return err.Error(), nil
	}
	if err != nil {
		return "", err
	}
	if result.already {
		return checkinAlready, nil
	}
	total, _, err := checkinProgress(ctx, tx, uid, at)
	if err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	s.invalidate(ctx, uid)
	text := fmt.Sprintf("✅ **签到成功**\n到账：USD %.2f\n累计签到 %d 天\n连签 %d 天", result.amount, total, result.streak)
	if result.couponGranted {
		text += fmt.Sprintf("\n充值优惠券 × %d，发送「我的优惠券」查看", cfg.CouponQuantity)
	}
	text += result.milestoneText
	streakReward := cfg.streakReward()
	if result.bonus {
		text += "\n\n连签奖励：" + streakReward.description() + "\n" + streakReward.deliveryNote()
	}
	if streakReward.enabled() && cfg.streakDays() > 0 {
		text += fmt.Sprintf("\n距下次奖励 %d 天", cfg.streakDays()-result.streak%cfg.streakDays())
	}
	return text, nil
}
