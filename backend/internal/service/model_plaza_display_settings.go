package service

import (
	"context"
	"encoding/json"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// PlazaGroupInsertAfter is a presentation instruction, not a group sort_order.
// Apply in array order, skipping pairs not present in the current view.
type PlazaGroupInsertAfter struct {
	GroupID      int64 `json:"group_id"`
	AfterGroupID int64 `json:"after_group_id"`
}

type ModelPlazaDisplayConfig struct {
	InsertAfter []PlazaGroupInsertAfter `json:"insert_after" binding:"required"`
}

func (cfg ModelPlazaDisplayConfig) validate() error {
	if cfg.InsertAfter == nil || len(cfg.InsertAfter) > 50 {
		return infraerrors.BadRequest("INVALID_MODEL_PLAZA_DISPLAY", "insert_after must be an array of at most 50 rules")
	}
	seen := make(map[int64]bool, len(cfg.InsertAfter))
	for _, rule := range cfg.InsertAfter {
		if rule.GroupID <= 0 || rule.AfterGroupID <= 0 || rule.GroupID == rule.AfterGroupID || seen[rule.GroupID] {
			return infraerrors.BadRequest("INVALID_MODEL_PLAZA_DISPLAY", "group IDs must be positive and distinct; move each group at most once")
		}
		seen[rule.GroupID] = true
	}
	return nil
}

// Never apply only a prefix of a malformed configuration. The admin can
// replace a missing or damaged document just like an empty rule list.
func parseModelPlazaDisplay(raw string) ModelPlazaDisplayConfig {
	var cfg ModelPlazaDisplayConfig
	if raw == "" || json.Unmarshal([]byte(raw), &cfg) != nil || cfg.validate() != nil {
		return ModelPlazaDisplayConfig{InsertAfter: []PlazaGroupInsertAfter{}}
	}
	return cfg
}

func (s *SettingService) GetModelPlazaDisplay(ctx context.Context) (ModelPlazaDisplayConfig, error) {
	values, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeyModelPlazaDisplay})
	if err != nil {
		return ModelPlazaDisplayConfig{}, err
	}
	return parseModelPlazaDisplay(values[SettingKeyModelPlazaDisplay]), nil
}

func (s *SettingService) UpdateModelPlazaDisplay(ctx context.Context, cfg ModelPlazaDisplayConfig) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.settingRepo.Set(ctx, SettingKeyModelPlazaDisplay, string(data))
}
