package parser

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParseResult represents the normalized output of parsing either a Clash YAML,
// a Base64-encoded node subscription, or raw proxy share links.
type ParseResult struct {
	Format   string           `json:"format"` // "clash-yaml" | "base64" | "uri-list"
	Proxies  []map[string]any `json:"proxies"`
	RawYAML  map[string]any   `json:"-"`
	Warnings []string         `json:"warnings,omitempty"`
}

// ParseContent automatically detects and parses Clash YAML, Base64 subscriptions,
// or newline-separated share URIs (vless, vmess, trojan, ss, hysteria2, hy2, tuic, socks5, http).
func ParseContent(raw string, prefix string) (*ParseResult, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("订阅或节点内容为空")
	}

	// 1. Try direct URI lines first if it clearly starts with a known scheme
	if looksLikeURIList(trimmed) {
		proxies, warnings := parseURILines(trimmed, prefix)
		if len(proxies) == 0 {
			return nil, fmt.Errorf("未解析出有效节点（%s）", strings.Join(warnings, "; "))
		}
		return &ParseResult{
			Format:   "uri-list",
			Proxies:  proxies,
			Warnings: warnings,
		}, nil
	}

	// 2. Try Clash YAML if it contains proxies or proxy-providers
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(trimmed), &doc); err == nil && doc != nil {
		if rawProxies, ok := doc["proxies"].([]any); ok && len(rawProxies) > 0 {
			proxies := make([]map[string]any, 0, len(rawProxies))
			renamed := make(map[string]string)
			for _, item := range rawProxies {
				if m, ok := item.(map[string]any); ok {
					cp := cloneMap(m)
					if prefix != "" {
						if name, ok := cp["name"].(string); ok && !strings.HasPrefix(name, prefix) {
							cp["name"] = prefix + name
							renamed[name] = prefix + name
						}
					}
					proxies = append(proxies, cp)
				}
			}
			if len(proxies) > 0 {
				if len(renamed) > 0 {
					rewriteReferences(doc, proxies, renamed)
				}
				return &ParseResult{
					Format:  "clash-yaml",
					Proxies: proxies,
					RawYAML: doc,
				}, nil
			}
		}
		if _, hasProviders := doc["proxy-providers"]; hasProviders {
			return &ParseResult{
				Format:  "clash-yaml",
				Proxies: []map[string]any{},
				RawYAML: doc,
			}, nil
		}
	}

	// 3. Try Base64 decoding (standard, raw, URL-safe)
	if decoded, ok := decodeBase64Flexible(trimmed); ok && looksLikeURIList(decoded) {
		proxies, warnings := parseURILines(decoded, prefix)
		if len(proxies) > 0 {
			return &ParseResult{
				Format:   "base64",
				Proxies:  proxies,
				Warnings: warnings,
			}, nil
		}
	}

	// 4. Fallback: scan all lines for any embedded proxy URIs
	proxies, warnings := parseURILines(trimmed, prefix)
	if len(proxies) > 0 {
		return &ParseResult{
			Format:   "uri-list",
			Proxies:  proxies,
			Warnings: warnings,
		}, nil
	}

	return nil, errors.New("无法识别的内容格式：既不是有效的 Clash YAML，也未找到可解析的节点链接（支持 vless/vmess/trojan/ss/hysteria2/tuic/socks5/http 及 Base64 订阅）")
}

func looksLikeURIList(s string) bool {
	schemes := []string{"vless://", "vmess://", "trojan://", "ss://", "hysteria2://", "hy2://", "tuic://", "socks5://", "socks://", "http://", "https://"}
	for _, line := range strings.Split(s, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		lower := strings.ToLower(l)
		for _, sc := range schemes {
			if strings.HasPrefix(lower, sc) {
				return true
			}
		}
		return false
	}
	return false
}

