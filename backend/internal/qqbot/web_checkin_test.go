//go:build integration

package qqbot

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWebCheckinSharesQQRewards(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	bot := savedBot(t, db)
	web := newMatureFixtureService(db, testEncryptor{}, true, nil)
	cfg, err := bot.Config(ctx)
	require.NoError(t, err)
	for _, source := range []string{"qqbot", "web", "concurrent"} {
		t.Run(source, func(t *testing.T) {
			uid := user(t, db)
			bind(t, db, uid, source)
			job := Job{MemberID: source, GroupID: "group"}
			switch source {
			case "qqbot":
				message, err := bot.reward(ctx, cfg, job, "checkin")
				require.NoError(t, err)
				require.Contains(t, message, "签到成功")
			case "web":
				first, err := web.PerformWebCheckin(ctx, uid)
				require.NoError(t, err)
				require.False(t, first.AlreadyCheckedIn)
				require.Equal(t, .1, first.RewardAmount)
			case "concurrent":
				var group sync.WaitGroup
				var qqMessage string
				var qqErr, webErr error
				var webResult WebCheckinResult
				start := make(chan struct{})
				group.Go(func() { <-start; qqMessage, qqErr = bot.reward(ctx, cfg, job, "checkin") })
				group.Go(func() { <-start; webResult, webErr = web.PerformWebCheckin(ctx, uid) })
				close(start)
				group.Wait()
				require.NoError(t, qqErr)
				require.NoError(t, webErr)
				require.Equal(t, qqMessage != checkinAlready, webResult.AlreadyCheckedIn)
			}
			status, err := web.WebCheckinStatus(ctx, uid)
			require.NoError(t, err)
			require.True(t, status.CheckedToday)
			require.Equal(t, .1, status.TodayReward)
			require.Equal(t, 1, status.StreakDays)
			require.Equal(t, 1, status.TotalDays)
			require.Len(t, status.RecentRecords, 1)
			if source != "concurrent" {
				require.Equal(t, WebCheckinRecord{Date: status.TodayDate, Amount: .1, Source: source}, status.RecentRecords[0])
			}
			repeat, err := web.PerformWebCheckin(ctx, uid)
			require.NoError(t, err)
			require.True(t, repeat.AlreadyCheckedIn)
			require.Equal(t, .1, repeat.RewardAmount)
			require.Equal(t, status, repeat.Status)
			message, err := bot.reward(ctx, cfg, job, "checkin")
			require.NoError(t, err)
			require.Equal(t, "今日已签到。", message)
			var balance float64
			var rewards, history int
			require.NoError(t, db.QueryRow(`SELECT balance, (SELECT COUNT(*) FROM qq_bot_rewards WHERE user_id=$1), (SELECT COUNT(*) FROM redeem_codes WHERE used_by=$1) FROM users WHERE id=$1`, uid).Scan(&balance, &rewards, &history))
			require.Equal(t, .1, balance)
			require.Equal(t, 1, rewards)
			require.Equal(t, 1, history)
		})
	}
}

func TestWebCheckinWithoutQQAppAndAfterBinding(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	web := newMatureFixtureService(db, testEncryptor{}, true, nil)
	uid := user(t, db)
	_, err := web.PerformWebCheckin(ctx, uid)
	require.ErrorContains(t, err, "签到活动未开启")
	streakReward := GrowthReward{Type: "balance", Amount: .2}
	milestone := CheckinMilestone{ID: "first", Name: "首次签到", Days: 1, Enabled: true, Reward: GrowthReward{Type: "balance", Amount: .3}}
	require.NoError(t, web.SaveCheckinConfig(ctx, CheckinConfig{Enabled: true, StreakDays: 1, StreakReward: &streakReward, Milestones: []CheckinMilestone{milestone}}))
	status, err := web.WebCheckinStatus(ctx, uid)
	require.NoError(t, err)
	require.True(t, status.Eligible)
	require.False(t, status.CheckedToday)
	require.NotNil(t, status.RecentRecords)
	first, err := web.PerformWebCheckin(ctx, uid)
	require.NoError(t, err)
	require.False(t, first.AlreadyCheckedIn)
	require.Equal(t, float64(0), first.RewardAmount)
	require.Equal(t, .2, first.BonusAmount)
	require.True(t, first.Status.CheckedToday)
	var appID, memberID string
	var balance float64
	require.NoError(t, db.QueryRow(`SELECT app_id,member_id FROM qq_bot_rewards WHERE kind='checkin' AND user_id=$1`, uid).Scan(&appID, &memberID))
	require.Equal(t, "web", appID)
	require.Contains(t, memberID, "web:")
	bot := savedBot(t, db)
	cfg, err := bot.Config(ctx)
	require.NoError(t, err)
	bind(t, db, uid, "member")
	message, err := bot.reward(ctx, cfg, Job{MemberID: "member", GroupID: "group"}, "checkin")
	require.NoError(t, err)
	require.Equal(t, checkinAlready, message)
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=$1`, uid).Scan(&balance))
	require.Equal(t, .5, balance)
	require.NoError(t, web.SaveCheckinConfig(ctx, CheckinConfig{}))
	repeat, err := web.PerformWebCheckin(ctx, uid)
	require.NoError(t, err)
	require.True(t, repeat.AlreadyCheckedIn)
	require.False(t, repeat.Status.Enabled)
}

func TestWebCheckinUsesShanghaiDayAndLegacyIdentity(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	bot := savedBot(t, db)
	previous, current := user(t, db), user(t, db)
	bind(t, db, current, "member")
	date := day(time.Now())
	_, err := db.Exec(`INSERT INTO qq_bot_rewards(reward_key,app_id,group_id,member_id,user_id,kind,amount,created_at)
 VALUES('legacy-member','app','group','member',$1,'checkin',.25,$2::date::timestamp AT TIME ZONE 'Asia/Shanghai')`, previous, date)
	require.NoError(t, err)
	result, err := bot.PerformWebCheckin(ctx, current)
	require.NoError(t, err)
	require.True(t, result.AlreadyCheckedIn)
	require.Equal(t, .25, result.RewardAmount)
	require.Equal(t, date, result.Status.TodayDate)
	require.Empty(t, result.Status.RecentRecords)
	_, err = db.Exec(`INSERT INTO qq_bot_rewards(reward_key,app_id,group_id,member_id,user_id,kind,amount,created_at)
 VALUES('legacy-account','old-app','group','old-member',$1,'checkin',.5,$2::date::timestamp AT TIME ZONE 'Asia/Shanghai')`, current, date)
	require.NoError(t, err)
	status, err := bot.WebCheckinStatus(ctx, current)
	require.NoError(t, err)
	require.Equal(t, .5, status.TodayReward)
	require.Equal(t, []WebCheckinRecord{{Date: date, Amount: .5, Source: "qqbot"}}, status.RecentRecords)
}
