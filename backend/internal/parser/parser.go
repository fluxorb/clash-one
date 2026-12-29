package parser

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

	links := func(text, format string) *ParseResult {
		proxies, warnings := parseURILines(text, prefix)
		return &ParseResult{Format: format, Proxies: proxies, Warnings: warnings}
	}
	if looksLikeURIList(trimmed) {
		result := links(trimmed, "uri-list")
		if len(result.Proxies) == 0 {
			return nil, fmt.Errorf("未解析出有效节点（%s）", strings.Join(result.Warnings, "; "))
		}
		return result, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(trimmed), &doc); err == nil {
		rawNodes, _ := doc["proxies"].([]any)
		proxies := make([]map[string]any, 0, len(rawNodes))
		renamed := make(map[string]string)
		for _, item := range rawNodes {
			node, ok := item.(map[string]any)
			if !ok {
				continue
			}
			cp := maps.Clone(node)
			if name, ok := cp["name"].(string); ok && !strings.HasPrefix(name, prefix) {
				cp["name"] = prefix + name
				renamed[name] = prefix + name
			}
			proxies = append(proxies, cp)
		}
		if len(renamed) > 0 {
			rewriteReferences(doc, proxies, renamed)
		}
		if _, providers := doc["proxy-providers"]; len(proxies) > 0 || providers {
			return &ParseResult{Format: "clash-yaml", Proxies: proxies, RawYAML: doc}, nil
		}
	}
	if decoded, ok := decodeBase64Flexible(trimmed); ok && looksLikeURIList(decoded) {
		if result := links(decoded, "base64"); len(result.Proxies) > 0 {
			return result, nil
		}
	}
	if result := links(trimmed, "uri-list"); len(result.Proxies) > 0 {
		return result, nil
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
	scheme, _, ok := strings.Cut(lower, "://")
	if !ok {
		return nil, errors.New("不支持的协议前缀")
	}
	switch scheme {
	case "vmess":
		return parseVMess(uri)
	case "ss":
		return parseSS(uri)
	case "hy2":
		scheme, uri = "hysteria2", "hysteria2://"+uri[6:]
	case "socks":
		scheme = "socks5"
	case "https":
		scheme = "http"
	case "vless", "trojan", "hysteria2", "tuic", "socks5", "http":
	default:
		return nil, errors.New("不支持的协议前缀")
	}
	return parseURLProxy(uri, scheme)
}

// These protocols share URL authority, fragment naming and TLS query options.
func parseURLProxy(raw, kind string) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	host, user := u.Hostname(), u.User.Username()
	port, err := strconv.Atoi(u.Port())
	label := strings.ToUpper(kind)
	var credential string
	switch kind {
	case "tuic", "vless":
		credential = "uuid"
	case "trojan":
		label, credential = "Trojan", "password"
	case "hysteria2":
		label, credential = "Hysteria2", "password"
	}
	if host == "" || err != nil || (credential != "" && user == "") {
		if kind == "http" {
			return nil, errors.New("HTTP 代理链接缺少 server 或 port")
		}
		if credential != "" {
			credential += "、"
		}
		return nil, fmt.Errorf("%s 链接缺少 %sserver 或 port", label, credential)
	}
	if kind == "hysteria2" {
		label = "HY2"
	}
	name := decodeFragment(u.Fragment, fmt.Sprintf("%s-%s:%d", label, host, port))
	p := map[string]any{"name": name, "type": kind, "server": host, "port": port}
	if kind == "socks5" || kind == "trojan" || kind == "vless" {
		p["udp"] = true
	}
	if credential == "" {
		if u.Scheme == "https" {
			p["tls"] = true
		}
		if user != "" {
			p["username"] = user
			if password, ok := u.User.Password(); ok {
				p["password"] = password
			}
		}
		return p, nil
	}
	p[credential] = user
	q := u.Query()
	option := func(key, value string) {
		if value != "" {
			p[key] = value
		}
	}
	sniKey, sni, insecure := "sni", q.Get("sni"), "allowInsecure"
	security := strings.ToLower(q.Get("security"))
	if kind == "vless" || kind == "trojan" {
		sni = firstNonEmpty(sni, q.Get("peer"))
		option("client-fingerprint", firstNonEmpty(q.Get("fp"), q.Get("fingerprint")))
		network := strings.ToLower(firstNonEmpty(q.Get("type"), "tcp"))
		if kind == "vless" && network == "tcp" {
			p["network"] = network
		}
		applyTransport(p, network, q)
	}
	switch kind {
	case "tuic":
		insecure = "allow_insecure"
		p["password"], _ = u.User.Password()
		option("congestion-controller", q.Get("congestion_control"))
		option("udp-relay-mode", q.Get("udp_relay_mode"))
	case "hysteria2":
		if obfs := q.Get("obfs"); obfs != "" {
			p["obfs"] = obfs
			option("obfs-password", q.Get("obfs-password"))
		}
	case "vless":
		option("flow", q.Get("flow"))
		if security != "tls" && security != "reality" {
			return p, nil
		}
		sniKey = "servername"
		p["tls"] = true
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
	option(sniKey, sni)
	if alpn := q.Get("alpn"); alpn != "" {
		p["alpn"] = splitCSV(alpn)
	}
	if isTrue(q.Get(insecure)) || isTrue(q.Get("insecure")) {
		p["skip-cert-verify"] = true
	}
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

func applyTransport(p map[string]any, netType string, q url.Values) {
	switch netType {
	case "grpc":
		p["network"] = "grpc"
		if sn := firstNonEmpty(q.Get("serviceName"), q.Get("path")); sn != "" {
			p["grpc-opts"] = map[string]any{"grpc-service-name": sn}
		}
	case "ws", "httpupgrade", "h2", "http":
		network := "ws"
		opts := map[string]any{}
		if path := q.Get("path"); path != "" {
			opts["path"] = path
		}
		host := q.Get("host")
		if netType == "h2" || netType == "http" {
			network = "h2"
			if host != "" {
				opts["host"] = splitCSV(host)
			}
		} else if host != "" {
			opts["headers"] = map[string]any{"Host": host}
		}
		if netType == "httpupgrade" {
			opts["v2ray-http-upgrade"] = true
		}
		p["network"] = network
		if len(opts) > 0 {
			p[network+"-opts"] = opts
		}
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
