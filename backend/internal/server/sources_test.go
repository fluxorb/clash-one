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
