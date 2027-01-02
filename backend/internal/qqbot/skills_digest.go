package qqbot

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// skillTokenCount bounds each BPE tokenization call to <= 2048 bytes so
// pathological single-word payloads cannot trigger quadratic BPE CPU spikes.
func skillTokenCount(text string) int {
	if len(text) <= 2048 {
		return groupHistoryTokens(text)
	}
	total := 0
	for len(text) > 0 {
		cut := min(len(text), 2048)
		for cut < len(text) && !utf8.RuneStart(text[cut]) {
			cut--
		}
		if cut <= 0 {
			_, size := utf8.DecodeRuneInString(text)
			cut = size
		}
		total += groupHistoryTokens(text[:cut])
		text = text[cut:]
	}
	return total
}

// generateLiteDigest deterministically compacts a large SKILL.md (e.g. 12KB+)
// into a high-signal ~600-800 token always-on digest preserving role, trigger
// boundaries, core rules/tables, prohibitions, and 2-3 brief examples.
func generateLiteDigest(name, description, body string, targetTokens int) string {
	if targetTokens <= 0 {
		targetTokens = skillDigestTargetTokens
	}
	if skillTokenCount(body) <= targetTokens {
		return strings.TrimSpace(body)
	}
	type mdSection struct {
		heading string
		content string
		weight  int
		order   int
	}
	sections := make([]mdSection, 0)
	curHeading := ""
	var curBuf []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(curBuf, "\n"))
		if text == "" && curHeading == "" {
			return
		}
		sections = append(sections, mdSection{
			heading: curHeading,
			content: text,
			weight:  sectionDigestWeight(curHeading, len(sections) == 0),
			order:   len(sections),
		})
	}
	for _, line := range strings.Split(body, "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "## ") {
			flush()
			curHeading = trimmed
			curBuf = nil
			continue
		}
		curBuf = append(curBuf, line)
	}
	flush()

	var out strings.Builder
	if name != "" {
		_, _ = out.WriteString("# " + name + "\n")
	}
	if description != "" {
		_, _ = out.WriteString(description + "\n\n")
	}
	used := skillTokenCount(out.String())

	prioritized := append([]mdSection(nil), sections...)
	sort.SliceStable(prioritized, func(i, j int) bool {
		if prioritized[i].weight == prioritized[j].weight {
			return prioritized[i].order < prioritized[j].order
		}
		return prioritized[i].weight > prioritized[j].weight
	})
	chosen := make([]mdSection, 0, len(prioritized))
	for _, sec := range prioritized {
		if sec.weight <= 0 {
			continue
		}
		compact := compactSectionForDigest(sec.heading, sec.content, min(240, max(100, targetTokens-used)))
		if compact == "" {
			continue
		}
		block := compact + "\n\n"
		if sec.heading != "" {
			block = sec.heading + "\n" + block
		}
		toks := skillTokenCount(block)
		if used+toks > targetTokens && len(chosen) > 0 {
			continue
		}
		sec.content = compact
		chosen = append(chosen, sec)
		used += toks
		if used >= targetTokens-40 {
			break
		}
	}
	sort.Slice(chosen, func(i, j int) bool { return chosen[i].order < chosen[j].order })
	for _, sec := range chosen {
		if sec.heading != "" {
			_, _ = out.WriteString(sec.heading + "\n")
		}
		_, _ = out.WriteString(sec.content + "\n\n")
	}
	return trimTextToTokens(strings.TrimSpace(out.String()), targetTokens)
}

func sectionDigestWeight(heading string, isIntro bool) int {
	if isIntro {
		return 100
	}
	h := strings.ToLower(heading)
	if strings.Contains(h, "参考文件") || strings.Contains(h, "reference") || strings.Contains(h, "appendix") {
		return 0
	}
	switch {
	case strings.Contains(h, "什么时候不用") || strings.Contains(h, "不要做") || strings.Contains(h, "禁") || strings.Contains(h, "when not") || strings.Contains(h, "never"):
		return 95
	case strings.Contains(h, "什么时候用") || strings.Contains(h, "触发") || strings.Contains(h, "when to use"):
		return 90
	case strings.Contains(h, "核心") || strings.Contains(h, "黑话") || strings.Contains(h, "规则") || strings.Contains(h, "风格") || strings.Contains(h, "方式") || strings.Contains(h, "core") || strings.Contains(h, "style"):
		return 85
	case strings.Contains(h, "例") || strings.Contains(h, "example"):
		return 60
	default:
		return 50
	}
}

