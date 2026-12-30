package server

import (
	"context"
	"crypto/rand"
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
	internalPorts sync.Map
	history       history
	ranking       ranking
	releases      releases
	probes        chan struct{}
	maintenanceMu sync.Mutex
	changeMu      sync.Mutex // serialize validation, kernel application and state publication
	applyConfig   func(context.Context, []byte, bool, func() error) error
	store         *store.Store
	mihomo        *mihomo.Manager
	accounts      *Accounts
	exitCache     exitCache
	proxy         *httputil.ReverseProxy
	mux           *http.ServeMux
}

func New(st *store.Store, mgr *mihomo.Manager, accounts *Accounts) *Server {
	target, _ := url.Parse("http://" + mgr.ControllerAddr())
	rp := httputil.NewSingleHostReverseProxy(target)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.Header.Del("Proxy-Authorization")
		if strings.HasPrefix(req.URL.Path, "/api/mihomo/configs") {
			req.Header.Del("Accept-Encoding")
		}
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
		probes:      make(chan struct{}, 8),
		applyConfig: mgr.ApplyCandidate,
		store:       st,
		mihomo:      mgr,
		accounts:    accounts,
		proxy:       rp,
		mux:         http.NewServeMux(),
	}
	rp.ModifyResponse = func(res *http.Response) error {
		if res.StatusCode < 300 && (res.Request.Method == "PUT" || res.Request.Method == "PATCH") {
			s.exitCache.invalidate()
		}
		return filterCoreSettings(res)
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
	for _, route := range []string{"setup", "login", "logout", "account", "revoke"} {
		s.mux.HandleFunc("POST /api/auth/"+route, s.handleAuth)
	}

	s.mux.HandleFunc("POST /api/settings/proxy-password", s.requireAuth(s.handleNewPassword))
	s.mux.HandleFunc("GET /api/proxy-users", s.requireAuth(s.handleProxyUsers))
	s.mux.HandleFunc("PATCH /api/proxy-users", s.requireAuth(s.changeProxyUsers))
	s.mux.HandleFunc("POST /api/system/self-check", s.requireAuth(s.handleSelfCheck))
	// System
	for _, method := range []string{"GET", "PATCH", "DELETE"} {
		s.mux.HandleFunc(method+" /api/settings/traffic", s.requireAuth(s.handleTrafficSettings))
	}
	s.mux.HandleFunc("GET /api/system/ranking", s.requireAuth(s.handleRanking))
	s.mux.HandleFunc("GET /api/system/history", s.requireAuth(s.handleHistory))
	s.mux.HandleFunc("POST /api/system/probe/{site}", s.requireAuth(s.handleProbe))
	s.mux.HandleFunc("GET /api/system/status", s.requireAuth(s.handleSystemStatus))
	s.mux.HandleFunc("POST /api/system/reload", s.requireAuth(s.handleSystemReload))
	s.mux.HandleFunc("POST /api/system/restart", s.requireAuth(s.handleSystemRestart))
	s.mux.HandleFunc("GET /api/system/maintenance", s.requireAuth(s.handleMaintenance))
	s.mux.HandleFunc("POST /api/system/geo-update", s.requireAuth(s.handleMaintenance))
	s.mux.HandleFunc("POST /api/system/core-versions", s.requireAuth(s.handleMaintenance))
	s.mux.HandleFunc("POST /api/system/core-update", s.requireAuth(s.handleMaintenance))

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
	s.mux.HandleFunc("PATCH /api/settings/proxy-host", s.requireAuth(s.handleProxyHost))
	s.mux.HandleFunc("GET /api/settings", s.requireAuth(s.handleGetSettings))
	s.mux.HandleFunc("PATCH /api/settings/updates", s.requireAuth(s.handleUpdateSettings))
	s.mux.HandleFunc("PUT /api/settings", s.requireAuth(s.handleUpdateSettings))

	// Reverse proxy to mihomo controller (REST + WebSockets)
	s.mux.HandleFunc("/api/mihomo/", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		// Do not allow the raw controller to bypass managed downloads.
		if r.Method == http.MethodPost || (r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/mihomo/configs")) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "请使用面板维护接口"})
			return
		}
		s.proxy.ServeHTTP(w, r)
	}))

	// Static SPA assets
	distFS, err := fs.Sub(web.DistFS, "dist")
	if err == nil {
		fileServer := http.FileServer(http.FS(distFS))
		// These names stay constant across releases. Revalidate on each visit
		// and return a real 404 if an installation asset is missing.
		serveInstallAsset := func(contentType string) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("Content-Type", contentType)
				fileServer.ServeHTTP(w, r)
			}
		}
		s.mux.HandleFunc("GET /manifest.webmanifest", serveInstallAsset("application/manifest+json"))
		s.mux.HandleFunc("GET /service-worker.js", serveInstallAsset("text/javascript; charset=utf-8"))
		s.mux.HandleFunc("GET /icons/{name}", serveInstallAsset("image/png"))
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
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "不允许跨站访问面板"})
				return
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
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
