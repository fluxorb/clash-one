package server

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mihomo-verge/internal/official"
)

type exitCache struct {
	sync.Mutex
	revision       atomic.Uint64
	cachedRevision uint64
	fetched        time.Time
	data           map[string]any
}

func (c *exitCache) invalidate() { c.revision.Add(1) }

var sites = map[string]string{
	"Google":     "https://www.google.com/generate_204",
	"GitHub":     "https://github.com/",
	"YouTube":    "https://www.youtube.com/generate_204",
	"ChatGPT":    "https://chatgpt.com/",
	"Cloudflare": "https://www.cloudflare.com/cdn-cgi/trace",
	"百度":         "https://www.baidu.com/",
}

func (s *Server) handleProbe(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("site")
	target := sites[name]
	cache := &s.exitCache
	var revision uint64
	if name == "ip" {
		cache.Lock()
		defer cache.Unlock()
		revision = cache.revision.Load()
		if r.URL.Query().Get("auto") == "1" {
			_, active := s.store.ListProfiles()
			if active == "" {
				writeJSON(w, 409, map[string]string{"error": "暂无启用的配置"})
				return
			}
			if cache.cachedRevision == revision && cache.data != nil && time.Since(cache.fetched) < 30*time.Second {
				cache.data["ageMs"] = time.Since(cache.fetched).Milliseconds()
				writeJSON(w, 200, cache.data)
				return
			}
		}
		target = "ip"
	}
	if target == "" {
		writeJSON(w, 400, map[string]string{"error": "不支持的测试网站"})
		return
	}
	select {
	case s.probes <- struct{}{}:
		defer func() { <-s.probes }()
	default:
		writeJSON(w, 429, map[string]string{"error": "测试繁忙"})
		return
	}
	c := s.updateClient(false)
	defer c.CloseIdleConnections()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	w.Header().Set("Cache-Control", "no-store")
	if name != "ip" {
		c.Timeout = 10 * time.Second
		req, _ := http.NewRequestWithContext(r.Context(), "GET", target, nil)
		start := time.Now()
		resp, err := c.Do(req)
		if err != nil {
			msg := "连接失败"
			if e, ok := err.(net.Error); ok && e.Timeout() {
				msg = "超时"
			}
			writeJSON(w, 502, map[string]string{"error": msg})
			return
		}
		defer resp.Body.Close()
		writeJSON(w, 200, map[string]any{"ms": time.Since(start).Milliseconds(), "status": resp.StatusCode})
		return
	}
	info, errMsg := fetchExitIP(r.Context(), c)
	if info == nil {
		writeJSON(w, 502, map[string]string{"error": errMsg})
		return
	}
	if revision != cache.revision.Load() {
		writeJSON(w, 409, map[string]string{"error": "代理已变化，请刷新"})
		return
	}
	cache.cachedRevision = revision
	cache.fetched = time.Now()
	info["checkedAt"] = cache.fetched.UnixMilli()
	cache.data = info
	writeJSON(w, 200, cache.data)
}

func parseASOrg(org string) (int, string) {
	org = strings.TrimSpace(org)
	if !strings.HasPrefix(strings.ToUpper(org), "AS") {
		return 0, org
	}
	rest := org[2:]
	space := strings.IndexByte(rest, ' ')
	if space < 0 {
		asn, err := strconv.Atoi(rest)
		if err != nil {
			return 0, org
		}
		return asn, ""
	}
	asn, err := strconv.Atoi(rest[:space])
	if err != nil {
		return 0, org
	}
	return asn, strings.TrimSpace(rest[space+1:])
}

