package qqbot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	githubOwnerRepoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	githubRefPattern       = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,120}$`)
	githubAllowedHosts     = map[string]bool{
		"github.com":                    true,
		"api.github.com":                true,
		"codeload.github.com":           true,
		"raw.githubusercontent.com":     true,
		"objects.githubusercontent.com": true,
	}
)

type githubSkillTarget struct {
	Owner  string
	Repo   string
	Ref    string
	Subdir string
	RawURL string
}

type cachedSkillPreview struct {
	AppID        string
	SourceType   string
	SourceURL    string
	SourceRepo   string
	SourceRef    string
	SourceCommit string
	Bundles      []ParsedSkillBundle
	ExpiresAt    time.Time
}

type skillPreviewStore struct {
	mu      sync.Mutex
	entries map[string]cachedSkillPreview
}

var globalSkillPreviews = &skillPreviewStore{entries: map[string]cachedSkillPreview{}}

func (p *skillPreviewStore) put(item cachedSkillPreview) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for k, v := range p.entries {
		if now.After(v.ExpiresAt) {
			delete(p.entries, k)
		}
	}
	if len(p.entries) >= skillPreviewMaxEntries {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range p.entries {
			if oldestKey == "" || v.ExpiresAt.Before(oldestTime) {
				oldestKey, oldestTime = k, v.ExpiresAt
			}
		}
		if oldestKey != "" {
			delete(p.entries, oldestKey)
		}
	}
	token := randomID()
	item.ExpiresAt = now.Add(skillPreviewTTL)
	p.entries[token] = item
	return token
}

func (p *skillPreviewStore) get(token, appID string) (cachedSkillPreview, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	item, ok := p.entries[token]
	if !ok || time.Now().After(item.ExpiresAt) || item.AppID != appID {
		if ok && time.Now().After(item.ExpiresAt) {
			delete(p.entries, token)
		}
		return cachedSkillPreview{}, false
	}
	return item, true
}

func (p *skillPreviewStore) consume(token, appID string) (cachedSkillPreview, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	item, ok := p.entries[token]
	if !ok || time.Now().After(item.ExpiresAt) || item.AppID != appID {
		if ok && time.Now().After(item.ExpiresAt) {
			delete(p.entries, token)
		}
		return cachedSkillPreview{}, false
	}
	delete(p.entries, token)
	return item, true
}

func parseGitHubSkillURL(rawURL string) (githubSkillTarget, error) {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "github.com") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return githubSkillTarget{}, invalidSkillErr("仅支持标准的 https://github.com/[owner]/[repo] 地址（不含查询参数或凭据）")
	}
	if u.Port() != "" && u.Port() != "443" {
		return githubSkillTarget{}, invalidSkillErr("GitHub 地址仅允许标准 HTTPS 443 端口")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return githubSkillTarget{}, invalidSkillErr("GitHub 仓库地址缺少 owner 或 repo")
	}
	owner := parts[0]
	repo := strings.TrimSuffix(parts[1], ".git")
	if !githubOwnerRepoPattern.MatchString(owner) || !githubOwnerRepoPattern.MatchString(repo) || owner == "." || owner == ".." || repo == "." || repo == ".." {
		return githubSkillTarget{}, invalidSkillErr("GitHub 仓库名称格式不正确")
	}
	target := githubSkillTarget{
		Owner:  owner,
		Repo:   repo,
		RawURL: fmt.Sprintf("https://github.com/%s/%s", owner, repo),
	}
	if len(parts) >= 4 && (parts[2] == "tree" || parts[2] == "blob") {
		ref := parts[3]
		if !githubRefPattern.MatchString(ref) || strings.Contains(ref, "..") {
			return githubSkillTarget{}, invalidSkillErr("GitHub 分支或提交引用格式不正确")
		}
		target.Ref = ref
		if len(parts) > 4 {
			subdir := strings.Join(parts[4:], "/")
			if parts[2] == "blob" {
				if !strings.EqualFold(parts[len(parts)-1], "SKILL.md") {
					return githubSkillTarget{}, invalidSkillErr("GitHub 文件链接须指向 SKILL.md，或改用仓库/目录链接")
				}
				subdir = strings.Join(parts[4:len(parts)-1], "/")
			}
			if subdir != "" {
				clean, ok := sanitizeZipPath(subdir)
				if !ok {
					return githubSkillTarget{}, invalidSkillErr("GitHub 子目录路径不合法")
				}
				target.Subdir = clean
			}
		}
	} else if len(parts) > 2 {
		return githubSkillTarget{}, invalidSkillErr("不支持的 GitHub 路径格式，请使用仓库主页、tree 目录或 SKILL.md 链接")
	}
	return target, nil
}

func validateGitHubFetchURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return errors.New("仅允许访问公网 HTTPS GitHub 域名")
	}
	if u.Port() != "" && u.Port() != "443" {
		return errors.New("仅允许访问标准 HTTPS 443 端口")
	}
	if !githubAllowedHosts[strings.ToLower(u.Hostname())] {
		return fmt.Errorf("拒绝访问非白名单域名：%s", u.Hostname())
	}
	return nil
}

// newSkillFetchHTTPClient builds an SSRF-hardened client exclusively for
// GitHub skill retrieval: public-IP pinned dialer + host allowlist + bounded
// redirect re-validation.
func newSkillFetchHTTPClient() *http.Client {
	transport := &http.Transport{
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		DialContext:           botPublicDial,
	}
	return &http.Client{
		Timeout:   20 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("GitHub 重定向次数过多")
			}
			return validateGitHubFetchURL(req.URL.String())
		},
	}
}

var sharedSkillFetchClient = sync.OnceValue(newSkillFetchHTTPClient)

func (s *Service) skillFetchClient() (*http.Client, bool) {
	if s.skillHTTP != nil {
		return s.skillHTTP, true
	}
	return sharedSkillFetchClient(), false
}

func (s *Service) githubEndpoints() (apiBase, codeloadBase string) {
	if s.skillGitHubAPIBase != "" {
		apiBase = strings.TrimRight(s.skillGitHubAPIBase, "/")
	} else {
		apiBase = "https://api.github.com"
	}
	if s.skillGitHubCodeloadBase != "" {
		codeloadBase = strings.TrimRight(s.skillGitHubCodeloadBase, "/")
	} else {
		codeloadBase = "https://codeload.github.com"
	}
	return apiBase, codeloadBase
}

func (s *Service) skillHTTPGet(ctx context.Context, targetURL, accept string, maxBytes int64) ([]byte, int, error) {
	client, customClient := s.skillFetchClient()
	if !customClient {
		if err := validateGitHubFetchURL(targetURL); err != nil {
			return nil, 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "Sub2API-QQBot-SkillFetcher/1.0")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := client.Do(req) //nolint:gosec // G704: targetURL is validated against the HTTPS GitHub host allowlist and dialed through public-IP pinned botPublicDial.
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if int64(len(data)) > maxBytes {
		if maxBytes >= 1<<20 {
			return nil, resp.StatusCode, invalidSkillErr(fmt.Sprintf("远端文件超过 %d MB 安全限制", maxBytes/(1<<20)))
		}
		return nil, resp.StatusCode, invalidSkillErr(fmt.Sprintf("远端文件超过 %d KB 安全限制", maxBytes/1024))
	}
	return data, resp.StatusCode, nil
}

func (s *Service) fetchGitHubSkillArchive(ctx context.Context, target githubSkillTarget) (zipBytes []byte, resolvedRef, resolvedCommit string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	apiBase, codeloadBase := s.githubEndpoints()
	resolvedRef = target.Ref

	// Resolve default branch & exact commit SHA when API is reachable and unthrottled.
	if resolvedRef == "" {
		metaURL := fmt.Sprintf("%s/repos/%s/%s", apiBase, target.Owner, target.Repo)
		body, status, reqErr := s.skillHTTPGet(ctx, metaURL, "application/vnd.github+json", 256<<10)
		if reqErr == nil && status == http.StatusOK {
			var repoMeta struct {
				DefaultBranch string `json:"default_branch"`
			}
			if json.Unmarshal(body, &repoMeta) == nil && repoMeta.DefaultBranch != "" {
				resolvedRef = repoMeta.DefaultBranch
			}
		} else if status == http.StatusNotFound {
			return nil, "", "", errors.New("未找到该 GitHub 仓库（私有仓库请先本地下载 ZIP 上传）")
		}
	}
	if resolvedRef != "" {
		commitURL := fmt.Sprintf("%s/repos/%s/%s/commits/%s", apiBase, target.Owner, target.Repo, url.PathEscape(resolvedRef))
		body, status, reqErr := s.skillHTTPGet(ctx, commitURL, "application/vnd.github+json", 256<<10)
		if reqErr == nil && status == http.StatusOK {
			var commitMeta struct {
				SHA string `json:"sha"`
			}
			if json.Unmarshal(body, &commitMeta) == nil && len(commitMeta.SHA) >= 7 {
				resolvedCommit = commitMeta.SHA
			}
		}
	}

	// Single zipball request minimizes GitHub API rate-limit pressure.
	var zipURLs []string
	if resolvedCommit != "" {
		zipURLs = append(zipURLs, fmt.Sprintf("%s/%s/%s/zip/%s", codeloadBase, target.Owner, target.Repo, url.PathEscape(resolvedCommit)))
	}
	if resolvedRef != "" {
		zipURLs = append(zipURLs,
			fmt.Sprintf("%s/%s/%s/zip/refs/heads/%s", codeloadBase, target.Owner, target.Repo, url.PathEscape(resolvedRef)),
			fmt.Sprintf("%s/%s/%s/zip/refs/tags/%s", codeloadBase, target.Owner, target.Repo, url.PathEscape(resolvedRef)),
			fmt.Sprintf("%s/%s/%s/zip/%s", codeloadBase, target.Owner, target.Repo, url.PathEscape(resolvedRef)),
		)
	} else {
		zipURLs = append(zipURLs,
			fmt.Sprintf("%s/%s/%s/zip/refs/heads/main", codeloadBase, target.Owner, target.Repo),
			fmt.Sprintf("%s/%s/%s/zip/refs/heads/master", codeloadBase, target.Owner, target.Repo),
		)
	}

	var lastErr error
	for _, zURL := range zipURLs {
		data, status, reqErr := s.skillHTTPGet(ctx, zURL, "application/zip", skillMaxArchiveBytes)
		if reqErr != nil {
			lastErr = reqErr
			continue
		}
		if status == http.StatusOK && len(data) > 0 {
			if resolvedRef == "" {
				if strings.Contains(zURL, "/heads/master") {
					resolvedRef = "master"
				} else {
					resolvedRef = "main"
				}
			}
			return data, resolvedRef, resolvedCommit, nil
		}
		lastErr = fmt.Errorf("GitHub 下载返回 HTTP %d", status)
	}
	if lastErr == nil {
		lastErr = errors.New("无法从 GitHub 拉取仓库压缩包")
	}
	return nil, "", "", invalidSkillErr(fmt.Sprintf("GitHub 拉取失败（服务器出网受限时可本地下载 ZIP 上传）：%s", lastErr.Error()))
}

func (s *Service) PreviewGitHubSkill(ctx context.Context, rawURL string) (SkillImportPreview, error) {
	c, err := s.Config(ctx)
	if err != nil {
		return SkillImportPreview{}, err
	}
	if c.AppID == "" {
		return SkillImportPreview{}, invalidSkillErr("请先配置并保存机器人 AppID")
	}
	target, err := parseGitHubSkillURL(rawURL)
	if err != nil {
		return SkillImportPreview{}, err
	}
	zipBytes, ref, commit, err := s.fetchGitHubSkillArchive(ctx, target)
	if err != nil {
		return SkillImportPreview{}, err
	}
	bundles, err := parseSkillArchive(zipBytes, target.Subdir)
	if err != nil {
		return SkillImportPreview{}, err
	}
	return s.buildSkillImportPreview(ctx, c.AppID, "github", target.RawURL, target.Owner+"/"+target.Repo, ref, commit, bundles)
}

func (s *Service) PreviewZipSkill(ctx context.Context, filename string, zipBytes []byte) (SkillImportPreview, error) {
	c, err := s.Config(ctx)
	if err != nil {
		return SkillImportPreview{}, err
	}
	if c.AppID == "" {
		return SkillImportPreview{}, invalidSkillErr("请先配置并保存机器人 AppID")
	}
	bundles, err := parseSkillArchive(zipBytes, "")
	if err != nil {
		return SkillImportPreview{}, err
	}
	return s.buildSkillImportPreview(ctx, c.AppID, "zip", limitText(strings.TrimSpace(filename), 200), "", "", "", bundles)
}

func (s *Service) buildSkillImportPreview(ctx context.Context, appID, sourceType, sourceURL, sourceRepo, sourceRef, sourceCommit string, bundles []ParsedSkillBundle) (SkillImportPreview, error) {
	installedSlugs, err := s.listInstalledSkillSlugs(ctx, appID)
	if err != nil {
		return SkillImportPreview{}, err
	}
	token := globalSkillPreviews.put(cachedSkillPreview{
		AppID:        appID,
		SourceType:   sourceType,
		SourceURL:    sourceURL,
		SourceRepo:   sourceRepo,
		SourceRef:    sourceRef,
		SourceCommit: sourceCommit,
		Bundles:      bundles,
	})
	candidates := make([]SkillPreviewCandidate, 0, len(bundles))
	for _, b := range bundles {
		fileMeta := make([]SkillFile, 0, len(b.Files))
		for _, f := range b.Files {
			fileMeta = append(fileMeta, SkillFile{
				RelPath:       f.RelPath,
				Kind:          f.Kind,
				MediaType:     f.MediaType,
				PriorityRank:  f.PriorityRank,
				ChunkCount:    f.ChunkCount,
				ByteSize:      f.ByteSize,
				TokenEstimate: f.TokenEstimate,
				SHA256:        f.SHA256,
			})
		}
		candidates = append(candidates, SkillPreviewCandidate{
			Slug:                b.Slug,
			Name:                b.Name,
			Description:         b.Description,
			Subdir:              b.Subdir,
			RecommendedLoadMode: b.RecommendedLoadMode,
			TriggerKeywords:     b.TriggerKeywords,
			LiteDigest:          b.LiteDigest,
			TokenEstimate:       b.TokenEstimate,
			LiteTokenEstimate:   b.LiteTokenEstimate,
			TotalBytes:          b.TotalBytes,
			Files:               fileMeta,
			IgnoredFiles:        b.IgnoredFiles,
			SecurityWarnings:    b.SecurityWarnings,
			ContentSHA256:       b.ContentSHA256,
			AlreadyInstalled:    installedSlugs[b.Slug],
		})
	}
	return SkillImportPreview{
		PreviewToken: token,
		SourceType:   sourceType,
		SourceURL:    sourceURL,
		SourceRepo:   sourceRepo,
		SourceRef:    sourceRef,
		SourceCommit: sourceCommit,
		Candidates:   candidates,
	}, nil
}
