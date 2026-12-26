package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/official"
	"mihomo-verge/internal/store"
)

func TestMaintenanceUsesCoreByDefault(t *testing.T) {
	var connects atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "api.github.com:443" {
			t.Errorf("unexpected CONNECT target %s %s", r.Method, r.Host)
		}
		connects.Add(1)
		http.Error(w, "offline", http.StatusBadGateway)
	}))
	defer proxy.Close()
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.UpdateSettings(func(s *store.Settings) { s.MixedPort = proxy.Listener.Addr().(*net.TCPAddr).Port })
	if err != nil {
		t.Fatal(err)
	}
	server := New(st, mihomo.NewManager("", dir, ""), testAccounts())
	if server.updateClient(true).Transport.(*http.Transport).Proxy != nil {
		t.Fatal("direct client unexpectedly proxied")
	}
	client := server.updateClient(settings.DirectUpdates)
	defer client.CloseIdleConnections()
	addr, err := client.Transport.(*http.Transport).Proxy(nil)
	if err != nil || addr.Port() != strconv.Itoa(settings.MixedPort) {
		t.Fatal(addr, err)
	}
	ctx := context.Background()
	if _, err := official.Versions(ctx, client, "amd64"); err == nil {
		t.Fatal("version check bypassed failed proxy")
	}
	if _, err := official.Lookup(ctx, client, official.Geo, "latest"); err == nil {
		t.Fatal("database update bypassed failed proxy")
	}
	if _, err := official.Lookup(ctx, client, official.Core, "v1.19.35"); err == nil {
		t.Fatal("core update bypassed failed proxy")
	}
	if connects.Load() != 3 {
		t.Fatalf("expected three proxy requests, got %d", connects.Load())
	}
}

func TestMaintenanceGuards(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.GetSettings().AutoGeo || st.GetSettings().DirectUpdates {
		t.Fatal("unsafe update defaults")
	}
	mgr := mihomo.NewManager("", dir, "127.0.0.1:1")
	s := New(st, mgr, testAccounts())
	client := s.updateClient(st.GetSettings().DirectUpdates)
	proxy, err := client.Transport.(*http.Transport).Proxy(nil)
	if err != nil || proxy.String() != "http://127.0.0.1:7890" {
		t.Fatal("fresh install must use the configured core proxy", proxy, err)
	}
	for _, tc := range []struct {
		method, path, body, origin string
		status                     int
	}{
		{"GET", "/api/system/maintenance", "", "", 200},
		{"POST", "/api/system/core-update", `{"version":"v1.19.35"}`, "", 403},
		{"POST", "/api/system/geo-update", `{"name":"../config.yaml"}`, "", 400},
		{"POST", "/api/system/geo-update", `{"url":"https://example.org/"}`, "", 400},
		{"POST", "/api/system/core-versions", "{}", "https://example.invalid", 403},
		{"POST", "/api/mihomo/upgrade", "", "", 403},
		{"POST", "/api/mihomo/configs/geo", "", "", 403},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		authenticated(s).ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(tc.path, w.Code, w.Body.String())
		}
		if tc.method == "GET" && strings.Count(w.Body.String(), "modified") != 4 {
			t.Fatal(w.Body.String())
		}
	}
	private := New(st, mgr, testAccounts())
	w := httptest.NewRecorder()
	private.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/system/core-update", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestMaintenanceProgressAndPreferences(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/system/geo-update", strings.NewReader(`{"name":"unknown"}`))
	r.Header.Set("Accept", "application/x-ndjson")
	authenticated(s).ServeHTTP(w, r)
	body := w.Body.String()
	if !w.Flushed || !strings.Contains(body, `"stage"`) || !strings.Contains(body, `"ok":false`) {
		t.Fatal(body)
	}
	initial := st.GetSettings()
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{"geoDays":3,"geoTime":"16:15","autoGeo":true,"mixedPort":3210}`, 200},
		{`{"geoDays":31,"geoTime":"25:10"}`, 400},
	} {
		w = httptest.NewRecorder()
		authenticated(s).ServeHTTP(w, httptest.NewRequest("PATCH", "/api/settings/updates", strings.NewReader(tc.body)))
		if w.Code != tc.code {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	reloaded, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings := reloaded.GetSettings()
	if settings.GeoDays != 3 || settings.GeoTime != "16:15" || !settings.AutoGeo || settings.MixedPort != initial.MixedPort || settings.AllowLan != initial.AllowLan {
		t.Fatal("unexpected settings")
	}
}
