package qqbot

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *Service) ConfirmSkillImport(ctx context.Context, expectedSource string, opts SkillInstallOptions) (Skill, error) {
	c, err := s.Config(ctx)
	if err != nil {
		return Skill{}, err
	}
	if c.AppID == "" {
		return Skill{}, invalidSkillErr("请先配置并保存机器人 AppID")
	}
	cached, ok := globalSkillPreviews.get(strings.TrimSpace(opts.PreviewToken), c.AppID)
	if !ok || (expectedSource != "" && cached.SourceType != expectedSource) {
		return Skill{}, invalidSkillErr("导入预览已过期或无效，请重新解析预览")
	}
	chosen := selectPreviewBundle(cached.Bundles, opts.Slug, opts.Subdir)
	if chosen == nil {
		return Skill{}, invalidSkillErr("请明确选择要安装的候选 Skill")
	}
	installed, err := s.installParsedSkill(ctx, c, *chosen, cached.SourceType, cached.SourceURL, cached.SourceRepo, cached.SourceRef, cached.SourceCommit, opts)
	if err == nil {
		_, _ = globalSkillPreviews.consume(strings.TrimSpace(opts.PreviewToken), c.AppID)
	}
	return installed, err
}

func selectPreviewBundle(bundles []ParsedSkillBundle, slug, subdir string) *ParsedSkillBundle {
	if slug != "" && subdir != "" {
		for i := range bundles {
			if bundles[i].Slug == slug && bundles[i].Subdir == subdir {
				return &bundles[i]
			}
		}
	}
	for i := range bundles {
		if (subdir != "" && bundles[i].Subdir == subdir) || (slug != "" && bundles[i].Slug == slug) {
			return &bundles[i]
		}
	}
	if len(bundles) == 1 && slug == "" && subdir == "" {
		return &bundles[0]
	}
	return nil
}

func (s *Service) CreateManualSkill(ctx context.Context, req SkillManualCreateRequest) (Skill, error) {
	c, err := s.Config(ctx)
	if err != nil {
		return Skill{}, err
	}
	if c.AppID == "" {
		return Skill{}, invalidSkillErr("请先配置并保存机器人 AppID")
	}
	bundle, err := parseManualSkill(req)
	if err != nil {
		return Skill{}, err
	}
	opts := SkillInstallOptions{
		Enabled:          req.Enabled,
		LoadMode:         req.LoadMode,
		SuppressOnSiteQA: req.SuppressOnSiteQA,
		Priority:         req.Priority,
		GroupScope:       req.GroupScope,
		GroupIDs:         req.GroupIDs,
		TriggerKeywords:  req.TriggerKeywords,
		MaxTokens:        req.MaxTokens,
		LiteDigest:       req.LiteDigest,
	}
	return s.installParsedSkill(ctx, c, bundle, "manual", "", "", "", "", opts)
}

