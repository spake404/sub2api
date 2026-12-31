package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type openAIMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type openAIChatRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	Stream      bool            `json:"stream"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature *float64        `json:"temperature,omitempty"`
	TopP        *float64        `json:"top_p,omitempty"`
}

func extractTextContent(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				if t, _ := m["type"].(string); t == "text" {
					if txt, _ := m["text"].(string); txt != "" {
						parts = append(parts, txt)
					}
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

func parseDataURI(raw string) (string, string, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "data:") {
		return "", "", false
	}
	rest := strings.TrimPrefix(raw, "data:")
	commaIdx := strings.Index(rest, ",")
	if commaIdx < 0 {
		return "", "", false
	}
	meta := rest[:commaIdx]
	data := strings.TrimSpace(rest[commaIdx+1:])
	if data == "" || !strings.Contains(strings.ToLower(meta), ";base64") {
		return "", "", false
	}
	mimeType := strings.TrimSpace(strings.Split(meta, ";")[0])
	mimeType = strings.ToLower(mimeType)
	if mimeType == "image/jpg" {
		mimeType = "image/jpeg"
	}
	if mimeType == "" {
		return "", "", false
	}
	return mimeType, data, true
}

func extractImageURLFromPart(m map[string]any) string {
	switch v := m["image_url"].(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		if u, ok := v["url"].(string); ok {
			return strings.TrimSpace(u)
		}
	}
	return ""
}

func extractFileDataFromPart(m map[string]any) string {
	if fd, ok := m["file_data"].(string); ok && strings.TrimSpace(fd) != "" {
		return strings.TrimSpace(fd)
	}
	if f, ok := m["file"].(map[string]any); ok {
		if fd, ok := f["file_data"].(string); ok && strings.TrimSpace(fd) != "" {
			return strings.TrimSpace(fd)
		}
	}
	return ""
}

func extractAnthropicContentBlocks(content any) []map[string]any {
	switch v := content.(type) {
	case string:
		if v != "" {
			return []map[string]any{{"type": "text", "text": v}}
		}
	case []any:
		var blocks []map[string]any
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			partType, _ := m["type"].(string)
			switch partType {
			case "text", "input_text":
				if txt, _ := m["text"].(string); txt != "" {
					blocks = append(blocks, map[string]any{"type": "text", "text": txt})
				}
			case "image_url", "input_image":
				url := extractImageURLFromPart(m)
				if mimeType, b64, ok := parseDataURI(url); ok {
					if strings.HasPrefix(mimeType, "image/") {
						blocks = append(blocks, map[string]any{
							"type": "image",
							"source": map[string]any{
								"type":       "base64",
								"media_type": mimeType,
								"data":       b64,
							},
						})
					} else if mimeType == "application/pdf" {
						blocks = append(blocks, map[string]any{
							"type": "document",
							"source": map[string]any{
								"type":       "base64",
								"media_type": mimeType,
								"data":       b64,
							},
						})
					}
				} else if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
					blocks = append(blocks, map[string]any{
						"type":   "image",
						"source": map[string]any{"type": "url", "url": url},
					})
				}
			case "file", "input_file":
				if mimeType, b64, ok := parseDataURI(extractFileDataFromPart(m)); ok {
					blockType := ""
					if mimeType == "application/pdf" {
						blockType = "document"
					} else if strings.HasPrefix(mimeType, "image/") {
						blockType = "image"
					}
					if blockType != "" {
						blocks = append(blocks, map[string]any{
							"type": blockType,
							"source": map[string]any{
								"type":       "base64",
								"media_type": mimeType,
								"data":       b64,
							},
						})
					}
				}
			}
		}
		return blocks
	}
	return nil
}

func extractGeminiParts(content any) []map[string]any {
	switch v := content.(type) {
	case string:
		if v != "" {
			return []map[string]any{{"text": v}}
		}
	case []any:
		var parts []map[string]any
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			partType, _ := m["type"].(string)
			switch partType {
			case "text", "input_text":
				if txt, _ := m["text"].(string); txt != "" {
					parts = append(parts, map[string]any{"text": txt})
				}
			case "image_url", "input_image":
				url := extractImageURLFromPart(m)
				if mimeType, b64, ok := parseDataURI(url); ok {
					parts = append(parts, map[string]any{
						"inlineData": map[string]any{
							"mimeType": mimeType,
							"data":     b64,
						},
					})
				} else if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
					parts = append(parts, map[string]any{
						"fileData": map[string]any{"fileUri": url},
					})
				}
			case "file", "input_file":
				if mimeType, b64, ok := parseDataURI(extractFileDataFromPart(m)); ok {
					parts = append(parts, map[string]any{
						"inlineData": map[string]any{
							"mimeType": mimeType,
							"data":     b64,
						},
					})
				}
			}
		}
		return parts
	}
	return nil
}

func writeOpenAIChunk(w http.ResponseWriter, flusher http.Flusher, id, model string, delta map[string]any, finishReason any) {
	chunk := map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]any{{
			"index":         0,
			"delta":         delta,
			"finish_reason": finishReason,
		}},
	}
	raw, _ := json.Marshal(chunk)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
	if flusher != nil {
		flusher.Flush()
	}
}

func (b *Bridge) handleAnthropicCompat(w http.ResponseWriter, r *http.Request, req openAIChatRequest, apiKey string) {
	var sysParts []string
	type anthMsg struct {
		Role    string           `json:"role"`
		Content []map[string]any `json:"content"`
	}
	var msgs []anthMsg
	for _, m := range req.Messages {
		if m.Role == "system" || m.Role == "developer" {
			txt := extractTextContent(m.Content)
			if txt != "" {
				sysParts = append(sysParts, txt)
			}
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		blocks := extractAnthropicContentBlocks(m.Content)
		if len(blocks) == 0 {
			blocks = []map[string]any{{"type": "text", "text": " "}}
		}
		if len(msgs) > 0 && msgs[len(msgs)-1].Role == role {
			msgs[len(msgs)-1].Content = append(msgs[len(msgs)-1].Content, blocks...)
		} else {
			msgs = append(msgs, anthMsg{Role: role, Content: blocks})
		}
	}
	if len(msgs) == 0 {
		msgs = append(msgs, anthMsg{Role: "user", Content: []map[string]any{{"type": "text", "text": "Hi"}}})
	}

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 8192
	}
	payload := map[string]any{
		"model":      req.Model,
		"max_tokens": maxTokens,
		"messages":   msgs,
		"stream":     req.Stream,
	}
	if len(sysParts) > 0 {
		payload["system"] = strings.Join(sysParts, "\n\n")
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}

	bodyBytes, _ := json.Marshal(payload)
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, b.sub2apiURL+"/v1/messages", bytes.NewReader(bodyBytes))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("x-api-key", apiKey)
	upReq.Header.Set("anthropic-version", "2023-06-01")

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(upReq)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":{"message":%q}}`, err.Error()), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		return
	}

	if !req.Stream {
		raw, _ := io.ReadAll(resp.Body)
		var ar struct {
			ID      string `json:"id"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		_ = json.Unmarshal(raw, &ar)
		var text strings.Builder
		for _, c := range ar.Content {
			if c.Type == "text" {
				text.WriteString(c.Text)
			}
		}
		out := map[string]any{
			"id":      ar.ID,
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   req.Model,
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": text.String()},
				"finish_reason": "stop",
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)

	msgID := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
	writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{"role": "assistant"}, nil)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var ev struct {
			Type  string `json:"type"`
			Delta struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"delta"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		if ev.Type == "content_block_delta" {
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{"content": ev.Delta.Text}, nil)
			} else if ev.Delta.Type == "thinking_delta" && ev.Delta.Thinking != "" {
				writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{"reasoning_content": ev.Delta.Thinking}, nil)
			}
		}
	}
	writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{}, "stop")
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func (b *Bridge) handleGeminiCompat(w http.ResponseWriter, r *http.Request, req openAIChatRequest, apiKey string) {
	var sysParts []string
	var contents []map[string]any
	for _, m := range req.Messages {
		if m.Role == "system" || m.Role == "developer" {
			txt := extractTextContent(m.Content)
			if txt != "" {
				sysParts = append(sysParts, txt)
			}
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		parts := extractGeminiParts(m.Content)
		if len(parts) == 0 {
			parts = []map[string]any{{"text": " "}}
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": parts,
		})
	}
	if len(contents) == 0 {
		contents = append(contents, map[string]any{"role": "user", "parts": []map[string]any{{"text": "Hi"}}})
	}
	payload := map[string]any{"contents": contents}
	if len(sysParts) > 0 {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": strings.Join(sysParts, "\n\n")}},
		}
	}
	genCfg := map[string]any{}
	if req.Temperature != nil {
		genCfg["temperature"] = *req.Temperature
	}
	if req.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = req.MaxTokens
	}
	if len(genCfg) > 0 {
		payload["generationConfig"] = genCfg
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:streamGenerateContent?alt=sse", b.sub2apiURL, req.Model)
	if !req.Stream {
		endpoint = fmt.Sprintf("%s/v1beta/models/%s:generateContent", b.sub2apiURL, req.Model)
	}
	bodyBytes, _ := json.Marshal(payload)
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("x-goog-api-key", apiKey)

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(upReq)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":{"message":%q}}`, err.Error()), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		return
	}

	if !req.Stream {
		raw, _ := io.ReadAll(resp.Body)
		var gr struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		_ = json.Unmarshal(raw, &gr)
		var text strings.Builder
		if len(gr.Candidates) > 0 {
			for _, p := range gr.Candidates[0].Content.Parts {
				if !p.Thought {
					text.WriteString(p.Text)
				}
			}
		}
		out := map[string]any{
			"id":      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   req.Model,
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": text.String()},
				"finish_reason": "stop",
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)

	msgID := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
	writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{"role": "assistant"}, nil)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var gr struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if json.Unmarshal([]byte(data), &gr) != nil || len(gr.Candidates) == 0 {
			continue
		}
		for _, p := range gr.Candidates[0].Content.Parts {
			if p.Text == "" {
				continue
			}
			if p.Thought {
				writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{"reasoning_content": p.Text}, nil)
			} else {
				writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{"content": p.Text}, nil)
			}
		}
	}
	writeOpenAIChunk(w, flusher, msgID, req.Model, map[string]any{}, "stop")
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}
