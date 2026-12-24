package server

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

const maxImportBytes = 16 << 20

// Only user-entered source lists are expanded. Never follow links found in a
// fetched response or in arbitrary YAML fields.
var separator = regexp.MustCompile(`(?i)\|[ \t]*((?:sub:|proxy:)?[a-z][a-z0-9+.-]*://)`)
var linkStart = regexp.MustCompile(`(?i)^(?:sub:|proxy:)?[a-z][a-z0-9+.-]*://`)

type source struct {
	value  string
	remote bool
	remark string
}

func splitSources(raw string) ([]source, error) {
	var out []source
	seen := map[string]bool{}
	for _, line := range strings.Split(separator.ReplaceAllString(raw, "\n$1"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(out) == 0 && !linkStart.MatchString(line) {
			return nil, nil // YAML or Base64
		}
		forceSub := strings.HasPrefix(strings.ToLower(line), "sub:")
		forceProxy := strings.HasPrefix(strings.ToLower(line), "proxy:")
		if forceSub || forceProxy {
			line = line[strings.IndexByte(line, ':')+1:]
		}
		lower := strings.ToLower(line)
		web := strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
		if forceSub && !web {
			return nil, fmt.Errorf("订阅地址仅支持 HTTP 和 HTTPS，请每行填写一个地址")
		}
		remote := false
		remark := ""
		if web {
			u, err := url.Parse(line)
			if err != nil || u.Hostname() == "" {
				return nil, fmt.Errorf("第 %d 个地址格式无效", len(out)+1)
			}
			remote = forceSub || (!forceProxy && (u.Port() == "" || u.RawQuery != "" || (u.Path != "" && u.Path != "/")))
			if remote {
				remark = strings.TrimSpace(u.Fragment)
				u.Fragment = ""
				line = u.String()
				if seen[line] {
					continue
				}
				seen[line] = true
				if len(seen) > 32 {
					return nil, fmt.Errorf("单次聚合最多支持 32 个订阅地址")
				}
			}
		}
		out = append(out, source{line, remote, remark})
	}
	return out, nil
}

func (s *Server) parsePaste(ctx context.Context, p *store.Profile) (*parser.ParseResult, error) {
	sources, err := splitSources(p.RawContent)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return parser.ParseContent(p.RawContent, p.Prefix)
	}
	for _, src := range sources {
		if src.remote {
			warnings, err := s.mergeSources(ctx, p, sources)
			if err != nil {
				return nil, err
			}
			result, err := parser.ParseContent(p.RawContent, p.Prefix)
			if err == nil {
				result.Format = p.SourceFormat
				result.Warnings = warnings
			}
			return result, err
		}
	}
	p.RawContent = separator.ReplaceAllString(p.RawContent, "\n$1")
	return parser.ParseContent(p.RawContent, p.Prefix)
}

func (s *Server) fetchRemoteProfile(ctx context.Context, p *store.Profile) ([]string, error) {
	start := time.Now()
	// URL keeps the original list, including fixed links. RawContent is only
	// the last usable snapshot and is never used as input for a refresh.
	sources, err := splitSources(p.URL)
	var warnings []string
	if err == nil {
		switch {
		case len(sources) == 0:
			err = fmt.Errorf("请填写订阅地址或节点链接，每行一条或用 | 分隔")
		case len(sources) == 1 && sources[0].remote:
			tmp := *p
			tmp.URL = sources[0].value
			tmp.SourceUsage = nil
			var result *parser.ParseResult
			result, err = s.fetchOne(ctx, &tmp, nil)
			if err == nil {
				warnings = result.Warnings
				tmp.URL = p.URL
				*p = tmp
			}
		default:
			warnings, err = s.mergeSources(ctx, p, sources)
		}
	}
	p.LastDuration = time.Since(start).Milliseconds()
	if err != nil {
		p.LastStatus = "error"
		p.LastError = err.Error()
	}
	return warnings, err
}

// Keep the previous snapshot until every source succeeds. Prefixing is applied
// later by GenerateConfig, so stored names remain editable.
func (s *Server) mergeSources(ctx context.Context, p *store.Profile, sources []source) ([]string, error) {
	var nodes []map[string]any
	var warnings []string
	var fixed []bool
	var usage []store.SourceUsage
	names := map[string]bool{}
	remoteCount := 0
	total := 0
	for i, src := range sources {
		part := *p
		part.Prefix = ""
		part.RawContent = src.value
		var result *parser.ParseResult
		var err error
		if src.remote {
			part.URL = src.value
			var title string
			result, err = s.fetchOne(ctx, &part, &title)
			if err != nil {
				return nil, fmt.Errorf("第 %d 个来源：%w", i+1, err)
			}
			remoteCount++
			if p.Type == "remote" {
				name := src.displayName(title, remoteCount, names)
				if info := part.UserInfo; info != nil && (info.Total > 0 || info.Expire > 0) {
					usage = append(usage, store.SourceUsage{Name: name, SubscriptionInfo: *info})
				}
			}
		} else {
			node, parseErr := parser.ParseSingleURI(src.value)
			if parseErr != nil {
				return nil, fmt.Errorf("第 %d 个来源不是有效的节点链接，请检查格式", i+1)
			}
			result = &parser.ParseResult{Proxies: []map[string]any{node}}
		}
		total += len(part.RawContent)
		if total > maxImportBytes {
			return nil, fmt.Errorf("聚合内容超过 16 MiB")
		}
		if err != nil || len(result.Proxies) == 0 {
			return nil, fmt.Errorf("第 %d 个来源没有可合并的节点，请检查链接或单独导入提供商配置", i+1)
		}
		warnings = append(warnings, result.Warnings...)
		for _, node := range result.Proxies {
			name, _ := node["name"].(string)
			if name == "" {
				name = fmt.Sprintf("%v-%v", node["type"], node["server"])
			}
			node["name"] = name
			nodes = append(nodes, node)
			fixed = append(fixed, !src.remote)
		}
	}
	assignNames(nodes, fixed, p)
	raw, err := yaml.Marshal(map[string]any{"proxies": nodes})
	if err != nil {
		return nil, fmt.Errorf("生成聚合节点失败：%w", err)
	}
	now := time.Now()
	p.RawContent = string(raw)
	p.SourceFormat = "merged"
	p.NodeCount = len(nodes)
	p.UseTemplate = true
	p.UserInfo = nil
	p.SourceUsage = usage
	if remoteCount == 1 && len(usage) == 1 {
		p.UserInfo = &usage[0].SubscriptionInfo
		p.SourceUsage = nil
	}
	p.LastStatus = "success"
	p.LastError = ""
	p.LastUpdated = &now
	return warnings, nil
}
