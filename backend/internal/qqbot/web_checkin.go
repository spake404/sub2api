package qqbot

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const webCheckinSource = "web"

type WebCheckinRecord struct {
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
	Source string  `json:"source"`
}

type WebCheckinStatus struct {
	Enabled          bool                `json:"enabled"`
	CheckedToday     bool                `json:"checked_today"`
	TodayReward      float64             `json:"today_reward"`
	TodayDate        string              `json:"today_date"`
	StreakDays       int                 `json:"streak_days"`
	CycleDays        int                 `json:"cycle_days"`
	TotalDays        int                 `json:"total_days"`
	MinAmount        float64             `json:"min_amount"`
	MaxAmount        float64             `json:"max_amount"`
	StreakMinAmount  float64             `json:"streak_min_amount"`
	StreakMaxAmount  float64             `json:"streak_max_amount"`
	Eligible         bool                `json:"eligible"`
	IneligibleReason string              `json:"ineligible_reason,omitempty"`
	RecentRecords    []WebCheckinRecord  `json:"recent_records"`
	Activities       []WorkbenchActivity `json:"activities"`
}

type WebCheckinResult struct {
	AlreadyCheckedIn bool             `json:"already_checked_in"`
	RewardAmount     float64          `json:"reward_amount"`
	BonusAmount      float64          `json:"bonus_amount"`
	Message          string           `json:"message,omitempty"`
	Status           WebCheckinStatus `json:"status"`
}

func (s *Service) WebCheckinStatus(ctx context.Context, uid int64) (WebCheckinStatus, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return WebCheckinStatus{}, err
	}
	defer func() { _ = tx.Rollback() }()
	c, err := s.loadConfig(ctx, tx)
	if err != nil {
		return WebCheckinStatus{}, err
	}
	cfg, err := loadCheckinConfig(ctx, tx, c.CheckinReward)
	if err != nil {
		return WebCheckinStatus{}, err
	}
	member, err := webCheckinMember(ctx, tx, c.AppID, uid)
	if err != nil {
		return WebCheckinStatus{}, err
	}
	status, err := readWebCheckinStatus(ctx, tx, c, cfg, member, uid, time.Now())
	if err != nil {
		return WebCheckinStatus{}, err
	}
	return status, tx.Commit()
}

func (s *Service) PerformWebCheckin(ctx context.Context, uid int64) (WebCheckinResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return WebCheckinResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	c, err := s.lockConfig(ctx, tx)
	if err != nil {
		return WebCheckinResult{}, err
	}
	configuredApp := c.AppID
	if c.AppID == "" {
		c.AppID = "web"
	} else if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1,273))`, c.AppID); err != nil {
		return WebCheckinResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,272))`, c.AppID); err != nil {
		return WebCheckinResult{}, err
	}
	cfg, err := lockCheckinConfig(ctx, tx, c)
	if err != nil {
		return WebCheckinResult{}, err
	}
	if !cfg.webEnabled() {
		return WebCheckinResult{}, &WebCheckinUnavailable{Reason: checkinDisabled}
	}
	member, err := webCheckinMember(ctx, tx, configuredApp, uid)
	if err != nil {
		return WebCheckinResult{}, err
	}
	job := Job{MemberID: member}
	if job.MemberID == "" {
		job.MemberID = fmt.Sprintf("web:%d", uid)
	}
	at := time.Now().Truncate(time.Microsecond)
	settlement, err := settleDailyCheckin(ctx, tx, c, cfg, job, uid, webCheckinSource, at)
	if err != nil {
		return WebCheckinResult{}, err
	}
	status, err := readWebCheckinStatus(ctx, tx, c, cfg, member, uid, at)
	if err != nil {
		return WebCheckinResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return WebCheckinResult{}, err
	}
	result := WebCheckinResult{AlreadyCheckedIn: settlement.already, RewardAmount: settlement.amount, Status: status, Message: "签到成功。"}
	if settlement.already {
		result.Message = checkinAlready
	} else {
		if reward := cfg.streakReward(); settlement.bonus && reward.Type == "balance" {
			result.BonusAmount = reward.Amount
		}
		s.invalidate(ctx, uid)
	}
	return result, nil
}

func webCheckinMember(ctx context.Context, tx *sql.Tx, appID string, uid int64) (string, error) {
	var active bool
	var member string
	err := tx.QueryRowContext(ctx, `SELECT status='active' AND deleted_at IS NULL, COALESCE((
 SELECT member_id FROM qq_bot_bindings WHERE app_id=NULLIF($1,'') AND user_id=$2), '') FROM users WHERE id=$2`, appID, uid).Scan(&active, &member)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		return "", ErrWebCheckinAccount
	}
	return member, err
}

func (c CheckinConfig) webEnabled() bool {
	return c.Enabled && c.WebCheckinEnabled
}

func readWebCheckinStatus(ctx context.Context, tx *sql.Tx, c Config, cfg CheckinConfig, member string, uid int64, at time.Time) (WebCheckinStatus, error) {
	status := WebCheckinStatus{
		Enabled: cfg.webEnabled(), TodayDate: day(at), CycleDays: cfg.streakDays(),
		MinAmount: cfg.MinAmount, MaxAmount: cfg.MaxAmount, RecentRecords: []WebCheckinRecord{},
	}
	if status.CycleDays <= 0 {
		status.CycleDays = 7
	}
	if reward := cfg.streakReward(); reward.Type == "balance" {
		status.StreakMinAmount, status.StreakMaxAmount = reward.Amount, reward.Amount
	}
	var err error
	status.TodayReward, status.CheckedToday, err = todayCheckin(ctx, tx, c.AppID, member, uid, status.TodayDate)
	if err != nil {
		return status, err
	}
	status.TotalDays, status.StreakDays, err = checkinProgress(ctx, tx, uid, at)
	if err != nil {
		return status, err
	}
	if status.StreakDays > 0 {
		status.StreakDays = (status.StreakDays-1)%status.CycleDays + 1
	}
	status.IneligibleReason = checkinDisabled
	if status.Enabled {
		status.IneligibleReason, err = checkinIneligibleReason(ctx, tx, cfg, uid, false)
		if err != nil {
			return status, err
		}
	}
	status.Eligible = status.IneligibleReason == ""
	rows, err := tx.QueryContext(ctx, `SELECT TO_CHAR(created_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'), amount,
 CASE WHEN source_member_id=$2 THEN 'web' ELSE 'qqbot' END FROM qq_bot_rewards
 WHERE user_id=$1 AND kind='checkin' AND created_at <= $3 ORDER BY created_at DESC, id DESC LIMIT 30`, uid, webCheckinSource, at)
	if err != nil {
		return status, err
	}
	defer rows.Close()
	for rows.Next() {
		var record WebCheckinRecord
		if err = rows.Scan(&record.Date, &record.Amount, &record.Source); err != nil {
			return status, err
		}
		status.RecentRecords = append(status.RecentRecords, record)
	}
	if err := rows.Err(); err != nil {
		return status, err
	}
	status.Activities, err = readWorkbenchActivities(ctx, tx, cfg, status, member, uid, at)
	return status, err
}
