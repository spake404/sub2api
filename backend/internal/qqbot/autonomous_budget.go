package qqbot

import (
	"encoding/json"
	"errors"
	"strings"
)

// Text uses the existing local tokenizer. Image accounting is a planning
// allowance, not provider billing; actual input/output usage remains separate.
const autonomousImageAllowance = 1024

type AutonomousInputEstimate struct {
	System    int `json:"system"`
	Knowledge int `json:"knowledge"`
	Skills    int `json:"skills"`
	History   int `json:"history"`
	Current   int `json:"current"`
	Images    int `json:"images"`
	Total     int `json:"total"`
	Removed   int `json:"removed"`
}

type AutonomousExecution struct {
	Mode             string                  `json:"mode"`
	BatchMessages    int                     `json:"batch_messages"`
	MergedHistoryIDs []string                `json:"merged_history_ids,omitempty"`
	InputEstimate    AutonomousInputEstimate `json:"input_estimate"`
	ModelStarted     bool                    `json:"model_started"`
	ModelMS          int64                   `json:"model_ms"`
}

func estimateAutonomousInput(messages []Message) AutonomousInputEstimate {
	var out AutonomousInputEstimate
	for i, m := range messages {
		n := groupHistoryTokens(m.Content) + 8
		switch {
		case i == len(messages)-1:
			out.Current += n
		case strings.HasPrefix(m.Content, siteKnowledgeInstructions):
			out.Knowledge += n
		case isAnySkillMessage(m.Content):
			out.Skills += n
		case m.Role == "system" || m.Role == "developer":
			out.System += n
		default:
			out.History += n
		}
		out.Images += len(m.Images) * autonomousImageAllowance
	}
	out.Total = out.System + out.Knowledge + out.Skills + out.History + out.Current + out.Images
	return out
}

// Preserve the current message, persona and protocol. Under budget pressure,
// drop in strict order:
//  1. Skill reference chunks (lowest relevance / last appended first)
//  2. Lower-priority skill core wrappers (keeping at most the highest-priority skill)
//  3. Oldest chat history messages
//  4. Remaining high-priority skill core wrappers (plus skill safety header if no skills remain)
//  5. Optional site knowledge entries
//
// Never truncate a JSON data wrapper, and never let third-party skills cause an input_budget failure.
func budgetAutonomousInput(messages []Message, budget int, mergedIDs []string) ([]Message, AutonomousInputEstimate, error) {
	out, est, _, err := budgetMessagesWithSkillTraces(messages, budget, mergedIDs, nil)
	return out, est, err
}

func budgetChatInput(messages []Message, budget int, traces []MatchedSkillTrace) ([]Message, AutonomousInputEstimate, []MatchedSkillTrace) {
	out, est, updatedTraces, _ := budgetMessagesWithSkillTraces(messages, budget, nil, traces)
	return out, est, updatedTraces
}

func budgetMessagesWithSkillTraces(messages []Message, budget int, mergedIDs []string, traces []MatchedSkillTrace) ([]Message, AutonomousInputEstimate, []MatchedSkillTrace, error) {
	out := make([]Message, 0, len(messages))
	seenSystem := map[string]bool{}
	for i, m := range messages {
		if i < len(messages)-1 {
			if m.Role == "system" || m.Role == "developer" {
				if strings.TrimSpace(m.Content) == "" || seenSystem[m.Content] {
					continue
				}
				seenSystem[m.Content] = true
			}
			if m.Role == "user" {
				var entry groupHistoryEntry
				if json.Unmarshal([]byte(m.Content), &entry) == nil {
					merged := false
					for _, id := range mergedIDs {
						if entry.ID == id {
							merged = true
							break
						}
					}
					if merged {
						continue
					}
				}
			}
		}
		out = append(out, m)
	}
	updatedTraces := append([]MatchedSkillTrace(nil), traces...)
	for i := range updatedTraces {
		if len(updatedTraces[i].ReferenceChunks) > 0 {
			updatedTraces[i].ReferenceChunks = append([]string(nil), updatedTraces[i].ReferenceChunks...)
		}
	}
	original := estimateAutonomousInput(messages).Total
	for budget > 0 && estimateAutonomousInput(out).Total > budget {
		index := findNextBudgetDropIndex(out)
		if index < 0 {
			estimate := estimateAutonomousInput(out)
			estimate.Removed = original - estimate.Total
			return out, estimate, updatedTraces, errors.New("当前消息、图片及必需提示词超过自动接话输入预算，请提高预算或缩短人设")
		}
		dropped := out[index]
		out = append(out[:index], out[index+1:]...)
		recordDroppedSkillTrace(updatedTraces, dropped)
		out = pruneOrphanSkillSafety(out)
	}
	estimate := estimateAutonomousInput(out)
	estimate.Removed = original - estimate.Total
	return out, estimate, updatedTraces, nil
}

