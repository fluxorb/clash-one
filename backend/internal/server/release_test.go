package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/store"
)

// Run only in an isolated test container with the real core and Geo bundle.
func TestMihomoRelease(t *testing.T) {
	bin := os.Getenv("MIHOMO_TEST_BIN")
	if bin == "" {
		t.Skip("set MIHOMO_TEST_BIN in an isolated test container")
	}
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const addr = "127.0.0.1:19090"
	mgr := mihomo.NewManager(bin, dir, addr)
	mgr.EnableCoreUpdates("test-only")
	standby, err := generator.GenerateConfig(nil, st.GetSettings(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if err = mgr.WriteConfig(standby); err != nil {
		t.Fatal(err)
	}
	if err = mgr.Start(); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
	s := New(st, mgr, testAccounts())
	client := &http.Client{Timeout: 5 * time.Second}
	for i := 0; i < 100; i++ {
		r, err := client.Get("http://" + addr + "/version")
		if err == nil {
			r.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var stage atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch stage.Load() {
		case 0:
			fmt.Fprint(w, "socks5://192.0.2.3:1080#first")
		case 1:
			fmt.Fprint(w, "http://192.0.2.4:8080#fixed")
		case 2:
			fmt.Fprint(w, "proxies: [{name: broken, type: notaprotocol, server: example.org, port: 80}]")
		case 3:
			fmt.Fprint(w, "proxies: [{name: one, type: socks5, server: 192.0.2.3, port: 1080}]\nproxy-groups: [{name: choose, type: select, proxies: [one]}]\nrules: ['DOMAIN,example.org,one','GEOIP,JP,one,no-resolve','MATCH,choose']")
		}
	}))
	defer feed.Close()
	p := store.Profile{ID: "user", Type: "remote", URL: feed.URL + "/sub\nsocks5://192.0.2.2:1080#fixed", AutoUpdate: true, UpdateInterval: 1440}
	if _, err := s.fetchRemoteProfile(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveProfile(ctx, nil, &p, true); err != nil {
		t.Fatal(err)
	}
	proxy := func(name string) string { return "http://" + addr + "/proxies/" + url.PathEscape(name) }
	get := func(name, key string) string {
		t.Helper()
		r, err := client.Get(proxy(name))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var result map[string]any
		if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(result[key])
	}
	const group = "🚀 节点选择"
	req, _ := http.NewRequest("PUT", proxy(group), strings.NewReader(`{"name":"fixed"}`))
	req.Header.Set("Content-Type", "application/json")
	r, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	stage.Store(1)
	if err := s.RefreshRemoteProfile(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if get(group, "now") != "fixed" || get("fixed", "type") != "Socks5" || get("fixed #2", "type") != "Http" {
		t.Fatal("manual choice changed")
	}
	t.Log("CHECK collision: selected fixed=Socks5; subscription fixed #2=Http")
	previous, err := os.ReadFile(mgr.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	good, _ := st.GetProfile(p.ID)
	stage.Store(2)
	if err := s.RefreshRemoteProfile(ctx, p.ID); err == nil {
		t.Fatal("invalid automatic update accepted")
	}
	rec := httptest.NewRecorder()
	authenticated(s).ServeHTTP(rec, httptest.NewRequest("POST", "/api/profiles/user/update", nil))
	var response struct {
		OK, ReloadOK bool
		Error        string
	}
	if json.Unmarshal(rec.Body.Bytes(), &response) != nil || response.OK || response.ReloadOK || response.Error == "" {
		t.Fatal("bad batch result", rec.Body.String())
	}
	disk, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := disk.GetProfile(p.ID)
	after, _ := os.ReadFile(mgr.ConfigPath())
	if saved.RawContent != good.RawContent || saved.LastStatus != "error" || !bytes.Equal(previous, after) || get("fixed", "type") != "Socks5" {
		t.Fatal("failed refresh overwrote good profile")
	}
	if err := mgr.ReloadConfig(ctx); err != nil {
		t.Fatal(err)
	}
	t.Log("CHECK rejected invalid scheduled and manual updates; restored disk config reloaded; response ok=false reloadOk=false")
	bad := store.Profile{ID: "bad", Type: "remote", URL: feed.URL + "/sub"}
	if _, err := s.fetchRemoteProfile(ctx, &bad); err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveProfile(ctx, nil, &bad, false); err == nil {
		t.Fatal("invalid inactive profile saved")
	}
	stage.Store(3)
	one := store.Profile{ID: "prefix", URL: feed.URL + "/sub", Type: "remote", Prefix: "A-", AutoUpdate: true}
	if _, err := s.fetchRemoteProfile(ctx, &one); err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveProfile(ctx, nil, &one, false); err != nil {
		t.Fatal(err)
	}
	if one.AutoUpdate || get("fixed", "type") != "Socks5" {
		t.Fatal("inactive changed active or scheduled interval zero")
	}
	cfg, err := generator.GenerateConfig(&one, st.GetSettings(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(cfg, []byte("GEOIP,JP,A-one,no-resolve")) {
		t.Fatal("rule target")
	}
	if err := mgr.ApplyCandidate(ctx, cfg, true, func() error { return errors.New("simulated disk error") }); err == nil {
		t.Fatal("rollback expected")
	}
	after, _ = os.ReadFile(mgr.ConfigPath())
	if !bytes.Equal(previous, after) || get("fixed", "type") != "Socks5" {
		t.Fatal("rollback failed")
	}
	t.Log("CHECK inactive validation and simulated persist failure rollback passed")
	rec = httptest.NewRecorder()
	authenticated(s).ServeHTTP(rec, httptest.NewRequest("POST", "/api/profiles/prefix/activate", nil))
	if rec.Code != 200 || get("choose", "now") != "A-one" {
		t.Fatal("prefix failed", rec.Body.String())
	}
	fixed := store.Profile{ID: "fixed", Type: "remote", URL: "socks5://192.0.2.2:1080#manual", AutoUpdate: true, UpdateInterval: 10}
	if _, err := s.fetchRemoteProfile(ctx, &fixed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveProfile(ctx, nil, &fixed, false); err != nil {
		t.Fatal(err)
	}
	if !fixed.FixedOnly || fixed.AutoUpdate || fixed.UpdateInterval != 0 {
		t.Fatal("fixed scheduled")
	}
	if err := s.RefreshRemoteProfile(ctx, fixed.ID); err != nil {
		t.Fatal(err)
	}
	unchanged, _ := st.GetProfile(fixed.ID)
	if !fixed.Equal(unchanged) {
		t.Fatal("fixed profile rewritten")
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".candidate-*")); len(matches) > 0 {
		t.Fatal("stale candidate")
	}
	t.Log("CHECK prefix rules and groups, zero interval, fixed-only skip passed")
	for _, db := range mgr.Maintenance().Databases {
		if fi, err := os.Stat(filepath.Join(dir, "geodata", db.Name)); err != nil || fi.Size() != db.Size || db.Size == 0 {
			t.Fatal(db, err)
		}
	}
	if err := mgr.UpdateGeo(ctx, client, "", true); err != nil {
		t.Fatal("offline database restore", err)
	}
	if err := mgr.SwitchCore(ctx, client, "builtin"); err != nil {
		t.Fatal("builtin core restore", err)
	}
	if err := mgr.ReloadConfig(ctx); err != nil {
		t.Fatal("reload after restore", err)
	}
}
