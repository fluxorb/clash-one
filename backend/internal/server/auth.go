package server

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type credentials struct {
	Username   string `json:"username"`
	Salt       string `json:"salt"`
	Hash       []byte `json:"pbkdf2_sha256"`
	Iterations int    `json:"iterations"`
	Days       int    `json:"days"`
}
type session struct {
	ctx      context.Context
	cancel   context.CancelFunc
	remember bool
}
type Accounts struct {
	mu         sync.Mutex
	path, code string
	user       credentials
	sessions   map[string]session
	attempts   int
	retry      time.Time
}

func derive(password string, c credentials) []byte {
	key, err := pbkdf2.Key(sha256.New, password, []byte(c.Salt), c.Iterations, 32)
	if err != nil {
		panic(err)
	}
	return key
}
func validName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 48 && strings.IndexFunc(name, unicode.IsControl) < 0
}
func (a *Accounts) save(name, password string, days int) error {
	if !validName(name) {
		return errors.New("用户名需要 1 至 48 个可见字符")
	}
	if days != 1 && days != 7 && days != 30 {
		return errors.New("登录有效期无效")
	}
	c := a.user
	c.Username, c.Days = name, days
	if password != "" || len(c.Hash) == 0 {
		if utf8.RuneCountInString(strings.TrimSpace(password)) < 8 || len(password) > 1024 {
			return errors.New("密码至少 8 个字符，最多 1024 字节")
		}
		c.Salt = randomHex(16)
		c.Iterations = 600000
		c.Hash = derive(password, c)
	}
	f, err := os.CreateTemp(filepath.Dir(a.path), ".auth-*")
	if err != nil {
		return errors.New("无法写入管理员配置")
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(c)
	closeErr := f.Close()
	if err != nil || closeErr != nil || os.Rename(f.Name(), a.path) != nil {
		return errors.New("保存管理员配置失败")
	}
	a.user = c
	a.code = ""
	return nil
}

// Only the container operator can initiate recovery. The code changes on each start.
func ResetAccount(dir string) error {
	return os.WriteFile(filepath.Join(dir, ".reset-auth"), nil, 0600)
}

func OpenAccounts(dir, name, password string) (*Accounts, error) {
	a := &Accounts{path: filepath.Join(dir, "auth.json"), sessions: make(map[string]session)}
	marker := filepath.Join(dir, ".reset-auth")
	_, resetErr := os.Lstat(marker)
	if resetErr == nil {
		if err := os.Rename(marker, a.path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(resetErr) {
		return nil, resetErr
	}
	data, err := os.ReadFile(a.path)
	switch {
	case os.IsNotExist(err):
		if password != "" {
			if name == "" {
				name = "admin"
			}
			return a, a.save(strings.TrimSpace(name), password, 7)
		}
	case err != nil:
		return nil, err
	case len(data) > 0:
		c := &a.user
		if json.Unmarshal(data, c) != nil || !validName(c.Username) || len(c.Hash) != 32 || len(c.Salt) != 32 || c.Iterations != 600000 || (c.Days != 1 && c.Days != 7 && c.Days != 30) {
			return nil, errors.New("管理员配置损坏，请执行本地 reset-auth 后重启")
		}
		return a, nil
	}
	a.code = randomHex(12)
	log.Printf("[auth] 管理员一次性初始化码 %s", a.code)
	return a, nil
}

func (a *Accounts) current(r *http.Request) (string, session, bool) {
	cookie, err := r.Cookie("mv_session")
	if err != nil {
		return "", session{}, false
	}
	sess, ok := a.sessions[cookie.Value]
	if !ok || sess.ctx.Err() != nil {
		return "", session{}, false
	}
	return cookie.Value, sess, true
}
func (a *Accounts) revoke(keep string) {
	for token, sess := range a.sessions {
		if token != keep {
			sess.cancel()
			delete(a.sessions, token)
		}
	}
}
func (a *Accounts) issue(w http.ResponseWriter, r *http.Request, remember bool) {
	for key, v := range a.sessions {
		if v.ctx.Err() != nil {
			delete(a.sessions, key)
		}
	}
	if len(a.sessions) >= 64 {
		for key, v := range a.sessions {
			v.cancel()
			delete(a.sessions, key)
			break
		}
	}
	ttl := time.Duration(a.user.Days) * 24 * time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), ttl)
	token := randomHex(32)
	a.sessions[token] = session{ctx, cancel, remember}
	cookie := &http.Cookie{Name: "mv_session", Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode}
	if remember {
		cookie.MaxAge = int(ttl.Seconds())
	}
	http.SetCookie(w, cookie)
}
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a := s.accounts
		a.mu.Lock()
		_, sess, ok := a.current(r)
		a.mu.Unlock()
		if !ok {
			writeJSON(w, 401, map[string]string{"error": "请先登录管理面板"})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			stop := context.AfterFunc(sess.ctx, cancel)
			defer stop()
			r = r.WithContext(ctx)
		}
		next(w, r)
	}
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	a := s.accounts
	a.mu.Lock()
	defer a.mu.Unlock()
	_, _, ok := a.current(r)
	status := map[string]any{"authRequired": true, "authenticated": ok, "setup": a.code != ""}
	if ok {
		status["username"] = a.user.Username
		status["days"] = a.user.Days
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, status)
}
func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	a := s.accounts
	var req struct {
		Username, Password, Code, Current string
		Days                              int
		Remember                          bool
	}
	fail := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }
	if r.URL.Path != "/api/auth/logout" && json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
		fail(400, "请求格式错误")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key, sess, ok := a.current(r)
	if r.URL.Path == "/api/auth/logout" {
		if ok {
			sess.cancel()
			delete(a.sessions, key)
		}
		http.SetCookie(w, &http.Cookie{Name: "mv_session", Path: "/", MaxAge: -1, HttpOnly: true})
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if time.Now().Before(a.retry) {
		fail(429, "尝试过于频繁，请稍后再试")
		return
	}
	reject := func(msg string) {
		a.attempts++
		if a.attempts >= 5 {
			a.retry = time.Now().Add(time.Minute)
			a.attempts = 0
		}
		fail(401, msg)
	}
	req.Username = strings.TrimSpace(req.Username)
	switch r.URL.Path {
	case "/api/auth/setup":
		if a.code == "" {
			fail(409, "管理员已初始化")
			return
		}
		if subtle.ConstantTimeCompare([]byte(a.code), []byte(strings.TrimSpace(req.Code))) != 1 {
			reject("初始化码不正确")
			return
		}
		if err := a.save(req.Username, req.Password, 7); err != nil {
			fail(400, err.Error())
			return
		}
		a.issue(w, r, req.Remember)
	case "/api/auth/login":
		if a.code != "" {
			fail(409, "请先初始化管理员")
			return
		}
		if subtle.ConstantTimeCompare(derive(req.Password, a.user), a.user.Hash) != 1 || req.Username != a.user.Username {
			reject("用户名或密码不正确")
			return
		}
		if ok {
			sess.cancel()
			delete(a.sessions, key)
		}
		a.issue(w, r, req.Remember)
	case "/api/auth/account", "/api/auth/revoke":
		if !ok {
			fail(401, "请重新登录")
			return
		}
		if subtle.ConstantTimeCompare(derive(req.Current, a.user), a.user.Hash) != 1 {
			reject("当前密码不正确")
			return
		}
		if r.URL.Path == "/api/auth/revoke" {
			a.revoke(key)
		} else {
			if err := a.save(req.Username, req.Password, req.Days); err != nil {
				fail(400, err.Error())
				return
			}
			a.revoke("")
			a.issue(w, r, sess.remember)
		}
	default:
		fail(404, "未知操作")
		return
	}
	a.attempts = 0
	writeJSON(w, 200, map[string]bool{"ok": true})
}
