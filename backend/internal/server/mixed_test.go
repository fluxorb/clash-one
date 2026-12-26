package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

func TestMixedSourceLifecycle(t *testing.T) {
	var version, hits atomic.Int32
	version.Store(1)
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		v := version.Load()
		if r.URL.Path == "/b" && v == 4 {
			http.Error(w, "source down", 503)
			return
		}
		fmt.Fprintf(w, "socks5://192.0.2.4:1080#%s%d", strings.TrimPrefix(r.URL.Path, "/"), v)
	}))
	defer feed.Close()
	dir := t.TempDir()
	open := func() *Server {
		st, err := store.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		srv := New(st, mihomo.NewManager("", dir, "127.0.0.1:9090"), testAccounts())
		srv.applyConfig = func(_ context.Context, _ []byte, _ bool, commit func() error) error { return commit() }
		return srv
	}
	s := open()
	panel := httptest.NewServer(authenticated(s))
	defer func() { panel.Close() }()
	type reply struct {
		OK      bool
		Profile store.Profile
		Nodes   []struct{ Name string }
		Error   string
	}
	call := func(method, path string, payload any) reply {
		t.Helper()
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(method, panel.URL+"/api/profiles"+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := panel.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var got reply
		if err = json.NewDecoder(resp.Body).Decode(&got); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s %s %d %v %s", method, path, resp.StatusCode, err, got.Error)
		}
		return got
	}
	check := func(p store.Profile, want string) {
		t.Helper()
		y, err := generator.GenerateConfig(&p, store.DefaultSettings(), "127.0.0.1:9090")
		if err != nil {
			t.Fatal(err)
		}
		result, err := parser.ParseContent(string(y), "")
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, node := range result.Proxies {
			names = append(names, node["name"].(string))
			if node["name"] == "fixed" && (node["type"] != "trojan" || node["password"] != "test-pass") {
				t.Fatal("fixed node fields changed")
			}
		}
		if strings.Join(names, ",") != want || p.NodeCount != len(names) {
			t.Fatalf("want %s, got %v count=%d", want, names, p.NodeCount)
		}
		t.Log(p.Type, p.LastStatus, names)
	}
	fixed := "trojan://test-pass@192.0.2.3:443#fixed"
	list := feed.URL + "/a | " + fixed + "\n" + feed.URL + "/b"
	for _, kind := range []string{"local", "remote"} {
		v := call("POST", "/preview", map[string]any{"type": kind, "content": list})
		if !v.OK || len(v.Nodes) != 3 || v.Nodes[1].Name != "fixed" {
			t.Fatalf("preview: %+v", v)
		}
	}
	local := call("POST", "", map[string]any{"type": "local", "rawContent": list}).Profile
	remote := call("POST", "", map[string]any{"type": "remote", "url": list, "autoUpdate": true}).Profile
	check(local, "a1,fixed,b1")
	check(remote, "a1,fixed,b1")
	if local.URL != "" || remote.URL != list || !remote.AutoUpdate || !remote.UseTemplate {
		t.Fatal("incorrect source persistence")
	}
	// Add another fixed node through the profile editor.
	list += "\nhttp://192.0.2.7:8080#manual"
	edited := call("PUT", "/"+remote.ID, map[string]any{"url": list}).Profile
	check(edited, "a1,fixed,b1,manual")
	if err := s.store.SaveRefresh(remote, remote); err == nil {
		t.Fatal("stale refresh overwrote edit")
	}
	panel.Close()
	s = open()
	panel = httptest.NewServer(authenticated(s))
	version.Store(2)
	hits.Store(0)
	updated := call("POST", "/"+remote.ID+"/update", nil)
	if !updated.OK || hits.Load() != 2 {
		t.Fatal("manual update failed")
	}
	check(updated.Profile, "a2,fixed,b2,manual")
	version.Store(3)
	if err := s.RefreshRemoteProfile(context.Background(), remote.ID); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.store.GetProfile(remote.ID)
	check(stored, "a3,fixed,b3,manual")
	if stored.URL != list || hits.Load() != 4 {
		t.Fatal("fixed source or fetch count changed")
	}
	version.Store(4)
	failed := call("POST", "/"+remote.ID+"/update", nil)
	if failed.OK || failed.Profile.RawContent != stored.RawContent || failed.Profile.URL != list {
		t.Fatal("failed update modified sources")
	}
	check(failed.Profile, "a3,fixed,b3,manual")
	frozen, _ := s.store.GetProfile(local.ID)
	check(frozen, "a1,fixed,b1")
	version.Store(5)
	recovered := call("POST", "/"+remote.ID+"/update", nil)
	if !recovered.OK {
		t.Fatal("refresh after failure")
	}
	check(recovered.Profile, "a5,fixed,b5,manual")
	hits.Store(0)
	for _, kind := range []string{"local", "remote"} {
		for _, input := range []string{fixed, fixed + "|socks5://192.0.2.5:1080#other"} {
			key := "url"
			if kind == "local" {
				key = "rawContent"
			}
			p := call("POST", "", map[string]any{"type": kind, key: input}).Profile
			want := "fixed"
			if input != fixed {
				want += ",other"
			}
			check(p, want)
		}
	}
	if hits.Load() != 0 {
		t.Fatal("node-only import accessed subscription")
	}
	payload := map[string]any{"type": "remote", "url": feed.URL + "/a"}
	if !call("POST", "", payload).Profile.UseTemplate {
		t.Fatal("new subscription should default to the local template")
	}
	payload["useTemplate"] = false
	original := call("POST", "", payload).Profile
	if original.UseTemplate || call("POST", "/"+original.ID+"/update", nil).Profile.UseTemplate {
		t.Fatal("explicit template opt-out must survive a refresh")
	}
}
