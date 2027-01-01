//go:build embed

package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	htmlpkg "html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const (
	// NonceHTMLPlaceholder is the placeholder for nonce in HTML script tags
	NonceHTMLPlaceholder = "__CSP_NONCE_VALUE__"
)

//go:embed all:dist
var frontendFS embed.FS

// PublicSettingsProvider is an interface to fetch public settings
type PublicSettingsProvider interface {
	GetPublicSettingsForInjection(ctx context.Context) (any, error)
}

type cachedSiteLogo struct {
	contentType string
	data        []byte
}

type PublicTransitPageSettingsProvider interface {
	PublicSettingsProvider
	GetPublicTransitRuntime(ctx context.Context) service.PublicTransitRuntime
}

// FrontendServer serves the embedded frontend with settings injection
type FrontendServer struct {
	distFS            fs.FS
	fileServer        http.Handler
	baseHTML          []byte
	portalPreloadTags []byte
	cache             *HTMLCache
	logos             sync.Map // map[string]*cachedSiteLogo
	settings          PublicSettingsProvider
	overrideDir       string // local file override directory
}

// NewFrontendServer creates a new frontend server with settings injection
func NewFrontendServer(settingsProvider PublicSettingsProvider) (*FrontendServer, error) {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		return nil, err
	}

	// Read base HTML once
	file, err := distFS.Open("index.html")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	baseHTML, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	cache := NewHTMLCache()
	cache.SetBaseHTML(baseHTML)

	return &FrontendServer{
		distFS:            distFS,
		fileServer:        http.FileServer(http.FS(distFS)),
		baseHTML:          baseHTML,
		portalPreloadTags: discoverPortalPreloadTags(distFS, baseHTML),
		cache:             cache,
		settings:          settingsProvider,
		overrideDir:       filepath.Join("data", "public"),
	}, nil
}

// InvalidateCache invalidates the HTML cache (call when settings change)
func (s *FrontendServer) InvalidateCache() {
	if s != nil && s.cache != nil {
		s.cache.Invalidate()
	}
}

