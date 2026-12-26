package generator

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"mihomo-verge/internal/official"
	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

var unicodeEscapeRe = regexp.MustCompile(`\\U([0-9A-Fa-f]{8})`)

// unescapeEmojiYAML converts yaml.v3's \U000xxxxx escapes back to literal UTF-8 emoji
// so generated config.yaml stays human-readable in YAML preview and editors.
func unescapeEmojiYAML(b []byte) []byte {
	return unicodeEscapeRe.ReplaceAllFunc(b, func(match []byte) []byte {
		hexStr := string(match[2:])
		code, err := strconv.ParseInt(hexStr, 16, 32)
		if err != nil || code <= 0xFFFF || code > 0x10FFFF {
			return match
		}
		return []byte(string(rune(code)))
	})
}

type regionSpec struct {
	name    string
	pattern string
	re      *regexp.Regexp
}

var regionalSpecs = []regionSpec{
	{
		name:    "🇭🇰 香港节点",
		pattern: `(?i)(香港|港|🇭🇰|\bhk\b|hong\s?kong)`,
		re:      regexp.MustCompile(`(?i)(香港|港|🇭🇰|\bhk\b|hong\s?kong)`),
	},
	{
		name:    "🇹🇼 台湾节点",
		pattern: `(?i)(台湾|台灣|🇹🇼|\btw\b|taiwan|taipei)`,
		re:      regexp.MustCompile(`(?i)(台湾|台灣|🇹🇼|\btw\b|taiwan|taipei)`),
	},
	{
		name:    "🇯🇵 日本节点",
		pattern: `(?i)(日本|东京|大阪|🇯🇵|\bjp\b|japan|tokyo|osaka)`,
		re:      regexp.MustCompile(`(?i)(日本|东京|大阪|🇯🇵|\bjp\b|japan|tokyo|osaka)`),
	},
	{
		name:    "🇸🇬 新加坡节点",
		pattern: `(?i)(新加坡|狮城|🇸🇬|\bsg\b|singapore)`,
		re:      regexp.MustCompile(`(?i)(新加坡|狮城|🇸🇬|\bsg\b|singapore)`),
	},
	{
		name:    "🇺🇲 美国节点",
		pattern: `(?i)(美国|美國|洛杉矶|硅谷|圣何塞|西雅图|纽约|🇺🇲|🇺🇸|\bus\b|\busa\b|united\s?states|america)`,
		re:      regexp.MustCompile(`(?i)(美国|美國|洛杉矶|硅谷|圣何塞|西雅图|纽约|🇺🇲|🇺🇸|\bus\b|\busa\b|united\s?states|america)`),
	},
	{
		name:    "🇪🇺 欧洲节点",
		pattern: `(?i)(英国|德国|法国|荷兰|瑞士|瑞典|芬兰|挪威|意大利|西班牙|爱尔兰|波兰|🇬🇧|🇩🇪|🇫🇷|🇳🇱|🇨🇭|🇪🇺|\buk\b|\bde\b|\bfr\b|\bnl\b|london|frankfurt|paris|amsterdam|europe)`,
		re:      regexp.MustCompile(`(?i)(英国|德国|法国|荷兰|瑞士|瑞典|芬兰|挪威|意大利|西班牙|爱尔兰|波兰|🇬🇧|🇩🇪|🇫🇷|🇳🇱|🇨🇭|🇪🇺|\buk\b|\bde\b|\bfr\b|\bnl\b|london|frankfurt|paris|amsterdam|europe)`),
	},
}

// GenerateConfig produces the final mihomo config.yaml bytes from the active profile
// (or a clean standby config when profile is nil) and global settings.
func GenerateConfig(profile *store.Profile, settings store.Settings, controllerAddr string) ([]byte, error) {
	var cfg map[string]any

	if profile != nil && profile.RawContent != "" {
		parsed, err := parser.ParseContent(profile.RawContent, profile.Prefix)
		if err != nil {
			return nil, fmt.Errorf("解析配置失败: %w", err)
		}

		if parsed.Format == "clash-yaml" && !profile.UseTemplate && parsed.RawYAML != nil {
			// Preserve subscription's own proxy-groups and rules
			cfg = make(map[string]any, len(parsed.RawYAML))
			for k, v := range parsed.RawYAML {
				cfg[k] = v
			}
			if len(parsed.Proxies) > 0 {
				cfg["proxies"] = parsed.Proxies
			}
		} else {
			tpl := profile.Template
			if tpl == "" {
				tpl = store.TemplateACL4SSR
			}
			cfg = buildTemplateConfig(parsed.Proxies, tpl)
		}
	} else {
		// Standby config so mihomo starts cleanly even before any profile is added
		cfg = buildTemplateConfig(nil, store.TemplateACL4SSR)
	}

	applyRuntimeSettings(cfg, settings, controllerAddr)

	out, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("生成 YAML 失败: %w", err)
	}
	return unescapeEmojiYAML(out), nil
}