func compactSectionForDigest(heading, content string, maxTokens int) string {
	h := strings.ToLower(heading)
	if strings.Contains(h, "例") || strings.Contains(h, "example") {
		parts := strings.Split(content, "\n### ")
		if len(parts) > 3 {
			content = strings.Join(parts[:3], "\n### ")
		}
	}
	return trimTextToTokens(content, maxTokens)
}

func trimTextToTokens(text string, budget int) string {
	if budget <= 0 || skillTokenCount(text) <= budget {
		return strings.TrimSpace(text)
	}
	lines := strings.Split(text, "\n")
	var out []string
	used := 0
	for _, line := range lines {
		t := skillTokenCount(line) + 1
		if used+t > budget {
			break
		}
		out = append(out, line)
		used += t
	}
	if len(out) > 0 {
		return strings.TrimSpace(strings.Join(out, "\n"))
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	best := ""
	for lo <= hi {
		mid := (lo + hi) / 2
		cand := string(runes[:mid])
		if skillTokenCount(cand) <= budget {
			best, lo = cand, mid+1
		} else {
			hi = mid - 1
		}
	}
	return strings.TrimSpace(best)
}

func chunkReferenceFile(relPath, mediaType, content string) []SkillChunk {
	if mediaType == "application/json" {
		return chunkJSONReference(relPath, content)
	}
	return chunkMarkdownReference(relPath, content)
}

func chunkMarkdownReference(relPath, content string) []SkillChunk {
	chunks := make([]SkillChunk, 0)
	heading := path.Base(relPath)
	var buf []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(buf, "\n"))
		if text == "" {
			return
		}
		for partIdx, part := range splitOversizedChunk(text, 280) {
			h := heading
			if partIdx > 0 {
				h = fmt.Sprintf("%s (%d)", heading, partIdx+1)
			}
			chunks = append(chunks, SkillChunk{
				ID:       fmt.Sprintf("%s#%d", relPath, len(chunks)+1),
				Heading:  h,
				Keywords: extractChunkKeywords(h, part),
				Text:     part,
				Tokens:   skillTokenCount(part),
			})
		}
	}
	for _, line := range strings.Split(content, "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "### ") {
			flush()
			heading = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			buf = nil
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return chunks
}

func chunkJSONReference(relPath, content string) []SkillChunk {
	var root map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &root) == nil {
		keys := make([]string, 0, len(root))
		for k := range root {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		chunks := make([]SkillChunk, 0)
		for _, k := range keys {
			raw := strings.TrimSpace(string(root[k]))
			if len(raw) < 4 {
				continue
			}
			for idx, part := range splitOversizedChunk(raw, 260) {
				h := k
				if idx > 0 {
					h = fmt.Sprintf("%s (%d)", k, idx+1)
				}
				chunks = append(chunks, SkillChunk{
					ID:       fmt.Sprintf("%s#%d", relPath, len(chunks)+1),
					Heading:  h,
					Keywords: extractChunkKeywords(k, part),
					Text:     fmt.Sprintf("%s: %s", k, part),
					Tokens:   skillTokenCount(part) + 4,
				})
			}
		}
		return chunks
	}
	var items []json.RawMessage
	if json.Unmarshal([]byte(content), &items) == nil && len(items) > 0 {
		chunks := make([]SkillChunk, 0)
		var buf []string
		used := 0
		flushArr := func() {
			if len(buf) == 0 {
				return
			}
			text := strings.Join(buf, "\n")
			h := fmt.Sprintf("%s (%d)", path.Base(relPath), len(chunks)+1)
			chunks = append(chunks, SkillChunk{
				ID:       fmt.Sprintf("%s#%d", relPath, len(chunks)+1),
				Heading:  h,
				Keywords: extractChunkKeywords(h, text),
				Text:     text,
				Tokens:   skillTokenCount(text),
			})
			buf, used = nil, 0
		}
		for _, item := range items {
			s := strings.TrimSpace(string(item))
			t := skillTokenCount(s) + 1
			if len(buf) > 0 && used+t > 260 {
				flushArr()
			}
			buf = append(buf, trimTextToTokens(s, 260))
			used += min(t, 260)
		}
		flushArr()
		return chunks
	}
	text := trimTextToTokens(content, 280)
	return []SkillChunk{{
		ID:       relPath + "#1",
		Heading:  path.Base(relPath),
		Keywords: extractChunkKeywords(path.Base(relPath), text),
		Text:     text,
		Tokens:   skillTokenCount(text),
	}}
}