func (s *Service) installParsedSkill(ctx context.Context, c Config, bundle ParsedSkillBundle, sourceType, sourceURL, sourceRepo, sourceRef, sourceCommit string, opts SkillInstallOptions) (Skill, error) {
	if s.db == nil {
		return Skill{}, errors.New("数据库未就绪")
	}
	loadMode := strings.TrimSpace(opts.LoadMode)
	if loadMode == "" {
		loadMode = bundle.RecommendedLoadMode
	}
	if err := validateSkillLoadMode(loadMode); err != nil {
		return Skill{}, err
	}
	suppress := true
	if opts.SuppressOnSiteQA != nil {
		suppress = *opts.SuppressOnSiteQA
	}
	priority := 100
	if opts.Priority != nil {
		priority = *opts.Priority
	}
	maxTokens := skillDefaultMaxTokens
	if opts.MaxTokens != nil {
		maxTokens = *opts.MaxTokens
	}
	if err := validateSkillPriorityAndBudget(priority, maxTokens); err != nil {
		return Skill{}, err
	}
	groupScope := strings.TrimSpace(opts.GroupScope)
	if groupScope == "" {
		groupScope = "all"
	}
	groupIDs, err := validateSkillGroupScope(c, groupScope, opts.GroupIDs)
	if err != nil {
		return Skill{}, err
	}
	keywords := bundle.TriggerKeywords
	if opts.TriggerKeywords != nil {
		keywords, err = normalizeSkillKeywords(opts.TriggerKeywords)
		if err != nil {
			return Skill{}, err
		}
	}
	liteDigest := bundle.LiteDigest
	liteCustom := false
	if opts.LiteDigest != nil && strings.TrimSpace(*opts.LiteDigest) != "" {
		val := strings.TrimSpace(*opts.LiteDigest)
		if utf8.RuneCountInString(val) > skillMaxDigestRunes {
			return Skill{}, invalidSkillErr("轻量常驻摘要不能超过 8000 字")
		}
		liteDigest = val
		liteCustom = val != bundle.LiteDigest
	}
	liteTokens := skillTokenCount(liteDigest)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Skill{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 714279))`, c.AppID); err != nil {
		return Skill{}, err
	}
	var totalCount, enabledCount, dupCount int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE enabled), COUNT(*) FILTER (WHERE slug=$2) FROM qq_bot_skills WHERE app_id=$1`, c.AppID, bundle.Slug).Scan(&totalCount, &enabledCount, &dupCount); err != nil {
		return Skill{}, err
	}
	if dupCount > 0 {
		return Skill{}, ErrSkillConflict
	}
	if totalCount >= skillMaxInstalledPerBot {
		return Skill{}, invalidSkillErr(fmt.Sprintf("每个机器人最多安装 %d 个 Skill", skillMaxInstalledPerBot))
	}
	if opts.Enabled && enabledCount >= skillMaxEnabledPerBot {
		return Skill{}, invalidSkillErr(fmt.Sprintf("每个机器人最多同时启用 %d 个 Skill", skillMaxEnabledPerBot))
	}

	id := "skill_" + randomID()
	groupIDsJSON, _ := json.Marshal(groupIDs)
	keywordsJSON, _ := json.Marshal(keywords)
	ignoredJSON, _ := json.Marshal(bundle.IgnoredFiles)
	warningsJSON, _ := json.Marshal(bundle.SecurityWarnings)
	var syncedAt any
	if sourceType == "github" {
		syncedAt = time.Now().UTC()
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO qq_bot_skills (
			id, app_id, slug, name, description,
			source_type, source_url, source_repo, source_ref, source_subdir, source_commit,
			enabled, load_mode, suppress_on_site_qa, priority, group_scope,
			group_ids, trigger_keywords, max_tokens, skill_md, lite_digest, lite_digest_custom,
			token_estimate, lite_token_estimate, total_bytes,
			ignored_files, security_warnings, content_sha256, last_synced_at
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,
			$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29
		)`,
		id, c.AppID, bundle.Slug, bundle.Name, bundle.Description,
		sourceType, sourceURL, sourceRepo, sourceRef, bundle.Subdir, sourceCommit,
		opts.Enabled, loadMode, suppress, priority, groupScope,
		string(groupIDsJSON), string(keywordsJSON), maxTokens, bundle.SkillMD, liteDigest, liteCustom,
		bundle.TokenEstimate, liteTokens, bundle.TotalBytes,
		string(ignoredJSON), string(warningsJSON), bundle.ContentSHA256, syncedAt,
	)
	if err != nil {
		return Skill{}, err
	}
	if err = replaceSkillFilesTx(ctx, tx, id, bundle.Files); err != nil {
		return Skill{}, err
	}
	installed, err := s.getSkillByAppAndID(ctx, tx, c.AppID, id, true)
	if err != nil {
		return Skill{}, err
	}
	if err = tx.Commit(); err != nil {
		return Skill{}, err
	}
	return installed, nil
}

func replaceSkillFilesTx(ctx context.Context, tx *sql.Tx, skillID string, files []SkillFile) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM qq_bot_skill_files WHERE skill_id=$1`, skillID); err != nil {
		return err
	}
	for _, f := range files {
		chunksJSON, _ := json.Marshal(f.Chunks)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO qq_bot_skill_files (skill_id, rel_path, kind, media_type, priority_rank, content, chunks, byte_size, token_estimate, sha256)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			skillID, f.RelPath, f.Kind, f.MediaType, f.PriorityRank, f.Content, string(chunksJSON), f.ByteSize, f.TokenEstimate, f.SHA256,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SyncSkill(ctx context.Context, id string) (SkillSyncResult, error) {
	cur, err := s.GetSkill(ctx, id)
	if err != nil {
		return SkillSyncResult{}, err
	}
	if cur.SourceType != "github" || cur.SourceRepo == "" {
		return SkillSyncResult{}, invalidSkillErr("仅 GitHub 来源的 Skill 支持在线同步更新")
	}
	owner, repo, ok := strings.Cut(cur.SourceRepo, "/")
	if !ok {
		return SkillSyncResult{}, invalidSkillErr("Skill 仓库地址异常")
	}
	target := githubSkillTarget{
		Owner:  owner,
		Repo:   repo,
		Ref:    cur.SourceRef,
		Subdir: cur.SourceSubdir,
		RawURL: cur.SourceURL,
	}
	zipBytes, ref, commit, err := s.fetchGitHubSkillArchive(ctx, target)
	if err != nil {
		return SkillSyncResult{}, err
	}
	bundles, err := parseSkillArchive(zipBytes, cur.SourceSubdir)
	if err != nil {
		return SkillSyncResult{}, err
	}
	matched := selectPreviewBundle(bundles, cur.Slug, cur.SourceSubdir)
	if matched == nil {
		return SkillSyncResult{}, invalidSkillErr("上游仓库中未找到对应的 Skill 目录")
	}

	// Re-lock and re-read inside the transaction to prevent TOCTOU races with
	// concurrent UpdateSkill (custom lite_digest) or DeleteSkill calls.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SkillSyncResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 714279))`, cur.AppID); err != nil {
		return SkillSyncResult{}, err
	}
	latest, err := s.getSkillByAppAndID(ctx, tx, cur.AppID, cur.ID, false)
	if err != nil {
		return SkillSyncResult{}, err
	}
	prevCommit := latest.SourceCommit
	if matched.ContentSHA256 == latest.ContentSHA256 && (commit == "" || commit == latest.SourceCommit) {
		if _, err = tx.ExecContext(ctx, `UPDATE qq_bot_skills SET last_synced_at=NOW() WHERE app_id=$1 AND id=$2`, latest.AppID, latest.ID); err != nil {
			return SkillSyncResult{}, err
		}
		refreshed, err := s.getSkillByAppAndID(ctx, tx, latest.AppID, latest.ID, true)
		if err != nil {
			return SkillSyncResult{}, err
		}
		if err = tx.Commit(); err != nil {
			return SkillSyncResult{}, err
		}
		return SkillSyncResult{Updated: false, PreviousCommit: prevCommit, CurrentCommit: latest.SourceCommit, Skill: refreshed}, nil
	}

	liteDigest := latest.LiteDigest
	liteTokens := latest.LiteTokenEstimate
	if !latest.LiteDigestCustom {
		liteDigest = matched.LiteDigest
		liteTokens = matched.LiteTokenEstimate
	}
	ignoredJSON, _ := json.Marshal(matched.IgnoredFiles)
	warningsJSON, _ := json.Marshal(matched.SecurityWarnings)
	_, err = tx.ExecContext(ctx, `
		UPDATE qq_bot_skills
		SET name=$3, description=$4, source_ref=$5, source_commit=$6,
		    skill_md=$7, lite_digest=$8, token_estimate=$9, lite_token_estimate=$10,
		    total_bytes=$11, ignored_files=$12, security_warnings=$13, content_sha256=$14,
		    last_synced_at=NOW(), updated_at=NOW()
		WHERE app_id=$1 AND id=$2`,
		latest.AppID, latest.ID, matched.Name, matched.Description, ref, commit,
		matched.SkillMD, liteDigest, matched.TokenEstimate, liteTokens,
		matched.TotalBytes, string(ignoredJSON), string(warningsJSON), matched.ContentSHA256,
	)
	if err != nil {
		return SkillSyncResult{}, err
	}
	if err = replaceSkillFilesTx(ctx, tx, latest.ID, matched.Files); err != nil {
		return SkillSyncResult{}, err
	}
	updated, err := s.getSkillByAppAndID(ctx, tx, latest.AppID, latest.ID, true)
	if err != nil {
		return SkillSyncResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return SkillSyncResult{}, err
	}
	return SkillSyncResult{Updated: true, PreviousCommit: prevCommit, CurrentCommit: commit, Skill: updated}, nil
}
