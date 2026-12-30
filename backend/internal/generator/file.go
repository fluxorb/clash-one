package generator

import (
	"crypto/sha256"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

// EditableFile excludes runtime-only settings, including the controller secret.
func EditableFile(p *store.Profile) ([]byte, string, error) {
	cfg, err := profileConfig(p)
	if err != nil {
		return nil, "", err
	}
	for _, key := range managedKeys {
		delete(cfg, key)
	}
	data, err := marshalConfig(cfg)
	if err == nil && len(p.FileComments) > 0 {
		data, err = applyComments(data, p.FileComments)
	}
	return data, fmt.Sprintf("%x", sha256.Sum256(data)), err
}

// These fields are replaced or removed by applyRuntimeSettings, regardless of source.
var managedKeys = []string{"authentication", "skip-auth-prefixes", "mixed-port", "allow-lan", "ipv6", "mode", "log-level", "unified-delay", "tcp-concurrent", "external-controller", "secret", "find-process-mode", "global-client-fingerprint", "geodata-mode", "geo-auto-update", "geox-url", "profile", "tun"}

// Split at the first catch-all. Never guess which rules belong to a custom
// block if both the block and its boundary have changed ambiguously.
func splitRules(next *store.Profile, old, doc map[string]any) error {
	rows, ok := doc["rules"].([]any)
	if !ok {
		if _, present := doc["rules"]; present {
			return fmt.Errorf("rules 必须为列表")
		}
		if len(next.PrependRules)+len(next.AppendRules) > 0 {
			return fmt.Errorf("请保留 rules，或先在「编辑规则」中清空自定义规则")
		}
		return nil
	}
	for i, row := range rows {
		if _, ok := row.(string); !ok {
			return fmt.Errorf("第 %d 条规则必须是字符串", i+1)
		}
	}
	before, after := len(next.PrependRules), len(next.AppendRules)
	if before+after == 0 {
		return nil
	}
	ordinary := func(items []any) []any {
		for i, item := range items {
			kind, _, _ := strings.Cut(item.(string), ",")
			if isFallback(kind) {
				return items[:i]
			}
		}
		return items
	}
	prior, _ := old["rules"].([]any)
	prev, now := ordinary(prior), ordinary(rows)
	ambiguous := fmt.Errorf("无法区分自定义规则和普通规则，请在「编辑规则」中增删前置或后置规则后再修改文件")
	if len(prev) < before+after {
		return ambiguous
	}
	if len(now) != len(prev) {
		// Unchanged edges allow insertions and deletions anywhere in the base.
		intact := len(now) >= before+after && slices.Equal(prev[:before], now[:before]) && slices.Equal(prev[len(prev)-after:], now[len(now)-after:])
		if !intact {
			middle := prev[before : len(prev)-after]
			if len(middle) == 0 {
				return ambiguous
			}
			pos := -1
			for i := 0; i+len(middle) <= len(now); i++ {
				if (before == 0 && i != 0) || (after == 0 && i+len(middle) != len(now)) {
					continue
				}
				if now[i] == middle[0] && slices.Equal(now[i:i+len(middle)], middle) {
					if pos != -1 {
						return ambiguous
					}
					pos = i
				}
			}
			if pos < 0 {
				return ambiguous
			}
			before, after = pos, len(now)-pos-len(middle)
		}
	}
	block := func(items []any) []string {
		out := make([]string, len(items))
		for i, row := range items {
			out[i] = strings.TrimSpace(row.(string))
		}
		return out
	}
	next.PrependRules = block(now[:before])
	next.AppendRules = block(now[len(now)-after:])
	base := append([]any{}, now[before:len(now)-after]...)
	doc["rules"] = append(base, rows[len(now):]...)
	return nil
}

func SaveEditableFile(p *store.Profile, text, revision string) error {
	current, rev, err := EditableFile(p)
	if err != nil {
		return err
	}
	if rev != revision {
		return fmt.Errorf("配置已更新，请重新打开文件后编辑")
	}
	var old, doc map[string]any
	if err = yaml.Unmarshal(current, &old); err != nil {
		return err
	}
	dec := yaml.NewDecoder(strings.NewReader(text))
	if err = dec.Decode(&doc); err != nil {
		return fmt.Errorf("YAML 格式错误：%w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("请只填写一份 YAML 配置")
	}
	for _, key := range managedKeys {
		if _, found := doc[key]; found {
			return fmt.Errorf("%s 由面板统一管理，不能在文件中设置。请移除此项，端口等参数请在设置页修改", key)
		}
	}
	comments, err := readComments([]byte(text))
	if err != nil {
		return err
	}
	if reflect.DeepEqual(old, doc) {
		p.FileComments = comments
		return nil
	}
	parsed, err := parser.ParseContent(text, "")
	if err != nil || parsed.Format != "clash-yaml" {
		return fmt.Errorf("请保留有效的 proxies 节点或 proxy-providers")
	}
	next := *p
	next.FileComments = comments
	if !reflect.DeepEqual(old["proxies"], doc["proxies"]) || !reflect.DeepEqual(old["proxy-providers"], doc["proxy-providers"]) {
		// Only replace node data. Never copy generated groups or injected rules into the source.
		source, err := parser.ParseContent(p.RawContent, "")
		if err != nil {
			return err
		}
		snapshot := source.RawYAML
		if snapshot == nil {
			snapshot = map[string]any{}
			next.UseTemplate = true
		}
		for _, key := range []string{"proxies", "proxy-providers"} {
			if value, ok := doc[key]; ok {
				snapshot[key] = value
			} else {
				delete(snapshot, key)
			}
		}
		data, err := marshalConfig(snapshot)
		if err != nil {
			return err
		}
		next.RawContent = string(data)
		next.NodeCount = len(parsed.Proxies)
		if next.SourceFormat != "merged" {
			next.SourceFormat = "clash-yaml"
		}
	}
	if err := splitRules(&next, old, doc); err != nil {
		return err
	}

	// Compare against the unmodified template or provider, normalizing typed Go slices.
	base, err := sourceConfig(&next)
	if err != nil {
		return err
	}
	raw, err := marshalConfig(base)
	if err != nil {
		return err
	}
	var original map[string]any
	if err = yaml.Unmarshal(raw, &original); err != nil {
		return err
	}
	for _, key := range managedKeys {
		delete(original, key)
	}
	edits := map[string]any{}
	for key, value := range doc {
		if key != "proxies" && !reflect.DeepEqual(value, original[key]) {
			edits[key] = value
		}
	}
	for key := range original {
		if _, ok := doc[key]; !ok && key != "proxies" {
			edits[key] = nil
		}
	}
	// Keep legacy overrides hidden from the editor, including explicit removals.
	if p.FileOverrides != "" {
		var previous map[string]any
		if err := yaml.Unmarshal([]byte(p.FileOverrides), &previous); err != nil {
			return err
		}
		for _, key := range []string{"authentication", "skip-auth-prefixes"} {
			if value, ok := previous[key]; ok {
				edits[key] = value
			}
		}
	}
	next.FileOverrides = ""
	if len(edits) > 0 {
		data, err := marshalConfig(edits)
		if err != nil {
			return err
		}
		next.FileOverrides = string(data)
	}
	*p = next
	return nil
}