func parseURILines(content string, prefix string) ([]map[string]any, []string) {
	var proxies []map[string]any
	var warnings []string
	usedNames := make(map[string]int)

	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p, err := ParseSingleURI(line)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("第 %d 行解析跳过: %v", idx+1, err))
			continue
		}
		name, _ := p["name"].(string)
		if name == "" {
			name = fmt.Sprintf("%v-%v", p["type"], p["server"])
		}
		if prefix != "" && !strings.HasPrefix(name, prefix) {
			name = prefix + name
		}
		if count, exists := usedNames[name]; exists {
			usedNames[name] = count + 1
			name = fmt.Sprintf("%s #%d", name, count+1)
		} else {
			usedNames[name] = 1
		}
		p["name"] = name
		proxies = append(proxies, p)
	}
	return proxies, warnings
}

// ParseSingleURI parses one proxy share link into a mihomo proxy map.
func ParseSingleURI(uri string) (map[string]any, error) {
	lower := strings.ToLower(uri)
	if strings.HasPrefix(lower, "proxy:") {
		uri = uri[len("proxy:"):]
		lower = lower[len("proxy:"):]
	}
	switch {
	case strings.HasPrefix(lower, "vless://"):
		return parseVLESS(uri)
	case strings.HasPrefix(lower, "vmess://"):
		return parseVMess(uri)
	case strings.HasPrefix(lower, "trojan://"):
		return parseTrojan(uri)
	case strings.HasPrefix(lower, "ss://"):
		return parseSS(uri)
	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		return parseHysteria2(uri)
	case strings.HasPrefix(lower, "tuic://"):
		return parseTUIC(uri)
	case strings.HasPrefix(lower, "socks5://"), strings.HasPrefix(lower, "socks://"):
		return parseSocks5(uri)
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return parseHTTP(uri)
	default:
		return nil, errors.New("不支持的协议前缀")
	}
}

func parseVLESS(raw string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	uuid := u.User.Username()
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if uuid == "" || host == "" || err != nil {
		return nil, errors.New("VLESS 链接缺少 uuid、server 或 port")
	}
	q := u.Query()
	name := decodeFragment(u.Fragment, fmt.Sprintf("VLESS-%s:%d", host, port))

	p := map[string]any{
		"name":   name,
		"type":   "vless",
		"server": host,
		"port":   port,
		"uuid":   uuid,
		"udp":    true,
	}
	if flow := q.Get("flow"); flow != "" {
		p["flow"] = flow
	}
	if fp := firstNonEmpty(q.Get("fp"), q.Get("fingerprint")); fp != "" {
		p["client-fingerprint"] = fp
	}

	security := strings.ToLower(q.Get("security"))
	if security == "tls" || security == "reality" {
		p["tls"] = true
		if sni := firstNonEmpty(q.Get("sni"), q.Get("peer")); sni != "" {
			p["servername"] = sni
		}
		if alpn := q.Get("alpn"); alpn != "" {
			p["alpn"] = splitCSV(alpn)
		}
		if isTrue(q.Get("allowInsecure")) || isTrue(q.Get("insecure")) {
			p["skip-cert-verify"] = true
		}
		if security == "reality" {
			ro := map[string]any{}
			if pbk := q.Get("pbk"); pbk != "" {
				ro["public-key"] = pbk
			}
			if sid := q.Get("sid"); sid != "" {
				ro["short-id"] = sid
			}
			if q.Has("support-x25519mlkem768") {
				ro["support-x25519mlkem768"] = isTrue(q.Get("support-x25519mlkem768"))
			}
			if len(ro) > 0 {
				p["reality-opts"] = ro
			}
		}
	}

	network := strings.ToLower(firstNonEmpty(q.Get("type"), "tcp"))
	if network == "tcp" {
		p["network"] = network
	}
	applyTransport(p, network, q)
	return p, nil
}

