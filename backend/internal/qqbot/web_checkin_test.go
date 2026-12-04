//go:build integration

package qqbot

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWebCheckinRequiresExplicitOptIn(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	bot := savedBot(t, db)
	uid := user(t, db)
	bind(t, db, uid, "member")

	assertDisabled := func() {
		t.Helper()
		status, err := bot.WebCheckinStatus(ctx, uid)
		require.NoError(t, err)
		require.False(t, status.Enabled)
		require.False(t, status.Eligible)
		require.Equal(t, checkinDisabled, status.IneligibleReason)
		_, err = bot.PerformWebCheckin(ctx, uid)
		var unavailable *WebCheckinUnavailable
		require.ErrorAs(t, err, &unavailable)
	}
	assertDisabled()

	legacyJSON := `{"enabled":true,"min_amount":0.1,"max_amount":0.1}`
	_, err := db.Exec(`INSERT INTO settings(key,value) VALUES($1,$2)`, checkinConfigKey, legacyJSON)
	require.NoError(t, err)
	assertDisabled()
	var rewards int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM qq_bot_rewards WHERE user_id=$1`, uid).Scan(&rewards))
	require.Zero(t, rewards)

	cfg, err := bot.Config(ctx)
	require.NoError(t, err)
	message, err := bot.reward(ctx, cfg, Job{MemberID: "member", GroupID: "group"}, "checkin")
	require.NoError(t, err)
	require.Contains(t, message, "签到成功")

	saveJSON := func(raw string, enabled bool) {
		t.Helper()
		var change CheckinConfig
		require.NoError(t, json.Unmarshal([]byte(raw), &change))
		current, err := bot.CheckinConfig(ctx)
		require.NoError(t, err)
		section := "checkin"
		versioned := WithCheckinSection(WithConfigVersion(ctx, CheckinSectionVersion(current, section)), section)
		require.NoError(t, bot.SaveCheckinConfig(versioned, change))
		stored, err := bot.CheckinConfig(ctx)
		require.NoError(t, err)
		require.Equal(t, enabled, stored.WebCheckinEnabled)
		payload, err := json.Marshal(stored)
		require.NoError(t, err)
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(payload, &fields))
		require.Equal(t, json.RawMessage(strconv.FormatBool(enabled)), fields["web_checkin_enabled"])
	}
	saveJSON(`{"enabled":true,"web_checkin_enabled":true,"min_amount":0.1,"max_amount":0.1}`, true)
	saveJSON(legacyJSON, true)
	webUID := user(t, db)
	first, err := bot.PerformWebCheckin(ctx, webUID)
	require.NoError(t, err)
	require.True(t, first.Status.Enabled)
	require.Equal(t, .1, first.RewardAmount)
	saveJSON(`{"enabled":false,"web_checkin_enabled":true}`, true)
	assertDisabled()
	saveJSON(`{"enabled":true,"web_checkin_enabled":false,"min_amount":0.1,"max_amount":0.1}`, false)
	saveJSON(legacyJSON, false)
	assertDisabled()
}

func TestWebCheckinSharesQQRewards(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	bot := savedBot(t, db)
	web := newMatureFixtureService(db, testEncryptor{}, true, nil)
	cfg, err := bot.Config(ctx)
	require.NoError(t, err)
	require.NoError(t, web.SaveCheckinConfig(ctx, CheckinConfig{Enabled: true, WebCheckinEnabled: true, MinAmount: .1, MaxAmount: .1}))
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
	require.NoError(t, web.SaveCheckinConfig(ctx, CheckinConfig{Enabled: true, WebCheckinEnabled: true, StreakDays: 1, StreakReward: &streakReward, Milestones: []CheckinMilestone{milestone}}))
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
	_, err = web.PerformWebCheckin(ctx, uid)
	require.ErrorContains(t, err, "签到活动未开启")
	status, err = web.WebCheckinStatus(ctx, uid)
	require.NoError(t, err)
	require.True(t, status.CheckedToday)
	require.False(t, status.Enabled)
}

func TestWebCheckinRebindingUsesShanghaiDayAndHidesPreviousReward(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	bot := savedBot(t, db)
	require.NoError(t, bot.SaveCheckinConfig(ctx, CheckinConfig{Enabled: true, WebCheckinEnabled: true, MinAmount: .1, MaxAmount: .1}))
	previous, current := user(t, db), user(t, db)
	bind(t, db, previous, "member")
	date := day(time.Now())
	_, err := db.Exec(`INSERT INTO qq_bot_rewards(reward_key,app_id,group_id,member_id,user_id,kind,amount,created_at)
 VALUES('legacy-member','app','group','member',$1,'checkin',.25,$2::date::timestamp AT TIME ZONE 'Asia/Shanghai')`, previous, date)
	require.NoError(t, err)
	require.NoError(t, bot.Unbind(ctx, previous, observedBinding(t, bot, previous, "member")))
	bind(t, db, current, "member")
	status, err := bot.WebCheckinStatus(ctx, current)
	require.NoError(t, err)
	require.True(t, status.CheckedToday)
	require.Zero(t, status.TodayReward)
	require.Empty(t, status.RecentRecords)
	result, err := bot.PerformWebCheckin(ctx, current)
	require.NoError(t, err)
	require.True(t, result.AlreadyCheckedIn)
	require.Zero(t, result.RewardAmount)
	require.Zero(t, result.BonusAmount)
	require.Equal(t, status, result.Status)
	require.Equal(t, date, result.Status.TodayDate)
	var balance float64
	var rewards int
	require.NoError(t, db.QueryRow(`SELECT balance, (SELECT COUNT(*) FROM qq_bot_rewards WHERE user_id=$1) FROM users WHERE id=$1`, current).Scan(&balance, &rewards))
	require.Zero(t, balance)
	require.Zero(t, rewards)
	_, err = db.Exec(`INSERT INTO qq_bot_rewards(reward_key,app_id,group_id,member_id,user_id,kind,amount,created_at)
 VALUES('legacy-account','old-app','group','old-member',$1,'checkin',.5,$2::date::timestamp AT TIME ZONE 'Asia/Shanghai')`, current, date)
	require.NoError(t, err)
	status, err = bot.WebCheckinStatus(ctx, current)
	require.NoError(t, err)
	require.Equal(t, .5, status.TodayReward)
	require.Equal(t, []WebCheckinRecord{{Date: date, Amount: .5, Source: "qqbot"}}, status.RecentRecords)
}
