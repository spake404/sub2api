//go:build integration

package qqbot

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSiteDailySpend(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	s := savedBot(t, db)
	insightsUsageTable(t, db)
	c, err := s.Config(ctx)
	require.NoError(t, err)
	tid := couponFixture(t, db)
	daily := GrowthTask{ID: "dailyspend", Name: "累计消费金额", Period: "daily", Kind: "usage_amount", Target: 50, Enabled: true, WorkbenchVisible: true, Reward: &GrowthReward{Type: "coupon", Quantity: 1, CouponTemplateID: tid}}
	weekly := daily
	weekly.ID, weekly.Period, weekly.Name, weekly.WorkbenchVisible = "weeklyspend", "weekly", "每周消费", false
	cfg := CheckinConfig{Growth: GrowthConfig{Tasks: []GrowthTask{daily, weekly, {ID: "calls", Name: "调用", Period: "daily", Kind: "usage_count", Target: 1, Enabled: true, Chances: 1}}}}
	require.NoError(t, s.SaveCheckinConfig(ctx, cfg))
	unbound, bound, blocked, inactive, low, late := user(t, db), user(t, db), user(t, db), user(t, db), user(t, db), user(t, db)
	bind(t, db, bound, "member")
	bind(t, db, blocked, "blocked")
	_, err = db.Exec("UPDATE qq_bot_bindings SET group_id='forbidden' WHERE user_id=$1", blocked)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET status='disabled' WHERE id=$1", inactive)
	require.NoError(t, err)
	start := time.Date(2026, 12, 27, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	spend := func(uid int64, at time.Time, amount float64) {
		_, err := db.Exec("INSERT INTO usage_logs(user_id,model,created_at,actual_cost) VALUES($1,'test',$2,$3)", uid, at, amount)
		require.NoError(t, err)
	}
	for _, uid := range []int64{unbound, bound, blocked, inactive} {
		spend(uid, start, 50)
	}
	spend(low, start, 49.9999)
	spend(unbound, start.Add(-time.Microsecond), 51)
	spend(late, start.Add(24*time.Hour-time.Microsecond), 50)
	at := start.Add(time.Hour)
	checkPage := func(claimed bool) {
		tx, e := db.BeginTx(ctx, nil)
		require.NoError(t, e)
		defer tx.Rollback()
		items, e := readWorkbenchActivities(ctx, tx, cfg, WebCheckinStatus{}, "", unbound, at)
		require.NoError(t, e)
		for _, a := range items {
			if a.ID == "task:dailyspend" {
				require.True(t, a.Completed)
				require.Equal(t, claimed, a.Claimed)
				require.Contains(t, a.RewardText, "充值优惠券")
				if claimed {
					require.Equal(t, "fulfilled", a.Status)
				} else {
					require.Equal(t, "completed", a.Status)
				}
				return
			}
		}
		t.Fatal("missing activity")
	}
	checkPage(false)
	errs := make(chan error, 5)
	for range 4 {
		go func() { errs <- s.scanDailySpend(ctx, c, at) }()
	}
	go func() {
		_, _, e := s.processGrowthTasks(ctx, c, Job{MemberID: "member", GroupID: "group"}, at, false)
		errs <- e
	}()
	for range 5 {
		require.NoError(t, <-errs)
	}
	checkPage(true)
	count := func(query string, n int, args ...any) {
		var got int
		require.NoError(t, db.QueryRow(query, args...).Scan(&got))
		require.Equal(t, n, got, query)
	}
	count("SELECT COUNT(*) FROM user_recharge_coupons WHERE source='qq_growth' AND status='available'", 4)
	for _, id := range []int64{unbound, bound, blocked} {
		count("SELECT COUNT(*) FROM qq_bot_reward_codes WHERE source_key=$1 AND status='fulfilled'", 1, growthTaskRewardKey(id, daily, at))
	}
	count("SELECT COUNT(*) FROM qq_bot_reward_codes WHERE user_id IN ($1,$2)", 2, unbound, blocked)
	count("SELECT COUNT(*) FROM qq_bot_reward_codes WHERE user_id IN ($1,$2,$3)", 0, inactive, low, late)
	next := start.Add(24 * time.Hour)
	spend(unbound, next, 50)
	_, err = db.Exec("WITH paid AS (INSERT INTO payment_orders(user_id,amount) VALUES($1,100) RETURNING id) UPDATE user_recharge_coupons SET status='used',used_at=NOW(),order_id=(SELECT id FROM paid) WHERE user_id=$1", unbound)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, s.scanDailySpend(ctx, c, next))
	}
	count("SELECT COUNT(*) FROM qq_bot_reward_codes WHERE source_key=$1", 1, growthTaskRewardKey(late, daily, at))
	count("SELECT COUNT(*) FROM qq_bot_reward_codes WHERE source_key=$1", 1, growthTaskRewardKey(unbound, daily, next))
	count("SELECT COUNT(*) FROM user_recharge_coupons WHERE user_id=$1", 2, unbound)
	count("SELECT COUNT(*) FROM user_recharge_coupons", 6)
	_, err = db.Exec("UPDATE recharge_coupon_templates SET max_issues=issued_count WHERE id=$1", tid)
	require.NoError(t, err)
	spend(low, next, 50)
	require.Error(t, s.scanDailySpend(ctx, c, next))
	count("SELECT COUNT(*) FROM qq_bot_reward_codes WHERE user_id=$1", 0, low)
	count("SELECT COUNT(*) FROM user_recharge_coupons", 6)
}