type vmessJSON struct {
	V    any    `json:"v"`
	PS   string `json:"ps"`
	Add  string `json:"add"`
	Port any    `json:"port"`
	ID   string `json:"id"`
	Aid  any    `json:"aid"`
	Scy  string `json:"scy"`
	Net  string `json:"net"`
	Type string `json:"type"`
	Host string `json:"host"`
	Path string `json:"path"`
	TLS  string `json:"tls"`
	SNI  string `json:"sni"`
	ALPN string `json:"alpn"`
	FP   string `json:"fp"`
}

func parseVMess(raw string) (map[string]any, error) {
	payload := strings.TrimPrefix(raw, "vmess://")
	payload = strings.TrimPrefix(payload, "VMESS://")
	decoded, ok := decodeBase64Flexible(payload)
	if !ok {
		return nil, errors.New("VMess Base64 解码失败")
	}
	var v vmessJSON
	if err := json.Unmarshal([]byte(decoded), &v); err != nil {
		return nil, fmt.Errorf("VMess JSON 解析失败: %w", err)
	}
	port := anyToInt(v.Port)
	if v.Add == "" || port == 0 || v.ID == "" {
		return nil, errors.New("VMess 缺少 add、port 或 id")
	}
	cipher := firstNonEmpty(v.Scy, "auto")
	name := firstNonEmpty(strings.TrimSpace(v.PS), fmt.Sprintf("VMess-%s:%d", v.Add, port))

	p := map[string]any{
		"name":    name,
		"type":    "vmess",
		"server":  v.Add,
		"port":    port,
		"uuid":    v.ID,
		"alterId": anyToInt(v.Aid),
		"cipher":  cipher,
		"udp":     true,
	}
	if strings.EqualFold(v.TLS, "tls") {
		p["tls"] = true
		if sni := firstNonEmpty(v.SNI, v.Host); sni != "" {
			p["servername"] = sni
		}
		if v.ALPN != "" {
			p["alpn"] = splitCSV(v.ALPN)
		}
		if v.FP != "" {
			p["client-fingerprint"] = v.FP
		}
	}

	netType := strings.ToLower(firstNonEmpty(v.Net, "tcp"))
	q := url.Values{}
	if v.Path != "" {
		q.Set("path", v.Path)
		q.Set("serviceName", v.Path)
	}
	if v.Host != "" {
		q.Set("host", v.Host)
	}
	if v.Type != "" {
		q.Set("headerType", v.Type)
	}
	applyTransport(p, netType, q)
	return p, nil
}

func parseTrojan(raw string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	password := u.User.Username()
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if password == "" || host == "" || err != nil {
		return nil, errors.New("Trojan 链接缺少 password、server 或 port")
	}
	q := u.Query()
	name := decodeFragment(u.Fragment, fmt.Sprintf("Trojan-%s:%d", host, port))
	p := map[string]any{
		"name":     name,
		"type":     "trojan",
		"server":   host,
		"port":     port,
		"password": password,
		"udp":      true,
	}
	if sni := firstNonEmpty(q.Get("sni"), q.Get("peer")); sni != "" {
		p["sni"] = sni
	}
	if alpn := q.Get("alpn"); alpn != "" {
		p["alpn"] = splitCSV(alpn)
	}
	if isTrue(q.Get("allowInsecure")) || isTrue(q.Get("insecure")) {
		p["skip-cert-verify"] = true
	}
	if fp := firstNonEmpty(q.Get("fp"), q.Get("fingerprint")); fp != "" {
		p["client-fingerprint"] = fp
	}
	applyTransport(p, strings.ToLower(firstNonEmpty(q.Get("type"), "tcp")), q)
	return p, nil
}

