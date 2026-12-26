package qqbot

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
)

// The policy starts on a Beijing business day. The first previous-day
// sweep must not retroactively expand eligibility for older periods.
const dailySpendFirstDay = "2026-12-27"

func siteDailySpend(t GrowthTask) bool {
	return t.Kind == "usage_amount" && growthTaskPeriod(t) == "daily" && t.Enabled && t.reward().enabled()
}

// Keep the binding-based worker and its cursor independent. Only accounts
// with qualifying spend and missing daily keys need a locked recheck.
func (s *Service) scanDailySpend(ctx context.Context, c Config, at time.Time) error {
	if !c.Enabled || c.AppID == "" {
		return nil
	}
	cfg, err := loadCheckinConfig(ctx, s.db, c.CheckinReward)
	if err != nil {
		return err
	}
	var failures error
	for _, cutoff := range []time.Time{growthPreviousPeriodEnd("daily", at), at} {
		start := growthPeriodStart("daily", cutoff)
		if start.Format("2006-01-02") < dailySpendFirstDay {
			continue
		}
		var suffixes []string
		var targets []float64
		for _, t := range cfg.Growth.tasks() {
			if siteDailySpend(t) {
				suffixes = append(suffixes, growthTaskKeySuffix(t, cutoff))
				targets = append(targets, t.Target)
			}
		}
		if len(suffixes) == 0 {
			return nil
		}
		rows, err := s.db.QueryContext(ctx, `WITH totals AS (
   SELECT user_id,SUM(actual_cost) AS spent FROM usage_logs
   WHERE created_at >= $1 AND created_at <= $2 GROUP BY user_id)
   SELECT u.id FROM totals JOIN users u ON u.id=totals.user_id
   WHERE u.status='active' AND u.deleted_at IS NULL AND EXISTS (
    SELECT 1 FROM unnest($3::text[],$4::numeric[]) AS task(suffix,target)
    WHERE totals.spent>=task.target
    AND NOT EXISTS (SELECT 1 FROM qq_bot_reward_codes WHERE source_key='qq-growth:'||u.id||':'||task.suffix)
    AND NOT EXISTS (SELECT 1 FROM qq_bot_lottery_chance_grants WHERE source_key='qq-growth:'||u.id||':'||task.suffix))
   ORDER BY u.id`, start, cutoff, pq.Array(suffixes), pq.Array(targets))
		if err != nil {
			return errors.Join(failures, err)
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				break
			}
			ids = append(ids, id)
		}
		if err = errors.Join(err, rows.Err(), rows.Close()); err != nil {
			return errors.Join(failures, err)
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return errors.Join(failures, ctx.Err())
			}
			failures = errors.Join(failures, s.grantDailySpend(ctx, c.AppID, id, cutoff, at))
		}
	}
	return failures
}

func (s *Service) grantDailySpend(ctx context.Context, app string, uid int64, cutoff, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c, err := s.lockConfig(ctx, tx)
	if err != nil || !c.Enabled || c.AppID != app {
		return err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,272))`, app); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, checkinConfigLock); err != nil {
		return err
	}
	var j Job
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(b.member_id,''),COALESCE(b.group_id,'') FROM users u
 LEFT JOIN qq_bot_bindings b ON b.user_id=u.id AND b.app_id=$2
 WHERE u.id=$1 AND u.status='active' AND u.deleted_at IS NULL FOR UPDATE OF u`, uid, app).Scan(&j.MemberID, &j.GroupID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	cfg, err := loadCheckinConfig(ctx, tx, c.CheckinReward)
	if err != nil {
		return err
	}
	var tasks []GrowthTask
	for _, t := range cfg.Growth.tasks() {
		if siteDailySpend(t) {
			tasks = append(tasks, t)
		}
	}
	progress, err := loadGrowthProgress(ctx, tx, uid, tasks, cutoff, true)
	if err != nil {
		return err
	}
	changed := false
	for _, t := range tasks {
		if ok, _ := progress["daily"].task(t); !ok {
			continue
		}
		reward := t.reward()
		granted, e := grantActivityReward(ctx, tx, c, j, uid, growthTaskRewardKey(uid, t, cutoff), "growth", growthTaskPeriodLabel(t)+"："+t.Name, reward, at)
		if errors.Is(e, ErrRewardBudget) {
			continue
		}
		if e != nil {
			return e
		}
		changed = changed || (granted && reward.Type == "balance")
	}
	if err = tx.Commit(); err == nil && changed {
		s.invalidate(ctx, uid)
	}
	return err
}
