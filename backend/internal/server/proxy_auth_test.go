package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/store"
)

func authCall(t *testing.T, s *Server, method, path, body string, status int) string {
	t.Helper()
	w := httptest.NewRecorder()
	authenticated(s).ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	if w.Code != status {
		t.Fatalf("%s %s status %d wanted %d", method, path, w.Code, status)
	}
	return w.Body.String()
}

func TestProxyAuthSettings(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	var generated struct{ Password string }
	last := ""
	for range 4 {
		data := authCall(t, s, "POST", "/api/settings/proxy-password", "", 200)
		if json.Unmarshal([]byte(data), &generated) != nil || len(generated.Password) != 10 || last == generated.Password {
			t.Fatal("invalid generated password")
		}
		last = generated.Password
	}
	s.applyConfig = func(_ context.Context, _ []byte, _ bool, commit func() error) error { return commit() }
	put := func(user, password string, code int) string {
		data, _ := json.Marshal(map[string]any{"mixedPort": 7890, "proxyAuthEnabled": true, "proxyUsername": user, "proxyPassword": password})
		return authCall(t, s, "PUT", "/api/settings", string(data), code)
	}
	put("clash", "", 400)
	put("clash", "123456789", 400)
	put("bad:name", last, 400)
	put("clash", "abc123:4567", 400)
	result := put("clash", last, 200)
	put("changed", "", 200)
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":7890}`, 200)
	restored, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := restored.GetSettings()
	if cfg.ProxyUsername != "changed" || cfg.ProxyPassword != last || !cfg.ProxyPasswordSet {
		t.Fatal("credentials lost")
	}
	const path = "/api/settings?proxyDetails=1"
	guest := httptest.NewRecorder()
	s.Handler().ServeHTTP(guest, httptest.NewRequest("GET", path, nil))
	if guest.Code != 401 || strings.Contains(guest.Body.String(), last) {
		t.Fatal("guest received proxy details")
	}
	editor := httptest.NewRecorder()
	authenticated(s).ServeHTTP(editor, httptest.NewRequest("GET", path, nil))
	var details struct{ ProxyPassword string }
	if editor.Code != 200 || editor.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(editor.Body.Bytes(), &details) != nil || details.ProxyPassword != last {
		t.Fatal("settings editor did not restore saved password")
	}
	for _, host := range []string{"nas.example.org", "127.0.0.1", "8.8.8.8", "172.32.0.1", "192.168.1.100:7890", "10.0.0.256"} {
		authCall(t, s, "PUT", "/api/settings", fmt.Sprintf(`{"mixedPort":7890,"proxyHostIP":%q}`, host), 400)
	}
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":7890,"proxyHostIP":"192.168.10.100"}`, 200)
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":7890}`, 200)
	again, err := store.New(dir)
	if err != nil || again.GetSettings().ProxyHostIP != "192.168.10.100" || again.GetSettings().ProxyPassword != last {
		t.Fatal("host IP or proxy auth lost on reload")
	}
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":7890,"proxyHostIP":""}`, 200)
	if st.GetSettings().ProxyHostIP != "" {
		t.Fatal("host IP not cleared")
	}
	state, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{result, string(state), authCall(t, s, "GET", "/api/settings", "", 200), authCall(t, s, "GET", "/api/system/status", "", 200)} {
		if strings.Contains(text, last) {
			t.Fatal("password exposed")
		}
	}
	s.applyConfig = func(context.Context, []byte, bool, func() error) error { return errors.New("test rollback") }
	put("other", "1234567890", 400)
	if st.GetSettings().ProxyPassword != last {
		t.Fatal("failed change applied")
	}
	file := filepath.Join(dir, st.Snapshot().ProxyFile)
	if err = os.Remove(file); err != nil {
		t.Fatal(err)
	}
	broken, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := generator.GenerateConfig(nil, broken.GetSettings(), "127.0.0.1:1")
	if err != nil || !strings.Contains(string(data), "mixed-port: 0") {
		t.Fatal("missing file must close listener")
	}
}