func applyRuntimeSettings(cfg map[string]any, s store.Settings, controllerAddr string) {
	if s.MixedPort <= 0 {
		s.MixedPort = 7890
	}
	if s.Mode == "" {
		s.Mode = "rule"
	}
	if s.LogLevel == "" {
		s.LogLevel = "info"
	}
	if s.TunStack == "" {
		s.TunStack = "mixed"
	}

	cfg["mixed-port"] = s.MixedPort
	cfg["allow-lan"] = s.AllowLan
	cfg["ipv6"] = s.IPv6
	cfg["mode"] = s.Mode
	cfg["log-level"] = s.LogLevel
	cfg["unified-delay"] = s.UnifiedDelay
	cfg["tcp-concurrent"] = s.TCPConcurrent
	cfg["external-controller"] = controllerAddr
	cfg["secret"] = s.ControllerSecret
	cfg["find-process-mode"] = "strict"
	// Remove deprecated top-level field if present in imported Clash YAML
	delete(cfg, "global-client-fingerprint")

	cfg["geodata-mode"] = true
	cfg["geo-auto-update"] = false
	const geoBase = official.GeoBase
	cfg["geox-url"] = map[string]any{
		"geoip":   geoBase + "geoip.dat",
		"geosite": geoBase + "geosite.dat",
		"mmdb":    geoBase + "geoip.metadb",
		"asn":     geoBase + "GeoLite2-ASN.mmdb",
	}

	cfg["profile"] = map[string]any{
		"store-selected": true,
		"store-fake-ip":  true,
	}

	if _, ok := cfg["sniffer"]; !ok {
		cfg["sniffer"] = map[string]any{
			"enable": true,
			"sniff": map[string]any{
				"HTTP": map[string]any{"ports": []any{80, "8080-8880"}, "override-destination": true},
				"TLS":  map[string]any{"ports": []any{443, 8443}},
				"QUIC": map[string]any{"ports": []any{443, 8443}},
			},
			"skip-domain": []string{"Mijia Cloud", "+.push.apple.com"},
		}
	}

	dnsMode := "redir-host"
	if s.FakeIP {
		dnsMode = "fake-ip"
	}
	if _, ok := cfg["dns"]; !ok {
		cnDNS := []string{
			"https://doh.pub/dns-query",
			"https://dns.alidns.com/dns-query",
		}
		foreignDNS := []string{
			"https://cloudflare-dns.com/dns-query",
			"https://dns.google/dns-query",
		}
		cfg["dns"] = map[string]any{
			"enable":        true,
			"ipv6":          s.IPv6,
			"enhanced-mode": dnsMode,
			"fake-ip-range": "198.18.0.1/16",
			"respect-rules": true,
			"fake-ip-filter": []string{
				"*.lan",
				"*.local",
				"+.msftconnecttest.com",
				"+.msftncsi.com",
				"localhost.ptlogin2.qq.com",
				"+.market.xiaomi.com",
				"time.*.com",
				"time.*.gov",
				"time.*.edu.cn",
				"time.*.apple.com",
				"ntp.*.com",
				"+.pool.ntp.org",
				"stun.*.*",
				"stun.*.*.*",
				"+.stun.*.*",
				"+.stun.*.*.*",
			},
			"default-nameserver": []string{
				"223.5.5.5",
				"119.29.29.29",
			},
			"proxy-server-nameserver": cnDNS,
			"nameserver":              foreignDNS,
			"nameserver-policy": map[string]any{
				"geosite:cn,private":      cnDNS,
				"geosite:geolocation-!cn": foreignDNS,
			},
		}
	}

	if s.TunEnable {
		cfg["tun"] = map[string]any{
			"enable":                true,
			"stack":                 s.TunStack,
			"dns-hijack":            []string{"any:53", "tcp://any:53"},
			"auto-route":            true,
			"auto-detect-interface": true,
			"strict-route":          true,
		}
	} else {
		cfg["tun"] = map[string]any{
			"enable": false,
		}
	}
}

