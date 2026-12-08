package service

import (
	"encoding/json"
	"strings"
)

type ModelOverviewCardConfig struct {
	GroupID     int64  `json:"group_id"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Tag         string `json:"tag,omitempty"`
	SortOrder   int    `json:"sort_order"`
	Hidden      bool   `json:"hidden,omitempty"`
}

type ModelOverviewConfig struct {
	RateDescription string                    `json:"rate_description,omitempty"`
	Cards           []ModelOverviewCardConfig `json:"cards,omitempty"`
}

// ParseModelOverviewConfig reads a stored config, using the zero value for missing or invalid JSON.
func ParseModelOverviewConfig(raw string) ModelOverviewConfig {
	var cfg ModelOverviewConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return ModelOverviewConfig{}
	}
	return NormalizeModelOverviewConfig(cfg)
}

// NormalizeModelOverviewConfig keeps the first card for each valid group ID in input order.
func NormalizeModelOverviewConfig(cfg ModelOverviewConfig) ModelOverviewConfig {
	trim := func(text string, max int) string {
		return strings.TrimSpace(trimRunes(strings.TrimSpace(text), max))
	}
	result := ModelOverviewConfig{RateDescription: trim(cfg.RateDescription, 1000)}
	seen := make(map[int64]struct{}, len(cfg.Cards))
	for _, card := range cfg.Cards {
		if card.GroupID <= 0 {
			continue
		}
		if _, ok := seen[card.GroupID]; ok {
			continue
		}
		seen[card.GroupID] = struct{}{}
		card.Title = trim(card.Title, 200)
		card.Description = trim(card.Description, 500)
		card.Tag = trim(card.Tag, 80)
		result.Cards = append(result.Cards, card)
	}
	return result
}

func parseOptionalModelOverviewConfig(raw string) *ModelOverviewConfig {
	cfg := ParseModelOverviewConfig(raw)
	if cfg.RateDescription == "" && len(cfg.Cards) == 0 {
		return nil
	}
	return &cfg
}