func TestProxyAuthMihomo(t *testing.T) {
	bin := os.Getenv("MIHOMO_TEST_BIN")
	if bin == "" {
		t.Skip("isolated real core required")
	}
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	const addr = "127.0.0.1:19095"
	mgr := mihomo.NewManager(bin, dir, addr)
	settings := st.GetSettings()
	settings.Mode = "direct"
	initial, err := generator.GenerateConfig(nil, settings, addr)
	if err != nil {
		t.Fatal(err)
	}
	if err = mgr.WriteConfig(initial); err != nil {
		t.Fatal(err)
	}
	if err = mgr.Start(); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
	s := New(st, mgr, testAccounts())
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != "" {
			t.Error("unexpected proxy header")
		}
		w.WriteHeader(204)
	}))
	defer target.Close()
	proxyClient := func(scheme, pass string) *http.Client {
		u := &url.URL{Scheme: scheme, Host: "127.0.0.1:7890"}
		if pass != "" {
			u.User = url.UserPassword("clash", pass)
		}
		tr := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}
		return &http.Client{Transport: tr, Timeout: 4 * time.Second}
	}
	// Mihomo can accept TCP connections before it starts forwarding traffic.
	// Retry only startup probes, never the authentication assertions below.
	waitReady := func(phase, pass string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		client := proxyClient("http", pass)
		client.Timeout = time.Second
		defer client.CloseIdleConnections()
		dialer := net.Dialer{Timeout: time.Second}
		var last error
		for attempt := 1; ; attempt++ {
			conn, err := dialer.DialContext(ctx, "tcp", addr)
			if err != nil {
				last = fmt.Errorf("controller %s: %w", addr, err)
			} else {
				conn.Close()
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
				if err != nil {
					t.Fatal(err)
				}
				res, err := client.Do(req)
				if err != nil {
					last = fmt.Errorf("HTTP proxy: %w", err)
				} else {
					res.Body.Close()
					switch res.StatusCode {
					case http.StatusNoContent:
						return
					case http.StatusBadGateway:
						last = fmt.Errorf("HTTP proxy: %s", res.Status)
					default:
						t.Fatalf("%s: unexpected proxy response %s", phase, res.Status)
					}
				}
			}
			select {
			case <-ctx.Done():
				t.Fatalf("%s: proxy not ready after 15s (%d attempts, expected HTTP 204): %v", phase, attempt, last)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	check := func(scheme, pass string, want bool) {
		t.Helper()
		client := proxyClient(scheme, pass)
		defer client.CloseIdleConnections()
		res, err := client.Get(target.URL)
		if err != nil {
			if want || scheme == "http" {
				t.Fatalf("%s request failed: %v", scheme, err)
			}
			return
		}
		defer res.Body.Close()
		expected := 204
		if !want {
			expected = 407
			if pass != "" {
				expected = 403
			}
		}
		if res.StatusCode != expected {
			t.Fatalf("%s accepted=%t status=%d", scheme, want, res.StatusCode)
		}
	}
	save := func(enabled bool, pass string) {
		authCall(t, s, "PUT", "/api/settings", fmt.Sprintf(`{"mode":"direct","mixedPort":7890,"proxyAuthEnabled":%t,"proxyUsername":"clash","proxyPassword":%q}`, enabled, pass), 200)
	}
	waitReady("startup", "")
	check("http", "", true)
	const pass = "test@pwd12"
	save(true, pass)
	for _, scheme := range []string{"http", "socks5"} {
		check(scheme, "", false)
		check(scheme, "wrong-pass", false)
		check(scheme, pass, true)
	}
	// The HTTP proxy also needs to authenticate CONNECT requests.
	tlsTarget := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer tlsTarget.Close()
	tunnel := tlsTarget.Client()
	tunnel.Timeout = 4 * time.Second
	tunnel.Transport.(*http.Transport).Proxy = http.ProxyURL(proxyAddress(st.GetSettings()))
	viaTLS, err := tunnel.Get(tlsTarget.URL)
	if err != nil {
		t.Fatal(err)
	}
	viaTLS.Body.Close()
	tunnel.CloseIdleConnections()
	if viaTLS.StatusCode != 204 {
		t.Fatal("CONNECT failed")
	}
	// SOCKS5 username/password negotiation and authenticated UDP association.
	udp, err := net.DialTimeout("tcp", "127.0.0.1:7890", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	udp.SetDeadline(time.Now().Add(3 * time.Second))
	exchange := func(request []byte, first, second byte) {
		t.Helper()
		if _, err := udp.Write(request); err != nil {
			t.Fatal(err)
		}
		var response [2]byte
		if _, err := io.ReadFull(udp, response[:]); err != nil || response != [2]byte{first, second} {
			t.Fatalf("unexpected SOCKS reply %v %v", response, err)
		}
	}
	exchange([]byte{5, 1, 2}, 5, 2)
	exchange(append([]byte{1, 5, 'c', 'l', 'a', 's', 'h', byte(len(pass))}, pass...), 1, 0)
	exchange([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}, 5, 0)
	udp.Close()
	client := s.updateClient(false)
	res, err := client.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	client.CloseIdleConnections()
	if res.StatusCode != 204 {
		t.Fatal("internal client failed")
	}
	if strings.Contains(authCall(t, s, "GET", "/api/mihomo/configs", "", 200), pass) {
		t.Fatal("controller leaked credentials")
	}
	save(true, "secondPwd1")
	check("http", pass, false)
	check("http", "secondPwd1", true)
	if err = mgr.Restart(); err != nil {
		t.Fatal(err)
	}
	waitReady("restart", "secondPwd1")
	check("socks5", "secondPwd1", true)
	save(false, "")
	check("socks5", "", true)
	check("http", "", true)
	checkUserMetadata(t, s)
}

func TestProxyAuthLegacy(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	next := st.Snapshot()
	next.ActiveProfileID = "example"
	next.Profiles = []store.Profile{{ID: "example", RawContent: "authentication: ['previous:legacy-demo']\nskip-auth-prefixes: [127.0.0.1/32]\nproxies: [{name: home, type: socks5, server: 192.0.2.1, port: 1080}]\nrules: ['MATCH,DIRECT']"}}
	if err = st.Commit(next); err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	var runtimeConfig string
	s.applyConfig = func(_ context.Context, data []byte, _ bool, commit func() error) error {
		runtimeConfig = string(data)
		return commit()
	}
	if !strings.Contains(authCall(t, s, "GET", "/api/settings", "", 200), `"legacyProxyAuth":true`) {
		t.Fatal("legacy not detected")
	}
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":7890,"proxyAuthEnabled":false}`, 200)
	if !strings.Contains(runtimeConfig, "previous:legacy-demo") {
		t.Fatal("unrelated edit lost legacy settings")
	}
	enable := `{"mixedPort":7890,"proxyAuthEnabled":true,"proxyUsername":"example","proxyPassword":"sample1234"}`
	authCall(t, s, "PUT", "/api/settings", enable, 409)
	authCall(t, s, "PUT", "/api/settings", strings.Replace(enable, "{", `{"takeOverProxyAuth":true,`, 1), 200)
	if strings.Contains(runtimeConfig, "legacy-demo") || strings.Contains(runtimeConfig, "skip-auth-prefixes") || !strings.Contains(runtimeConfig, "example:sample1234") {
		t.Fatal("takeover failed")
	}
	for _, query := range []string{"", "?file=1"} {
		y := authCall(t, s, "GET", "/api/profiles/example/yaml"+query, "", 200)
		if strings.Contains(y, "sample1234") || strings.Contains(y, "legacy-demo") {
			t.Fatal("preview exposed credentials")
		}
	}
	authCall(t, s, "PUT", "/api/settings", `{"mixedPort":7890,"proxyAuthEnabled":false}`, 200)
	if strings.Contains(runtimeConfig, "authentication") || strings.Contains(runtimeConfig, "skip-auth-prefixes") {
		t.Fatal("disabled auth reappeared")
	}
	files, err := filepath.Glob(filepath.Join(dir, "proxy-auth-*"))
	if err != nil || len(files) != 0 {
		t.Fatal("credential file not removed")
	}
}

func TestProxyHostNoReload(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), testAccounts())
	s.applyConfig = func(context.Context, []byte, bool, func() error) error {
		t.Fatal("host-only changes must not reload")
		return nil
	}
	const path = "/api/settings/proxy-host"
	guest := httptest.NewRecorder()
	s.Handler().ServeHTTP(guest, httptest.NewRequest("PATCH", path, strings.NewReader(`{"proxyHostIP":"10.23.45.67"}`)))
	if guest.Code != 401 {
		t.Fatal("guest host write")
	}
	for _, bad := range []string{"", "127.0.0.1", "nas.example.org", "8.8.8.8"} {
		authCall(t, s, "PATCH", path, fmt.Sprintf(`{"proxyHostIP":%q,"initialize":true}`, bad), 400)
	}
	patch := func(ip string, auto bool, want string) {
		t.Helper()
		text := authCall(t, s, "PATCH", path, fmt.Sprintf(`{"proxyHostIP":%q,"initialize":%t}`, ip, auto), 200)
		var result struct{ ProxyHostIP string }
		if json.Unmarshal([]byte(text), &result) != nil || result.ProxyHostIP != want || st.GetSettings().ProxyHostIP != want {
			t.Fatal("unexpected host", text)
		}
	}
	patch("10.23.45.67", true, "10.23.45.67")
	patch("192.168.1.7", true, "10.23.45.67")
	patch("172.17.1.8", false, "172.17.1.8")
	patch("10.23.45.67", true, "172.17.1.8")
	restored, err := store.New(dir)
	if err != nil || restored.GetSettings().ProxyHostIP != "172.17.1.8" {
		t.Fatal("manual host not persisted")
	}
}
