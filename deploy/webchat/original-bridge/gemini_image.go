package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

func (b *Bridge) generateNanoBananaImage(w http.ResponseWriter, r *http.Request, key, prompt string) {
	body, err := json.Marshal(map[string]any{
		"contents":         []any{map[string]any{"role": "user", "parts": []any{map[string]string{"text": prompt}}}},
		"generationConfig": map[string]any{"responseModalities": []string{"TEXT", "IMAGE"}},
	})
	if err != nil {
		mediaError(w, http.StatusBadRequest, "无法读取生图提示词")
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, b.sub2apiURL+"/v1beta/models/"+nanoBananaPro+":generateContent", bytes.NewReader(body))
	if err != nil {
		mediaError(w, http.StatusInternalServerError, "无法构建 Gemini 生图请求")
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("x-goog-api-key", key)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		mediaError(w, http.StatusBadGateway, "Gemini 生图服务连接失败")
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(response.StatusCode)
		io.Copy(w, io.LimitReader(response.Body, 1<<20))
		return
	}
	var output struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData struct {
						MimeType string
						Data     string
					}
					Thought bool
				}
			}
		}
	}
	if json.NewDecoder(io.LimitReader(response.Body, 64<<20)).Decode(&output) == nil {
		for _, candidate := range output.Candidates {
			for _, part := range candidate.Content.Parts {
				image := part.InlineData
				if !part.Thought && strings.HasPrefix(image.MimeType, "image/") && image.Data != "" {
					writeMediaJSON(w, http.StatusOK, map[string]any{"created": time.Now().Unix(), "data": []map[string]string{{"b64_json": image.Data}}})
					return
				}
			}
		}
	}
	mediaError(w, http.StatusBadGateway, "Gemini 未返回可显示的图片")
}
