package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const mediaBodyLimit = 32 << 20

const nanoBananaPro = "nano-banana-pro"

var videoTaskID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,250}$`)

func mediaKind(platform, model string, openAIVideos bool) string {
	switch {
	case platform == "gemini" && model == nanoBananaPro:
		return "image"
	case (platform == "grok" || platform == "composite") && strings.HasPrefix(model, "grok-imagine-video"):
		if !strings.Contains(model, "*") {
			return "video"
		}
	case openAIVideos && platform == "openai" && strings.HasPrefix(model, "seedance-"):
		if !strings.Contains(model, "*") {
			return "video"
		}
	case (platform == "openai" || platform == "composite" || platform == "grok") &&
		(strings.HasPrefix(model, "gpt-image-") || strings.HasPrefix(model, "grok-imagine-image")):
		if !strings.Contains(model, "*") {
			return "image"
		}
	}
	return ""
}

type mediaRoute struct {
	kind  string
	group int64
	rate  float64
}

func (c *ModelCatalog) mediaRoutes(ctx context.Context, groupIDs []int64, rates map[int64]float64) map[string]mediaRoute {
	if !c.ensureFresh(ctx) {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	routes := make(map[string]mediaRoute)
	for _, groupID := range groupIDs {
		group := c.groups[groupID]
		if group == nil {
			continue
		}
		rate := group.effectiveRate(rates)
		for model, kind := range group.MediaModels {
			current, exists := routes[model]
			if !exists || rate < current.rate || (rate == current.rate && groupID < current.group) {
				routes[model] = mediaRoute{kind, groupID, rate}
			}
		}
	}
	return routes
}

type mediaKeyID struct{ user, group int64 }
type mediaKeyCache struct {
	sync.Mutex
	keys map[mediaKeyID]string
}

var authExpired = errors.New("media authorization expired")
var authDenied = errors.New("media authorization denied")

func mediaKeyError(w http.ResponseWriter, err error) {
	switch err {
	case errPanelLimit:
		http.Error(w, "rate limited", 429)
	case authExpired:
		http.Error(w, "media authorization expired", 401)
	case authDenied:
		http.Error(w, "media authorization denied", 403)
	default:
		http.Error(w, "media service unavailable", 503)
	}
}
func (b *Bridge) mediaKey(ctx context.Context, user UserRecord, group int64, create bool) (string, error) {
	b.mediaKeys.Lock()
	defer b.mediaKeys.Unlock()
	return b.findMediaKey(ctx, user, group, create, false)
}
func (b *Bridge) findMediaKey(ctx context.Context, user UserRecord, group int64, create, locked bool) (string, error) {
	name := fmt.Sprintf("WebChat Media (%d)", group)
	raw, status, err := b.sub2Request(ctx, http.MethodGet, "/api/v1/keys?page=1&page_size=100&search="+url.QueryEscape(name), user.BearerToken, nil)
	if status == 429 {
		return "", errPanelLimit
	}
	if status == 401 {
		return "", authExpired
	}
	if status == 403 {
		return "", authDenied
	}
	if err != nil || status != http.StatusOK {
		return "", errors.New("could not list media keys")
	}
	type keyRecord struct {
		Name   string  `json:"name"`
		Key    string  `json:"key"`
		Status string  `json:"status"`
		Groups []int64 `json:"group_ids"`
	}
	var existing struct {
		Data struct {
			Items []keyRecord `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &existing); err != nil {
		return "", err
	}
	for _, item := range existing.Data.Items {
		if item.Name == name && (item.Status != "active" || len(item.Groups) != 1 || item.Groups[0] != group || item.Key == "") {
			return "", authDenied
		}
		if item.Name == name && item.Status == "active" && len(item.Groups) == 1 && item.Groups[0] == group && item.Key != "" {

			return item.Key, nil
		}
	}
	if !create {
		return "", nil
	}
	if !locked {
		unlock, e := b.lockCreation(ctx, user.UserID)
		if e != nil {
			return "", e
		}
		defer unlock()
		verified, code := b.validate(ctx, user, true)
		switch code {
		case 401:
			return "", authExpired
		case 403:
			return "", authDenied
		case 429:
			return "", errPanelLimit
		case 200:
		default:
			return "", errors.New("authority unavailable")
		}
		if !slices.Contains(verified.AllGroupIDs, group) || group == 53 && !verified.Images {
			return "", authDenied
		}
		if user.rates != nil && !maps.Equal(user.rates, verified.rates) {
			return "", errors.New("group rates changed")
		}
		return b.findMediaKey(ctx, verified, group, true, true)
	}
	raw, status, err = b.sub2Request(ctx, http.MethodPost, "/api/v1/keys", user.BearerToken, map[string]any{"name": name, "group_ids": []int64{group}})
	if status == 429 {
		return "", errPanelLimit
	}
	if status == 403 {
		return "", authDenied
	}
	if err != nil || (status != http.StatusOK && status != http.StatusCreated) {
		return "", errors.New("could not create media key")
	}
	var created struct {
		Data keyRecord `json:"data"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || created.Data.Key == "" || created.Data.Name != name || created.Data.Status != "active" || len(created.Data.Groups) != 1 || created.Data.Groups[0] != group {
		return "", errors.New("invalid media key response")
	}

	return created.Data.Key, nil
}

func mediaModel(contentType string, raw []byte) string {
	kind, params, _ := mime.ParseMediaType(contentType)
	if kind != "multipart/form-data" {
		var data struct {
			Model string `json:"model"`
		}
		if json.Unmarshal(raw, &data) != nil {
			return ""
		}
		return data.Model
	}
	reader := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			return ""
		}
		if part.FormName() == "model" {
			value, err := io.ReadAll(io.LimitReader(part, 1025))
			if err != nil || len(value) > 1024 {
				return ""
			}
			return string(value)
		}
	}
}

func writeMediaJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func mediaError(w http.ResponseWriter, status int, message string) {
	writeMediaJSON(w, status, map[string]any{"error": map[string]string{"message": message}})
}

func (b *Bridge) handleMedia(w http.ResponseWriter, r *http.Request) {
	token := extractBearer(r)
	if b.mediaToken == "" || subtle.ConstantTimeCompare([]byte(token), []byte(b.mediaToken)) != 1 {
		http.NotFound(w, r)
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.Header.Get("X-OpenWebUI-User-Email")))
	user := current(r)
	found := user.Device != ""
	if email == "" || !found || user.UserID <= 0 {
		mediaError(w, http.StatusUnauthorized, "请从账户工作台重新进入聊天")
		return
	}
	routes := b.catalog.mediaRoutes(r.Context(), user.AllGroupIDs, user.rates)
	if routes == nil {
		mediaError(w, 503, "模型目录暂不可用")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/media")
	if r.Method == http.MethodGet && (path == "/v1/models" || path == "/v1/model/info" || path == "/v1/videos/models") {
		names := make([]string, 0, len(routes))
		for name := range routes {
			names = append(names, name)
		}
		sort.Strings(names)
		data := make([]map[string]any, 0, len(names))
		for _, name := range names {
			if path == "/v1/videos/models" && routes[name].kind != "video" {
				continue
			}
			if path == "/v1/models" || path == "/v1/videos/models" {
				data = append(data, map[string]any{"id": name, "object": "model"})
				continue
			}
			endpoint := "/v1/images/generations"
			if routes[name].kind == "video" {
				endpoint = "/v1/videos"
			}
			data = append(data, map[string]any{"model_name": name, "model_info": map[string]any{"mode": routes[name].kind + "_generation", "supported_endpoints": []string{endpoint}}})
		}
		// Open WebUI's OpenAI-model discovery needs a typed non-media entry even
		// when the account temporarily has no image models.
		if path == "/v1/models" {
			data = append(data, map[string]any{"id": "sub2api-chat", "object": "model"})
		} else if path == "/v1/model/info" {
			data = append(data, map[string]any{"model_name": "sub2api-chat", "model_info": map[string]any{"mode": "chat"}})
		}
		writeMediaJSON(w, http.StatusOK, map[string]any{"data": data})
		return
	}

	if r.Method == "POST" && (path == "/v1/images/edits/check" || path == "/v1/images/edits") {
		if !user.Images || b.catalog.mediaRoutes(r.Context(), []int64{53}, user.rates)["gpt-image-2"].group != 53 {
			http.Error(w, "editing unavailable", 403)
			return
		}
		check := path == "/v1/images/edits/check"
		k, e := b.mediaKey(r.Context(), user, 53, !check)
		if e != nil {
			mediaKeyError(w, e)
			return
		}
		if check {
			w.WriteHeader(204)
			return
		}
		r.Header.Del("X-OpenWebUI-User-Email")
		r.Header.Set("Authorization", "Bearer "+k)
		r.URL.Path = path
		r.URL.RawPath = ""
		b.v1Proxy.ServeHTTP(w, r)
		return
	}
	var group int64
	var geminiPrompt string
	videoCreate := r.Method == http.MethodPost && path == "/v1/videos"
	if videoCreate {
		mediaError(w, http.StatusServiceUnavailable, "视频生成暂未开放")
		return
	}
	videoStatus := false
	switch {
	case videoCreate || (r.Method == http.MethodPost && path == "/v1/images/generations"):
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mediaBodyLimit))
		if err != nil {
			mediaError(w, http.StatusBadRequest, "生成请求过大或无法读取")
			return
		}
		model := strings.TrimSpace(mediaModel(r.Header.Get("Content-Type"), raw))
		route := routes[model]
		if (videoCreate && route.kind != "video") || (!videoCreate && route.kind != "image") {
			mediaError(w, http.StatusForbidden, "当前账号没有此模型的生成分组")
			return
		}
		if videoCreate {
			raw, err = videoPayload(raw)
			if err != nil {
				mediaError(w, http.StatusBadRequest, "视频生成参数无效")
				return
			}
			r.Header.Set("Content-Type", "application/json")
		}
		group = route.group
		if model == nanoBananaPro && !videoCreate {
			var input struct {
				Prompt string `json:"prompt"`
				N      int    `json:"n"`
			}
			if json.Unmarshal(raw, &input) != nil || strings.TrimSpace(input.Prompt) == "" || input.N > 1 {
				mediaError(w, http.StatusBadRequest, "请输入提示词，每次生成一张图片")
				return
			}
			geminiPrompt = input.Prompt
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		r.ContentLength = int64(len(raw))
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/v1/videos/"):
		task, tail, _ := strings.Cut(strings.TrimPrefix(path, "/v1/videos/"), "/")
		groupText, id, ok := strings.Cut(task, "~")
		group, _ = strconv.ParseInt(groupText, 10, 64)
		allowed := false
		for _, allowedGroup := range user.AllGroupIDs {
			if allowedGroup == group {
				allowed = true
				break
			}
		}
		if !ok || !allowed || group <= 0 || !videoTaskID.MatchString(id) || (tail != "" && tail != "content") {
			http.NotFound(w, r)
			return
		}
		videoStatus = tail == ""
		path = "/v1/videos/" + id
		if tail != "" {
			path += "/" + tail
		}
	default:
		http.NotFound(w, r)
		return
	}
	key, err := b.mediaKey(r.Context(), user, group, true)
	if err != nil {
		mediaKeyError(w, err)
		return
	}
	r.Header.Set("Authorization", "Bearer "+key)
	if geminiPrompt != "" {
		b.generateNanoBananaImage(w, r, key, geminiPrompt)
		return
	}
	for _, name := range []string{"Email", "Name", "Id", "Role"} {
		r.Header.Del("X-OpenWebUI-User-" + name)
	}
	r.URL.Path = path
	r.URL.RawPath = ""
	r.Header.Del("Accept-Encoding")
	proxy := *b.v1Proxy
	if videoCreate || videoStatus {
		proxy.ModifyResponse = func(resp *http.Response) error {
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return nil
			}
			defer resp.Body.Close()
			var job map[string]json.RawMessage
			if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&job); err != nil {
				return err
			}
			if videoCreate {
				var id string
				for _, field := range []string{"id", "request_id", "task_id"} {
					if _ = json.Unmarshal(job[field], &id); videoTaskID.MatchString(id) {
						break
					}
				}
				if !videoTaskID.MatchString(id) {
					return errors.New("missing video task identifier")
				}
				job["id"], _ = json.Marshal(fmt.Sprintf("%d~%s", group, id))
			} else {
				var status string
				_ = json.Unmarshal(job["status"], &status)
				switch status {
				case "done", "succeeded":
					job["status"] = json.RawMessage(`"completed"`)
				case "error", "expired", "cancelled", "canceled":
					job["status"] = json.RawMessage(`"failed"`)
				}
			}
			payload, err := json.Marshal(job)
			if err != nil {
				return err
			}
			resp.Body = io.NopCloser(bytes.NewReader(payload))
			resp.ContentLength = int64(len(payload))
			resp.Header.Set("Content-Length", strconv.Itoa(len(payload)))
			return nil
		}
	}
	proxy.ServeHTTP(w, r)
}

// Translate the web interface's video connection payload to Grok JSON.
func videoPayload(raw []byte) ([]byte, error) {
	var request struct {
		Model    string `json:"model"`
		Prompt   string `json:"prompt"`
		Duration int    `json:"duration"`
		Size     string `json:"size"`
		Frames   []struct {
			Type  string `json:"frame_type"`
			Image struct {
				URL string `json:"url"`
			} `json:"image_url"`
		} `json:"frame_images"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	payload := map[string]any{"model": request.Model, "prompt": request.Prompt}
	if request.Duration > 0 {
		payload["duration"] = request.Duration
	}
	if strings.HasPrefix(request.Model, "grok-") && (request.Size == "480p" || request.Size == "720p") {
		payload["resolution"] = request.Size
	}
	if len(request.Frames) == 1 && request.Frames[0].Type == "first_frame" && request.Frames[0].Image.URL != "" {
		payload["image"] = map[string]string{"url": request.Frames[0].Image.URL}
	}
	return json.Marshal(payload)
}
