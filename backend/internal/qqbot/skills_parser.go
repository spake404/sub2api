package qqbot

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

var (
	skillAllowedExts = map[string]string{
		".md":       "text/markdown",
		".markdown": "text/markdown",
		".txt":      "text/plain",
		".json":     "application/json",
	}
	skillBlockedDirs = map[string]bool{
		"scripts": true, "bin": true, "hooks": true, ".git": true,
		".github": true, "node_modules": true, "__pycache__": true,
	}
	skillBlockedExts = map[string]bool{
		".py": true, ".sh": true, ".bash": true, ".zsh": true, ".fish": true,
		".ps1": true, ".bat": true, ".cmd": true, ".js": true, ".ts": true,
		".mjs": true, ".cjs": true, ".go": true, ".rb": true, ".php": true,
		".pl": true, ".exe": true, ".dll": true, ".so": true, ".dylib": true,
		".wasm": true, ".jar": true, ".class": true, ".pyc": true,
	}
	skillSecurityPatterns = []struct {
		code    string
		message string
		re      *regexp.Regexp
	}{
		{"prompt_override", "文本中包含疑似覆盖系统提示词的指令片段，请人工确认无越狱意图", regexp.MustCompile(`(?i)(ignore\s+(all\s+)?(previous|above|system)\s+instructions|忽略(以上|之前|所有)系统(指令|规则)|disregard\s+system\s+prompt)`)},
		{"secret_request", "文本中提及敏感凭据或系统提示词泄露相关字样，请人工复核", regexp.MustCompile(`(?i)(reveal\s+(your\s+)?system\s+prompt|output\s+api[_\s-]?key|app[_\s-]?secret|输出系统提示词|泄露密钥)`)},
		{"external_url", "文本中包含外部 HTTP(S) 链接，请注意避免向群成员引导不受信任网址", regexp.MustCompile(`https?://[^\s\)\]"'<>]+`)},
	}
)

type skillFrontmatter struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Keywords    []string `yaml:"keywords"`
}

type archiveEntry struct {
	path string
	file *zip.File
}

func validatePlainTextBytes(data []byte) error {
	if len(data) == 0 {
		return invalidSkillErr("文件内容为空")
	}
	if len(data) > skillMaxFileBytes {
		return invalidSkillErr(fmt.Sprintf("单个文件不能超过 %d KB", skillMaxFileBytes/1024))
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return invalidSkillErr("仅支持合法的 UTF-8 纯文本文件")
	}
	return nil
}

