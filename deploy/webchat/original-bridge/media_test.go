package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestWebChatMediaRouting(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/keys":
			if r.Header.Get("Authorization") != "Bearer site-session" {
				t.Error("missing site session for key lookup")
			}
			if !strings.Contains(r.URL.Query().Get("search"), "55") {
				t.Error("wrong group key search")
			}
			w.Write([]byte(`{"data":{"items":[{"name":"WebChat Media (55)","status":"active","group_ids":[55],"key":"media-provider-key"}]}}`))
		case "/v1/images/generations":
			if r.Header.Get("Authorization") != "Bearer media-provider-key" {
				t.Error("image key mismatch")
			}
			w.Write([]byte(`{"data":[{"url":"https://example.test/sample.png"}]}`))
		case "/v1beta/models/nano-banana-pro:generateContent":
			if r.Header.Get("x-goog-api-key") != "media-provider-key" {
				t.Error("missing Gemini group key")
			}
			w.Write([]byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"U1VSMg=="}}]}}]}`))
		case "/v1/videos":
			if r.Header.Get("Authorization") != "Bearer media-provider-key" {
				t.Error("video key mismatch")
			}
			var req map[string]any
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			if req["model"] != "seedance-2.5-720p" || req["duration"] != float64(8) || req["image"] == nil {
				t.Errorf("video parameters lost: %v", req)
			}
			w.Write([]byte(`{"request_id":"sample-task","status":"pending"}`))
		case "/v1/videos/sample-task":
			if r.Header.Get("Authorization") != "Bearer media-provider-key" {
				t.Error("video status key mismatch")
			}
			w.Write([]byte(`{"status":"done"}`))
		case "/v1/videos/sample-task/content":
			if r.Header.Get("Authorization") != "Bearer media-provider-key" {
				t.Error("video content key mismatch")
			}
			w.Header().Set("Content-Type", "video/mp4")
			w.Write([]byte("mock video"))
		default:
			t.Errorf("unexpected upstream path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	origin, _ := url.Parse(upstream.URL)
	bridge := Bridge{
		sub2apiURL: upstream.URL,
		httpClient: upstream.Client(),
		v1Proxy:    httputil.NewSingleHostReverseProxy(origin),
		mediaToken: "internal-test-token",
		mediaKeys:  mediaKeyCache{keys: make(map[mediaKeyID]string)},
		catalog:    &ModelCatalog{loadedAt: time.Now(), groups: map[int64]*GroupCatalogEntry{55: {ID: 55, MediaModels: map[string]string{"gpt-image-2.5-flare": "image", "seedance-2.5-720p": "video", nanoBananaPro: mediaKind("gemini", nanoBananaPro, false)}}}},
		users:      map[string]UserRecord{"qa@example.test": {UserID: 1, BearerToken: "site-session", AllGroupIDs: []int64{55}}},
	}
	cases := []struct {
		method, path, body, token string
		status                    int
		result                    string
	}{
		{"GET", "models", "", "", 404, ""},
		{"GET", "videos/models", "", "internal-test-token", 200, "seedance-2.5-720p"},
		{"POST", "images/generations", `{"model":"unentitled"}`, "internal-test-token", 403, ""},
		{"POST", "images/generations", `{"model":"nano-banana-pro","prompt":"draw a leaf"}`, "internal-test-token", 200, `"b64_json":"U1VSMg=="`},
		{"POST", "images/generations", `{"model":"gpt-image-2.5-flare","prompt":"Example"}`, "internal-test-token", 200, "sample.png"},
		{"POST", "videos", `{"model":"seedance-2.5-720p","prompt":"Example","duration":8,"frame_images":[{"image_url":{"url":"data:image/png;base64,AA=="},"frame_type":"first_frame"}]}`, "internal-test-token", 503, "视频生成暂未开放"},
		{"GET", "videos/46~sample-task", "", "internal-test-token", 404, ""},
		{"GET", "videos/55~sample-task", "", "internal-test-token", 200, "completed"},
		{"GET", "videos/55~sample-task/content", "", "internal-test-token", 200, "mock video"},
	}
	for _, test := range cases {
		req := httptest.NewRequest(test.method, "/media/v1/"+test.path, strings.NewReader(test.body))
		req.Header.Set("Authorization", "Bearer "+test.token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-OpenWebUI-User-Email", "qa@example.test")
		rec := httptest.NewRecorder()
		u := bridge.users["qa@example.test"]
		u.Device = "synthetic"
		bridge.handleMedia(rec, req.WithContext(context.WithValue(req.Context(), authCtx{}, u)))
		if rec.Code != test.status || !strings.Contains(rec.Body.String(), test.result) {
			t.Errorf("%s %s: status %v body %s", test.method, test.path, rec.Code, rec.Body.String())
		}
	}
}
