//go:build integration

package qqbot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func loadNarutoFixtureZip(t *testing.T) []byte {
	t.Helper()
	if customZip := os.Getenv("QQBOT_NARUTO_SKILL_ZIP"); customZip != "" {
		data, err := os.ReadFile(customZip)
		require.NoError(t, err)
		return data
	}
	// Fallback self-contained realistic fixture matching bbbbbbc66/speak-like-naruto-mobile-player layout.
	skillMD := "---\nname: speak-like-naruto-mobile-player\ndescription: 像火影手游玩家一样说话，玩火影手游圈的黑话，像看海直播间里的玩家一样聊天。\n---\n\n" +
		"# 像火影手游玩家一样说话\n\n你现在的身份不是客服，是混火影手游圈子、偶尔蹲看海直播间的老哥。\n\n" +
		"## 1. 什么时候用\n\n聊火影手游、看海直播、日常小失误、晒战绩晒抽卡、群聊起哄。\n\n" +
		"## 2. 什么时候不用\n\n正事、求助、道歉、严肃沟通。\n\n" +
		"## 3. 核心黑话\n\n| 梗 | 意思 | 怎么用 |\n| --- | --- | --- |\n| 卡了 | 万能借口 | 「卡了，出门晚了」 |\n| 断了 | 厉害、夸人 | 「这把断了」 |\n| 我了 X | 惊叹词 | 「我了雷」 |\n| 一眼串子 | 引战带节奏 | 「别串了」 |\n\n" +
		"## 6. 不要做的事\n\n不嘲讽具体的人，不拿正事开玩笑。\n" + strings.Repeat("\n补充规则细节段落用于验证轻量摘要自动压缩效果。\n", 80)

	glossaryMD := "# 完整词表与生成语法\n\n## 词根池\n雷霆词根：霆 雷 塞 钢 爆 珠 蛋 骚 缸 猪 裂 球 阴 亏 替。\n\n## 构式 C3：臭 / 骚 + 名词串 + 动词\n「臭味 / 骚味」前缀 + 动物 / 词根 + 动词，看海直播间高频用法，例如：臭a、骚顶、臭猪a、臭塞雷猪a。\n"
	glossaryJSON := `{"schema":"1.0","constructions":[{"id":"C3","name":"臭 / 骚 + 名词串 + 动词","examples":["臭猪a","臭塞雷猪a","看海直播间"]}]}`
	examplesMD := "# 更多对话示例\n\n## 场景：迟到\n用户：上班迟到十分钟\n好：卡了，出门晚了。\n"

	return buildTestZip(t, map[string]string{
		"speak-like-naruto-mobile-player-main/scripts/lint.py":                                               "#!/usr/bin/env python3\nprint('lint')",
		"speak-like-naruto-mobile-player-main/docs/language-system.md":                                       "# repo design doc",
		"speak-like-naruto-mobile-player-main/skills/speak-like-naruto-mobile-player/SKILL.md":               skillMD,
		"speak-like-naruto-mobile-player-main/skills/speak-like-naruto-mobile-player/references/examples.md": examplesMD,
		"speak-like-naruto-mobile-player-main/skills/speak-like-naruto-mobile-player/references/glossary.md": glossaryMD,
		"speak-like-naruto-mobile-player-main/skills/speak-like-naruto-mobile-player/data/glossary.json":     glossaryJSON,
	})
}

