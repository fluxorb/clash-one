package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"mihomo-verge/internal/store"
)

type userInfo struct {
	store.ProxyUser
	Active int   `json:"active"`
	Today  int64 `json:"today"`
	Recent int64 `json:"recent"`
}

func (s *Server) handleProxyUsers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	state := s.store.Snapshot()
	cfg := state.Settings
	if id := r.URL.Query().Get("id"); id != "" {
		for _, user := range cfg.ProxyUsers {
			if cfg.ProxyAuthEnabled && user.ID == id {
				writeJSON(w, 200, user)
				return
			}
		}
		writeJSON(w, 404, map[string]string{"error": "代理用户不可用"})
		return
	}
	users := make([]userInfo, 0, len(cfg.ProxyUsers))
	if cfg.ProxyAuthEnabled {
		for _, u := range cfg.ProxyUsers {
			u.Password = ""
			users = append(users, userInfo{ProxyUser: u})
		}
	}
	prefs := s.ranking.userTotals(time.Now(), users)
	writeJSON(w, 200, map[string]any{
		"enabled": cfg.ProxyAuthEnabled, "legacy": legacyAuth(state), "saved": len(cfg.ProxyUsers),
		"broken": state.ProxyFile != "" && len(cfg.ProxyUsers) == 0 || cfg.ProxyAuthEnabled && !cfg.ProxyPasswordSet,
		"ip":     cfg.ProxyHostIP, "port": cfg.ProxyHostPort, "mixedPort": cfg.MixedPort, "confirmed": cfg.ProxyHostConfirmed,
		"allowLan": cfg.AllowLan, "users": users, "traffic": prefs, "revision": cfg.ProxyRevision,
	})
}

type userChange struct {
	Action     string          `json:"action"`
	Revision   int             `json:"revision"`
	User       store.ProxyUser `json:"user"`
	IP         string          `json:"ip"`
	Port       int             `json:"port"`
	CustomPort *bool           `json:"customPort"`
	Takeover   bool            `json:"takeover"`
}

func (c userChange) apply(cfg *store.Settings) error {
	users := cfg.ProxyUsers
	if c.Action != "enable" && c.Action != "address" && !cfg.ProxyAuthEnabled {
		return errors.New("请先开启代理认证")
	}
	// An account-only enable must preserve the guest address, even when unconfirmed.
	// Older clients also send an address on enable.
	if c.Action == "address" || (c.Action == "enable" && (c.IP != "" || c.Port != 0 || c.CustomPort != nil)) {
		if !validProxyHost(c.IP) {
			return errors.New("请填写 NAS 的局域网 IPv4 地址")
		}
		if c.CustomPort != nil && !*c.CustomPort {
			c.Port = 0 // Resolve against the current mixed port when displaying connection details.
		} else if c.Port < 1 || c.Port > 65535 {
			return errors.New("代理端口须为 1 至 65535")
		} else if c.CustomPort == nil && c.Port == cfg.MixedPort {
			c.Port = 0 // Legacy clients inferred the mode by comparing the two ports.
		}
		cfg.ProxyHostIP, cfg.ProxyHostPort, cfg.ProxyHostConfirmed = c.IP, c.Port, true
		if c.Action == "address" {
			return nil
		}
	}
	if c.Action == "enable" {
		if cfg.ProxyAuthEnabled {
			return errors.New("认证已开启，请刷新页面")
		}
		if len(users) > 0 {
			return cfg.SetProxyUsers(true, users)
		}
		c.Action = "create"
	}
	u := c.User
	u.Username, u.Note = strings.TrimSpace(u.Username), strings.TrimSpace(u.Note)
	switch c.Action {
	case "disable":
		return cfg.SetProxyUsers(false, users)
	case "create":
		u.ID = rand.Text()
		users = append(users, u)
	case "edit", "delete", "toggle":
		i := slices.IndexFunc(users, func(v store.ProxyUser) bool { return v.ID == u.ID })
		if i < 0 {
			return errors.New("代理用户不存在")
		}
		switch c.Action {
		case "edit":
			if u.Password == "" {
				u.Password = users[i].Password
			}
			users[i] = u
		case "toggle":
			users[i].Enabled = u.Enabled
		case "delete":
			users = slices.Delete(users, i, i+1)
		}
	default:
		return errors.New("未知操作")
	}
	return cfg.SetProxyUsers(true, users)
}

func (s *Server) changeProxyUsers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req userChange
	fail := func(code int, msg string) { writeJSON(w, code, map[string]string{"error": msg}) }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
		fail(400, "请求无效")
		return
	}
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	next := s.store.Snapshot()
	if next.Settings.ProxyRevision != req.Revision {
		fail(409, "代理设置已变更，请刷新后重试")
		return
	}
	if legacyAuth(next) && !req.Takeover {
		fail(409, "请确认接管配置文件中的代理认证")
		return
	}
	// Panel takeover is persisted even while authentication is switched off.
	// Report the first activation only to the request that successfully commits it.
	firstActivation := req.Action == "enable" && !next.Settings.ProxyAuthManaged
	if err := req.apply(&next.Settings); err != nil {
		fail(400, err.Error())
		return
	}
	next.Settings.ProxyRevision++
	var err error
	if req.Action == "address" {
		err = s.store.Commit(next)
	} else {
		err = s.publish(r.Context(), next, nil)
	}
	if err != nil {
		fail(500, "应用代理设置失败，请检查内核状态")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true, "firstActivation": firstActivation})
}