func splitOversizedChunk(text string, maxTokens int) []string {
	if skillTokenCount(text) <= maxTokens {
		return []string{text}
	}
	var out, cur []string
	used := 0
	for _, line := range strings.Split(text, "\n") {
		t := skillTokenCount(line) + 1
		if len(cur) > 0 && used+t > maxTokens {
			out = append(out, strings.TrimSpace(strings.Join(cur, "\n")))
			cur, used = nil, 0
		}
		if t > maxTokens {
			out = append(out, trimTextToTokens(line, maxTokens))
			continue
		}
		cur = append(cur, line)
		used += t
	}
	if len(cur) > 0 {
		out = append(out, strings.TrimSpace(strings.Join(cur, "\n")))
	}
	return out
}

func extractChunkKeywords(heading, text string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 16)
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || utf8.RuneCountInString(s) < 2 || utf8.RuneCountInString(s) > 24 {
			return
		}
		low := strings.ToLower(s)
		if seen[low] || len(out) >= 16 {
			return
		}
		seen[low] = true
		out = append(out, s)
	}
	add(heading)
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "|") && !strings.HasPrefix(t, "| ---") && !strings.HasPrefix(t, "|---") {
			if cols := strings.Split(t, "|"); len(cols) >= 3 {
				for _, seg := range strings.Split(cols[1], "/") {
					add(strings.Trim(seg, " `*「」"))
				}
			}
		}
	}
	for _, tok := range strings.FieldsFunc(heading+" "+limitText(text, 240), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-'
	}) {
		if utf8.RuneCountInString(tok) >= 2 && utf8.RuneCountInString(tok) <= 16 {
			add(tok)
		}
	}
	return out
}

func extractTriggerKeywords(name, desc, body string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 16)
	add := func(s string) {
		s = strings.TrimSpace(strings.Trim(s, "「」《》\"'`*：:，,。.、"))
		rLen := utf8.RuneCountInString(s)
		if rLen < 2 || rLen > 24 {
			return
		}
		key := strings.ToLower(s)
		if seen[key] || len(out) >= 16 {
			return
		}
		seen[key] = true
		out = append(out, s)
	}
	add(name)
	for _, sep := range strings.FieldsFunc(desc, func(r rune) bool {
		return strings.ContainsRune("，,、。；;（）()「」\"' \t\n", r)
	}) {
		if utf8.RuneCountInString(sep) >= 2 && utf8.RuneCountInString(sep) <= 12 {
			add(sep)
		}
	}
	for _, kw := range extractChunkKeywords("", limitText(body, 2500)) {
		add(kw)
	}
	return out
}

func mergeTriggerKeywords(primary, secondary []string) []string {
	all := append(append([]string{}, primary...), secondary...)
	out, err := normalizeSkillKeywords(all)
	if err != nil {
		if len(all) > skillMaxKeywords {
			all = all[:skillMaxKeywords]
		}
		out, _ = normalizeSkillKeywords(all)
	}
	if out == nil {
		return []string{}
	}
	return out
}

func inferRecommendedLoadMode(name, desc, body string) string {
	sample := strings.ToLower(name + "\n" + desc + "\n" + limitText(body, 800))
	for _, marker := range []string{"说话", "风格", "语气", "口气", "人设", "黑话", "玩梗", "闲聊", "speak-like", "persona", "tone", "style"} {
		if strings.Contains(sample, marker) {
			return "always_lite"
		}
	}
	return "on_demand"
}
