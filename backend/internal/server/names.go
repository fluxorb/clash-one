package server

import (
	"fmt"
	"strings"

	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

// Keep the display order. Reserve fixed names first, then reuse names from
// the previous working snapshot before allocating suffixes to new endpoints.
func assignNames(nodes []map[string]any, fixed []bool, p *store.Profile) {
	type endpoint struct{ kind, server, port, user string }
	identity := func(n map[string]any) endpoint {
		return endpoint{fmt.Sprint(n["type"]), fmt.Sprint(n["server"]), fmt.Sprint(n["port"]), fmt.Sprint(n["uuid"], n["username"], n["password"])}
	}
	previous := map[endpoint][]string{}
	if p.Type == "remote" && p.RawContent != "" {
		if old, err := parser.ParseContent(p.RawContent, ""); err == nil {
			for _, n := range old.Proxies {
				if name, ok := n["name"].(string); ok {
					key := identity(n)
					previous[key] = append(previous[key], name)
				}
			}
		}
	}
	used := map[string]bool{}
	assigned := make([]bool, len(nodes))
	reserve := func(i int, name string) {
		nodes[i]["name"] = name
		used[name] = true
		assigned[i] = true
	}
	counters := map[string]int{}
	for _, manual := range []bool{true, false} {
		for i, n := range nodes {
			if fixed[i] != manual {
				continue
			}
			base := n["name"].(string)
			for _, old := range previous[identity(n)] {
				if !used[old] && (old == base || strings.HasPrefix(old, base+" #") && !manual) {
					reserve(i, old)
					break
				}
			}
		}
		for i, n := range nodes {
			if fixed[i] != manual || assigned[i] {
				continue
			}
			base := n["name"].(string)
			name := base
			for used[name] {
				counters[base]++
				name = fmt.Sprintf("%s #%d", base, counters[base]+1)
			}
			reserve(i, name)
		}
	}
}
