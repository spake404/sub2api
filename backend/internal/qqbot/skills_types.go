package qqbot

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	skillMaxInstalledPerBot         = 20
	skillMaxEnabledPerBot           = 8
	skillMaxArchiveBytes            = 5 << 20   // 5 MB compressed archive / upload ceiling
	skillMaxUnzippedTotalBytes      = 4 << 20   // 4 MB cumulative decompressed bytes ceiling (anti zip-bomb)
	skillMaxZipEntries              = 500       // Max entries scanned inside a ZIP
	skillMaxFileBytes               = 128 << 10 // 128 KB per text file
	skillMaxTotalTextBytes          = 512 << 10 // 512 KB total effective text per skill
	skillMaxFilesPerSkill           = 20        // Max reference/data files per skill (excluding SKILL.md)
	skillMaxCandidatesPerArchive    = 20
	skillMinMaxTokens               = 200
	skillDefaultMaxTokens           = 1600
	skillMaxMaxTokens               = 4000
	skillDefaultExplicitTotalBudget = 2400
	skillMaxAutonomousBudgetCap     = 2000
	skillDigestTargetTokens         = 740
	skillMaxDigestRunes             = 8000
	skillMaxKeywords                = 32
	skillPreviewTTL                 = 15 * time.Minute
	skillPreviewMaxEntries          = 32
)

var (
	ErrSkillNotFound = errors.New("未找到指定的 Skill")
	ErrSkillConflict = errors.New("已存在同标识（slug）的 Skill")
	ErrSkillInvalid  = errors.New("Skill 参数或格式无效")
	skillSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,79}$`)
)

type skillInvalidError struct{ msg string }

func (e skillInvalidError) Error() string { return e.msg }
func (e skillInvalidError) Unwrap() error { return ErrSkillInvalid }

func invalidSkillErr(msg string) error { return skillInvalidError{msg: msg} }

type Skill struct {
	ID                string                 `json:"id"`
	AppID             string                 `json:"app_id"`
	Slug              string                 `json:"slug"`
	Name              string                 `json:"name"`
	Description       string                 `json:"description"`
	SourceType        string                 `json:"source_type"`
	SourceURL         string                 `json:"source_url"`
	SourceRepo        string                 `json:"source_repo"`
	SourceRef         string                 `json:"source_ref"`
	SourceSubdir      string                 `json:"source_subdir"`
	SourceCommit      string                 `json:"source_commit"`
	Enabled           bool                   `json:"enabled"`
	LoadMode          string                 `json:"load_mode"`
	SuppressOnSiteQA  bool                   `json:"suppress_on_site_qa"`
	Priority          int                    `json:"priority"`
	GroupScope        string                 `json:"group_scope"`
	GroupIDs          []string               `json:"group_ids"`
	TriggerKeywords   []string               `json:"trigger_keywords"`
	MaxTokens         int                    `json:"max_tokens"`
	SkillMD           string                 `json:"skill_md"`
	LiteDigest        string                 `json:"lite_digest"`
	LiteDigestCustom  bool                   `json:"lite_digest_custom"`
	TokenEstimate     int                    `json:"token_estimate"`
	LiteTokenEstimate int                    `json:"lite_token_estimate"`
	TotalBytes        int                    `json:"total_bytes"`
	IgnoredFiles      []IgnoredSkillFile     `json:"ignored_files"`
	SecurityWarnings  []SkillSecurityWarning `json:"security_warnings"`
	ContentSHA256     string                 `json:"content_sha256"`
	LastSyncedAt      *time.Time             `json:"last_synced_at,omitempty"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
	Files             []SkillFile            `json:"files,omitempty"`
}

