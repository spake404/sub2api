package service

import "encoding/json"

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
