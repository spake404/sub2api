package qqbot

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestWorkbenchConfigValidation(t *testing.T) {
	var cfg CheckinConfig
	require.NoError(t, json.Unmarshal([]byte(`{"growth":{"tasks":[{"id":"calls","name":"Calls","kind":"usage_count","target":2}]}}`), &cfg))
	require.True(t, cfg.workbenchVisible())
	require.Zero(t, cfg.WorkbenchOrder)
	require.False(t, cfg.Growth.Tasks[0].WorkbenchVisible)
	require.Zero(t, cfg.Growth.Tasks[0].WorkbenchOrder)
	require.NoError(t, validateCheckin(cfg))

	cfg.WorkbenchOrder, cfg.Growth.Tasks[0].WorkbenchOrder = 999, 999
	require.NoError(t, validateCheckin(cfg))
	for _, invalid := range []int{-1, 1000} {
		cfg.WorkbenchOrder = invalid
		require.ErrorContains(t, validateCheckin(cfg), "工作台显示位次")
		cfg.WorkbenchOrder = 0
		cfg.Growth.Tasks[0].WorkbenchOrder = invalid
		require.ErrorContains(t, validateGrowth(cfg), "工作台显示位次")
		cfg.Growth.PeriodicTasks, cfg.Growth.Tasks = cfg.Growth.Tasks, []GrowthTask{}
		require.ErrorContains(t, validateGrowth(cfg), "工作台显示位次")
		cfg.Growth.Tasks, cfg.Growth.PeriodicTasks = cfg.Growth.PeriodicTasks, nil
	}
	cfg.Growth.Tasks[0].WorkbenchOrder = 0
	for _, valid := range []string{"", "keep", "hide", "sink"} {
		cfg.Growth.Tasks[0].WorkbenchCompletedBehavior = valid
		require.NoError(t, validateGrowth(cfg))
	}
	cfg.Growth.Tasks[0].WorkbenchCompletedBehavior = "archive"
	require.ErrorContains(t, validateGrowth(cfg), "领完后的工作台显示方式")
	cfg.Growth.Tasks[0].WorkbenchCompletedBehavior = ""
}

func TestWorkbenchCheckinConfigMerge(t *testing.T) {
	const stored = `{"workbench_visible":false,"workbench_order":6}`
	for _, tc := range []struct {
		name, section, request string
		visible                bool
		order                  int
	}{
		{"legacy JSON", "", `{}`, false, 6},
		{"check-in omission", "checkin", `{}`, false, 6},
		{"growth section", "tasks", `{"workbench_visible":true,"workbench_order":2}`, false, 6},
		{"periodic section", "periodic_tasks", `{}`, false, 6},
		{"check-in updates", "checkin", `{"workbench_visible":true,"workbench_order":2}`, true, 2},
		{"check-in resets position", "checkin", `{"workbench_order":0}`, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			var next CheckinConfig
			require.NoError(t, json.Unmarshal([]byte(tc.request), &next))
			ctx := WithCheckinSection(context.Background(), tc.section)
			mock.ExpectBegin()
			mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs(checkinConfigLock).WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectQuery(`SELECT value FROM settings`).WithArgs(configKey).WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(`SELECT value FROM settings`).WithArgs(checkinConfigKey).WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(stored))
			var payload checkinConfigArgument
			mock.ExpectExec(`INSERT INTO settings`).WithArgs(checkinConfigKey, &payload).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			require.NoError(t, (&Service{db: db}).SaveCheckinConfig(ctx, next))
			require.NoError(t, mock.ExpectationsWereMet())
			require.NotNil(t, payload.WorkbenchVisible)
			require.Equal(t, tc.visible, payload.workbenchVisible())
			require.Equal(t, tc.order, payload.WorkbenchOrder)
		})
	}
}

type checkinConfigArgument struct{ CheckinConfig }

func (arg *checkinConfigArgument) Match(value driver.Value) bool {
	raw, ok := value.(string)
	return ok && json.Unmarshal([]byte(raw), &arg.CheckinConfig) == nil
}

func TestWorkbenchSkipsHiddenGrowthQueries(t *testing.T) {
	for _, visible := range []bool{true, false} {
		cfg := CheckinConfig{WorkbenchVisible: &visible, Growth: GrowthConfig{
			Tasks:         []GrowthTask{{Enabled: true, Kind: "usage_count"}},
			PeriodicTasks: []GrowthTask{{WorkbenchVisible: true, Kind: "usage_count"}},
		}}
		activities, err := readWorkbenchActivities(context.Background(), nil, cfg, WebCheckinStatus{CheckedToday: true}, "", 42, time.Now())
		require.NoError(t, err)
		if visible {
			require.Len(t, activities, 1)
			require.Equal(t, "checkin", activities[0].ID)
			require.True(t, activities[0].Completed)
		} else {
			payload, err := json.Marshal(WebCheckinStatus{Activities: activities})
			require.NoError(t, err)
			require.Contains(t, string(payload), `"activities":[]`)
		}
	}
}