type SkillSummary struct {
	ID                string                 `json:"id"`
	AppID             string                 `json:"app_id"`
	Slug              string                 `json:"slug"`
	Name              string                 `json:"name"`
	Description       string                 `json:"description"`
	SourceType        string                 `json:"source_type"`
	SourceURL         string                 `json:"source_url"`
	SourceRepo        string                 `json:"source_repo"`
	SourceRef         string                 `json:"source_ref"`
	SourceSubdir      string                 `json:"source_subdir"`
	SourceCommit      string                 `json:"source_commit"`
	Enabled           bool                   `json:"enabled"`
	LoadMode          string                 `json:"load_mode"`
	SuppressOnSiteQA  bool                   `json:"suppress_on_site_qa"`
	Priority          int                    `json:"priority"`
	GroupScope        string                 `json:"group_scope"`
	GroupIDs          []string               `json:"group_ids"`
	TriggerKeywords   []string               `json:"trigger_keywords"`
	MaxTokens         int                    `json:"max_tokens"`
	LiteDigestCustom  bool                   `json:"lite_digest_custom"`
	TokenEstimate     int                    `json:"token_estimate"`
	LiteTokenEstimate int                    `json:"lite_token_estimate"`
	TotalBytes        int                    `json:"total_bytes"`
	FileCount         int                    `json:"file_count"`
	IgnoredFiles      []IgnoredSkillFile     `json:"ignored_files"`
	SecurityWarnings  []SkillSecurityWarning `json:"security_warnings"`
	ContentSHA256     string                 `json:"content_sha256"`
	LastSyncedAt      *time.Time             `json:"last_synced_at,omitempty"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type SkillFile struct {
	ID            int64        `json:"id,omitempty"`
	SkillID       string       `json:"skill_id,omitempty"`
	RelPath       string       `json:"rel_path"`
	Kind          string       `json:"kind"`
	MediaType     string       `json:"media_type"`
	PriorityRank  int          `json:"priority_rank"`
	Content       string       `json:"content,omitempty"`
	Chunks        []SkillChunk `json:"chunks,omitempty"`
	ChunkCount    int          `json:"chunk_count"`
	ByteSize      int          `json:"byte_size"`
	TokenEstimate int          `json:"token_estimate"`
	SHA256        string       `json:"sha256"`
}

type SkillChunk struct {
	ID       string   `json:"id"`
	Heading  string   `json:"heading"`
	Keywords []string `json:"keywords"`
	Text     string   `json:"text"`
	Tokens   int      `json:"tokens"`
}

type IgnoredSkillFile struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type SkillSecurityWarning struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ParsedSkillBundle struct {
	Slug                string                 `json:"slug"`
	Name                string                 `json:"name"`
	Description         string                 `json:"description"`
	Subdir              string                 `json:"subdir"`
	RecommendedLoadMode string                 `json:"recommended_load_mode"`
	TriggerKeywords     []string               `json:"trigger_keywords"`
	SkillMD             string                 `json:"skill_md"`
	LiteDigest          string                 `json:"lite_digest"`
	TokenEstimate       int                    `json:"token_estimate"`
	LiteTokenEstimate   int                    `json:"lite_token_estimate"`
	TotalBytes          int                    `json:"total_bytes"`
	Files               []SkillFile            `json:"files"`
	IgnoredFiles        []IgnoredSkillFile     `json:"ignored_files"`
	SecurityWarnings    []SkillSecurityWarning `json:"security_warnings"`
	ContentSHA256       string                 `json:"content_sha256"`
}

type SkillPreviewCandidate struct {
	Slug                string                 `json:"slug"`
	Name                string                 `json:"name"`
	Description         string                 `json:"description"`
	Subdir              string                 `json:"subdir"`
	RecommendedLoadMode string                 `json:"recommended_load_mode"`
	TriggerKeywords     []string               `json:"trigger_keywords"`
	LiteDigest          string                 `json:"lite_digest"`
	TokenEstimate       int                    `json:"token_estimate"`
	LiteTokenEstimate   int                    `json:"lite_token_estimate"`
	TotalBytes          int                    `json:"total_bytes"`
	Files               []SkillFile            `json:"files"`
	IgnoredFiles        []IgnoredSkillFile     `json:"ignored_files"`
	SecurityWarnings    []SkillSecurityWarning `json:"security_warnings"`
	ContentSHA256       string                 `json:"content_sha256"`
	AlreadyInstalled    bool                   `json:"already_installed"`
}

type SkillImportPreview struct {
	PreviewToken string                  `json:"preview_token"`
	SourceType   string                  `json:"source_type"`
	SourceURL    string                  `json:"source_url"`
	SourceRepo   string                  `json:"source_repo,omitempty"`
	SourceRef    string                  `json:"source_ref,omitempty"`
	SourceCommit string                  `json:"source_commit,omitempty"`
	Candidates   []SkillPreviewCandidate `json:"candidates"`
}

type SkillGitHubPreviewRequest struct {
	URL string `json:"url"`
}

type SkillInstallOptions struct {
	PreviewToken     string   `json:"preview_token"`
	Slug             string   `json:"slug,omitempty"`
	Subdir           string   `json:"subdir,omitempty"`
	Enabled          bool     `json:"enabled"`
	LoadMode         string   `json:"load_mode,omitempty"`
	SuppressOnSiteQA *bool    `json:"suppress_on_site_qa,omitempty"`
	Priority         *int     `json:"priority,omitempty"`
	GroupScope       string   `json:"group_scope,omitempty"`
	GroupIDs         []string `json:"group_ids,omitempty"`
	TriggerKeywords  []string `json:"trigger_keywords,omitempty"`
	MaxTokens        *int     `json:"max_tokens,omitempty"`
	LiteDigest       *string  `json:"lite_digest,omitempty"`
}

type SkillManualCreateRequest struct {
	Slug             string   `json:"slug,omitempty"`
	Name             string   `json:"name,omitempty"`
	Description      string   `json:"description,omitempty"`
	SkillMD          string   `json:"skill_md"`
	Enabled          bool     `json:"enabled"`
	LoadMode         string   `json:"load_mode,omitempty"`
	SuppressOnSiteQA *bool    `json:"suppress_on_site_qa,omitempty"`
	Priority         *int     `json:"priority,omitempty"`
	GroupScope       string   `json:"group_scope,omitempty"`
	GroupIDs         []string `json:"group_ids,omitempty"`
	TriggerKeywords  []string `json:"trigger_keywords,omitempty"`
	MaxTokens        *int     `json:"max_tokens,omitempty"`
	LiteDigest       *string  `json:"lite_digest,omitempty"`
}

type SkillUpdateRequest struct {
	Enabled          *bool     `json:"enabled,omitempty"`
	LoadMode         *string   `json:"load_mode,omitempty"`
	SuppressOnSiteQA *bool     `json:"suppress_on_site_qa,omitempty"`
	Priority         *int      `json:"priority,omitempty"`
	GroupScope       *string   `json:"group_scope,omitempty"`
	GroupIDs         *[]string `json:"group_ids,omitempty"`
	TriggerKeywords  *[]string `json:"trigger_keywords,omitempty"`
	MaxTokens        *int      `json:"max_tokens,omitempty"`
	LiteDigest       *string   `json:"lite_digest,omitempty"`
	ResetLiteDigest  bool      `json:"reset_lite_digest,omitempty"`
}

type SkillSyncResult struct {
	Updated        bool   `json:"updated"`
	PreviousCommit string `json:"previous_commit"`
	CurrentCommit  string `json:"current_commit"`
	Skill          Skill  `json:"skill"`
}

type MatchedSkillTrace struct {
	SkillID         string   `json:"skill_id"`
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	LoadMode        string   `json:"load_mode"`
	Status          string   `json:"status"`
	Reason          string   `json:"reason"`
	ReferenceChunks []string `json:"reference_chunks,omitempty"`
	Tokens          int      `json:"tokens"`
}

func normalizeSkillSlug(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastDash := false
	for _, r := range raw {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-':
			_, _ = b.WriteRune(r)
			lastDash = false
		case unicode.IsSpace(r) || r == '/' || r == '.' || r == ':':
			if !lastDash && b.Len() > 0 {
				_ = b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 80 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-_")
	if !skillSlugPattern.MatchString(slug) {
		return ""
	}
	return slug
}

func validateSkillLoadMode(mode string) error {
	if mode != "always_lite" && mode != "on_demand" {
		return invalidSkillErr("Skill 加载模式须为 always_lite 或 on_demand")
	}
	return nil
}

func validateSkillGroupScope(c Config, scope string, groupIDs []string) ([]string, error) {
	switch scope {
	case "all":
		return []string{}, nil
	case "allowlist", "denylist":
	default:
		return nil, invalidSkillErr("Skill 群范围须为 all、allowlist 或 denylist")
	}
	seen := make(map[string]bool, len(groupIDs))
	cleaned := make([]string, 0, len(groupIDs))
	for _, raw := range groupIDs {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		if !c.allows(id) {
			return nil, invalidSkillErr("Skill 绑定的群必须在机器人允许群列表中")
		}
		seen[id] = true
		cleaned = append(cleaned, id)
	}
	return cleaned, nil
}

func normalizeSkillKeywords(keywords []string) ([]string, error) {
	if len(keywords) > skillMaxKeywords {
		return nil, invalidSkillErr("Skill 触发关键词最多 32 个")
	}
	seen := make(map[string]bool, len(keywords))
	out := make([]string, 0, len(keywords))
	for _, raw := range keywords {
		word := strings.TrimSpace(raw)
		if word == "" {
			continue
		}
		if utf8.RuneCountInString(word) > 60 || strings.IndexFunc(word, unicode.IsControl) >= 0 {
			return nil, invalidSkillErr("Skill 触发关键词须为 1～60 字的普通文本")
		}
		key := strings.ToLower(word)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, word)
	}
	return out, nil
}

func validateSkillPriorityAndBudget(priority, maxTokens int) error {
	if priority < 1 || priority > 1000 {
		return invalidSkillErr("Skill 优先级须在 1 到 1000 之间")
	}
	if maxTokens < skillMinMaxTokens || maxTokens > skillMaxMaxTokens {
		return invalidSkillErr("单 Skill Token 上限须在 200 到 4000 之间")
	}
	return nil
}

func (s Skill) matchesGroup(groupID string) bool {
	switch s.GroupScope {
	case "allowlist":
		for _, id := range s.GroupIDs {
			if id == groupID {
				return true
			}
		}
		return false
	case "denylist":
		for _, id := range s.GroupIDs {
			if id == groupID {
				return false
			}
		}
		return true
	default:
		return true
	}
}
