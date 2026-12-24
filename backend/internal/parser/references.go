package parser

import "strings"

// Only rewrite outbound references, never rule match expressions, provider
// names or substrings in unrelated identifiers.
func rewriteReferences(doc map[string]any, nodes []map[string]any, names map[string]string) {
	replace := func(obj map[string]any, key string) {
		if v, ok := obj[key].(string); ok && names[v] != "" {
			obj[key] = names[v]
		}
	}
	for _, node := range nodes {
		replace(node, "dialer-proxy")
	}
	groups, _ := doc["proxy-groups"].([]any)
	for _, g := range groups {
		group, _ := g.(map[string]any)
		proxies, _ := group["proxies"].([]any)
		for i, raw := range proxies {
			if v, ok := raw.(string); ok && names[v] != "" {
				proxies[i] = names[v]
			}
		}
	}
	for _, section := range []string{"proxy-providers", "rule-providers"} {
		providers, _ := doc[section].(map[string]any)
		for _, entry := range providers {
			provider, _ := entry.(map[string]any)
			replace(provider, "proxy")
			overrides, _ := provider["override"].(map[string]any)
			replace(overrides, "dialer-proxy")
		}
	}
	rewriteRules := func(raw any) {
		rules, _ := raw.([]any)
		for i, item := range rules {
			line, ok := item.(string)
			if !ok {
				continue
			}
			fields := strings.Split(line, ",")
			if len(fields) < 2 || strings.EqualFold(strings.TrimSpace(fields[0]), "SUB-RULE") {
				continue
			}
			last := len(fields) - 1
			for last > 1 {
				flag := strings.TrimSpace(fields[last])
				if !strings.EqualFold(flag, "no-resolve") && !strings.EqualFold(flag, "src") {
					break
				}
				last--
			}
			if name := names[strings.TrimSpace(fields[last])]; name != "" {
				fields[last] = name
				rules[i] = strings.Join(fields, ",")
			}
		}
	}
	rewriteRules(doc["rules"])
	sub, _ := doc["sub-rules"].(map[string]any)
	for _, r := range sub {
		rewriteRules(r)
	}
}
