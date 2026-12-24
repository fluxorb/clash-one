package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"

	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/store"
	"mihomo-verge/web"
)

type Server struct {
	changeMu    sync.Mutex // serialize validation, kernel application and state publication
	applyConfig func(context.Context, []byte, bool, func() error) error
	store       *store.Store
	mihomo      *mihomo.Manager
	webPassword string
	sessionsMu  sync.RWMutex
	sessions    map[string]bool
	proxy       *httputil.ReverseProxy
	mux         *http.ServeMux
}

func New(st *store.Store, mgr *mihomo.Manager, webPassword string) *Server {
	target, _ := url.Parse("http://" + mgr.ControllerAddr())
	rp := httputil.NewSingleHostReverseProxy(target)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.URL.Path = strings.TrimPrefix(req.URL.Path, "/api/mihomo")
		if req.URL.Path == "" {
			req.URL.Path = "/"
		}
		if req.URL.RawPath != "" {
			req.URL.RawPath = strings.TrimPrefix(req.URL.RawPath, "/api/mihomo")
		}
		secret := st.GetSettings().ControllerSecret
		if secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
			q := req.URL.Query()
			if q.Get("token") == "" {
				q.Set("token", secret)
				req.URL.RawQuery = q.Encode()
			}
		}
		req.Host = target.Host
	}

	s := &Server{
		applyConfig: mgr.ApplyCandidate,
		store:       st,
		mihomo:      mgr,
		webPassword: strings.TrimSpace(webPassword),
		sessions:    make(map[string]bool),
		proxy:       rp,
		mux:         http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.corsMiddleware(s.mux)
}

func (s *Server) registerRoutes() {
	// Auth
	s.mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)

	// System
	s.mux.HandleFunc("GET /api/system/status", s.requireAuth(s.handleSystemStatus))
	s.mux.HandleFunc("POST /api/system/reload", s.requireAuth(s.handleSystemReload))
	s.mux.HandleFunc("POST /api/system/restart", s.requireAuth(s.handleSystemRestart))
	s.mux.HandleFunc("POST /api/system/geo-update", s.requireAuth(s.handleGeoUpdate))

	// Profiles
	s.mux.HandleFunc("GET /api/profiles", s.requireAuth(s.handleListProfiles))
	s.mux.HandleFunc("POST /api/profiles", s.requireAuth(s.handleCreateProfile))
	s.mux.HandleFunc("POST /api/profiles/preview", s.requireAuth(s.handlePreviewContent))
	s.mux.HandleFunc("PUT /api/profiles/{id}", s.requireAuth(s.handleUpdateProfile))
	s.mux.HandleFunc("DELETE /api/profiles/{id}", s.requireAuth(s.handleDeleteProfile))
	s.mux.HandleFunc("POST /api/profiles/{id}/activate", s.requireAuth(s.handleActivateProfile))
	s.mux.HandleFunc("POST /api/profiles/{id}/update", s.requireAuth(s.handleRefreshProfile))
	s.mux.HandleFunc("GET /api/profiles/{id}/yaml", s.requireAuth(s.handleProfileYAML))

	// Settings
	s.mux.HandleFunc("GET /api/settings", s.requireAuth(s.handleGetSettings))
	s.mux.HandleFunc("PUT /api/settings", s.requireAuth(s.handleUpdateSettings))

	// Reverse proxy to mihomo controller (REST + WebSockets)
	s.mux.HandleFunc("/api/mihomo/", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		s.proxy.ServeHTTP(w, r)
	}))

	// Static SPA assets
	distFS, err := fs.Sub(web.DistFS, "dist")
	if err == nil {
		fileServer := http.FileServer(http.FS(distFS))
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "API 路由不存在"})
				return
			}
			cleanPath := strings.TrimPrefix(r.URL.Path, "/")
			if cleanPath == "" {
				cleanPath = "index.html"
			}
			if _, err := fs.Stat(distFS, cleanPath); err != nil {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				fileServer.ServeHTTP(w, r2)
				return
			}
			fileServer.ServeHTTP(w, r)
		})
	}
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) isAuthenticated(r *http.Request) bool {
	if s.webPassword == "" {
		return true
	}
	c, err := r.Cookie("mv_session")
	if err != nil {
		return false
	}
	s.sessionsMu.RLock()
	ok := s.sessions[c.Value]
	s.sessionsMu.RUnlock()
	return ok
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "请先登录管理面板"})
			return
		}
		next(w, r)
	}
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authRequired":  s.webPassword != "",
		"authenticated": s.isAuthenticated(r),
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if s.webPassword == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Password), []byte(s.webPassword)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "密码不正确"})
		return
	}
	tok := randomHex(24)
	s.sessionsMu.Lock()
	s.sessions[tok] = true
	s.sessionsMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     "mv_session",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400 * 7,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("mv_session"); err == nil {
		s.sessionsMu.Lock()
		delete(s.sessions, c.Value)
		s.sessionsMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:   "mv_session",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