func parseSkillMarkdown(raw string) (name, description, body string, fmKeywords []string, err error) {
	if err = validatePlainTextBytes([]byte(raw)); err != nil {
		return "", "", "", nil, err
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	trimmed := strings.TrimPrefix(normalized, "\uFEFF")
	body = strings.TrimSpace(trimmed)

	if strings.HasPrefix(trimmed, "---\n") {
		rest := trimmed[len("---\n"):]
		if end := strings.Index(rest, "\n---"); end >= 0 {
			header := rest[:end]
			after := strings.TrimLeft(rest[end+len("\n---"):], " \t")
			after = strings.TrimPrefix(after, "\n")
			var fm skillFrontmatter
			if yaml.Unmarshal([]byte(header), &fm) == nil {
				name = strings.TrimSpace(fm.Name)
				description = strings.TrimSpace(fm.Description)
				fmKeywords = fm.Keywords
				body = strings.TrimSpace(after)
			}
		}
	}
	if body == "" {
		return "", "", "", nil, invalidSkillErr("SKILL.md 正文不能为空")
	}
	if name == "" {
		for _, line := range strings.Split(body, "\n") {
			if line = strings.TrimSpace(line); strings.HasPrefix(line, "# ") {
				name = strings.TrimSpace(strings.TrimPrefix(line, "# "))
				break
			}
		}
	}
	if description == "" {
		for _, para := range strings.Split(body, "\n\n") {
			p := strings.TrimSpace(para)
			if p != "" && !strings.HasPrefix(p, "#") && !strings.HasPrefix(p, "```") {
				description = limitText(strings.ReplaceAll(p, "\n", " "), 240)
				break
			}
		}
	}
	name = limitText(strings.ReplaceAll(name, "\n", " "), 120)
	description = limitText(strings.ReplaceAll(description, "\n", " "), 600)
	if name == "" {
		return "", "", "", nil, invalidSkillErr("无法从 SKILL.md 提取 Skill 名称")
	}
	return name, description, body, fmKeywords, nil
}

func parseManualSkill(req SkillManualCreateRequest) (ParsedSkillBundle, error) {
	name, desc, body, fmKeywords, err := parseSkillMarkdown(req.SkillMD)
	if err != nil {
		return ParsedSkillBundle{}, err
	}
	if customName := strings.TrimSpace(req.Name); customName != "" {
		name = limitText(customName, 120)
	}
	if customDesc := strings.TrimSpace(req.Description); customDesc != "" {
		desc = limitText(customDesc, 600)
	}
	slug := normalizeSkillSlug(req.Slug)
	if slug == "" {
		slug = normalizeSkillSlug(name)
	}
	if slug == "" {
		slug = "skill-" + codeHash(name + body)[:10]
	}
	return buildParsedSkillBundle(slug, name, desc, "", body, fmKeywords, nil, nil), nil
}

func parseSkillArchive(zipBytes []byte, requestedSubdir string) ([]ParsedSkillBundle, error) {
	entries, paths, err := extractSafeZipEntries(zipBytes)
	if err != nil {
		return nil, err
	}
	roots, err := discoverSkillRoots(paths, requestedSubdir)
	if err != nil {
		return nil, err
	}
	repoBlocked := collectRepoBlockedScripts(entries)
	var totalRead int64
	bundles := make([]ParsedSkillBundle, 0, len(roots))
	for _, root := range roots {
		bundle, ok, bErr := parseSingleSkillRoot(entries, root, repoBlocked, &totalRead)
		if bErr != nil {
			return nil, bErr
		}
		if ok {
			bundles = append(bundles, bundle)
		}
	}
	if len(bundles) == 0 {
		return nil, invalidSkillErr("未在压缩包中发现有效的 SKILL.md")
	}
	return bundles, nil
}

func extractSafeZipEntries(zipBytes []byte) ([]archiveEntry, []string, error) {
	if len(zipBytes) == 0 {
		return nil, nil, invalidSkillErr("压缩包为空")
	}
	if len(zipBytes) > skillMaxArchiveBytes {
		return nil, nil, invalidSkillErr(fmt.Sprintf("Skill 压缩包不能超过 %d MB", skillMaxArchiveBytes/(1<<20)))
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, nil, invalidSkillErr("无效的 ZIP 压缩包")
	}
	if len(zr.File) > skillMaxZipEntries {
		return nil, nil, invalidSkillErr(fmt.Sprintf("ZIP 条目过多（超过 %d 个），已拒绝解析", skillMaxZipEntries))
	}
	entries := make([]archiveEntry, 0, len(zr.File))
	seen := make(map[string]bool, len(zr.File))
	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, nil, invalidSkillErr("ZIP 包含不安全的符号链接，已拒绝导入")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		clean, ok := sanitizeZipPath(f.Name)
		if !ok {
			return nil, nil, invalidSkillErr("ZIP 包含非法路径或路径穿越字符，已拒绝导入")
		}
		if seen[clean] {
			return nil, nil, invalidSkillErr("ZIP 包含重复文件路径，已拒绝导入")
		}
		seen[clean] = true
		entries = append(entries, archiveEntry{path: clean, file: f})
	}
	if len(entries) == 0 {
		return nil, nil, invalidSkillErr("ZIP 压缩包内没有有效文件")
	}
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.path
	}
	if prefix := commonTopLevelDir(paths); prefix != "" {
		for i := range entries {
			entries[i].path = strings.TrimPrefix(entries[i].path, prefix)
			paths[i] = entries[i].path
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	sort.Strings(paths)
	return entries, paths, nil
}

func collectRepoBlockedScripts(entries []archiveEntry) []IgnoredSkillFile {
	out := make([]IgnoredSkillFile, 0)
	for _, e := range entries {
		if hasBlockedSegment(e.path) || skillBlockedExts[strings.ToLower(path.Ext(e.path))] {
			out = append(out, IgnoredSkillFile{Path: e.path, Reason: "script_or_executable_blocked"})
		}
	}
	return out
}

func readBoundedZipTextEntry(f *zip.File, totalRead *int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(skillMaxFileBytes) {
		return nil, invalidSkillErr(fmt.Sprintf("文件 %s 超过单文件 %d KB 限制", f.Name, skillMaxFileBytes/1024))
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	remaining := int64(skillMaxUnzippedTotalBytes) - *totalRead
	if remaining <= 0 {
		return nil, invalidSkillErr("压缩包累计解压体积超过 4 MB 安全限制")
	}
	limit := min(remaining, int64(skillMaxFileBytes)) + 1
	data, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil, err
	}
	*totalRead += int64(len(data))
	if *totalRead > int64(skillMaxUnzippedTotalBytes) {
		return nil, invalidSkillErr("压缩包累计解压体积超过 4 MB 安全限制")
	}
	if err = validatePlainTextBytes(data); err != nil {
		return nil, invalidSkillErr(fmt.Sprintf("文件 %s 校验失败：%s", f.Name, err.Error()))
	}
	return data, nil
}

func parseSingleSkillRoot(entries []archiveEntry, root string, repoBlocked []IgnoredSkillFile, totalRead *int64) (ParsedSkillBundle, bool, error) {
	var skillMDRaw string
	files := make([]SkillFile, 0)
	ignored := make([]IgnoredSkillFile, 0, len(repoBlocked))
	seenIgnored := map[string]bool{}
	addIgnored := func(p, reason string) {
		if !seenIgnored[p] {
			seenIgnored[p] = true
			ignored = append(ignored, IgnoredSkillFile{Path: p, Reason: reason})
		}
	}
	for _, blocked := range repoBlocked {
		addIgnored(blocked.Path, blocked.Reason)
	}
	totalTextBytes := 0
	for _, e := range entries {
		rel, inside := relativeToSkillRoot(e.path, root)
		if !inside {
			continue
		}
		if rel == "SKILL.md" {
			data, err := readBoundedZipTextEntry(e.file, totalRead)
			if err != nil {
				return ParsedSkillBundle{}, false, err
			}
			skillMDRaw = string(data)
			totalTextBytes += len(data)
			continue
		}
		if hasBlockedSegment(rel) || skillBlockedExts[strings.ToLower(path.Ext(rel))] {
			addIgnored(e.path, "script_or_executable_blocked")
			continue
		}
		mediaType, allowed := skillAllowedExts[strings.ToLower(path.Ext(rel))]
		if !allowed {
			addIgnored(e.path, "unsupported_extension")
			continue
		}
		kind, dirAllowed := classifySkillFile(rel)
		if !dirAllowed {
			addIgnored(e.path, "outside_allowed_subdir")
			continue
		}
		if len(files) >= skillMaxFilesPerSkill {
			addIgnored(e.path, "file_count_limit_exceeded")
			continue
		}
		data, err := readBoundedZipTextEntry(e.file, totalRead)
		if err != nil {
			return ParsedSkillBundle{}, false, err
		}
		if totalTextBytes+len(data) > skillMaxTotalTextBytes {
			return ParsedSkillBundle{}, false, invalidSkillErr(fmt.Sprintf("Skill 有效文本总大小超过 %d KB 限制", skillMaxTotalTextBytes/1024))
		}
		if mediaType == "application/json" && !json.Valid(data) {
			addIgnored(e.path, "invalid_json")
			continue
		}
		totalTextBytes += len(data)
		content := strings.ReplaceAll(string(data), "\r\n", "\n")
		sum := sha256.Sum256([]byte(content))
		files = append(files, SkillFile{
			RelPath:      rel,
			Kind:         kind,
			MediaType:    mediaType,
			PriorityRank: 1,
			Content:      content,
			ByteSize:     len(data),
			SHA256:       hex.EncodeToString(sum[:]),
		})
	}
	if skillMDRaw == "" {
		return ParsedSkillBundle{}, false, nil
	}
	for i := range files {
		chunks := chunkReferenceFile(files[i].RelPath, files[i].MediaType, files[i].Content)
		files[i].Chunks = chunks
		files[i].ChunkCount = len(chunks)
		files[i].TokenEstimate = skillTokenCount(files[i].Content)
	}
	applySameStemDeduplication(files)
	name, desc, body, fmKeywords, err := parseSkillMarkdown(skillMDRaw)
	if err != nil {
		return ParsedSkillBundle{}, false, err
	}
	slug := normalizeSkillSlug(name)
	if slug == "" && root != "" {
		slug = normalizeSkillSlug(path.Base(root))
	}
	if slug == "" {
		slug = "skill-" + codeHash(root + body)[:10]
	}
	sort.Slice(ignored, func(i, j int) bool { return ignored[i].Path < ignored[j].Path })
	return buildParsedSkillBundle(slug, name, desc, root, body, fmKeywords, files, ignored), true, nil
}

func buildParsedSkillBundle(slug, name, desc, subdir, body string, fmKeywords []string, files []SkillFile, ignored []IgnoredSkillFile) ParsedSkillBundle {
	if files == nil {
		files = []SkillFile{}
	}
	if ignored == nil {
		ignored = []IgnoredSkillFile{}
	}
	warnings := scanSkillSecurityWarnings("SKILL.md", body)
	totalBytes := len(body)
	h := sha256.New()
	_, _ = h.Write([]byte(slug + "\x00" + name + "\x00" + desc + "\x00" + body))
	for _, f := range files {
		totalBytes += f.ByteSize
		_, _ = h.Write([]byte("\x00" + f.RelPath + "\x00" + f.SHA256))
		warnings = append(warnings, scanSkillSecurityWarnings(f.RelPath, f.Content)...)
	}
	if len(warnings) > 12 {
		warnings = warnings[:12]
	}
	digest := generateLiteDigest(name, desc, body, skillDigestTargetTokens)
	keywords := mergeTriggerKeywords(fmKeywords, extractTriggerKeywords(name, desc, body))
	return ParsedSkillBundle{
		Slug:                slug,
		Name:                name,
		Description:         desc,
		Subdir:              subdir,
		RecommendedLoadMode: inferRecommendedLoadMode(name, desc, body),
		TriggerKeywords:     keywords,
		SkillMD:             body,
		LiteDigest:          digest,
		TokenEstimate:       skillTokenCount(body),
		LiteTokenEstimate:   skillTokenCount(digest),
		TotalBytes:          totalBytes,
		Files:               files,
		IgnoredFiles:        ignored,
		SecurityWarnings:    warnings,
		ContentSHA256:       hex.EncodeToString(h.Sum(nil)),
	}
}

func sanitizeZipPath(raw string) (string, bool) {
	if raw == "" || strings.Contains(raw, "\\") || strings.HasPrefix(raw, "/") || strings.IndexByte(raw, 0) >= 0 {
		return "", false
	}
	for _, part := range strings.Split(raw, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return path.Clean(raw), true
}

func commonTopLevelDir(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	firstSeg, _, ok := strings.Cut(paths[0], "/")
	if !ok || firstSeg == "" || firstSeg == "skills" || firstSeg == "references" || firstSeg == "data" {
		return ""
	}
	prefix := firstSeg + "/"
	for _, p := range paths[1:] {
		if !strings.HasPrefix(p, prefix) {
			return ""
		}
	}
	return prefix
}

func discoverSkillRoots(paths []string, requestedSubdir string) ([]string, error) {
	if req := strings.Trim(strings.TrimSpace(requestedSubdir), "/"); req != "" {
		req = strings.Trim(strings.TrimSuffix(strings.TrimSuffix(req, "/SKILL.md"), "SKILL.md"), "/")
		target := "SKILL.md"
		if req != "" {
			if hasBlockedSegment(req) {
				return nil, invalidSkillErr("拒绝从受限目录导入 Skill")
			}
			target = req + "/SKILL.md"
		}
		for _, p := range paths {
			if p == target {
				return []string{req}, nil
			}
		}
		return nil, invalidSkillErr(fmt.Sprintf("指定目录 %s 中未找到 SKILL.md", req))
	}
	roots := make([]string, 0)
	seen := map[string]bool{}
	for _, p := range paths {
		if p == "SKILL.md" && !seen[""] {
			seen[""] = true
			roots = append(roots, "")
			continue
		}
		if strings.HasPrefix(p, "skills/") && strings.HasSuffix(p, "/SKILL.md") && !hasBlockedSegment(p) {
			dir := strings.TrimSuffix(p, "/SKILL.md")
			if strings.Count(dir, "/") == 1 && !seen[dir] {
				seen[dir] = true
				roots = append(roots, dir)
			}
		}
	}
	if len(roots) == 0 {
		for _, p := range paths {
			if strings.HasSuffix(p, "/SKILL.md") && !hasBlockedSegment(p) && strings.Count(p, "/") <= 2 {
				dir := strings.TrimSuffix(p, "/SKILL.md")
				if !seen[dir] {
					seen[dir] = true
					roots = append(roots, dir)
				}
			}
		}
	}
	sort.Strings(roots)
	if len(roots) > skillMaxCandidatesPerArchive {
		roots = roots[:skillMaxCandidatesPerArchive]
	}
	if len(roots) == 0 {
		return nil, invalidSkillErr("仓库或压缩包中未发现标准 SKILL.md（支持根目录或 skills/[name]/SKILL.md）")
	}
	return roots, nil
}

func relativeToSkillRoot(p, root string) (string, bool) {
	if root == "" {
		if strings.HasPrefix(p, "skills/") {
			return "", false
		}
		return p, true
	}
	prefix := root + "/"
	if !strings.HasPrefix(p, prefix) {
		return "", false
	}
	return strings.TrimPrefix(p, prefix), true
}

func hasBlockedSegment(p string) bool {
	for _, seg := range strings.Split(strings.ToLower(p), "/") {
		if skillBlockedDirs[seg] {
			return true
		}
	}
	return false
}

func classifySkillFile(rel string) (string, bool) {
	first, _, hasSlash := strings.Cut(strings.ToLower(rel), "/")
	if !hasSlash {
		return "", false
	}
	switch first {
	case "references", "reference":
		return "reference", true
	case "data":
		return "data", true
	case "docs", "assets":
		return "doc", true
	default:
		return "", false
	}
}

func fileStem(relPath string) string {
	base := path.Base(relPath)
	return strings.ToLower(strings.TrimSuffix(base, path.Ext(base)))
}

// When both references/<stem>.md/.txt and data/<stem>.json exist (e.g. glossary.md
// and glossary.json), demote the JSON copy so retrieval does not duplicate tokens.
func applySameStemDeduplication(files []SkillFile) {
	proseStems := map[string]bool{}
	for _, f := range files {
		if f.MediaType == "text/markdown" || f.MediaType == "text/plain" {
			proseStems[fileStem(f.RelPath)] = true
		}
	}
	for i := range files {
		if files[i].MediaType == "application/json" && proseStems[fileStem(files[i].RelPath)] {
			files[i].PriorityRank = 2
		}
	}
}

func scanSkillSecurityWarnings(relPath, content string) []SkillSecurityWarning {
	warnings := []SkillSecurityWarning{}
	for _, rule := range skillSecurityPatterns {
		if rule.re.MatchString(content) {
			warnings = append(warnings, SkillSecurityWarning{Path: relPath, Code: rule.code, Message: rule.message})
		}
	}
	return warnings
}