func TestWorkbenchActivitiesProgressSnapshotsAndOrder(t *testing.T) {
	const uid = int64(42)
	at := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.MatchExpectationsInOrder(false)
	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	weekly := GrowthTask{ID: "weekly", Name: "Weekly usage", Kind: "usage_count", Period: "weekly", Target: 5, Enabled: true, WorkbenchVisible: true, WorkbenchOrder: 2, Chances: 10}
	binding := GrowthTask{ID: "binding", Name: "Bind QQ", Kind: "binding", Target: 1, Enabled: true, WorkbenchVisible: true}
	cycle := GrowthTask{ID: "cycle", Name: "Usage cycle", Kind: "usage_tokens", Target: 25, Enabled: true, WorkbenchVisible: true, WorkbenchOrder: 1}
	streak := GrowthTask{ID: "streak", Name: "Usage streak", Kind: "usage_amount_streak", Target: 2, DailyAmount: 3, Enabled: true, WorkbenchVisible: true}
	cfg := CheckinConfig{WorkbenchOrder: 2, Growth: GrowthConfig{
		Tasks:         []GrowthTask{weekly, binding, {ID: "hidden", Kind: "recharge_total", Enabled: true}, {ID: "disabled", Kind: "invite_count", WorkbenchVisible: true}},
		PeriodicTasks: []GrowthTask{cycle, streak},
	}}
	usageColumns := []string{"calls", "tokens", "spent", "days", "models"}
	mock.ExpectQuery(`FROM usage_logs`).WithArgs(uid, at, growthPeriodStart("weekly", at)).WillReturnRows(sqlmock.NewRows(usageColumns).AddRow(5, "40", "6", 3, 2))
	mock.ExpectQuery(`FROM usage_logs`).WithArgs(uid, at, nil).WillReturnRows(sqlmock.NewRows(usageColumns).AddRow(12, "70", "15", 4, 2))
	mock.ExpectQuery(`SELECT COALESCE\(jsonb_agg`).WithArgs(uid, at).WillReturnRows(sqlmock.NewRows([]string{"days"}).AddRow(`[{"day":"2026-11-20","amount":"3"},{"day":"2026-11-21","amount":"3"},{"day":"2026-11-22","amount":"3"},{"day":"2026-11-23","amount":"4"}]`))
	mock.ExpectQuery(`FROM qq_bot_reward_codes`).WithArgs(growthTaskRewardKey(uid, weekly, at)).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`FROM qq_bot_lottery_chance_grants`).WithArgs(growthTaskRewardKey(uid, weekly, at)).WillReturnRows(sqlmock.NewRows([]string{"chances"}).AddRow(3))
	mock.ExpectQuery(`FROM qq_bot_reward_codes`).WithArgs(growthTaskRewardKey(uid, binding, at)).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`FROM qq_bot_lottery_chance_grants`).WithArgs(growthTaskRewardKey(uid, binding, at)).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`FROM qq_bot_periodic_growth_progress`).WithArgs(uid, cycle.ID, cycle.Kind).WillReturnRows(sqlmock.NewRows([]string{"consumed", "cycles"}).AddRow("50", 2))
	mock.ExpectQuery(`FROM qq_bot_growth_amount_day_progress`).WithArgs(uid, streak.ID, streak.Kind).WillReturnRows(sqlmock.NewRows([]string{"last_reward_day", "cycles"}).AddRow(time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC), 1))

	activities, err := readWorkbenchActivities(ctx, tx, cfg, WebCheckinStatus{Enabled: true, Eligible: true}, "", uid, at)
	require.NoError(t, err)
	require.Equal(t, []WorkbenchActivity{
		{ID: "periodic:cycle", Type: "periodic_task", Name: cycle.Name, Kind: cycle.Kind, Period: "periodic", Order: 1, Current: 20, Target: 25, ProgressText: "20/25 Token", RewardText: "0 次抽奖机会", Status: "in_progress", Claimed: true, Cycles: 2},
		{ID: "checkin", Type: "checkin", Name: "每日签到", Period: "daily", Order: 2, Target: 1, Status: "available"},
		{ID: "task:weekly", Type: "growth_task", Name: weekly.Name, Kind: weekly.Kind, Period: "weekly", Order: 2, Current: 5, Target: 5, ProgressText: "5/5 次", RewardText: "3 次抽奖机会", Status: "fulfilled", Completed: true, Claimed: true},
		{ID: "task:binding", Type: "growth_task", Name: binding.Name, Kind: binding.Kind, Period: "once", Target: 1, ProgressText: "未绑定 QQ", RewardText: "0 次抽奖机会", Status: "unbound"},
		{ID: "periodic:streak", Type: "periodic_task", Name: streak.Name, Kind: streak.Kind, Period: "periodic", Current: 2, Target: 2, DailyAmount: 3, ProgressText: "未结算最长连续 2/2 天（每日消费满 USD 3.00）", RewardText: "0 次抽奖机会", Status: "completed", Completed: true, Claimed: true, Cycles: 1},
	}, activities)
	mock.ExpectRollback()
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestWorkbenchGrowthTaskNumericProgress(t *testing.T) {
	at := growthPeriodStart("daily", time.Now())
	days := []growthAmountDay{{Day: at.AddDate(0, 0, -1), Amount: decimal.NewFromInt(3)}, {Day: at, Amount: decimal.NewFromInt(4)}}
	progress := growthProgress{
		at: at, usage: 7, days: 2, models: 3, invites: 4, total: 8, streak: 6,
		tokens: decimal.NewFromInt(123), spent: decimal.NewFromFloat(2.75), recharge: decimal.NewFromFloat(30.25),
		amountDays: map[string][]growthAmountDay{"usage": days, "recharge": days},
	}
	for kind, current := range map[string]float64{
		"binding": 1, "usage_count": 7, "usage_days": 2, "model_count": 3, "invite_count": 4, "checkin_total": 8,
		"checkin_streak": 6, "usage_tokens": 123, "usage_amount": 2.75, "recharge_total": 30.25,
		"usage_amount_days": 2, "usage_amount_streak": 2, "recharge_days": 2, "recharge_streak": 2,
	} {
		t.Run(kind, func(t *testing.T) {
			target := float64(5)
			if kind == "binding" {
				target = 1
			}
			task := GrowthTask{Kind: kind, Target: target, DailyAmount: 3}
			activity := workbenchGrowthTask(task, progress, "member", GrowthReward{}, "")
			require.Equal(t, current, activity.Current)
			require.Equal(t, target, activity.Target)
			require.Equal(t, current >= target, activity.Completed)
			require.NotEmpty(t, activity.ProgressText)
		})
	}
}

