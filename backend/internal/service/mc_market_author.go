package service

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/lib/pq"
)

// MCMarketAuthorProfile 只承载可公开展示的字段，原始账号资料不进入响应结构。
type MCMarketAuthorProfile struct {
	UserID             int64  `json:"user_id"`
	UsernameDisplay    string `json:"username_display"`
	MaskedEmail        string `json:"masked_email"`
	DefaultDisplayName string `json:"default_display_name"`
	FallbackSource     string `json:"fallback_source"`
}

func MaskMCMarketEmail(raw string) string {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), "＠", "@")
	local, domain, ok := strings.Cut(raw, "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") ||
		strings.HasSuffix(strings.ToLower(domain), "-connect.invalid") ||
		strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return ""
	}

	host, suffix := domain, ""
	if i := strings.LastIndexByte(domain, '.'); i >= 0 {
		host = domain[:i]
		if i+1 < len(domain) {
			suffix = domain[i:]
		}
	}
	mask := func(s string, localPart bool) string {
		r := []rune(s)
		switch len(r) {
		case 0, 1:
			return "*"
		case 2:
			return string(r[0]) + "*"
		case 3:
			return string(r[0]) + "**"
		}
		if !localPart {
			return string(r[0]) + "***"
		}
		if len(r) == 4 {
			return string(r[0]) + "**" + string(r[3])
		}
		return string(r[:2]) + "***" + string(r[len(r)-1])
	}
	return mask(local, true) + "@" + mask(host, false) + suffix
}

// 支持无点号域名、国际化地址及已脱敏的片段，标点分隔的多个地址分别处理。
// 国际化地址的本地部分可含 Unicode 符号，尖括号作为地址分隔符处理。
var mcMarketEmailFragment = regexp.MustCompile(
	`(?:"[^"@＠]+"|(?:[\pL\pM\pN.!#$%&'*+/=?^_\x60{|}~-]|[^\P{S}<>])+)[@＠]` +
		// 优先识别 ASCII 域名，避免吞掉紧跟在域名后的中文及下一处邮箱。
		`(?:[\w*-]+(?:\.[\w*-]+)+|[\pL\pM\pN_*-]+(?:\.[\pL\pM\pN_*-]+)*)`)

func SanitizeMCMarketPublicName(raw string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, raw)
	// 先脱敏再截断，避免长地址的 @ 被截掉后泄露本地部分。
	name = mcMarketEmailFragment.ReplaceAllStringFunc(name, func(fragment string) string {
		// “联系a@b.cn” 中紧贴 ASCII 地址的中文前缀属于昵称。
		at := strings.IndexAny(fragment, "@＠")
		local := strings.TrimLeftFunc(fragment[:at], func(r rune) bool { return unicode.Is(unicode.Han, r) })
		if local != "" && local[0] < unicode.MaxASCII {
			start := at - len(local)
			return fragment[:start] + MaskMCMarketEmail(fragment[start:])
		}
		return MaskMCMarketEmail(fragment)
	})
	r := []rune(strings.Join(strings.Fields(name), " "))
	if len(r) > 40 {
		r = r[:40]
	}
	return strings.TrimSpace(string(r))
}

func (s *MCMarketService) GetAuthorProfiles(ctx context.Context, userIDs []int64) (map[string]*MCMarketAuthorProfile, error) {
	seen := make(map[int64]bool)
	var ids []int64
	for _, id := range userIDs {
		if id <= 0 || seen[id] {
			continue
		}
		if len(ids) == 200 {
			return nil, marketError(400, "INVALID_USER_IDS", "最多查询 200 位作者")
		}
		seen[id] = true
		ids = append(ids, id)
	}
	profiles := make(map[string]*MCMarketAuthorProfile, len(ids))
	if len(ids) == 0 {
		return profiles, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(username, ''), COALESCE(email, '')
 FROM users WHERE id = ANY($1) AND deleted_at IS NULL`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var username, email string
		if err := rows.Scan(&id, &username, &email); err != nil {
			return nil, err
		}
		p := &MCMarketAuthorProfile{
			UserID:          id,
			UsernameDisplay: SanitizeMCMarketPublicName(username),
			MaskedEmail:     MaskMCMarketEmail(email),
		}
		switch {
		case p.UsernameDisplay != "":
			p.DefaultDisplayName, p.FallbackSource = p.UsernameDisplay, "username"
		case p.MaskedEmail != "":
			p.DefaultDisplayName, p.FallbackSource = p.MaskedEmail, "masked_email"
		default:
			p.DefaultDisplayName, p.FallbackSource = fmt.Sprintf("创作者 #%d", id), "anonymous_id"
		}
		profiles[strconv.FormatInt(id, 10)] = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return profiles, nil
}
