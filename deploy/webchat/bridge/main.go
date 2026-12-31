package main

import (
	"bytes"
	"crypto/subtle"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

const model = "gpt-image-2"

type bridge struct {
	token, media string
	client       *http.Client
}

func validForm(r *http.Request) bool {
	reader, err := r.MultipartReader()
	if err != nil {
		return false
	}
	seen := map[string]bool{}
	count := 0
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return false
		}
		field := part.FormName()
		if field == "image" || field == "image[]" {
			count++
			if count > 4 || part.FileName() == "" {
				return false
			}
			head, err := io.ReadAll(io.LimitReader(part, 512))
			if err != nil || len(head) < 16 || !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, http.DetectContentType(head)) {
				return false
			}
			continue
		}
		if seen[field] || part.FileName() != "" {
			return false
		}
		seen[field] = true
		raw, err := io.ReadAll(io.LimitReader(part, 65537))
		if err != nil || len(raw) > 65536 {
			return false
		}
		v := string(raw)
		switch field {
		case "model":
			if v != model {
				return false
			}
		case "prompt":
			if strings.TrimSpace(v) == "" {
				return false
			}
		case "n":
			if v != "1" {
				return false
			}
		case "size":
			if !slices.Contains([]string{"auto", "1024x1024", "1024x1536", "1536x1024"}, v) {
				return false
			}
		default:
			return false
		}
	}
	return count > 0 && seen["model"] && seen["prompt"] && seen["n"]
}
func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	check := r.URL.Path == "/media/v1/images/edits/check"
	if r.Method != "POST" || (!check && r.URL.Path != "/media/v1/images/edits") || b.token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+b.token)) != 1 {
		http.NotFound(w, r)
		return
	}
	var raw []byte
	if !check {
		var err error
		raw, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if err != nil || !validForm(r) {
			http.Error(w, "图片编辑参数无效", 400)
			return
		}
	}
	device := r.Header.Get("X-Webchat-Device")
	email := r.Header.Get("X-OpenWebUI-User-Email")
	if device == "" || email == "" {
		http.Error(w, "device authorization required", 401)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "POST", b.media+r.URL.Path, bytes.NewReader(raw))
	if err != nil {
		http.Error(w, "service unavailable", 503)
		return
	}
	req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	req.Header.Set("Authorization", "Bearer "+b.token)
	req.Header.Set("X-Webchat-Device", device)
	req.Header.Set("X-OpenWebUI-User-Email", email)
	res, err := b.client.Do(req)
	if err != nil {
		http.Error(w, "图片编辑未确认，请先核对用量", 502)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(res.StatusCode)
	io.Copy(w, io.LimitReader(res.Body, 48<<20))
}
func main() {
	b := &bridge{token: os.Getenv("WEBCHAT_MEDIA_TOKEN"), media: "http://sub2api-webchat-bridge:3081", client: &http.Client{Timeout: 300 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if b.token == "" {
		log.Fatal("缺少媒体授权")
	}
	s := http.Server{Addr: ":3082", Handler: b, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second}
	log.Fatal(s.ListenAndServe())
}