func TestWorkbenchCompletedBehaviorHideAndSink(t *testing.T) {
	const uid = int64(42)
	at := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.MatchExpectationsInOrder(false)
	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	hidden := GrowthTask{ID: "bind_hide", Name: "Hide after claim", Kind: "binding", Target: 1, Enabled: true, WorkbenchVisible: true, WorkbenchOrder: 1, WorkbenchCompletedBehavior: "hide"}
	sunk := GrowthTask{ID: "bind_sink", Name: "Sink after claim", Kind: "binding", Target: 1, Enabled: true, WorkbenchVisible: true, WorkbenchOrder: 1, WorkbenchCompletedBehavior: "sink"}
	kept := GrowthTask{ID: "bind_keep", Name: "Keep after claim", Kind: "binding", Target: 1, Enabled: true, WorkbenchVisible: true, WorkbenchOrder: 2, WorkbenchCompletedBehavior: "keep"}
	unclaimedHide := GrowthTask{ID: "bind_unclaimed", Name: "Unclaimed hide", Kind: "binding", Target: 1, Enabled: true, WorkbenchVisible: true, WorkbenchOrder: 3, WorkbenchCompletedBehavior: "hide"}
	cfg := CheckinConfig{WorkbenchOrder: 2, Growth: GrowthConfig{Tasks: []GrowthTask{hidden, sunk, kept, unclaimedHide}}}

	grantRow := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"reward_type", "amount", "quantity", "prize_name", "claim_instructions", "status", "coupon_template_id"}).
			AddRow("balance", "2.00", 0, "", "", "fulfilled", 0)
	}
	mock.ExpectQuery(`FROM qq_bot_reward_codes`).WithArgs(growthTaskRewardKey(uid, hidden, at)).WillReturnRows(grantRow())
	mock.ExpectQuery(`FROM qq_bot_reward_codes`).WithArgs(growthTaskRewardKey(uid, sunk, at)).WillReturnRows(grantRow())
	mock.ExpectQuery(`FROM qq_bot_reward_codes`).WithArgs(growthTaskRewardKey(uid, kept, at)).WillReturnRows(grantRow())
	mock.ExpectQuery(`FROM qq_bot_reward_codes`).WithArgs(growthTaskRewardKey(uid, unclaimedHide, at)).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`FROM qq_bot_lottery_chance_grants`).WithArgs(growthTaskRewardKey(uid, unclaimedHide, at)).WillReturnError(sql.ErrNoRows)

	activities, err := readWorkbenchActivities(ctx, tx, cfg, WebCheckinStatus{Enabled: true, Eligible: true}, "member-1", uid, at)
	require.NoError(t, err)
	ids := make([]string, len(activities))
	for i, item := range activities {
		ids[i] = item.ID
	}
	require.Equal(t, []string{"checkin", "task:bind_keep", "task:bind_unclaimed", "task:bind_sink"}, ids)
	mock.ExpectRollback()
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}
