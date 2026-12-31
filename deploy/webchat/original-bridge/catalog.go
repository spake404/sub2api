package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
)

type ModelGroupOption struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Platform       string  `json:"platform"`
	RateMultiplier float64 `json:"rate_multiplier"`
}

type GroupCatalogEntry struct {
	ID             int64
	Name           string
	Platform       string
	RateMultiplier float64
	Models         []string
	ModelSet       map[string]bool
	MediaModels    map[string]string
}

type ModelCatalog struct {
	db       *sql.DB
	mu       sync.RWMutex
	groups   map[int64]*GroupCatalogEntry
	loadedAt time.Time
}

func isNonChatOrRetiredModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" || strings.Contains(m, "*") {
		return true
	}
	// Pure video & image generation models are not text chat models for /v1/chat/completions
	nonChatPrefixes := []string{
		"seedance-", "wan3", "wan2", "vidu-", "muse-video", "muse-podcast",
		"minimax-h3", "omni-v2v", "omni-fast", "gemini-omni-",
		"grok-imagine-video", "grok-imagine-image", "gpt-image-", "dall-e-",
		"flux-", "midjourney", "ideogram", "nano-banana",
	}
	for _, p := range nonChatPrefixes {
		if strings.HasPrefix(m, p) {
			return true
		}
	}
	// Retired legacy prefill IDs
	if strings.HasPrefix(m, "claude-3-") ||
		strings.HasSuffix(m, "-20250514") ||
		strings.HasSuffix(m, "-20250805") {
		return true
	}
	return false
}

func newModelCatalog() *ModelCatalog {
	host := strings.TrimSpace(os.Getenv("DATABASE_HOST"))
	if host == "" {
		return &ModelCatalog{groups: map[int64]*GroupCatalogEntry{}}
	}
	port := envOr("DATABASE_PORT", "5432")
	user := envOr("DATABASE_USER", "postgres")
	pass := os.Getenv("DATABASE_PASSWORD")
	dbname := envOr("DATABASE_DBNAME", "sub2api")
	sslmode := envOr("DATABASE_SSLMODE", "disable")
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s connect_timeout=5",
		host, port, user, pass, dbname, sslmode)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Printf("webchat-bridge: open db failed: %v", err)
		return &ModelCatalog{groups: map[int64]*GroupCatalogEntry{}}
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	c := &ModelCatalog{db: db, groups: map[int64]*GroupCatalogEntry{}}
	c.refresh(context.Background())
	return c
}

func (c *ModelCatalog) refresh(ctx context.Context) {
	if c.db == nil {
		return
	}
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	rows, err := c.db.QueryContext(qctx, `
		SELECT g.id, g.name, g.platform, COALESCE(g.rate_multiplier, 1.0),
		       COALESCE(g.model_allowlist::text, ''),
		       COALESCE(ag.allowed_models::text, ''),
		       COALESCE(a.credentials->'model_mapping', '{}'::jsonb)::text,
		       COALESCE(a.extra->'model_rate_limits', '{}'::jsonb)::text,
               g.allow_image_generation,
               COALESCE((a.credentials->'openai_capabilities') ? 'videos', false)
		FROM groups g
		JOIN account_groups ag ON ag.group_id = g.id
		JOIN accounts a ON a.id = ag.account_id
		WHERE g.status = 'active'
		  AND g.deleted_at IS NULL
		  AND a.status = 'active'
		  AND a.schedulable = true
		  AND a.deleted_at IS NULL
		  AND (a.temp_unschedulable_until IS NULL OR a.temp_unschedulable_until <= NOW())
		  AND (a.overload_until IS NULL OR a.overload_until <= NOW())
		  AND (a.expires_at IS NULL OR a.expires_at > NOW())
	`)
	if err != nil {
		log.Printf("webchat-bridge: catalog query failed: %v", err)
		return
	}
	defer rows.Close()

	next := map[int64]*GroupCatalogEntry{}
	allowlists := map[int64][]string{}
	allowEnabled := map[int64]bool{}

	for rows.Next() {
		var id int64
		var name, platform, allowJSON, agAllowJSON, mappingJSON, rateLimitsJSON string
		var rate float64
		var mediaEnabled, openAIVideos bool
		if err := rows.Scan(&id, &name, &platform, &rate, &allowJSON, &agAllowJSON, &mappingJSON, &rateLimitsJSON, &mediaEnabled, &openAIVideos); err != nil {
			return
		}
		entry, ok := next[id]
		if !ok {
			entry = &GroupCatalogEntry{
				ID:             id,
				Name:           name,
				Platform:       strings.ToLower(strings.TrimSpace(platform)),
				RateMultiplier: rate,
				ModelSet:       map[string]bool{},
				MediaModels:    map[string]string{},
			}
			next[id] = entry
			if allowJSON != "" {
				var al struct {
					Enabled bool     `json:"enabled"`
					Models  []string `json:"models"`
				}
				if json.Unmarshal([]byte(allowJSON), &al) == nil && al.Enabled {
					allowEnabled[id] = true
					allowlists[id] = al.Models
				}
			}
		}

		// Parse per-account model 404 blacklists recorded by Sub2API runtime
		deadModels := map[string]bool{}
		if rateLimitsJSON != "" {
			var rl map[string]struct {
				Reason string `json:"reason"`
			}
			if json.Unmarshal([]byte(rateLimitsJSON), &rl) == nil {
				for m, info := range rl {
					if strings.Contains(info.Reason, "404") || strings.Contains(info.Reason, "model_not_found") {
						deadModels[strings.TrimSpace(m)] = true
					}
				}
			}
		}

		var agAllowed map[string]bool
		if agAllowJSON != "" && agAllowJSON != "null" && agAllowJSON != "[]" {
			var list []string
			if json.Unmarshal([]byte(agAllowJSON), &list) == nil && len(list) > 0 {
				agAllowed = map[string]bool{}
				for _, item := range list {
					agAllowed[strings.TrimSpace(item)] = true
				}
			}
		}

		var mapping map[string]any
		if json.Unmarshal([]byte(mappingJSON), &mapping) == nil {
			for k := range mapping {
				m := strings.TrimSpace(k)
				if deadModels[m] {
					continue
				}
				if agAllowed != nil && !agAllowed[m] {
					continue
				}
				if kind := mediaKind(entry.Platform, m, openAIVideos); mediaEnabled && kind != "" {
					entry.MediaModels[m] = kind
				}
				if !isNonChatOrRetiredModel(m) {
					entry.ModelSet[m] = true
				}
			}
		}
	}

	if rows.Err() != nil {
		return
	}
	for id, entry := range next {
		if allowEnabled[id] {
			allowed := map[string]bool{}
			for _, m := range allowlists[id] {
				allowed[strings.TrimSpace(m)] = true
			}
			for m := range entry.MediaModels {
				if !allowed[m] {
					delete(entry.MediaModels, m)
				}
			}
			for m := range entry.ModelSet {
				if !allowed[m] {
					delete(entry.ModelSet, m)
				}
			}
		}
		models := make([]string, 0, len(entry.ModelSet))
		for m := range entry.ModelSet {
			models = append(models, m)
		}
		sort.Strings(models)
		entry.Models = models
	}

	c.mu.Lock()
	c.groups = next
	c.loadedAt = time.Now()
	c.mu.Unlock()
}

