package service

import (
	"encoding/json"
	"slices"
	"strings"
)

func parseRechargeEstimatorGroupIDs(raw string) []int64 {
	var ids []int64
	if json.Unmarshal([]byte(raw), &ids) != nil {
		return nil
	}
	return normalizeRechargeEstimatorGroupIDs(ids)
}

func normalizeRechargeEstimatorGroupIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	var result []int64
	for _, id := range ids {
		if _, exists := seen[id]; id <= 0 || exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func parseRechargeEstimatorModels(raw string) map[int64][]string {
	var selection map[int64][]string
	if json.Unmarshal([]byte(raw), &selection) != nil {
		return nil
	}
	return normalizeRechargeEstimatorModels(selection)
}

func normalizeRechargeEstimatorModels(selection map[int64][]string) map[int64][]string {
	result := make(map[int64][]string)
	for groupID, models := range selection {
		if groupID <= 0 {
			continue
		}
		for _, model := range models {
			model = strings.TrimSpace(model)
			if model != "" && !slices.Contains(result[groupID], model) {
				result[groupID] = append(result[groupID], model)
			}
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
