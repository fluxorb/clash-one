package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"
)

// Track only sockets opened by this panel. Host-mode apps may also use loopback.
type panelConn struct {
	net.Conn
	closed func()
}

func (c *panelConn) Close() error {
	c.closed()
	return c.Conn.Close()
}

func (s *Server) useProxy(t *http.Transport, proxy *url.URL) {
	t.Proxy = http.ProxyURL(proxy)
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	t.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		c, err := dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		port := strconv.Itoa(c.LocalAddr().(*net.TCPAddr).Port)
		s.internalPorts.Store(port, time.Time{})
		return &panelConn{c, func() { s.internalPorts.Store(port, time.Now()) }}, nil
	}
}

func (s *Server) observeConnections(rows []connectionSample) {
	now := time.Now()
	s.internalPorts.Range(func(key, value any) bool {
		if t := value.(time.Time); !t.IsZero() && now.Sub(t) > time.Minute {
			s.internalPorts.CompareAndDelete(key, value)
		}
		return true
	})
	cfg := s.store.GetSettings()
	ids := map[string]string{}
	if cfg.ProxyAuthEnabled {
		for _, u := range cfg.ProxyUsers {
			if u.Enabled {
				ids[u.Username] = u.ID
			}
		}
	}
	for i := range rows {
		c := &rows[i]
		if c.Metadata.SourceIP == "127.0.0.1" && c.Metadata.Network == "tcp" {
			_, c.Internal = s.internalPorts.Load(c.Metadata.SourcePort)
		}
		c.Account = ids[c.Metadata.InboundUser]
	}
	s.ranking.observe(now, rows)
}

type checkResult struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// A TLS handshake starts only after the HTTP CONNECT or SOCKS5 tunnel is established.
func (s *Server) checkTunnel(ctx context.Context, proxy *url.URL, target string, t *http.Transport) (bool, bool) {
	var established atomic.Bool
	trace := &httptrace.ClientTrace{TLSHandshakeStart: func() { established.Store(true) }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), "GET", target, nil)
	if err != nil {
		return false, false
	}
	t.DisableKeepAlives = true
	s.useProxy(t, proxy)
	defer t.CloseIdleConnections()
	resp, err := t.RoundTrip(req)
	if err != nil {
		return established.Load(), false
	}
	resp.Body.Close()
	return established.Load(), resp.StatusCode >= 200 && resp.StatusCode < 400
}

func (s *Server) handleSelfCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input struct{ ID string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
		writeJSON(w, 400, map[string]string{"error": "自检参数无效"})
		return
	}
	select {
	case s.probes <- struct{}{}:
		defer func() { <-s.probes }()
	default:
		writeJSON(w, 429, map[string]string{"error": "测试繁忙"})
		return
	}
	cfg := s.store.GetSettings()
	if cfg.ProxyAuthEnabled || input.ID != "" {
		found := false
		for _, u := range cfg.ProxyUsers {
			if cfg.ProxyAuthEnabled && u.ID == input.ID && u.Enabled {
				cfg.ProxyUsername, cfg.ProxyPassword = u.Username, u.Password
				found = true
				break
			}
		}
		if !found {
			writeJSON(w, 400, map[string]string{"error": "请选择启用中的代理用户"})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	results := []checkResult{}
	check := func(name string, ok bool, success, failure string) {
		msg := success
		if !ok {
			msg = failure
		}
		results = append(results, checkResult{name, ok, msg})
	}
	running := s.mihomo.GetStatus(ctx).Running
	check("内核状态", running, "运行中", "请检查内核状态和配置")
	check("局域网访问", cfg.AllowLan, "已开启", "请在设置中开启允许局域网设备连接")
	if running {
		proxy := proxyAddress(cfg)
		conn, err := net.DialTimeout("tcp", proxy.Host, 2*time.Second)
		check("混合端口", err == nil, strconv.Itoa(cfg.MixedPort)+" 可连接", "请检查内核监听和端口占用")
		if err == nil {
			conn.Close()
			dns := make(chan bool, 1)
			go func() {
				ips, err := net.DefaultResolver.LookupHost(ctx, "www.cloudflare.com")
				dns <- err == nil && len(ips) > 0
			}()
			type outcome struct{ tunnel, network bool }
			run := func(scheme string) <-chan outcome {
				ch := make(chan outcome, 1)
				p := *proxy
				p.Scheme = scheme
				go func() { a, b := s.checkTunnel(ctx, &p, sites["Cloudflare"], &http.Transport{}); ch <- outcome{a, b} }()
				return ch
			}
			httpTest, socksTest := run("http"), run("socks5")
			h, k := <-httpTest, <-socksTest
			check("HTTP CONNECT", h.tunnel, "已建立连接", "请检查认证、分流规则或上游连接")
			check("SOCKS5", k.tunnel, "已建立连接", "请检查认证、分流规则或上游连接")
			if cfg.ProxyAuthEnabled {
				check("所选账号", h.tunnel && k.tunnel, "两种协议均已连通", "未能完成双协议验证")
			}
			check("容器 DNS", <-dns, "解析正常", "无法解析 www.cloudflare.com")
			results = append(results, networkCheck(h.network, k.network))
		}
	}
	writeJSON(w, 200, results)
}

func networkCheck(httpOK, socksOK bool) checkResult {
	msg := "外网访问失败，请检查网络或分流规则"
	switch {
	case httpOK && socksOK:
		msg = "HTTP 和 SOCKS5 均可访问外网"
	case httpOK:
		msg = "HTTP 正常，SOCKS5 访问失败"
	case socksOK:
		msg = "SOCKS5 正常，HTTP 访问失败"
	}
	return checkResult{"外网连通性", httpOK && socksOK, msg}
}
