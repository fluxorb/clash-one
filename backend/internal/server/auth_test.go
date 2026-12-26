package server

import (
	"context"
	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/store"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testAccounts() *Accounts {
	return &Accounts{sessions: map[string]session{"test": {ctx: context.Background(), cancel: func() {}}}}
}
func authenticated(s *Server) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "mv_session", Value: "test"})
		s.Handler().ServeHTTP(w, r)
	})
}

func TestAccountLifecycle(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := OpenAccounts(dir, "", "")
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, mihomo.NewManager("", dir, "127.0.0.1:1"), a)
	call := func(path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/auth/"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		s.Handler().ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w
	}
	input := `{"username":"admin","password":"test-only-123","code":"` + a.code + `","remember":true}`
	call("setup", `{"code":"wrong"}`, nil, 401)
	call("setup", strings.Replace(input, "test-only-123", "short", 1), nil, 400)
	one := call("setup", input, nil, 200).Result().Cookies()[0]
	if !one.HttpOnly || one.MaxAge != 604800 {
		t.Fatal("remember cookie")
	}
	call("setup", input, nil, 409)
	call("login", strings.Replace(input, "admin", "other", 1), nil, 401)
	two := call("login", input, nil, 200).Result().Cookies()[0]
	call("revoke", `{"current":"test-only-123"}`, one, 200)
	call("account", `{}`, two, 401)
	call("account", `{"current":"wrong"}`, one, 401)
	change := `{"current":"test-only-123","username":"本地管理","password":"12345678","days":30}`
	three := call("account", change, one, 200).Result().Cookies()[0]
	if three.MaxAge != 2592000 {
		t.Fatal("duration")
	}
	call("account", change, one, 401)
	call("logout", "", three, 200)
	call("revoke", "{}", three, 401)
	data, _ := os.ReadFile(filepath.Join(dir, "auth.json"))
	if strings.Contains(string(data), "12345678") {
		t.Fatal("plaintext")
	}
	s.accounts, err = OpenAccounts(dir, "admin", "test-only-123")
	if err != nil {
		t.Fatal(err)
	}
	call("login", input, nil, 401)
	cookie := call("login", change, nil, 200).Result().Cookies()[0]
	if cookie.MaxAge != 0 {
		t.Fatal("session cookie")
	}
	if err := ResetAccount(dir); err != nil {
		t.Fatal(err)
	}
	reset, err := OpenAccounts(dir, "admin", "test-only-123")
	if err != nil || reset.code == "" {
		t.Fatal("recovery failed")
	}
}