func (c *ModelCatalog) ensureFresh(ctx context.Context) bool {
	c.mu.RLock()
	stale := time.Since(c.loadedAt) > 20*time.Second
	c.mu.RUnlock()
	if stale {
		c.refresh(ctx)
		c.mu.RLock()
		defer c.mu.RUnlock()
		return time.Since(c.loadedAt) <= 20*time.Second
	}
	return true
}

func (g *GroupCatalogEntry) effectiveRate(rates map[int64]float64) float64 {
	if rate, ok := rates[g.ID]; ok && rate >= 0 {
		return rate
	}
	return g.RateMultiplier
}

func (c *ModelCatalog) Group(ctx context.Context, id int64) (*GroupCatalogEntry, bool) {
	c.ensureFresh(ctx)
	c.mu.RLock()
	defer c.mu.RUnlock()
	g, ok := c.groups[id]
	return g, ok
}

func (c *ModelCatalog) ModelsForGroups(ctx context.Context, groupIDs []int64) []string {
	c.ensureFresh(ctx)
	c.mu.RLock()
	defer c.mu.RUnlock()
	seen := map[string]bool{}
	var out []string
	for _, gid := range groupIDs {
		g, ok := c.groups[gid]
		if !ok || len(g.Models) == 0 {
			continue
		}
		for _, m := range g.Models {
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (c *ModelCatalog) ModelGroupsMap(ctx context.Context, groupIDs []int64, userRates map[int64]float64) map[string][]ModelGroupOption {
	if !c.ensureFresh(ctx) {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := map[string][]ModelGroupOption{}
	seenGroup := map[int64]bool{}
	for _, gid := range groupIDs {
		if seenGroup[gid] {
			continue
		}
		seenGroup[gid] = true
		g, ok := c.groups[gid]
		if !ok || len(g.Models) == 0 {
			continue
		}
		opt := ModelGroupOption{
			ID:             g.ID,
			Name:           g.Name,
			Platform:       g.Platform,
			RateMultiplier: g.effectiveRate(userRates),
		}
		for _, m := range g.Models {
			out[m] = append(out[m], opt)
		}
	}
	for m := range out {
		sort.Slice(out[m], func(i, j int) bool {
			if out[m][i].RateMultiplier != out[m][j].RateMultiplier {
				return out[m][i].RateMultiplier < out[m][j].RateMultiplier
			}
			return out[m][i].ID < out[m][j].ID
		})
	}
	return out
}

func (c *ModelCatalog) ResolvePlatform(ctx context.Context, selectedGroupID int64, allGroupIDs []int64, model string) string {
	c.ensureFresh(ctx)
	c.mu.RLock()
	defer c.mu.RUnlock()
	if selectedGroupID > 0 {
		if g, ok := c.groups[selectedGroupID]; ok && g.ModelSet[model] {
			return g.Platform
		}
	}
	var best *GroupCatalogEntry
	for _, gid := range allGroupIDs {
		g, ok := c.groups[gid]
		if !ok || !g.ModelSet[model] {
			continue
		}
		if best == nil || g.RateMultiplier < best.RateMultiplier {
			best = g
		}
	}
	if best != nil {
		return best.Platform
	}
	low := strings.ToLower(model)
	if strings.HasPrefix(low, "claude-") {
		return "anthropic"
	}
	if strings.HasPrefix(low, "gemini-") {
		return "gemini"
	}
	return "openai"
}
func (c *ModelCatalog) AllowedModelSet(ctx context.Context, groupIDs []int64) map[string]bool {
	c.ensureFresh(ctx)
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := map[string]bool{}
	if len(groupIDs) > 0 {
		for _, gid := range groupIDs {
			if g, ok := c.groups[gid]; ok {
				for _, m := range g.Models {
					out[m] = true
				}
			}
		}
		return out
	}
	for _, g := range c.groups {
		for _, m := range g.Models {
			out[m] = true
		}
	}
	return out
}