func buildTemplateConfig(proxies []map[string]any, templateName string) map[string]any {
	hasRemoteNodes := len(proxies) > 0
	var groups []map[string]any

	if !hasRemoteNodes {
		groups = []map[string]any{
			{"name": "🚀 节点选择", "type": "select", "proxies": []string{"DIRECT"}},
			{"name": "🎯 全球直连", "type": "select", "proxies": []string{"DIRECT"}},
			{"name": "🐟 漏网之鱼", "type": "select", "proxies": []string{"🚀 节点选择", "DIRECT"}},
		}
	} else if templateName == store.TemplateRegionalAuto {
		groups = buildRegionalAutoGroups(proxies)
	} else {
		groups = buildACL4SSRGroups()
	}

	rules := buildNativeRules(hasRemoteNodes)

	outProxies := proxies
	if outProxies == nil {
		outProxies = []map[string]any{}
	}
	return map[string]any{
		"proxies":      outProxies,
		"proxy-groups": groups,
		"rules":        rules,
	}
}

// buildACL4SSRGroups builds the ACL4SSR Enhanced template without country/region sub-groups.
func buildACL4SSRGroups() []map[string]any {
	return []map[string]any{
		{
			"name":        "🚀 节点选择",
			"type":        "select",
			"proxies":     []string{"♻️ 自动选择", "DIRECT"},
			"include-all": true,
		},
		{
			"name":        "♻️ 自动选择",
			"type":        "url-test",
			"include-all": true,
			"url":         "https://www.gstatic.com/generate_204",
			"interval":    300,
			"tolerance":   50,
		},
		{
			"name":        "🤖 AI 服务",
			"type":        "select",
			"proxies":     []string{"🚀 节点选择", "♻️ 自动选择"},
			"include-all": true,
		},
		{
			"name":        "🐱 GitHub",
			"type":        "select",
			"proxies":     []string{"🚀 节点选择", "♻️ 自动选择", "🎯 全球直连"},
			"include-all": true,
		},
		{
			"name":        "📲 电报信息",
			"type":        "select",
			"proxies":     []string{"🚀 节点选择", "♻️ 自动选择"},
			"include-all": true,
		},
		{
			"name":        "🌍 国外媒体",
			"type":        "select",
			"proxies":     []string{"🚀 节点选择", "♻️ 自动选择"},
			"include-all": true,
		},
		{
			"name":    "Ⓜ️ 微软服务",
			"type":    "select",
			"proxies": []string{"🎯 全球直连", "🚀 节点选择", "♻️ 自动选择"},
		},
		{
			"name":    "🍎 苹果服务",
			"type":    "select",
			"proxies": []string{"🎯 全球直连", "🚀 节点选择", "♻️ 自动选择"},
		},
		{
			"name":    "🎯 全球直连",
			"type":    "select",
			"proxies": []string{"DIRECT", "🚀 节点选择"},
		},
		{
			"name":    "🛑 全球拦截",
			"type":    "select",
			"proxies": []string{"REJECT", "DIRECT"},
		},
		{
			"name":    "🐟 漏网之鱼",
			"type":    "select",
			"proxies": []string{"🚀 节点选择", "♻️ 自动选择", "🎯 全球直连"},
		},
	}
}