func fetchExitIP(parent context.Context, c *http.Client) (map[string]any, string) {
	c.Timeout = 6 * time.Second
	providers := []struct {
		url   string
		parse func(io.Reader) map[string]any
	}{
		{
			url: "https://ipwho.is/?lang=zh-CN",
			parse: func(r io.Reader) map[string]any {
				var ip struct {
					Success                   bool
					IP, Country, City, Region string
					Connection                struct {
						ASN      int
						ISP, Org string
					}
					Timezone struct{ ID string }
				}
				if json.NewDecoder(io.LimitReader(r, 64<<10)).Decode(&ip) != nil || !ip.Success || net.ParseIP(ip.IP) == nil {
					return nil
				}
				isp := ip.Connection.ISP
				if isp == "" {
					isp = ip.Connection.Org
				}
				return map[string]any{"ip": ip.IP, "country": ip.Country, "city": ip.City, "region": ip.Region, "asn": ip.Connection.ASN, "isp": isp, "timezone": ip.Timezone.ID}
			},
		},
		{
			url: "https://api.ip.sb/geoip",
			parse: func(r io.Reader) map[string]any {
				var ip struct {
					IP, Country, Region, City, ISP, Organization, Timezone string
					ASN                                                    int
				}
				if json.NewDecoder(io.LimitReader(r, 64<<10)).Decode(&ip) != nil || net.ParseIP(ip.IP) == nil {
					return nil
				}
				isp := ip.ISP
				if isp == "" {
					isp = ip.Organization
				}
				return map[string]any{"ip": ip.IP, "country": ip.Country, "city": ip.City, "region": ip.Region, "asn": ip.ASN, "isp": isp, "timezone": ip.Timezone}
			},
		},
		{
			url: "https://ipinfo.io/json",
			parse: func(r io.Reader) map[string]any {
				var ip struct {
					IP, Country, Region, City, Org, Timezone string
				}
				if json.NewDecoder(io.LimitReader(r, 64<<10)).Decode(&ip) != nil || net.ParseIP(ip.IP) == nil {
					return nil
				}
				asn, isp := parseASOrg(ip.Org)
				return map[string]any{"ip": ip.IP, "country": ip.Country, "city": ip.City, "region": ip.Region, "asn": asn, "isp": isp, "timezone": ip.Timezone}
			},
		},
	}

	lastErr := "出口查询暂不可用"
	for _, p := range providers {
		if parent.Err() != nil {
			break
		}
		req, err := http.NewRequestWithContext(parent, "GET", p.url, nil)
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "clash-one")
		resp, err := c.Do(req)
		if err != nil {
			if e, ok := err.(net.Error); ok && e.Timeout() {
				lastErr = "超时"
			} else {
				lastErr = "连接失败"
			}
			continue
		}
		var info map[string]any
		if resp.StatusCode == 200 {
			info = p.parse(resp.Body)
		}
		resp.Body.Close()
		if info != nil {
			return info, ""
		}
		lastErr = "出口查询暂不可用"
	}
	return nil, lastErr
}

type releases struct {
	sync.RWMutex
	versions             []string
	requested, published uint64
	panel                string
}

var stableTag = regexp.MustCompile(`^v?[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)

func newer(a, b string) bool {
	if !stableTag.MatchString(a) || !stableTag.MatchString(b) {
		return false
	}
	x, y := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := range x {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

func latestTag(ctx context.Context, c *http.Client, repo string) string {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	resp, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var rel official.Release
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel) != nil || rel.Draft || rel.Prerelease || !stableTag.MatchString(rel.Tag) {
		return ""
	}
	return rel.Tag
}

// Publish an immutable list, keeping a slower check from overwriting a newer result.
func (r *releases) checkCore(ctx context.Context, c *http.Client) ([]string, error) {
	r.Lock()
	r.requested++
	sequence := r.requested
	r.Unlock()
	versions, err := official.Versions(ctx, c, runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	versions = versions[:min(10, len(versions))]
	r.Lock()
	defer r.Unlock()
	if sequence > r.published {
		r.versions = versions
		r.published = sequence
	}
	return r.versions, nil
}

func (r *releases) status(current string) ([]string, string, string) {
	r.RLock()
	defer r.RUnlock()
	var core, panel string
	if len(r.versions) > 0 && newer(r.versions[0], current) {
		core = r.versions[0]
	}
	if newer(r.panel, AppVersion) {
		panel = r.panel
	}
	return r.versions, core, panel
}

// Both startup checks are anchored to process start, regardless of request duration.
func nextCheck(started, attempt time.Time) time.Time {
	second := started.Add(10 * time.Minute)
	if attempt.Before(second) {
		return second
	}
	return attempt.Add(24 * time.Hour)
}

func (s *Server) CheckUpdates(ctx context.Context, started time.Time) {
	next := started.Add(time.Minute)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
		now := time.Now()
		_, id := s.store.ListProfiles()
		if id == "" {
			// Keep empty installations offline. Check locally for a newly enabled profile.
			next = now.Add(time.Minute)
			continue
		}
		next = nextCheck(started, now)
		c := s.updateClient(s.store.GetSettings().DirectUpdates)
		c.Timeout = 20 * time.Second
		_, _ = s.releases.checkCore(ctx, c)
		panel := latestTag(ctx, c, "fluxorb/clash-one")
		c.CloseIdleConnections()
		if panel != "" {
			s.releases.Lock()
			s.releases.panel = panel
			s.releases.Unlock()
		}
	}
}
