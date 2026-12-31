package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/store"
)

const usersPath = "/api/proxy-users"

func userPatch(t *testing.T, s *Server, body string, code int) string {
	t.Helper()
	return authCall(t, s, "PATCH", usersPath, fmt.Sprintf(`{"revision":%d,%s}`, s.store.GetSettings().ProxyRevision, body), code)
}

func TestProxyUsers(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	changes := 0
	var config string
	s.applyConfig = func(_ context.Context, data []byte, _ bool, commit func() error) error {
		changes++
		config = string(data)
		return commit()
	}
	const first = `"action":"enable","ip":"192.168.1.20","port":17890,"user":{"username":"mp","password":"example1234","enabled":true}`
	for _, bad := range []string{strings.Replace(first, "17890", "70000", 1), strings.Replace(first, "192.168.1.20", "127.0.0.1", 1), `"action":"create"`, `"action":"address","ip":"127.0.0.1","port":7890`} {
		userPatch(t, s, bad, 400)
	}
	guest := httptest.NewRecorder()
	s.Handler().ServeHTTP(guest, httptest.NewRequest("PATCH", usersPath, strings.NewReader("{"+first+"}")))
	if guest.Code != 401 || changes != 0 {
		t.Fatal("unauthorized change")
	}
	apply := s.applyConfig
	s.applyConfig = func(context.Context, []byte, bool, func() error) error { return fmt.Errorf("failed test reload") }
	userPatch(t, s, first, 500)
	if cfg := st.GetSettings(); cfg.ProxyAuthEnabled || cfg.ProxyHostConfirmed || cfg.ProxyRevision != 0 {
		t.Fatal("partial setup after failed reload")
	}
	s.applyConfig = apply
	if !strings.Contains(userPatch(t, s, first, 200), `"firstActivation":true`) {
		t.Fatal("missing first activation")
	}
	id := st.GetSettings().ProxyUsers[0].ID
	userPatch(t, s, `"action":"address","ip":"10.1.1.3","port":19890`, 200)
	if changes != 1 || st.GetSettings().ProxyHostPort != 19890 {
		t.Fatal("address reloaded core")
	}
	authCall(t, s, "PATCH", usersPath, `{"revision":0,"action":"disable"}`, 409)
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":7890,"proxyAuthEnabled":false}`, 409)
	const second = `"action":"create","user":{"username":"cms","password":"Example!987","enabled":true}`
	userPatch(t, s, second, 200)
	userPatch(t, s, second, 400)
	if !strings.Contains(config, "cms:Example!987") || !strings.Contains(config, "mp:example1234") {
		t.Fatal("missing credentials")
	}
	guest = httptest.NewRecorder()
	s.Handler().ServeHTTP(guest, httptest.NewRequest("GET", usersPath+"?id="+id, nil))
	if guest.Code != 401 {
		t.Fatal("guest received credentials")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{string(raw), authCall(t, s, "GET", "/api/settings?proxyDetails=1", "", 200), authCall(t, s, "GET", usersPath, "", 200), authCall(t, s, "GET", "/api/system/status", "", 200)} {
		if strings.Contains(out, "Example!987") || strings.Contains(out, "example1234") {
			t.Fatal("unexpected secret in summary")
		}
	}
	if !strings.Contains(authCall(t, s, "GET", usersPath+"?id="+id, "", 200), "example1234") {
		t.Fatal("detail missing")
	}
	userPatch(t, s, `"action":"edit","user":{"id":"`+id+`","username":"media","note":"NAS","enabled":true}`, 200)
	if !strings.Contains(config, "media:example1234") {
		t.Fatal("rename lost password")
	}
	userPatch(t, s, `"action":"toggle","user":{"id":"`+id+`","enabled":false}`, 200)
	if strings.Contains(config, "media:") || st.GetSettings().ProxyUsername != "cms" {
		t.Fatal("disabled account")
	}
	id2 := st.GetSettings().ProxyUsers[1].ID
	for _, action := range []string{"toggle", "delete"} {
		userPatch(t, s, `"action":"`+action+`","user":{"id":"`+id2+`"}`, 400)
	}
	userPatch(t, s, `"action":"disable"`, 200)
	if strings.Contains(config, "authentication:") || !strings.Contains(config, "mixed-port: 7890") {
		t.Fatal("anonymous listener not restored")
	}
	authCall(t, s, "GET", usersPath+"?id="+id, "", 404)
	restored, err := store.New(dir)
	if err != nil || len(restored.GetSettings().ProxyUsers) != 2 || restored.GetSettings().ProxyAuthEnabled {
		t.Fatal("disabled users lost")
	}
	s.store = restored
	if !strings.Contains(userPatch(t, s, `"action":"enable","ip":"10.1.1.3","port":19890`, 200), `"firstActivation":false`) {
		t.Fatal("repeated onboarding after restart")
	}
	userPatch(t, s, `"action":"delete","user":{"id":"`+id+`"}`, 200)
	if restored.GetSettings().ProxyUsers[0].ID != id2 || !strings.Contains(config, "cms:Example!987") {
		t.Fatal("restore failed")
	}
	authCall(t, s, "POST", "/api/system/self-check", `{}`, 400)
	if !strings.Contains(authCall(t, s, "POST", "/api/system/self-check", `{"id":"`+id2+`"}`, 200), "请检查内核") {
		t.Fatal("stopped core")
	}
}

func TestProxyUsersUpgrade(t *testing.T) {
	dir := t.TempDir()
	secret := []byte(`{"Username":"old","Password":"example1234"}`)
	state := fmt.Sprintf(`{"settings":{"mixedPort":7890,"proxyAuthEnabled":true,"proxyUsername":"old","proxyHostIP":"10.1.1.1"},"proxyFile":"proxy-auth-1234","proxyDigest":"%x"}`, sha256.Sum256(secret))
	for name, data := range map[string][]byte{"proxy-auth-1234": secret, "state.json": []byte(state)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	if !cfg.ProxyAuthEnabled || cfg.ProxyPassword != "example1234" || len(cfg.ProxyUsers) != 1 || cfg.ProxyHostConfirmed {
		t.Fatal("legacy migration")
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	userPatch(t, s, `"action":"address","ip":"10.1.1.1","port":7890`, 200)
	next, err := store.New(dir)
	if err != nil || !next.GetSettings().ProxyHostConfirmed || next.GetSettings().ProxyUsers[0].ID != cfg.ProxyUsers[0].ID {
		t.Fatal("legacy identity changed")
	}
}

func TestProxyUsersTraffic(t *testing.T) {
	dir := t.TempDir()
	st, _ := store.New(dir)
	u := store.ProxyUser{ID: "first", Username: "mp", Password: "example1234", Enabled: true}
	v := store.ProxyUser{ID: "second", Username: "cms", Password: "example5678", Enabled: true}
	commit := func() {
		next := st.Snapshot()
		if err := next.Settings.SetProxyUsers(true, []store.ProxyUser{u, v}); err != nil {
			t.Fatal(err)
		}
		if err := st.Commit(next); err != nil {
			t.Fatal(err)
		}
	}
	commit()
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	if err := s.ranking.open(dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	rows := make([]connectionSample, 5)
	for i, name := range []string{"mp", "cms", "", "mp", "mp"} {
		c := &rows[i]
		c.ID = fmt.Sprint(i)
		c.Download = int64(i+1) * 100
		c.Metadata.InboundUser = name
		c.Metadata.Host = "domain.test"
		c.Metadata.SourceIP = "172.17.0.1"
	}
	rows[3].Metadata.Host = ""
	rows[3].Metadata.DestinationIP = "192.0.2.1"
	rows[4].Metadata.SourceIP = "127.0.0.1"
	rows[4].Metadata.SourcePort = "55555"
	rows[4].Metadata.Network = "tcp"
	s.internalPorts.Store("55555", time.Time{})
	s.observeConnections(rows)
	u.Username = "renamed"
	commit()
	rows[0].Download += 7
	s.observeConnections(rows)
	info := []userInfo{{ProxyUser: u}, {ProxyUser: v}}
	s.ranking.userTotals(time.Now(), info)
	if info[0].Active != 2 || info[0].Today != 507 || info[1].Recent != 200 {
		t.Fatal("incorrect attribution")
	}
	s.CloseTraffic()
	restored := New(st, s.mihomo, testAccounts())
	if err := restored.ranking.open(dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	defer restored.CloseTraffic()
	result := authCall(t, restored, "GET", "/api/system/ranking?by=user&detail=first&period=week&search=domain", "", 200)
	if !strings.Contains(result, `"down":107`) || !strings.Contains(result, `"down":507`) || strings.Contains(result, "192.0.2.1") {
		t.Fatal(result)
	}
	authCall(t, restored, "GET", "/api/system/ranking?by=user&detail=unknown&period=week", "", 404)
}

// Exercise authenticated requests against the isolated real core, while their
// connections are still open. Both clients share exactly the same source IP.
func checkUserMetadata(t *testing.T, s *Server) {
	userPatch(t, s, `"action":"enable","ip":"10.2.2.2","port":7890,"user":{"username":"mp","password":"example1234","enabled":true}`, 200)
	userPatch(t, s, `"action":"create","user":{"username":"cms","password":"Example!987","enabled":true}`, 200)
	id := s.store.GetSettings().ProxyUsers[1].ID
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	target := httptest.NewServer(handler)
	defer target.Close()
	secure := httptest.NewTLSServer(handler)
	defer secure.Close()
	probe := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer probe.Close()
	for _, test := range []struct {
		scheme   string
		target   *httptest.Server
		internal bool
	}{
		{"http", target, false}, {"http", secure, false}, {"socks5", target, false}, {"socks5", secure, false}, {"http", secure, true}, {"socks5", secure, true},
	} {
		proxy := &url.URL{Scheme: test.scheme, Host: "127.0.0.1:7890", User: url.UserPassword("cms", "Example!987")}
		tr := test.target.Client().Transport.(*http.Transport).Clone()
		tr.Proxy = http.ProxyURL(proxy)
		if test.internal {
			s.useProxy(tr, proxy)
		}
		c := http.Client{Transport: tr, Timeout: 4 * time.Second}
		resp, err := c.Get(test.target.URL)
		if err != nil {
			t.Fatal(err)
		}
		s.sampleConnections(context.Background())
		resp.Body.Close()
		if (s.ranking.active[id] > 0) == test.internal {
			t.Errorf("%s TLS=%t internal=%t account attribution", test.scheme, test.target == secure, test.internal)
		}
		deadline := time.Now().Add(2 * time.Second)
		for len(s.ranking.owners) > 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			s.sampleConnections(context.Background())
		}
		if len(s.ranking.owners) > 0 {
			t.Fatal("previous connections still visible")
		}
	}
	for _, scheme := range []string{"http", "socks5"} {
		proxy := &url.URL{Scheme: scheme, Host: "127.0.0.1:7890", User: url.UserPassword("cms", "Example!987")}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		ok, network := s.checkTunnel(ctx, proxy, probe.URL, probe.Client().Transport.(*http.Transport).Clone())
		cancel()
		if !ok || !network {
			t.Fatalf("%s self check failed", scheme)
		}
	}
	userPatch(t, s, `"action":"delete","user":{"id":"`+id+`"}`, 200)
}

func TestProxyUsersOptionalAddress(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	s.applyConfig = func(_ context.Context, _ []byte, _ bool, commit func() error) error { return commit() }
	const start = `"action":"enable","user":{"username":"mp","password":"example1234","enabled":true}`
	userPatch(t, s, `"action":"enable"`, 400)
	if !strings.Contains(userPatch(t, s, start, 200), `"firstActivation":true`) {
		t.Fatal("first activation not reported")
	}
	cfg := st.GetSettings()
	if !cfg.ProxyAuthEnabled || cfg.ProxyHostConfirmed || cfg.ProxyHostIP != "" || cfg.ProxyHostPort != 0 {
		t.Fatal("activation should not set an address")
	}
	userPatch(t, s, `"action":"disable"`, 200)
	userPatch(t, s, `"action":"enable"`, 200)
	const addr = `"action":"address","ip":"192.168.1.20",`
	userPatch(t, s, addr+`"customPort":true,"port":0`, 400)
	userPatch(t, s, addr+`"customPort":true,"port":65536`, 400)
	userPatch(t, s, addr+`"customPort":true,"port":7890`, 200)
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":8890,"allowLan":true}`, 200)
	if st.GetSettings().ProxyHostPort != 7890 {
		t.Fatal("explicit mapping should remain fixed even when initially equal to the mixed port")
	}
	userPatch(t, s, addr+`"customPort":false`, 200)
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":9890,"allowLan":true}`, 200)
	reopened, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg = reopened.GetSettings()
	if !cfg.ProxyHostConfirmed || cfg.ProxyHostPort != 0 || cfg.MixedPort != 9890 || !cfg.ProxyAuthEnabled {
		t.Fatal("follow mode not preserved after a mixed port change and restart")
	}
}

func TestFirstActivationAfterGuestAddress(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	s.applyConfig = func(context.Context, []byte, bool, func() error) error {
		t.Fatal("address-only update reloaded core")
		return nil
	}
	addr := `"ip":"192.168.1.21","port":27890`
	userPatch(t, s, `"action":"address",`+addr, 200)
	restored, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.store = restored
	cfg := restored.GetSettings()
	if cfg.ProxyAuthManaged || cfg.ProxyAuthEnabled || cfg.ProxyHostPort != 27890 || !cfg.ProxyHostConfirmed {
		t.Fatal("guest address changed auth")
	}
	s.applyConfig = func(_ context.Context, _ []byte, _ bool, commit func() error) error { return commit() }
	enable := `"action":"enable"`
	if !strings.Contains(userPatch(t, s, enable+`,"user":{"username":"mp","password":"example1234","enabled":true}`, 200), `"firstActivation":true`) {
		t.Fatal("address consumed guide")
	}
	userPatch(t, s, `"action":"disable"`, 200)
	userPatch(t, s, `"action":"address",`+addr, 200)
	if !strings.Contains(userPatch(t, s, enable, 200), `"firstActivation":false`) {
		t.Fatal("repeated guide")
	}
	if cfg := s.store.GetSettings(); cfg.ProxyHostIP != "192.168.1.21" || cfg.ProxyHostPort != 27890 || !cfg.ProxyHostConfirmed {
		t.Fatal("account-only enable changed existing mapping")
	}
}

func TestNetworkCheck(t *testing.T) {
	for _, tc := range []struct {
		h, k bool
		want string
	}{
		{true, true, "HTTP 和 SOCKS5 均可访问外网"}, {true, false, "HTTP 正常，SOCKS5 访问失败"},
		{false, true, "SOCKS5 正常，HTTP 访问失败"}, {false, false, "外网访问失败"},
	} {
		result := networkCheck(tc.h, tc.k)
		if result.Name != "外网连通性" || result.OK != (tc.h && tc.k) || !strings.HasPrefix(result.Message, tc.want) {
			t.Fatal(result)
		}
	}
}
