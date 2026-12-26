package handler

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// This single-flight lab has no reference to payment, redeem or user stores.
// The desktop process owns the sandbox ledger. Never accept arbitrary commands.
type WxLab struct {
	mu      sync.Mutex
	secret  string
	beat    time.Time
	owner   int64
	expires time.Time
	state   wxLabState
}
type wxLabState struct {
	ID     string `json:"id"`
	Face   int    `json:"face"`
	Stage  string `json:"stage"`
	Scan   string `json:"scan,omitempty"`
	Action string `json:"action,omitempty"`
	Online bool   `json:"online"`
}

func NewWxLab() *WxLab {
	b, err := os.ReadFile("data/ld-wx-lab.key")
	if err != nil || len(b) != 64 {
		return &WxLab{}
	}
	if _, err = hex.DecodeString(string(b)); err != nil {
		return &WxLab{}
	}
	return &WxLab{secret: string(b)}
}
func (l *WxLab) online() bool { return time.Since(l.beat) < 12*time.Second }
func (l *WxLab) expire() {
	if time.Now().After(l.expires) {
		l.owner = 0
		l.state = wxLabState{}
	}
}
func (l *WxLab) Admin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	role, _ := middleware.GetUserRoleFromContext(c)
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 || role != service.RoleAdmin {
		response.Forbidden(c, "Administrator only")
		return
	}
	var in wxLabState
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if c.ShouldBindJSON(&in) != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.expire()
	uid := subject.UserID
	if l.owner != 0 && l.owner != uid {
		response.Error(c, 409, "Another test is active")
		return
	}
	switch c.Param("action") {
	case "start":
		if !l.online() {
			response.Error(c, 503, "Assistant offline")
			return
		}
		switch in.Face {
		case 1, 5, 10, 30, 50, 100:
		default:
			response.BadRequest(c, "Invalid face")
			return
		}
		if l.owner == 0 || l.state.Stage == "credited" || l.state.Stage == "cancelled" || l.state.Stage == "failed" {
			var id [16]byte
			if _, err := rand.Read(id[:]); err != nil {
				response.Error(c, 503, "Unavailable")
				return
			}
			l.state = wxLabState{ID: hex.EncodeToString(id[:]), Face: in.Face, Stage: "queued"}
			l.owner = uid
			l.expires = time.Now().Add(15 * time.Minute)
		} else if in.Face != l.state.Face {
			response.Error(c, 409, "Order already active")
			return
		}
	case "status":
	case "pay", "cancel", "repair":
		if !l.online() || in.ID == "" || in.ID != l.state.ID || l.state.Action != "" {
			response.Error(c, 409, "Unavailable")
			return
		}
		action := c.Param("action")
		if !(l.state.Stage == "pending" && action != "repair" || l.state.Stage == "blocked" && action == "repair") {
			response.Error(c, 409, "Wrong state")
			return
		}
		l.state.Action = action
	default:
		c.AbortWithStatus(404)
		return
	}
	visible := l.state
	visible.Online = l.online()
	if !visible.Online || visible.Stage != "pending" || visible.Action != "" {
		visible.Scan = ""
	}
	response.Success(c, visible)
}

var scanPath = regexp.MustCompile("^/scan/[a-f0-9]{32}$")

func safeLabScan(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || !scanPath.MatchString(u.Path) {
		return false
	}
	addr, e := netip.ParseAddrPort(u.Host)
	return e == nil && addr.Addr().Is4() && addr.Addr().IsPrivate() && addr.Port() > 1024 && raw == "http://"+addr.String()+u.Path
}
func (l *WxLab) Worker(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if l.secret == "" || c.GetHeader("Origin") != "" || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+l.secret)) != 1 {
		c.AbortWithStatus(404)
		return
	}
	var in wxLabState
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if c.ShouldBindJSON(&in) != nil {
		c.AbortWithStatus(400)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.expire()
	if in.Online {
		l.beat = time.Now()
	} else {
		l.beat = time.Time{}
	}
	if in.ID != "" && in.ID == l.state.ID && in.Face == l.state.Face {
		if in.Scan != "" && (!safeLabScan(in.Scan) || in.Stage != "pending") {
			c.AbortWithStatus(400)
			return
		}
		allowed := map[string]string{"queued": "queued pending paid blocked credited failed cancelled", "pending": "pending paid blocked credited cancelled", "paid": "paid blocked credited", "blocked": "blocked paid credited", "credited": "credited", "failed": "failed", "cancelled": "cancelled"}
		if in.Stage == "" || strings.ContainsAny(in.Stage, " \t\n") || !strings.Contains(" "+allowed[l.state.Stage]+" ", " "+in.Stage+" ") {
			c.AbortWithStatus(409)
			return
		}
		l.state.Stage = in.Stage
		l.state.Scan = in.Scan
		if in.Action == l.state.Action || in.Stage == "credited" || in.Stage == "cancelled" || in.Stage == "failed" {
			l.state.Action = ""
		}
	}
	c.JSON(200, gin.H{"id": l.state.ID, "face": l.state.Face, "stage": l.state.Stage, "action": l.state.Action})
}
