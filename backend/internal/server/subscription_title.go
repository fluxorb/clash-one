package server

import (
	"encoding/base64"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

func cleanTitle(s string) string {
	if !utf8.ValidString(s) || strings.Contains(s, "://") {
		return ""
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	runes := []rune(strings.TrimSpace(s))
	return string(runes[:min(len(runes), 80)])
}

func subscriptionTitle(h http.Header) string {
	title := strings.TrimSpace(h.Get("Profile-Title"))
	if len(title) >= 7 && strings.EqualFold(title[:7], "base64:") {
		data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(title[7:]), "="))
		title = ""
		if err == nil {
			title = string(data)
		}
	}
	if title = cleanTitle(title); title != "" {
		return title
	}
	_, params, err := mime.ParseMediaType(h.Get("Content-Disposition"))
	if err != nil || params["filename"] == "" {
		return ""
	}
	file := path.Base(strings.ReplaceAll(params["filename"], "\\", "/"))
	switch ext := path.Ext(file); strings.ToLower(ext) {
	case ".yaml", ".yml", ".txt", ".conf", ".json":
		file = strings.TrimSuffix(file, ext)
	}
	return cleanTitle(file)
}

func (s source) displayName(title string, index int, seen map[string]bool) string {
	name := cleanTitle(s.remark)
	if name == "" {
		name = title
	}
	if name == "" {
		if u, err := url.Parse(s.value); err == nil {
			name = u.Hostname()
		}
	}
	if name == "" {
		name = fmt.Sprintf("订阅 %d", index)
	}
	base := name
	for n := 2; seen[name]; n++ {
		name = fmt.Sprintf("%s (%d)", base, n)
	}
	seen[name] = true
	return name
}