func parseSS(raw string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	name := decodeFragment(u.Fragment, "")
	var method, password, host string
	var port int

	if u.Host != "" && u.User != nil {
		// SIP002 format: ss://base64(method:password)@host:port#name or ss://method:password@host:port#name
		host = u.Hostname()
		port, err = strconv.Atoi(u.Port())
		if err != nil {
			return nil, errors.New("SS 端口无效")
		}
		if pwd, hasPwd := u.User.Password(); hasPwd {
			method = u.User.Username()
			password = pwd
		} else {
			dec, ok := decodeBase64Flexible(u.User.Username())
			if !ok {
				return nil, errors.New("SS 用户信息 Base64 解码失败")
			}
			parts := strings.SplitN(dec, ":", 2)
			if len(parts) != 2 {
				return nil, errors.New("SS 加密方式与密码格式错误")
			}
			method, password = parts[0], parts[1]
		}
	} else {
		// Legacy format: ss://base64(method:password@host:port)#name
		body := strings.TrimPrefix(raw, "ss://")
		body = strings.TrimPrefix(body, "SS://")
		if idx := strings.Index(body, "#"); idx != -1 {
			name = decodeFragment(body[idx+1:], "")
			body = body[:idx]
		}
		dec, ok := decodeBase64Flexible(body)
		if !ok {
			return nil, errors.New("SS Legacy Base64 解码失败")
		}
		at := strings.LastIndex(dec, "@")
		if at == -1 {
			return nil, errors.New("SS Legacy 格式缺少 @")
		}
		mp := strings.SplitN(dec[:at], ":", 2)
		if len(mp) != 2 {
			return nil, errors.New("SS 加密方式格式错误")
		}
		method, password = mp[0], mp[1]
		h, pStr, splitErr := net.SplitHostPort(dec[at+1:])
		if splitErr != nil {
			return nil, errors.New("SS 主机端口解析失败")
		}
		host = h
		port, err = strconv.Atoi(pStr)
		if err != nil {
			return nil, errors.New("SS 端口无效")
		}
	}

	if name == "" {
		name = fmt.Sprintf("SS-%s:%d", host, port)
	}
	return map[string]any{
		"name":     name,
		"type":     "ss",
		"server":   host,
		"port":     port,
		"cipher":   method,
		"password": password,
		"udp":      true,
	}, nil
}

func parseHysteria2(raw string) (map[string]any, error) {
	norm := raw
	if strings.HasPrefix(strings.ToLower(norm), "hy2://") {
		norm = "hysteria2://" + norm[6:]
	}
	u, err := url.Parse(norm)
	if err != nil {
		return nil, err
	}
	password := u.User.Username()
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if password == "" || host == "" || err != nil {
		return nil, errors.New("Hysteria2 链接缺少 password、server 或 port")
	}
	q := u.Query()
	name := decodeFragment(u.Fragment, fmt.Sprintf("HY2-%s:%d", host, port))
	p := map[string]any{
		"name":     name,
		"type":     "hysteria2",
		"server":   host,
		"port":     port,
		"password": password,
	}
	if sni := q.Get("sni"); sni != "" {
		p["sni"] = sni
	}
	if obfs := q.Get("obfs"); obfs != "" {
		p["obfs"] = obfs
		if obfsPwd := q.Get("obfs-password"); obfsPwd != "" {
			p["obfs-password"] = obfsPwd
		}
	}
	if isTrue(q.Get("insecure")) || isTrue(q.Get("allowInsecure")) {
		p["skip-cert-verify"] = true
	}
	if alpn := q.Get("alpn"); alpn != "" {
		p["alpn"] = splitCSV(alpn)
	}
	return p, nil
}

func parseTUIC(raw string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	uuid := u.User.Username()
	password, _ := u.User.Password()
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if uuid == "" || host == "" || err != nil {
		return nil, errors.New("TUIC 链接缺少 uuid、server 或 port")
	}
	q := u.Query()
	name := decodeFragment(u.Fragment, fmt.Sprintf("TUIC-%s:%d", host, port))
	p := map[string]any{
		"name":     name,
		"type":     "tuic",
		"server":   host,
		"port":     port,
		"uuid":     uuid,
		"password": password,
	}
	if sni := q.Get("sni"); sni != "" {
		p["sni"] = sni
	}
	if cc := q.Get("congestion_control"); cc != "" {
		p["congestion-controller"] = cc
	}
	if udpMode := q.Get("udp_relay_mode"); udpMode != "" {
		p["udp-relay-mode"] = udpMode
	}
	if alpn := q.Get("alpn"); alpn != "" {
		p["alpn"] = splitCSV(alpn)
	}
	if isTrue(q.Get("allow_insecure")) || isTrue(q.Get("insecure")) {
		p["skip-cert-verify"] = true
	}
	return p, nil
}

