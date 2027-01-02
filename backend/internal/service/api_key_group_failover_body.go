package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
)

// SafeResponsesBody reuses the validated ingress copy unless the handler has
// rebuilt the request. Charge another decode only for a changed body.
func (s *APIKeyGroupFailover) SafeResponsesBody(ctx context.Context, body []byte) bool {
	s.mu.Lock()
	unchanged := bytes.Equal(s.body, body)
	s.mu.Unlock()
	if unchanged {
		return true
	}
	memory, release := pkghttputil.WithRequestBodyMemoryScope(ctx)
	defer release()
	return ctx.Err() == nil && pkghttputil.ReserveRequestBodyMemory(memory, 3*int64(len(body))) == nil && SafeGroupFailoverBody(body)
}

func SafeGroupFailoverBody(body []byte) bool {
	return safeGroupFailoverBody(body, "/v1/responses")
}

func safeGroupFailoverBody(body []byte, path string) bool {
	chat := path == "/v1/chat/completions" || path == "/chat/completions"
	if !chat && path != "/v1/responses" && path != "/responses" && path != "/backend-api/codex/responses" {
		return false
	}
	// Reject duplicates recursively; map decoding alone disagrees with gjson's
	// first-value semantics and could hide an owner-bound field.
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	budget := 1 << 16 // bound JSON complexity independently of request size
	v, ok := uniqueJSONValue(d, 0, &budget)
	if !ok {
		return false
	}
	if _, err := d.Token(); err != io.EOF {
		return false
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return false
	}
	model, ok := obj["model"].(string)
	if !ok || strings.TrimSpace(model) == "" || isOpenAIImageGenerationModel(model) {
		return false
	}
	for k, v := range obj {
		switch k {
		case "model", "instructions", "prompt_cache_key", "user", "safety_identifier":
			if _, ok := v.(string); !ok {
				return false
			}
		case "input", "messages":
			if (k == "messages") != chat || !safeTextInput(v, chat) {
				return false
			}
		case "stream", "parallel_tool_calls":
			if _, ok := v.(bool); !ok {
				return false
			}
		case "store", "background":
			if v != false {
				return false
			}
		case "temperature", "top_p", "max_output_tokens":
			if _, ok := v.(json.Number); !ok {
				return false
			}
		case "max_tokens", "max_completion_tokens", "frequency_penalty", "presence_penalty", "seed":
			if _, ok := v.(json.Number); !chat || !ok {
				return false
			}
		case "stream_options":
			options, ok := v.(map[string]any)
			if !ok {
				return false
			}
			for name, value := range options {
				if _, valid := value.(bool); !valid || (name != "include_usage" && name != "include_obfuscation") {
					return false
				}
			}
		case "tools":
			if !safeGroupFunctionTools(v, chat) {
				return false
			}
		case "tool_choice":
			if v != "auto" && v != "none" && v != "required" {
				return false
			}
		case "text":
			text, ok := v.(map[string]any)
			if !ok || chat {
				return false
			}
			for k, val := range text {
				if k == "format" && safeGroupTextFormat(val) {
					continue
				}
				if _, ok := val.(string); k != "verbosity" || !ok {
					return false
				}
			}
		case "response_format":
			if !chat || !safeGroupTextFormat(v) {
				return false
			}
		case "reasoning_effort", "service_tier":
			if _, ok := v.(string); !ok {
				return false
			}
		case "truncation":
			if v != "disabled" {
				return false
			}
		case "reasoning":
			m, ok := v.(map[string]any)
			if !ok {
				return false
			}
			for k, val := range m {
				if k != "effort" && k != "summary" {
					return false
				}
				if _, ok := val.(string); !ok {
					return false
				}
			}
		default:
			return false
		}
	}
	if chat {
		return obj["messages"] != nil
	}
	return obj["input"] != nil
}

// Accept only client function definitions. Schema property names under
// parameters are user-defined; the enclosing tool cannot hold execution state.
func safeGroupFunctionTools(v any, chat bool) bool {
	tools, ok := v.([]any)
	if !ok {
		return false
	}
	for _, item := range tools {
		tool, ok := item.(map[string]any)
		if !ok || tool["type"] != "function" {
			return false
		}
		if chat {
			if len(tool) != 2 {
				return false
			}
			tool, _ = tool["function"].(map[string]any)
		}
		if name, _ := tool["name"].(string); strings.TrimSpace(name) == "" {
			return false
		}
		for key, value := range tool {
			switch key {
			case "type":
				if chat {
					return false
				}
			case "name":
			case "description":
				if _, ok := value.(string); !ok && value != nil {
					return false
				}
			case "strict":
				if _, ok := value.(bool); !ok && value != nil {
					return false
				}
			case "parameters":
				if _, ok := value.(map[string]any); !ok && value != nil {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

func safeGroupTextFormat(v any) bool {
	format, ok := v.(map[string]any)
	return ok && (format["type"] == "text" || format["type"] == "json_object" || format["type"] == "json_schema")
}

func safeTextInput(v any, chat bool) bool {
	if _, ok := v.(string); ok {
		return !chat
	}
	items, ok := v.([]any)
	if !ok || len(items) == 0 {
		return false
	}
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return false
		}
		for k := range m {
			if k != "role" && k != "content" && k != "type" {
				return false
			}
		}
		if t, exists := m["type"]; exists && t != "message" {
			return false
		}
		switch m["role"] {
		case "user", "assistant", "system", "developer":
		default:
			return false
		}
		if _, ok := m["content"].(string); ok {
			continue
		}
		parts, ok := m["content"].([]any)
		if !ok || len(parts) == 0 {
			return false
		}
		for _, part := range parts {
			p, ok := part.(map[string]any)
			if !ok || len(p) != 2 || (chat && p["type"] != "text") || (!chat && p["type"] != "input_text" && p["type"] != "output_text") {
				return false
			}
			if _, ok := p["text"].(string); !ok {
				return false
			}
		}
	}
	return true
}

func uniqueJSONValue(d *json.Decoder, depth int, budget *int) (any, bool) {
	*budget--
	if *budget < 0 || depth > 32 {
		return nil, false
	}
	token, err := d.Token()
	if err != nil {
		return nil, false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return token, true
	}
	switch delim {
	case '{':
		obj := map[string]any{}
		for d.More() {
			t, err := d.Token()
			key, ok := t.(string)
			if err != nil || !ok {
				return nil, false
			}
			if _, exists := obj[key]; exists {
				return nil, false
			}
			value, ok := uniqueJSONValue(d, depth+1, budget)
			if !ok {
				return nil, false
			}
			obj[key] = value
		}
		t, err := d.Token()
		return obj, err == nil && t == json.Delim('}')
	case '[':
		var list []any
		for d.More() {
			value, ok := uniqueJSONValue(d, depth+1, budget)
			if !ok {
				return nil, false
			}
			list = append(list, value)
		}
		t, err := d.Token()
		return list, err == nil && t == json.Delim(']')
	default:
		return nil, false
	}
}