func findNextBudgetDropIndex(out []Message) int {
	limit := len(out) - 1
	// Tier 1: Drop skill reference chunks from last (lowest relevance/priority) to first.
	for i := limit - 1; i >= 0; i-- {
		if isSkillRefMessage(out[i].Content) {
			return i
		}
	}
	// Tier 2: Drop lower-priority skill core messages if more than one skill remains.
	coreIndices := make([]int, 0, 4)
	for i := 0; i < limit; i++ {
		if isSkillCoreMessage(out[i].Content) {
			coreIndices = append(coreIndices, i)
		}
	}
	if len(coreIndices) > 1 {
		return coreIndices[len(coreIndices)-1]
	}
	// Tier 3: Drop oldest chat history messages.
	for i := 0; i < limit; i++ {
		if out[i].Role != "system" && out[i].Role != "developer" {
			return i
		}
	}
	// Tier 4: Drop remaining high-priority skill core message.
	if len(coreIndices) == 1 {
		return coreIndices[0]
	}
	// Tier 5: Drop optional site knowledge.
	for i := 0; i < limit; i++ {
		if strings.HasPrefix(out[i].Content, siteKnowledgeInstructions) {
			return i
		}
	}
	return -1
}

func pruneOrphanSkillSafety(out []Message) []Message {
	hasSkillPayload := false
	safetyIdx := -1
	for i := 0; i < len(out)-1; i++ {
		if isSkillCoreMessage(out[i].Content) || isSkillRefMessage(out[i].Content) {
			hasSkillPayload = true
			break
		}
		if isSkillSafetyMessage(out[i].Content) {
			safetyIdx = i
		}
	}
	if !hasSkillPayload && safetyIdx >= 0 {
		return append(out[:safetyIdx], out[safetyIdx+1:]...)
	}
	return out
}

func recordDroppedSkillTrace(traces []MatchedSkillTrace, dropped Message) {
	if len(traces) == 0 {
		return
	}
	env, ok := parseSkillMessageEnvelope(dropped.Content)
	if !ok {
		return
	}
	droppedTokens := groupHistoryTokens(dropped.Content) + 8
	for i := range traces {
		if traces[i].SkillID != env.SkillID {
			continue
		}
		if isSkillRefMessage(dropped.Content) && env.Reference != nil {
			target := env.Reference.RelPath + "#" + env.Reference.Heading
			kept := traces[i].ReferenceChunks[:0]
			for _, ref := range traces[i].ReferenceChunks {
				if ref != target {
					kept = append(kept, ref)
				}
			}
			traces[i].ReferenceChunks = kept
			traces[i].Tokens = max(0, traces[i].Tokens-droppedTokens)
			return
		}
		if isSkillCoreMessage(dropped.Content) {
			traces[i].Status = "budget_dropped"
			traces[i].Reason = "budget_exceeded"
			traces[i].ReferenceChunks = nil
			traces[i].Tokens = 0
			return
		}
	}
}