func parseSocks5(raw string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if host == "" || err != nil {
		return nil, errors.New("SOCKS5 链接缺少 server 或 port")
	}
	name := decodeFragment(u.Fragment, fmt.Sprintf("SOCKS5-%s:%d", host, port))
	p := map[string]any{
		"name":   name,
		"type":   "socks5",
		"server": host,
		"port":   port,
		"udp":    true,
	}
	if u.User != nil && u.User.Username() != "" {
		p["username"] = u.User.Username()
		if pwd, ok := u.User.Password(); ok {
			p["password"] = pwd
		}
	}
	return p, nil
}

func parseHTTP(raw string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if host == "" || err != nil {
		return nil, errors.New("HTTP 代理链接缺少 server 或 port")
	}
	name := decodeFragment(u.Fragment, fmt.Sprintf("HTTP-%s:%d", host, port))
	p := map[string]any{
		"name":   name,
		"type":   "http",
		"server": host,
		"port":   port,
	}
	if strings.EqualFold(u.Scheme, "https") {
		p["tls"] = true
	}
	if u.User != nil && u.User.Username() != "" {
		p["username"] = u.User.Username()
		if pwd, ok := u.User.Password(); ok {
			p["password"] = pwd
		}
	}
	return p, nil
}

func applyTransport(p map[string]any, netType string, q url.Values) {
	switch netType {
	case "ws":
		p["network"] = "ws"
		wsOpts := map[string]any{}
		if path := q.Get("path"); path != "" {
			wsOpts["path"] = path
		}
		if host := q.Get("host"); host != "" {
			wsOpts["headers"] = map[string]any{"Host": host}
		}
		if len(wsOpts) > 0 {
			p["ws-opts"] = wsOpts
		}
	case "grpc":
		p["network"] = "grpc"
		if sn := firstNonEmpty(q.Get("serviceName"), q.Get("path")); sn != "" {
			p["grpc-opts"] = map[string]any{"grpc-service-name": sn}
		}
	case "h2", "http":
		p["network"] = "h2"
		h2Opts := map[string]any{}
		if path := q.Get("path"); path != "" {
			h2Opts["path"] = path
		}
		if host := q.Get("host"); host != "" {
			h2Opts["host"] = splitCSV(host)
		}
		if len(h2Opts) > 0 {
			p["h2-opts"] = h2Opts
		}
	case "httpupgrade":
		p["network"] = "ws"
		wsOpts := map[string]any{"v2ray-http-upgrade": true}
		if path := q.Get("path"); path != "" {
			wsOpts["path"] = path
		}
		if host := q.Get("host"); host != "" {
			wsOpts["headers"] = map[string]any{"Host": host}
		}
		p["ws-opts"] = wsOpts
	}
}

func decodeBase64Flexible(s string) (string, bool) {
	clean := strings.TrimSpace(s)
	clean = strings.ReplaceAll(clean, "\n", "")
	clean = strings.ReplaceAll(clean, "\r", "")
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range encodings {
		if b, err := enc.DecodeString(clean); err == nil && len(b) > 0 {
			return string(b), true
		}
	}
	return "", false
}

func decodeFragment(frag, fallback string) string {
	if frag == "" {
		return fallback
	}
	if dec, err := url.QueryUnescape(frag); err == nil && strings.TrimSpace(dec) != "" {
		return strings.TrimSpace(dec)
	}
	return strings.TrimSpace(frag)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func isTrue(s string) bool {
	l := strings.ToLower(strings.TrimSpace(s))
	return l == "1" || l == "true" || l == "yes"
}

func anyToInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(t))
		return i
	default:
		return 0
	}
}

func cloneMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
