package routes

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const ccOrigin = "https://dl.ccswitch.io/"

var ccVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

type ccManifest struct {
	Version   string           `json:"version"`
	Published time.Time        `json:"published"`
	Sizes     map[string]int64 `json:"sizes"`
}

// Only the manifest needs a same-origin endpoint. Never forward request headers,
// follow redirects, or serve upstream URLs or arbitrary response bodies.
func newCCSwitchManifestHandler(transport http.RoundTripper) gin.HandlerFunc {
	client := &http.Client{
		Transport:     transport,
		Timeout:       4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var mu sync.Mutex
	var cached *ccManifest
	var expires time.Time
	return func(c *gin.Context) {
		mu.Lock()
		if time.Now().After(expires) {
			cached = fetchCCManifest(client)
			ttl := 5 * time.Minute
			if cached == nil {
				ttl = 15 * time.Second
			}
			expires = time.Now().Add(ttl)
		}
		data := cached
		mu.Unlock()
		if data == nil {
			c.Status(http.StatusBadGateway)
			return
		}
		c.JSON(http.StatusOK, data)
	}
}

func fetchCCManifest(client *http.Client) *ccManifest {
	resp, err := client.Get(ccOrigin + "manifest.json")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	const limit = 128 << 10
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(b) > limit {
		return nil
	}
	var m struct {
		Version, Tag string
		PubDate      time.Time
		Files        []struct {
			Name, URL string
			Size      int64
		}
	}
	if json.Unmarshal(b, &m) != nil || !ccVersion.MatchString(m.Version) || m.Tag != "v"+m.Version || m.PubDate.IsZero() {
		return nil
	}
	sizes := make(map[string]int64)
	prefix := "CC-Switch-" + m.Tag + "-"
	for _, f := range m.Files {
		suffix, ok := strings.CutPrefix(f.Name, prefix)
		if !ok || f.URL != ccOrigin+m.Tag+"/"+f.Name || f.Size <= 0 {
			continue
		}
		switch suffix {
		case "Windows.msi", "Windows-arm64.msi", "Windows-Portable.zip", "Windows-arm64-Portable.zip", "macOS.dmg", "Linux-arm64.AppImage", "Linux-x86_64.AppImage":
			sizes[suffix] = f.Size
		}
	}
	if len(sizes) == 0 {
		return nil
	}
	return &ccManifest{m.Version, m.PubDate, sizes}
}
