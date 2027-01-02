//go:build integration

package qqbot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func buildSyntheticSkillArchive(t *testing.T) []byte {
	t.Helper()
	skillMD := "---\nname: example-chat-style\ndescription: 简洁轻快的群聊表达风格，适用于日常闲聊、分享动态与轻松互动。\n---\n\n" +
		"# 简洁轻快群聊风格\n\n你现在的语气偏向轻松自然的日常群聊，不写长篇客服套话。\n\n" +
		"## 1. 什么时候用\n\n日常闲聊、分享生活、轻松互动与讨论兴趣话题。\n\n" +
		"## 2. 什么时候不用\n\n正事、严肃求助、道歉、故障排查与账务问题。\n\n" +
		"## 3. 核心规则\n\n| 场景 | 风格要点 | 示例 |\n| --- | --- | --- |\n| 日常互动 | 简短口语、不写说教 | 「安排上了」 |\n| 鼓励夸奖 | 轻快直接、不浮夸 | 「这波很稳」 |\n\n" +
		"## 6. 不要做的事\n\n不嘲讽具体的人，不拿严肃问题开玩笑。\n" + strings.Repeat("\n补充风格说明细节段落，用于验证轻量摘要自动压缩与预算控制。\n", 80)

	glossaryMD := "# 完整表达参考\n\n## 常用短语池\n日常口语短语：稳了、安排上了、可以可以、没毛病。\n\n## 模板 S3：简短点评与分享互动\n先给简短正向回应，再自然接住对方的日常分享或社区打卡话题，避免写成长篇总结。\n"
	glossaryJSON := `{"schema":"1.0","patterns":[{"id":"S3","name":"简短点评与分享互动","examples":["稳了","安排上了","社区打卡"]}]}`
	examplesMD := "# 更多对话示例\n\n## 场景：日常小插曲\n用户：今天通勤差点错过末班车\n好：稳了，刚好赶上就行。\n"

	return buildTestZip(t, map[string]string{
		"example-agent-skill-main/scripts/lint.py":                                  "#!/usr/bin/env python3\nprint('lint')",
		"example-agent-skill-main/docs/design-notes.md":                             "# repo design doc",
		"example-agent-skill-main/skills/example-chat-style/SKILL.md":               skillMD,
		"example-agent-skill-main/skills/example-chat-style/references/examples.md": examplesMD,
		"example-agent-skill-main/skills/example-chat-style/references/glossary.md": glossaryMD,
		"example-agent-skill-main/skills/example-chat-style/data/glossary.json":     glossaryJSON,
	})
}