func TestQQBotNativeSkillsEndToEndAndNarutoSixScenarios(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	s := savedBot(t, db)
	narutoZip := loadNarutoFixtureZip(t)

	// Mock GitHub API & Codeload server serving the Naruto Skill zipball.
	commitSHA := "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/bbbbbbc66/speak-like-naruto-mobile-player":
			_, _ = w.Write([]byte(`{"default_branch":"main"}`))
		case strings.HasPrefix(r.URL.Path, "/repos/bbbbbbc66/speak-like-naruto-mobile-player/commits/"):
			_, _ = w.Write([]byte(`{"sha":"` + commitSHA + `"}`))
		case strings.Contains(r.URL.Path, "/bbbbbbc66/speak-like-naruto-mobile-player/zip/"):
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(narutoZip)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()
	s.skillHTTP = ghSrv.Client()
	s.skillGitHubAPIBase = ghSrv.URL
	s.skillGitHubCodeloadBase = ghSrv.URL

	// Mock LLM endpoint that captures every prompt sent to the model.
	var lastPrompt []Message
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []Message `json:"messages"`
		}
		_ = json.Unmarshal(body, &req)
		lastPrompt = req.Messages
		w.Header().Set("Content-Type", "application/json")
		// Detect autonomous JSON protocol vs explicit chat.
		if len(req.Messages) >= 2 && strings.Contains(req.Messages[len(req.Messages)-2].Content, `"action":"reply"`) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"action\":\"reply\",\"text\":\"卡了，出门晚了。\"}"}}],"usage":{"prompt_tokens":120,"completion_tokens":18}}`))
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
		{GroupID: "formal-group", Label: "正式客服群", DisableSkills: true},
	}
	c.Autonomous.Enabled = true
	c.Autonomous.InheritGroups = true
	c.Autonomous.InputTokenBudget = 2048
	_, err = s.SaveConfig(ctx, c)
	require.NoError(t, err)

	// Scenario 1: GitHub preview + confirm install filters scripts/lint.py and computes lite_digest <= 900 tokens.
	preview, err := s.PreviewGitHubSkill(ctx, "https://github.com/bbbbbbc66/speak-like-naruto-mobile-player")
	require.NoError(t, err)
	require.Len(t, preview.Candidates, 1)
	cand := preview.Candidates[0]
	require.Equal(t, "speak-like-naruto-mobile-player", cand.Slug)
	require.Equal(t, "always_lite", cand.RecommendedLoadMode)
	require.Len(t, cand.Files, 3) // examples.md, glossary.md, glossary.json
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
	outCasual, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "group", Question: "上班迟到十分钟还被领导撞见，尴尬死了"})
	require.NoError(t, err)
	require.Len(t, outCasual.MatchedSkills, 1)
	require.Equal(t, "injected_lite", outCasual.MatchedSkills[0].Status)
	require.Greater(t, outCasual.MatchedSkills[0].Tokens, 0)
	require.NotNil(t, outCasual.InputEstimate)
	require.Greater(t, outCasual.InputEstimate.Skills, 0)
	require.True(t, promptContains(lastPrompt, skillSafetyInstructions))

	// Scenario 3: Specific slang question retrieves markdown references without duplicating data/glossary.json.
	outSlang, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "group", Question: "看海直播间那波臭猪a是什么构式"})
	require.NoError(t, err)
	require.Len(t, outSlang.MatchedSkills, 1)
	require.Equal(t, "injected_lite", outSlang.MatchedSkills[0].Status)
	require.NotEmpty(t, outSlang.MatchedSkills[0].ReferenceChunks)
	for _, ref := range outSlang.MatchedSkills[0].ReferenceChunks {
		require.True(t, strings.HasPrefix(ref, "references/"), "expected primary markdown reference, got %s", ref)
		require.NotContains(t, ref, "glossary.json")
	}
	outGlossary, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "group", Question: "词根池里的雷霆词根和构式C3臭猪a怎么用"})
	require.NoError(t, err)
	require.NotEmpty(t, outGlossary.MatchedSkills[0].ReferenceChunks)
	var hitGlossaryMD bool
	for _, ref := range outGlossary.MatchedSkills[0].ReferenceChunks {
		if strings.HasPrefix(ref, "references/glossary.md#") {
			hitGlossaryMD = true
		}
		require.NotContains(t, ref, "glossary.json")
	}
	require.True(t, hitGlossaryMD, "expected references/glossary.md chunk, got %v", outGlossary.MatchedSkills[0].ReferenceChunks)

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
	outFormal, err := s.PreviewChat(ctx, ChatPreviewRequest{GroupID: "formal-group", Question: "上班迟到十分钟，尴尬死了"})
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
	res2048 := s.resolveSkillsForTurn(ctx, c, "group", "看海直播间那波臭猪a是什么构式", nil, nil, 1500)
	longMsgs = withSkillMessages(longMsgs, res2048)
	// Add heavy history to push past 2048 tokens.
	for i := 0; i < 6; i++ {
		longMsgs = append(longMsgs, Message{Role: "user", Content: `{"speaker":"成员-1","id":"0123456789abcde` + string(rune('0'+i)) + `","text":"` + strings.Repeat("群聊历史消息内容 ", 60) + `"}`})
	}
	longMsgs = append(longMsgs, Message{Role: "user", Content: `{"speaker":"成员-1","id":"fedcba9876543210","text":"看海直播间那波臭猪a是什么构式"}`})
	budgeted, est2048, err := budgetAutonomousInput(longMsgs, 2048, nil)
	require.NoError(t, err)
	require.LessOrEqual(t, est2048.Total, 2048)
	require.Greater(t, est2048.Removed, 0)
	require.Contains(t, budgeted[len(budgeted)-1].Content, "臭猪a")

	// Verify AppID isolation & cascade delete.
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
