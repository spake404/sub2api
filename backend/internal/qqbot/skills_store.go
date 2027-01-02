package qqbot

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

func (s *Service) listInstalledSkillSlugs(ctx context.Context, appID string) (map[string]bool, error) {
	out := map[string]bool{}
	if s.db == nil || appID == "" {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT slug FROM qq_bot_skills WHERE app_id=$1`, appID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var slug string
		if err = rows.Scan(&slug); err != nil {
			return nil, err
		}
		out[slug] = true
	}
	return out, rows.Err()
}

func (s *Service) ListSkills(ctx context.Context) ([]SkillSummary, error) {
	if s.db == nil {
		return []SkillSummary{}, nil
	}
	c, err := s.Config(ctx)
	if err != nil {
		return nil, err
	}
	if c.AppID == "" {
		return []SkillSummary{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.app_id, s.slug, s.name, s.description,
		       s.source_type, s.source_url, s.source_repo, s.source_ref, s.source_subdir, s.source_commit,
		       s.enabled, s.load_mode, s.suppress_on_site_qa, s.priority, s.group_scope,
		       s.group_ids, s.trigger_keywords, s.max_tokens, s.lite_digest_custom,
		       s.token_estimate, s.lite_token_estimate, s.total_bytes,
		       s.ignored_files, s.security_warnings, s.content_sha256,
		       s.last_synced_at, s.created_at, s.updated_at,
		       (SELECT COUNT(*) FROM qq_bot_skill_files f WHERE f.skill_id = s.id) AS file_count
		FROM qq_bot_skills s
		WHERE s.app_id = $1
		ORDER BY s.enabled DESC, s.priority ASC, s.created_at ASC`, c.AppID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []SkillSummary{}
	for rows.Next() {
		var item SkillSummary
		var groupIDsRaw, keywordsRaw, ignoredRaw, warningsRaw []byte
		var lastSynced sql.NullTime
		if err = rows.Scan(
			&item.ID, &item.AppID, &item.Slug, &item.Name, &item.Description,
			&item.SourceType, &item.SourceURL, &item.SourceRepo, &item.SourceRef, &item.SourceSubdir, &item.SourceCommit,
			&item.Enabled, &item.LoadMode, &item.SuppressOnSiteQA, &item.Priority, &item.GroupScope,
			&groupIDsRaw, &keywordsRaw, &item.MaxTokens, &item.LiteDigestCustom,
			&item.TokenEstimate, &item.LiteTokenEstimate, &item.TotalBytes,
			&ignoredRaw, &warningsRaw, &item.ContentSHA256,
			&lastSynced, &item.CreatedAt, &item.UpdatedAt, &item.FileCount,
		); err != nil {
			return nil, err
		}
		if lastSynced.Valid {
			t := lastSynced.Time
			item.LastSyncedAt = &t
		}
		item.GroupIDs = decodeStringSliceJSON(groupIDsRaw)
		item.TriggerKeywords = decodeStringSliceJSON(keywordsRaw)
		item.IgnoredFiles = decodeIgnoredFilesJSON(ignoredRaw)
		item.SecurityWarnings = decodeSecurityWarningsJSON(warningsRaw)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) GetSkill(ctx context.Context, id string) (Skill, error) {
	if s.db == nil {
		return Skill{}, ErrSkillNotFound
	}
	c, err := s.Config(ctx)
	if err != nil {
		return Skill{}, err
	}
	if c.AppID == "" || strings.TrimSpace(id) == "" {
		return Skill{}, ErrSkillNotFound
	}
	return s.getSkillByAppAndID(ctx, s.db, c.AppID, id, true)
}

func (s *Service) getSkillByAppAndID(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, appID, id string, includeFiles bool) (Skill, error) {
	var sk Skill
	var groupIDsRaw, keywordsRaw, ignoredRaw, warningsRaw []byte
	var lastSynced sql.NullTime
	err := db.QueryRowContext(ctx, `
		SELECT id, app_id, slug, name, description,
		       source_type, source_url, source_repo, source_ref, source_subdir, source_commit,
		       enabled, load_mode, suppress_on_site_qa, priority, group_scope,
		       group_ids, trigger_keywords, max_tokens, skill_md, lite_digest, lite_digest_custom,
		       token_estimate, lite_token_estimate, total_bytes,
		       ignored_files, security_warnings, content_sha256,
		       last_synced_at, created_at, updated_at
		FROM qq_bot_skills
		WHERE app_id = $1 AND id = $2`, appID, id).Scan(
		&sk.ID, &sk.AppID, &sk.Slug, &sk.Name, &sk.Description,
		&sk.SourceType, &sk.SourceURL, &sk.SourceRepo, &sk.SourceRef, &sk.SourceSubdir, &sk.SourceCommit,
		&sk.Enabled, &sk.LoadMode, &sk.SuppressOnSiteQA, &sk.Priority, &sk.GroupScope,
		&groupIDsRaw, &keywordsRaw, &sk.MaxTokens, &sk.SkillMD, &sk.LiteDigest, &sk.LiteDigestCustom,
		&sk.TokenEstimate, &sk.LiteTokenEstimate, &sk.TotalBytes,
		&ignoredRaw, &warningsRaw, &sk.ContentSHA256,
		&lastSynced, &sk.CreatedAt, &sk.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Skill{}, ErrSkillNotFound
	}
	if err != nil {
		return Skill{}, err
	}
	if lastSynced.Valid {
		t := lastSynced.Time
		sk.LastSyncedAt = &t
	}
	sk.GroupIDs = decodeStringSliceJSON(groupIDsRaw)
	sk.TriggerKeywords = decodeStringSliceJSON(keywordsRaw)
	sk.IgnoredFiles = decodeIgnoredFilesJSON(ignoredRaw)
	sk.SecurityWarnings = decodeSecurityWarningsJSON(warningsRaw)
	if includeFiles {
		files, fErr := loadSkillFiles(ctx, db, sk.ID)
		if fErr != nil {
			return Skill{}, fErr
		}
		sk.Files = files
	}
	return sk, nil
}

func loadSkillFiles(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, skillID string) ([]SkillFile, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, skill_id, rel_path, kind, media_type, priority_rank,
		       content, chunks, byte_size, token_estimate, sha256
		FROM qq_bot_skill_files
		WHERE skill_id = $1
		ORDER BY priority_rank ASC, id ASC`, skillID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []SkillFile{}
	for rows.Next() {
		var f SkillFile
		var chunksRaw []byte
		if err = rows.Scan(
			&f.ID, &f.SkillID, &f.RelPath, &f.Kind, &f.MediaType, &f.PriorityRank,
			&f.Content, &chunksRaw, &f.ByteSize, &f.TokenEstimate, &f.SHA256,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(chunksRaw, &f.Chunks)
		if f.Chunks == nil {
			f.Chunks = []SkillChunk{}
		}
		f.ChunkCount = len(f.Chunks)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Service) UpdateSkill(ctx context.Context, id string, req SkillUpdateRequest) (Skill, error) {
	if s.db == nil {
		return Skill{}, ErrSkillNotFound
	}
	c, err := s.Config(ctx)
	if err != nil {
		return Skill{}, err
	}
	if c.AppID == "" || strings.TrimSpace(id) == "" {
		return Skill{}, ErrSkillNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Skill{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 714279))`, c.AppID); err != nil {
		return Skill{}, err
	}
	cur, err := s.getSkillByAppAndID(ctx, tx, c.AppID, id, false)
	if err != nil {
		return Skill{}, err
	}
	wasEnabled := cur.Enabled
	if req.Enabled != nil {
		cur.Enabled = *req.Enabled
	}
	if req.LoadMode != nil {
		cur.LoadMode = strings.TrimSpace(*req.LoadMode)
		if err = validateSkillLoadMode(cur.LoadMode); err != nil {
			return Skill{}, err
		}
	}
	if req.SuppressOnSiteQA != nil {
		cur.SuppressOnSiteQA = *req.SuppressOnSiteQA
	}
	if req.Priority != nil {
		cur.Priority = *req.Priority
	}
	if req.MaxTokens != nil {
		cur.MaxTokens = *req.MaxTokens
	}
	if err = validateSkillPriorityAndBudget(cur.Priority, cur.MaxTokens); err != nil {
		return Skill{}, err
	}
	if req.GroupScope != nil || req.GroupIDs != nil {
		scope := cur.GroupScope
		if req.GroupScope != nil {
			scope = strings.TrimSpace(*req.GroupScope)
		}
		gids := cur.GroupIDs
		if req.GroupIDs != nil {
			gids = *req.GroupIDs
		}
		cur.GroupIDs, err = validateSkillGroupScope(c, scope, gids)
		if err != nil {
			return Skill{}, err
		}
		cur.GroupScope = scope
	}
	if req.TriggerKeywords != nil {
		cur.TriggerKeywords, err = normalizeSkillKeywords(*req.TriggerKeywords)
		if err != nil {
			return Skill{}, err
		}
	}
	if req.ResetLiteDigest {
		cur.LiteDigest = generateLiteDigest(cur.Name, cur.Description, cur.SkillMD, skillDigestTargetTokens)
		cur.LiteDigestCustom = false
	} else if req.LiteDigest != nil {
		val := strings.TrimSpace(*req.LiteDigest)
		if val == "" {
			return Skill{}, invalidSkillErr("轻量常驻摘要不能为空")
		}
		if utf8.RuneCountInString(val) > skillMaxDigestRunes {
			return Skill{}, invalidSkillErr("轻量常驻摘要不能超过 8000 字")
		}
		if val != cur.LiteDigest {
			cur.LiteDigest = val
			cur.LiteDigestCustom = true
		}
	}
	cur.LiteTokenEstimate = skillTokenCount(cur.LiteDigest)

	if !wasEnabled && cur.Enabled {
		var enabledCount int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM qq_bot_skills WHERE app_id=$1 AND enabled AND id<>$2`, c.AppID, id).Scan(&enabledCount); err != nil {
			return Skill{}, err
		}
		if enabledCount >= skillMaxEnabledPerBot {
			return Skill{}, invalidSkillErr(fmt.Sprintf("每个机器人最多同时启用 %d 个 Skill", skillMaxEnabledPerBot))
		}
	}

	groupIDsJSON, _ := json.Marshal(cur.GroupIDs)
	keywordsJSON, _ := json.Marshal(cur.TriggerKeywords)
	_, err = tx.ExecContext(ctx, `
		UPDATE qq_bot_skills
		SET enabled=$3, load_mode=$4, suppress_on_site_qa=$5, priority=$6,
		    group_scope=$7, group_ids=$8, trigger_keywords=$9, max_tokens=$10,
		    lite_digest=$11, lite_digest_custom=$12, lite_token_estimate=$13, updated_at=NOW()
		WHERE app_id=$1 AND id=$2`,
		c.AppID, id, cur.Enabled, cur.LoadMode, cur.SuppressOnSiteQA, cur.Priority,
		cur.GroupScope, string(groupIDsJSON), string(keywordsJSON), cur.MaxTokens,
		cur.LiteDigest, cur.LiteDigestCustom, cur.LiteTokenEstimate,
	)
	if err != nil {
		return Skill{}, err
	}
	updated, err := s.getSkillByAppAndID(ctx, tx, c.AppID, id, true)
	if err != nil {
		return Skill{}, err
	}
	if err = tx.Commit(); err != nil {
		return Skill{}, err
	}
	return updated, nil
}

func (s *Service) DeleteSkill(ctx context.Context, id string) error {
	if s.db == nil {
		return ErrSkillNotFound
	}
	c, err := s.Config(ctx)
	if err != nil {
		return err
	}
	if c.AppID == "" || strings.TrimSpace(id) == "" {
		return ErrSkillNotFound
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM qq_bot_skills WHERE app_id=$1 AND id=$2`, c.AppID, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSkillNotFound
	}
	return nil
}

func (s *Service) loadEnabledSkills(ctx context.Context, appID string) ([]Skill, error) {
	if s.db == nil || appID == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, app_id, slug, name, description,
		       source_type, source_url, source_repo, source_ref, source_subdir, source_commit,
		       enabled, load_mode, suppress_on_site_qa, priority, group_scope,
		       group_ids, trigger_keywords, max_tokens, skill_md, lite_digest, lite_digest_custom,
		       token_estimate, lite_token_estimate, total_bytes,
		       ignored_files, security_warnings, content_sha256,
		       last_synced_at, created_at, updated_at
		FROM qq_bot_skills
		WHERE app_id = $1 AND enabled = TRUE
		ORDER BY priority ASC, created_at ASC`, appID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	skills := []Skill{}
	for rows.Next() {
		var sk Skill
		var groupIDsRaw, keywordsRaw, ignoredRaw, warningsRaw []byte
		var lastSynced sql.NullTime
		if err = rows.Scan(
			&sk.ID, &sk.AppID, &sk.Slug, &sk.Name, &sk.Description,
			&sk.SourceType, &sk.SourceURL, &sk.SourceRepo, &sk.SourceRef, &sk.SourceSubdir, &sk.SourceCommit,
			&sk.Enabled, &sk.LoadMode, &sk.SuppressOnSiteQA, &sk.Priority, &sk.GroupScope,
			&groupIDsRaw, &keywordsRaw, &sk.MaxTokens, &sk.SkillMD, &sk.LiteDigest, &sk.LiteDigestCustom,
			&sk.TokenEstimate, &sk.LiteTokenEstimate, &sk.TotalBytes,
			&ignoredRaw, &warningsRaw, &sk.ContentSHA256,
			&lastSynced, &sk.CreatedAt, &sk.UpdatedAt,
		); err != nil {
			return nil, err
		}
		sk.GroupIDs = decodeStringSliceJSON(groupIDsRaw)
		sk.TriggerKeywords = decodeStringSliceJSON(keywordsRaw)
		sk.IgnoredFiles = decodeIgnoredFilesJSON(ignoredRaw)
		sk.SecurityWarnings = decodeSecurityWarningsJSON(warningsRaw)
		skills = append(skills, sk)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	for i := range skills {
		files, fErr := loadSkillFiles(ctx, s.db, skills[i].ID)
		if fErr != nil {
			return nil, fErr
		}
		skills[i].Files = files
	}
	return skills, nil
}

func decodeStringSliceJSON(raw []byte) []string {
	out := []string{}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return []string{}
	}
	return out
}

func decodeIgnoredFilesJSON(raw []byte) []IgnoredSkillFile {
	out := []IgnoredSkillFile{}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return []IgnoredSkillFile{}
	}
	return out
}

func decodeSecurityWarningsJSON(raw []byte) []SkillSecurityWarning {
	out := []SkillSecurityWarning{}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return []SkillSecurityWarning{}
	}
	return out
}
