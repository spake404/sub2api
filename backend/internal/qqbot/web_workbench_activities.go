package qqbot

import (
	"context"
	"database/sql"
	"sort"
	"time"
)

type WorkbenchActivity struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind,omitempty"`
	Period       string  `json:"period,omitempty"`
	Order        int     `json:"order"`
	Current      float64 `json:"current,omitempty"`
	Target       float64 `json:"target,omitempty"`
	DailyAmount  float64 `json:"daily_amount,omitempty"`
	ProgressText string  `json:"progress_text,omitempty"`
	RewardText   string  `json:"reward_text,omitempty"`
	Status       string  `json:"status,omitempty"`
	Completed    bool    `json:"completed,omitempty"`
	Claimed      bool    `json:"claimed,omitempty"`
	Cycles       int64   `json:"cycles,omitempty"`
}

func readWorkbenchActivities(ctx context.Context, tx *sql.Tx, cfg CheckinConfig, checkin WebCheckinStatus, member string, uid int64, at time.Time) ([]WorkbenchActivity, error) {
	type orderedActivity struct {
		activity WorkbenchActivity
		sunk     bool
	}
	ordered := []orderedActivity{}
	if cfg.workbenchVisible() {
		activity := WorkbenchActivity{ID: "checkin", Type: "checkin", Name: "每日签到", Period: "daily", Order: cfg.WorkbenchOrder, Target: 1, Status: "available"}
		switch {
		case checkin.CheckedToday:
			activity.Current, activity.Completed, activity.Claimed, activity.Status = 1, true, true, "completed"
		case !checkin.Enabled:
			activity.Status = "disabled"
		case !checkin.Eligible:
			activity.Status = "ineligible"
		}
		ordered = append(ordered, orderedActivity{activity: activity})
	}

	var visibleTasks []GrowthTask
	for _, tasks := range [][]GrowthTask{cfg.Growth.tasks(), cfg.Growth.PeriodicTasks} {
		for _, task := range tasks {
			if task.Enabled && task.WorkbenchVisible {
				visibleTasks = append(visibleTasks, task)
			}
		}
	}
	if len(visibleTasks) == 0 {
		activities := make([]WorkbenchActivity, len(ordered))
		for i, item := range ordered {
			activities[i] = item.activity
		}
		return activities, nil
	}
	progressByPeriod, err := loadGrowthProgress(ctx, tx, uid, visibleTasks, at, false)
	if err != nil {
		return nil, err
	}
	for _, task := range cfg.Growth.tasks() {
		if !task.Enabled || !task.WorkbenchVisible {
			continue
		}
		period := growthTaskPeriod(task)
		snapshot, status, err := activityRewardSnapshot(ctx, tx, growthTaskRewardKey(uid, task, at))
		if err != nil {
			return nil, err
		}
		activity := workbenchGrowthTask(task, progressByPeriod[period], member, snapshot, status)
		if activity.Claimed && task.WorkbenchCompletedBehavior == "hide" {
			continue
		}
		ordered = append(ordered, orderedActivity{
			activity: activity,
			sunk:     activity.Claimed && task.WorkbenchCompletedBehavior == "sink",
		})
	}
	for _, task := range cfg.Growth.PeriodicTasks {
		if !task.Enabled || !task.WorkbenchVisible {
			continue
		}
		state, err := readPeriodicGrowthProgress(ctx, tx, uid, task, progressByPeriod["once"], at)
		if err != nil {
			return nil, err
		}
		activity := WorkbenchActivity{
			ID: "periodic:" + task.ID, Type: "periodic_task", Name: task.Name, Kind: task.Kind, Period: "periodic",
			Order: task.WorkbenchOrder, Current: state.current, Target: task.Target, DailyAmount: task.DailyAmount,
			ProgressText: state.text, RewardText: task.reward().description(), Cycles: state.cycles,
			Completed: state.completed, Claimed: state.cycles > 0, Status: "in_progress",
		}
		if state.completed {
			activity.Status = "completed"
		}
		ordered = append(ordered, orderedActivity{activity: activity})
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].sunk != ordered[j].sunk {
			return !ordered[i].sunk
		}
		left, right := ordered[i].activity.Order, ordered[j].activity.Order
		return left > 0 && (right == 0 || left < right)
	})
	activities := make([]WorkbenchActivity, len(ordered))
	for i, item := range ordered {
		activities[i] = item.activity
	}
	return activities, nil
}

func workbenchGrowthTask(task GrowthTask, progress growthProgress, member string, snapshot GrowthReward, status string) WorkbenchActivity {
	current, completed, text := progress.taskProgress(task)
	reward := task.reward()
	claimed := status != ""
	if claimed {
		reward = snapshot
	}
	switch {
	case task.Kind == "binding" && member == "":
		current, completed, text, status = 0, false, "未绑定 QQ", "unbound"
	case !claimed && completed:
		status = "completed"
	case !claimed:
		status = "in_progress"
	}
	return WorkbenchActivity{
		ID: "task:" + task.ID, Type: "growth_task", Name: task.Name, Kind: task.Kind, Period: growthTaskPeriod(task),
		Order: task.WorkbenchOrder, Current: current, Target: task.Target, DailyAmount: task.DailyAmount,
		ProgressText: text, RewardText: reward.description(), Status: status, Completed: completed, Claimed: claimed,
	}
}