// Middleware returns the Gin middleware handler
func (s *FrontendServer) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if serveWebChat(c, s.distFS, s.fileServer) {
			return
		}

		// Skip API routes
		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}

		if strings.TrimRight(path, "/") == service.PublicTransitPagePath {
			c.Header("Cache-Control", "no-store")
			if !s.publicTransitPageEnabled(c.Request.Context()) {
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
			// Do not expose the general SPA config or use its shared HTML cache.
			config := []byte(`{"public_transit_enabled":true,"public_transit_page_enabled":true}`)
			page := replaceNoncePlaceholder(s.injectSettings(config), middleware.GetNonceFromContext(c))
			c.Data(http.StatusOK, "text/html; charset=utf-8", page)
			c.Abort()
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		// This image is configured per deployment in data/public.
		if cleanPath == "qq-group-trial.png" {
			c.Header("Cache-Control", "no-cache")
			if !s.tryServeOverride(c, cleanPath) {
				c.AbortWithStatus(http.StatusNotFound)
			}
			return
		}

		// Serve deduplicated & immutable-cached binary site logo extracted from data:image/* settings.
		if strings.HasPrefix(cleanPath, "site-logo.") {
			if s.serveInlineSiteLogo(c, "/"+cleanPath) {
				return
			}
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		// For index.html, always serve with injected settings
		if cleanPath == "index.html" {
			s.serveIndexHTML(c)
			return
		}

		// Try local override first
		if s.tryServeOverride(c, cleanPath) {
			return
		}

		// Missing embedded files: return 404 + no-store for /assets/* so version
		// transitions never serve or cache index.html as a JS/CSS bundle.
		if !s.fileExists(cleanPath) {
			if isEmbeddedAssetPath(cleanPath) {
				serveMissingAsset(c)
				return
			}
			s.serveIndexHTML(c)
			return
		}

		// Serve static files normally (hashed assets get long-lived cache headers)
		applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
		s.fileServer.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}

func (s *FrontendServer) publicTransitPageEnabled(ctx context.Context) bool {
	if s == nil || s.settings == nil {
		return false
	}
	provider, ok := s.settings.(PublicTransitPageSettingsProvider)
	if !ok {
		return false
	}
	return provider.GetPublicTransitRuntime(ctx).PageEnabled
}

func (s *FrontendServer) fileExists(path string) bool {
	file, err := s.distFS.Open(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

// tryServeOverride checks if a local override file exists and serves it.
// Files in overrideDir take precedence over embedded files.
func (s *FrontendServer) tryServeOverride(c *gin.Context, cleanPath string) bool {
	if s.overrideDir == "" {
		return false
	}
	filePath := filepath.Join(s.overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	c.File(filePath)
	c.Abort()
	return true
}

func (s *FrontendServer) serveIndexHTML(c *gin.Context) {
	// Get nonce from context (generated by SecurityHeaders middleware)
	nonce := middleware.GetNonceFromContext(c)

	// Check cache first
	portalEntry := isPortalEntryPath(c.Request.URL.Path) && len(s.portalPreloadTags) > 0
	_, tenantRequest := service.SubsiteTenantFromContext(c.Request.Context())
	cached := s.cache.Get()
	if tenantRequest {
		cached = nil
	}
	if cached != nil {
		etag := portalAdjustedETag(cached.ETag, portalEntry)
		// A matching ETag is only enough for 304 when the response has no
		// per-request nonce. Otherwise the browser would reuse HTML carrying a
		// stale nonce that no longer matches the CSP header of this request.
		if nonce == "" {
			if match := c.GetHeader("If-None-Match"); match == etag {
				applyHTMLNoCacheHeaders(c.Writer.Header())
				c.Status(http.StatusNotModified)
				c.Abort()
				return
			}
		}

		htmlBytes := cached.Content
		if portalEntry {
			htmlBytes = injectPortalPreloadTags(htmlBytes, s.portalPreloadTags)
		}
		// Replace nonce placeholder with actual nonce before serving
		content := replaceNoncePlaceholder(htmlBytes, nonce)

		c.Header("ETag", etag)
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
		c.Abort()
		return
	}

	// Cache miss - fetch settings and render
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	settings, err := s.settings.GetPublicSettingsForInjection(ctx)
	if err != nil {
		// Fallback: serve without injection
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", s.baseHTML)
		c.Abort()
		return
	}

	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		// Fallback: serve without injection
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", s.baseHTML)
		c.Abort()
		return
	}

	slimSettingsJSON := s.externalizeInlineSiteLogo(settingsJSON)
	rendered := s.injectSettings(slimSettingsJSON)
	if !tenantRequest {
		s.cache.Set(rendered, slimSettingsJSON)
	}

	htmlBytes := rendered
	if portalEntry {
		htmlBytes = injectPortalPreloadTags(htmlBytes, s.portalPreloadTags)
	}
	// Replace nonce placeholder with actual nonce before serving
	content := replaceNoncePlaceholder(htmlBytes, nonce)

	if !tenantRequest {
		cached = s.cache.Get()
	}
	if cached != nil {
		c.Header("ETag", portalAdjustedETag(cached.ETag, portalEntry))
	}
	applyHTMLNoCacheHeaders(c.Writer.Header())
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func (s *FrontendServer) injectSettings(settingsJSON []byte) []byte {
	// Create the script tag to inject with nonce placeholder
	// The placeholder will be replaced with actual nonce at request time
	script := []byte(`<script nonce="` + NonceHTMLPlaceholder + `">window.__APP_CONFIG__=` + string(settingsJSON) + `;</script>`)

	// Inject before </head>
	headClose := []byte("</head>")
	result := bytes.Replace(s.baseHTML, headClose, append(script, headClose...), 1)

	// Apply custom branding before the browser paints the static defaults.
	result = injectSiteTitle(result, settingsJSON)
	result = injectSiteFavicon(result, settingsJSON)

	return result
}

// injectSiteFavicon replaces the static favicon with a configured, browser-safe image URL.
func injectSiteFavicon(html, settingsJSON []byte) []byte {
	var cfg struct {
		SiteLogo string `json:"site_logo"`
	}
	if err := json.Unmarshal(settingsJSON, &cfg); err != nil {
		return html
	}

	logoURL := safeImageURL(cfg.SiteLogo)
	if logoURL == "" {
		return html
	}

	linkStart := bytes.Index(html, []byte(`<link rel="icon"`))
	if linkStart == -1 {
		return html
	}
	linkEndOffset := bytes.IndexByte(html[linkStart:], '>')
	if linkEndOffset == -1 {
		return html
	}
	linkEnd := linkStart + linkEndOffset + 1
	replacement := []byte(`<link rel="icon" href="` + htmlpkg.EscapeString(logoURL) + `" />`)

	var buf bytes.Buffer
	buf.Write(html[:linkStart])
	buf.Write(replacement)
	buf.Write(html[linkEnd:])
	return buf.Bytes()
}

func safeImageURL(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return trimmed
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
		return trimmed
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	return trimmed
}

// injectSiteTitle replaces the static <title> in HTML with the configured site name.
// This ensures the browser tab shows the correct title before JS executes.
func injectSiteTitle(html, settingsJSON []byte) []byte {
	var cfg struct {
		SiteName string `json:"site_name"`
	}
	if err := json.Unmarshal(settingsJSON, &cfg); err != nil || cfg.SiteName == "" {
		return html
	}

	// Find and replace the existing <title>...</title>
	titleStart := bytes.Index(html, []byte("<title>"))
	titleEnd := bytes.Index(html, []byte("</title>"))
	if titleStart == -1 || titleEnd == -1 || titleEnd <= titleStart {
		return html
	}

	newTitle := []byte("<title>" + htmlpkg.EscapeString(cfg.SiteName) + " - AI API Gateway</title>")
	var buf bytes.Buffer
	buf.Write(html[:titleStart])
	buf.Write(newTitle)
	buf.Write(html[titleEnd+len("</title>"):])
	return buf.Bytes()
}

// replaceNoncePlaceholder replaces the nonce placeholder with actual nonce value
func replaceNoncePlaceholder(html []byte, nonce string) []byte {
	return bytes.ReplaceAll(html, []byte(NonceHTMLPlaceholder), []byte(nonce))
}

func isPortalEntryPath(requestPath string) bool {
	return requestPath == "/" || requestPath == "/home" || requestPath == "/login"
}

func portalAdjustedETag(etag string, portalEntry bool) string {
	if !portalEntry || etag == "" || !strings.HasSuffix(etag, `"`) {
		return etag
	}
	return strings.TrimSuffix(etag, `"`) + `-p"`
}

func discoverPortalPreloadTags(distFS fs.FS, baseHTML []byte) []byte {
	entries, err := fs.ReadDir(distFS, "assets")
	if err != nil {
		return nil
	}
	prefixes := []string{
		"HaloFluxPortalView-",
		"core-",
		"siwc-",
	}
	var jsFiles []string
	var cssFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		matched := false
		for _, pfx := range prefixes {
			if strings.HasPrefix(name, pfx) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		assetHref := "/assets/" + name
		if bytes.Contains(baseHTML, []byte(assetHref)) {
			continue
		}
		if strings.HasSuffix(name, ".js") {
			jsFiles = append(jsFiles, assetHref)
		} else if strings.HasSuffix(name, ".css") {
			cssFiles = append(cssFiles, assetHref)
		}
	}
	sort.Strings(jsFiles)
	sort.Strings(cssFiles)
	var buf bytes.Buffer
	for _, href := range cssFiles {
		buf.WriteString(`<link rel="stylesheet" crossorigin href="`)
		buf.WriteString(htmlpkg.EscapeString(href))
		buf.WriteString(`">`)
	}
	for _, href := range jsFiles {
		buf.WriteString(`<link rel="modulepreload" crossorigin href="`)
		buf.WriteString(htmlpkg.EscapeString(href))
		buf.WriteString(`">`)
	}
	return buf.Bytes()
}

func injectPortalPreloadTags(html, preloadTags []byte) []byte {
	if len(preloadTags) == 0 {
		return html
	}
	marker := []byte(`<script nonce="` + NonceHTMLPlaceholder + `">window.__APP_CONFIG__=`)
	idx := bytes.Index(html, marker)
	if idx == -1 {
		idx = bytes.Index(html, []byte("</head>"))
	}
	if idx == -1 {
		return html
	}
	var buf bytes.Buffer
	buf.Write(html[:idx])
	buf.Write(preloadTags)
	buf.Write(html[idx:])
	return buf.Bytes()
}

func rasterMimeAndExt(subtype string) (string, string, bool) {
	switch strings.ToLower(strings.TrimSpace(subtype)) {
	case "png":
		return "image/png", ".png", true
	case "jpeg", "jpg":
		return "image/jpeg", ".jpg", true
	case "webp":
		return "image/webp", ".webp", true
	case "gif":
		return "image/gif", ".gif", true
	case "x-icon", "vnd.microsoft.icon":
		return "image/x-icon", ".ico", true
	default:
		return "", "", false
	}
}

// externalizeInlineSiteLogo extracts large base64 raster data:image/* site_logo strings
// into a content-hashed /site-logo.<hash>.<ext> endpoint so index.html does not inline
// two copies of a multi-kilobyte base64 blob on every uncached page load.
func (s *FrontendServer) externalizeInlineSiteLogo(settingsJSON []byte) []byte {
	if !bytes.Contains(settingsJSON, []byte("data:image/")) {
		return settingsJSON
	}
	var raw map[string]any
	if err := json.Unmarshal(settingsJSON, &raw); err != nil {
		return settingsJSON
	}
	logoVal, ok := raw["site_logo"].(string)
	if !ok || len(logoVal) <= 256 {
		return settingsJSON
	}
	trimmed := strings.TrimSpace(logoVal)
	if !strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
		return settingsJSON
	}
	commaIdx := strings.IndexByte(trimmed, ',')
	if commaIdx == -1 {
		return settingsJSON
	}
	meta := trimmed[len("data:image/"):commaIdx]
	semiIdx := strings.IndexByte(meta, ';')
	if semiIdx == -1 || !strings.Contains(strings.ToLower(meta[semiIdx+1:]), "base64") {
		return settingsJSON
	}
	mimeType, ext, allowed := rasterMimeAndExt(meta[:semiIdx])
	if !allowed {
		return settingsJSON
	}
	b64Payload := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, trimmed[commaIdx+1:])
	decoded, err := base64.StdEncoding.DecodeString(b64Payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(b64Payload)
		if err != nil || len(decoded) == 0 {
			return settingsJSON
		}
	}
	if len(decoded) == 0 {
		return settingsJSON
	}
	sum := sha256.Sum256(decoded)
	assetPath := "/site-logo." + hex.EncodeToString(sum[:8]) + ext
	s.logos.Store(assetPath, &cachedSiteLogo{
		contentType: mimeType,
		data:        decoded,
	})
	raw["site_logo"] = assetPath
	rewritten, err := json.Marshal(raw)
	if err != nil {
		return settingsJSON
	}
	return rewritten
}

func (s *FrontendServer) serveInlineSiteLogo(c *gin.Context, assetPath string) bool {
	val, ok := s.logos.Load(assetPath)
	if !ok && s.settings != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		settings, err := s.settings.GetPublicSettingsForInjection(ctx)
		cancel()
		if err == nil {
			if settingsJSON, mErr := json.Marshal(settings); mErr == nil {
				_ = s.externalizeInlineSiteLogo(settingsJSON)
				val, ok = s.logos.Load(assetPath)
			}
		}
	}
	if !ok {
		return false
	}
	logo := val.(*cachedSiteLogo)
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, logo.contentType, logo.data)
	c.Abort()
	return true
}

// ServeEmbeddedFrontend returns a middleware for serving embedded frontend
// This is the legacy function for backward compatibility when no settings provider is available
func ServeEmbeddedFrontend() gin.HandlerFunc {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		panic("failed to get dist subdirectory: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(distFS))
	overrideDir := filepath.Join("data", "public")

	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if serveWebChat(c, distFS, fileServer) {
			return
		}
		if strings.TrimRight(path, "/") == service.PublicTransitPagePath {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if cleanPath != "index.html" {
			if tryServeOverrideFile(c, overrideDir, cleanPath) {
				return
			}
		}

		if file, err := distFS.Open(cleanPath); err == nil {
			_ = file.Close()
			applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
			fileServer.ServeHTTP(c.Writer, c.Request)
			c.Abort()
			return
		}

		if cleanPath != "index.html" && isEmbeddedAssetPath(cleanPath) {
			serveMissingAsset(c)
			return
		}
		serveIndexHTML(c, distFS)
	}
}

func serveMissingAsset(c *gin.Context) {
	c.Header("Cache-Control", missingAssetCacheControl)
	c.String(http.StatusNotFound, "asset not found")
	c.Abort()
}

// tryServeOverrideFile is a standalone version of tryServeOverride for legacy usage.
func tryServeOverrideFile(c *gin.Context, overrideDir, cleanPath string) bool {
	if overrideDir == "" {
		return false
	}
	filePath := filepath.Join(overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	c.File(filePath)
	c.Abort()
	return true
}

func shouldBypassEmbeddedFrontend(path string) bool {
	trimmed := strings.TrimSpace(path)
	return strings.HasPrefix(trimmed, "/api/") ||
		trimmed == "/.well-known/oauth-protected-resource" ||
		trimmed == "/.well-known/oauth-protected-resource/api/v1/mcp" ||
		trimmed == "/.well-known/oauth-authorization-server" ||
		trimmed == service.PublicTransitWellKnownPath ||
		strings.HasPrefix(trimmed, "/v1/") ||
		strings.HasPrefix(trimmed, service.CustomAPIPath) ||
		strings.HasPrefix(trimmed, "/v1beta/") ||
		strings.HasPrefix(trimmed, "/backend-api/") ||
		strings.HasPrefix(trimmed, "/antigravity/") ||
		strings.HasPrefix(trimmed, "/setup/") ||
		trimmed == "/health" ||
		trimmed == "/models" ||
		strings.HasPrefix(trimmed, "/models/") ||
		trimmed == "/responses" ||
		strings.HasPrefix(trimmed, "/responses/") ||
		trimmed == "/chat/completions" ||
		trimmed == "/embeddings" ||
		trimmed == "/messages/count_tokens" ||
		trimmed == "/alpha/search" ||
		trimmed == "/web_search" ||
		trimmed == "/x_search" ||
		trimmed == "/tts" ||
		trimmed == "/stt" ||
		trimmed == "/realtime" ||
		trimmed == "/custom-voices" ||
		strings.HasPrefix(trimmed, "/custom-voices/") ||
		trimmed == "/contents/generations/tasks" ||
		strings.HasPrefix(trimmed, "/contents/generations/tasks/") ||
		trimmed == "/v3/contents/generations/tasks" ||
		strings.HasPrefix(trimmed, "/v3/contents/generations/tasks/") ||
		strings.HasPrefix(trimmed, "/images/") ||
		trimmed == "/videos" ||
		strings.HasPrefix(trimmed, "/videos/")
}

func serveIndexHTML(c *gin.Context, fsys fs.FS) {
	file, err := fsys.Open("index.html")
	if err != nil {
		c.String(http.StatusNotFound, "Frontend not found")
		c.Abort()
		return
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to read index.html")
		c.Abort()
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func HasEmbeddedFrontend() bool {
	_, err := frontendFS.ReadFile("dist/index.html")
	return err == nil
}
