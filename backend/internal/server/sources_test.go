package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

func TestSourceKinds(t *testing.T) {
	for _, tc := range []struct {
		line   string
		remote bool
	}{
		{"https://example.org:2099/random/path", true},
		{"https://example.org:443/?key=test", true},
		{"https://example.org", true},
		{"sub:http://example.org:9090", true},
		{"http://user:pass@example.org:8000#node", false},
		{"https://example.org:443", false},
		{"proxy:https://example.org:443/path", false},
	} {
		got, err := splitSources(tc.line)
		if err != nil || len(got) != 1 || got[0].remote != tc.remote {
			t.Fatalf("%s: %v %v", tc.line, got, err)
		}
	}
}

func TestSourceUsage(t *testing.T) {
	var s Server
	ctx := context.Background()
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			http.Error(w, "down", 503)
			return
		}
		if r.URL.Path != "/empty" {
			w.Header().Set("Subscription-Userinfo", "upload=10;download=20;total=100;expire=1900000000")
		}
		switch r.URL.Path {
		case "/a", "/b":
			w.Header().Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte("机场")))
			w.Header().Set("Content-Disposition", "attachment; filename=ignored.yaml")
		case "/c":
			w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''Test%20Feed.yaml")
		}
		fmt.Fprint(w, "socks5://example.org:1080#node")
	}))
	defer h.Close()
	p := store.Profile{Type: "remote", URL: h.URL + "/a#我的机场"}
	fetch := func() {
		t.Helper()
		if _, err := s.fetchRemoteProfile(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	fetch()
	if p.UserInfo == nil || len(p.SourceUsage) != 0 {
		t.Fatal("single subscription changed")
	}
	p.URL += "|socks5://example.org:1080#fixed"
	fetch()
	if p.UserInfo == nil || p.UserInfo.Total != 100 {
		t.Fatal("fixed nodes hid the quota")
	}
	for _, suffix := range []string{"/b", "/a#duplicate", "/c", "/d?token=test", "/e", "/empty"} {
		p.URL += "|" + h.URL + suffix
	}
	fetch()
	want := []string{"我的机场", "机场", "Test Feed", "127.0.0.1", "127.0.0.1 (2)"}
	if p.UserInfo != nil || len(p.SourceUsage) != len(want) {
		t.Fatal(p.SourceUsage)
	}
	for i, u := range p.SourceUsage {
		if u.Name != want[i] || u.Upload+u.Download != 30 || u.Total != 100 || u.Expire != 1900000000 {
			t.Fatal(i, u)
		}
	}
	p.URL = h.URL + "/b|" + h.URL + "/fail"
	if _, err := s.fetchRemoteProfile(ctx, &p); err == nil || len(p.SourceUsage) != len(want) || p.SourceUsage[0].Name != want[0] {
		t.Fatal("failed refresh overwrote usage")
	}
	p.URL = h.URL + "/empty"
	fetch()
	if p.UserInfo != nil || len(p.SourceUsage) != 0 {
		t.Fatal("stale usage after source change")
	}
}

func TestMixedImport(t *testing.T) {
	var s Server
	ctx := context.Background()
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/yaml":
			fmt.Fprint(w, "proxies:\n  - {name: node, type: http, server: example.org, port: 80}\nrules: ['MATCH,DIRECT']")
		case "/base":
			fmt.Fprint(w, base64.StdEncoding.EncodeToString([]byte("socks5://example.com:1080#node")))
		default:
			http.Error(w, "down", 503)
		}
	}))
	defer h.Close()
	urls := h.URL + "/yaml | " + h.URL + "/base\n" + h.URL + "/yaml"
	for _, typ := range []string{"local", "remote"} {
		body, _ := json.Marshal(map[string]string{"content": urls, "type": typ, "prefix": "A-"})
		w := httptest.NewRecorder()
		s.handlePreviewContent(w, httptest.NewRequest("POST", "/api/profiles/preview", strings.NewReader(string(body))))
		var preview struct {
			OK    bool
			Nodes []struct{ Name, Type string }
		}
		if json.Unmarshal(w.Body.Bytes(), &preview) != nil || !preview.OK || len(preview.Nodes) != 2 ||
			preview.Nodes[1].Type != "socks5" || preview.Nodes[1].Name != "A-node #2" {
			t.Fatalf("unexpected %s preview: %s", typ, w.Body.String())
		}
	}
	paste := store.Profile{RawContent: urls + "\nvless://test@example.org:443#node", Prefix: "A-"}
	parsed, err := s.parsePaste(ctx, &paste)
	if err != nil || len(parsed.Proxies) != 3 || parsed.Proxies[2]["name"] != "A-node" || parsed.Proxies[0]["name"] != "A-node #2" || strings.Contains(paste.RawContent, h.URL) {
		t.Fatalf("paste %v %v", parsed, err)
	}
	if strings.Contains(paste.RawContent, "A-node") {
		t.Fatal("prefix baked in")
	}
	p := store.Profile{Type: "remote", URL: urls}
	if _, err = s.fetchRemoteProfile(ctx, &p); err != nil || p.NodeCount != 2 || !p.UseTemplate || p.URL != urls {
		t.Fatalf("merge %v %v", p, err)
	}
	old := p.RawContent
	p.URL = h.URL + "/yaml\n" + h.URL + "/fail"
	if _, err = s.fetchRemoteProfile(ctx, &p); err == nil || p.RawContent != old || p.NodeCount != 2 || !strings.Contains(err.Error(), "第 2") {
		t.Fatal("failed refresh lost snapshot or source error")
	}
	single := store.Profile{URL: h.URL + "/yaml"}
	if _, err = s.fetchRemoteProfile(ctx, &single); err != nil || !strings.Contains(single.RawContent, "MATCH,DIRECT") || single.UseTemplate {
		t.Fatal("single subscription rules lost")
	}
	manual := store.Profile{RawContent: "proxy:" + h.URL + "/yaml|socks5://example.org:1080"}
	if _, err = s.parsePaste(ctx, &manual); err != nil {
		t.Fatal(err)
	}
	again, err := parser.ParseContent(manual.RawContent, "")
	if err != nil || len(again.Proxies) != 2 || again.Proxies[0]["type"] != "http" {
		t.Fatal("manual proxy lost")
	}
}