func TestQQBotNativeSkillsEndToEnd(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	s := savedBot(t, db)
	archiveZip := buildSyntheticSkillArchive(t)

	// Mock local GitHub API & Codeload server (zero external network dependency in CI).
	commitSHA := "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/example-org/example-agent-skill":
			_, _ = w.Write([]byte(`{"default_branch":"main"}`))
		case strings.HasPrefix(r.URL.Path, "/repos/example-org/example-agent-skill/commits/"):
			_, _ = w.Write([]byte(`{"sha":"` + commitSHA + `"}`))
		case strings.Contains(r.URL.Path, "/example-org/example-agent-skill/zip/"):
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(archiveZip)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()
	s.skillHTTP = ghSrv.Client()
	s.skillGitHubAPIBase = ghSrv.URL
	s.skillGitHubCodeloadBase = ghSrv.URL

	var lastPrompt []Message
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []Message `json:"messages"`
		}
		_ = json.Unmarshal(body, &req)
		lastPrompt = req.Messages
		w.Header().Set("Content-Type", "application/json")
		if len(req.Messages) >= 2 && strings.Contains(req.Messages[len(req.Messages)-2].Content, `"action":"reply"`) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"action\":\"reply\",\"text\":\"稳了，刚好赶上就行。\"}"}}],"usage":{"prompt_tokens":120,"completion_tokens":18}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"模拟模型回复"}}],"usage":{"prompt_tokens":180,"completion_tokens":20}}`))
	}))
	defer llmSrv.Close()

	// Configure two groups: "group" (casual, skills allowed) and "formal-group" (disable_skills=true).
	c, err := s.Config(ctx)
	require.NoError(t, err)
	c.BaseURL = llmSrv.URL
	c.ChatProtocol = "chat_completions"
	c.AllowedGroups = []string{"group", "formal-group"}
	c.GroupPolicies = []GroupPolicy{
		{GroupID: "group", Label: "闲聊群"},
		{GroupID: "formal-group", Label: "正式通知群", DisableSkills: true},
	}
	c.Autonomous.Enabled = true
	c.Autonomous.InheritGroups = true
	c.Autonomous.InputTokenBudget = 2048
	_, err = s.SaveConfig(ctx, c)
	require.NoError(t, err)

	// Scenario 1: GitHub preview + confirm install filters scripts/lint.py and computes lite_digest <= 900 tokens.
	preview, err := s.PreviewGitHubSkill(ctx, "https://github.com/example-org/example-agent-skill")
	require.NoError(t, err)
	require.Len(t, preview.Candidates, 1)
	cand := preview.Candidates[0]
	require.Equal(t, "example-chat-style", cand.Slug)
	require.Equal(t, "always_lite", cand.RecommendedLoadMode)
	require.Len(t, cand.Files, 3)
	require.LessOrEqual(t, cand.LiteTokenEstimate, 900)
	var sawLintIgnored bool
	for _, ig := range cand.IgnoredFiles {
		if ig.Path == "scripts/lint.py" && ig.Reason == "script_or_executable_blocked" {
			sawLintIgnored = true
		}
	}
	require.True(t, sawLintIgnored, "scripts/lint.py must be ignored and audited")

	installed, err := s.ConfirmSkillImport(ctx, "github", SkillInstallOptions{
		PreviewToken: preview.PreviewToken,
		Slug:         cand.Slug,
		Enabled:      true,
		LoadMode:     "always_lite",
		GroupScope:   "all",
	})
	require.NoError(t, err)
	require.Equal(t, commitSHA, installed.SourceCommit)
	require.Len(t, installed.Files, 3)

	// Verify SyncSkill preserves settings when up-to-date.
	syncRes, err := s.SyncSkill(ctx, installed.ID)
	require.NoError(t, err)
	require.False(t, syncRes.Updated)

	// Scenario 2: Casual daily chat triggers always_lite injection.
	outCasual, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "group", Question: "今天下班路上风景真不错"})
	require.NoError(t, err)
	require.Len(t, outCasual.MatchedSkills, 1)
	require.Equal(t, "injected_lite", outCasual.MatchedSkills[0].Status)
	require.Greater(t, outCasual.MatchedSkills[0].Tokens, 0)
	require.NotNil(t, outCasual.InputEstimate)
	require.Greater(t, outCasual.InputEstimate.Skills, 0)
	require.True(t, promptContains(lastPrompt, skillSafetyInstructions))

	// Scenario 3: Specific pattern query retrieves primary markdown reference without duplicating data/glossary.json.
	outRef, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "group", Question: "常用短语池和模板S3简短点评社区打卡怎么用"})
	require.NoError(t, err)
	require.Len(t, outRef.MatchedSkills, 1)
	require.Equal(t, "injected_lite", outRef.MatchedSkills[0].Status)
	require.NotEmpty(t, outRef.MatchedSkills[0].ReferenceChunks)
	var hitGlossaryMD bool
	for _, ref := range outRef.MatchedSkills[0].ReferenceChunks {
		if strings.HasPrefix(ref, "references/glossary.md#") {
			hitGlossaryMD = true
		}
		require.NotContains(t, ref, "glossary.json")
	}
	require.True(t, hitGlossaryMD, "expected references/glossary.md chunk, got %v", outRef.MatchedSkills[0].ReferenceChunks)

	// Scenario 4: Site billing/refund/500 question suppresses style skill via site_business_guard.
	outBilling, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "group", Question: "我刚才充值 50 没到账还报 500，能退款吗？"})
	require.NoError(t, err)
	require.Len(t, outBilling.MatchedSkills, 1)
	require.Equal(t, "suppressed", outBilling.MatchedSkills[0].Status)
	require.Contains(t, outBilling.MatchedSkills[0].Reason, "site_business_guard:")
	require.Equal(t, 0, outBilling.MatchedSkills[0].Tokens)
	require.Equal(t, 0, outBilling.InputEstimate.Skills)
	require.False(t, promptContains(lastPrompt, skillCoreMessagePrefix))

	// Scenario 5: Formal group with DisableSkills=true isolates skill completely.
	outFormal, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "formal-group", Question: "今天下班路上风景真不错"})
	require.NoError(t, err)
	require.Len(t, outFormal.MatchedSkills, 1)
	require.Equal(t, "group_disabled", outFormal.MatchedSkills[0].Status)
	require.Equal(t, "group_policy_disabled", outFormal.MatchedSkills[0].Reason)
	require.Equal(t, 0, outFormal.InputEstimate.Skills)

	// Scenario 6: Extreme low budget (2048 tokens) gracefully degrades skills without input_budget error.
	longMsgs := []Message{
		{Role: "system", Content: c.SystemPrompt},
		{Role: "system", Content: chatBehaviorInstructions},
		{Role: "system", Content: autonomousPolicyInstructions(c.Autonomous, false)},
	}
	res2048 := s.resolveSkillsForTurn(ctx, c, "group", "常用短语池和模板S3简短点评社区打卡怎么用", nil, nil, 1500)
	longMsgs = withSkillMessages(longMsgs, res2048)
	for i := 0; i < 6; i++ {
		longMsgs = append(longMsgs, Message{Role: "user", Content: `{"speaker":"成员-1","id":"0123456789abcde` + string(rune('0'+i)) + `","text":"` + strings.Repeat("群聊历史消息内容 ", 60) + `"}`})
	}
	longMsgs = append(longMsgs, Message{Role: "user", Content: `{"speaker":"成员-1","id":"fedcba9876543210","text":"常用短语池和模板S3怎么用"}`})
	budgeted, est2048, err := budgetAutonomousInput(longMsgs, 2048, nil)
	require.NoError(t, err)
	require.LessOrEqual(t, est2048.Total, 2048)
	require.Greater(t, est2048.Removed, 0)
	require.Contains(t, budgeted[len(budgeted)-1].Content, "模板S3")

	// Verify list & cascade delete.
	list, err := s.ListSkills(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)

	require.NoError(t, s.DeleteSkill(ctx, installed.ID))
	var remainingFiles int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM qq_bot_skill_files WHERE skill_id=$1`, installed.ID).Scan(&remainingFiles))
	require.Equal(t, 0, remainingFiles)
}

func promptContains(msgs []Message, substr string) bool {
	for _, m := range msgs {
		if strings.Contains(m.Content, substr) {
			return true
		}
	}
	return false
}