// buildRegionalAutoGroups builds the Global Regional Auto-Routing template with
// dynamic url-test region sub-groups (omitting regions with no matching nodes).
func buildRegionalAutoGroups(proxies []map[string]any) []map[string]any {
	activeRegions := make([]regionSpec, 0, len(regionalSpecs))
	matchedCount := make([]int, len(regionalSpecs))
	hasOther := false

	for _, p := range proxies {
		name, _ := p["name"].(string)
		matched := false
		for i, spec := range regionalSpecs {
			if spec.re.MatchString(name) {
				matchedCount[i]++
				matched = true
			}
		}
		if !matched {
			hasOther = true
		}
	}

	regionNames := make([]string, 0, len(regionalSpecs)+1)
	excludePatterns := make([]string, 0, len(regionalSpecs))
	for i, spec := range regionalSpecs {
		excludePatterns = append(excludePatterns, strings.TrimPrefix(spec.pattern, "(?i)"))
		if matchedCount[i] > 0 {
			activeRegions = append(activeRegions, spec)
			regionNames = append(regionNames, spec.name)
		}
	}
	if hasOther {
		regionNames = append(regionNames, "🌐 其它地区")
	}

	mainCandidates := make([]string, 0, len(regionNames)+3)
	mainCandidates = append(mainCandidates, "♻️ 自动选择")
	mainCandidates = append(mainCandidates, regionNames...)
	mainCandidates = append(mainCandidates, "📋 全部节点", "DIRECT")

	serviceCandidates := make([]string, 0, len(regionNames)+3)
	serviceCandidates = append(serviceCandidates, "🚀 节点选择")
	serviceCandidates = append(serviceCandidates, regionNames...)
	serviceCandidates = append(serviceCandidates, "♻️ 自动选择", "📋 全部节点")

	groups := []map[string]any{
		{"name": "🚀 节点选择", "type": "select", "proxies": mainCandidates},
		{
			"name":        "♻️ 自动选择",
			"type":        "url-test",
			"include-all": true,
			"url":         "https://www.gstatic.com/generate_204",
			"interval":    300,
			"tolerance":   50,
		},
		{"name": "🤖 AI 服务", "type": "select", "proxies": serviceCandidates},
		{"name": "🐱 GitHub", "type": "select", "proxies": append(append([]string{}, serviceCandidates...), "🎯 全球直连")},
		{"name": "📲 电报信息", "type": "select", "proxies": serviceCandidates},
		{"name": "🌍 国外媒体", "type": "select", "proxies": serviceCandidates},
		{"name": "Ⓜ️ 微软服务", "type": "select", "proxies": []string{"🎯 全球直连", "🚀 节点选择", "♻️ 自动选择"}},
		{"name": "🍎 苹果服务", "type": "select", "proxies": []string{"🎯 全球直连", "🚀 节点选择", "♻️ 自动选择"}},
		{"name": "🎯 全球直连", "type": "select", "proxies": []string{"DIRECT", "🚀 节点选择"}},
		{"name": "🛑 全球拦截", "type": "select", "proxies": []string{"REJECT", "DIRECT"}},
		{"name": "🐟 漏网之鱼", "type": "select", "proxies": []string{"🚀 节点选择", "♻️ 自动选择", "🎯 全球直连"}},
	}

	for _, spec := range activeRegions {
		groups = append(groups, map[string]any{
			"name":        spec.name,
			"type":        "url-test",
			"include-all": true,
			"filter":      spec.pattern,
			"url":         "https://www.gstatic.com/generate_204",
			"interval":    300,
			"tolerance":   50,
		})
	}

	if hasOther {
		groups = append(groups, map[string]any{
			"name":           "🌐 其它地区",
			"type":           "url-test",
			"include-all":    true,
			"exclude-filter": "(?i)(" + strings.Join(excludePatterns, "|") + ")",
			"url":            "https://www.gstatic.com/generate_204",
			"interval":       300,
			"tolerance":      50,
		})
	}

	groups = append(groups, map[string]any{
		"name":        "📋 全部节点",
		"type":        "select",
		"include-all": true,
	})

	return groups
}

func buildNativeRules(hasRemoteNodes bool) []string {
	rules := []string{
		"GEOSITE,private,DIRECT",
		"GEOIP,lan,DIRECT,no-resolve",
	}
	if !hasRemoteNodes {
		return append(rules, "MATCH,DIRECT")
	}
	return append(rules,
		"GEOSITE,category-ads-all,🛑 全球拦截",
		"GEOSITE,category-ai-!cn,🤖 AI 服务",
		"GEOSITE,openai,🤖 AI 服务",
		"GEOSITE,anthropic,🤖 AI 服务",
		"GEOSITE,google-gemini,🤖 AI 服务",
		"GEOSITE,telegram,📲 电报信息",
		"GEOIP,telegram,📲 电报信息,no-resolve",
		"GEOSITE,youtube,🌍 国外媒体",
		"GEOSITE,netflix,🌍 国外媒体",
		"GEOIP,netflix,🌍 国外媒体,no-resolve",
		"GEOSITE,disney,🌍 国外媒体",
		"GEOSITE,spotify,🌍 国外媒体",
		"GEOSITE,bahamut,🌍 国外媒体",
		"GEOSITE,github,🐱 GitHub",
		"GEOSITE,microsoft@cn,🎯 全球直连",
		"GEOSITE,microsoft,Ⓜ️ 微软服务",
		"GEOSITE,apple@cn,🎯 全球直连",
		"GEOSITE,apple,🍎 苹果服务",
		"GEOSITE,google,🚀 节点选择",
		"GEOIP,google,🚀 节点选择,no-resolve",
		"GEOSITE,geolocation-!cn,🚀 节点选择",
		"GEOSITE,cn,🎯 全球直连",
		"GEOIP,cn,🎯 全球直连",
		"MATCH,🐟 漏网之鱼",
	)
}
