package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var secretName = regexp.MustCompile("^proxy-auth-[0-9]+$")
var proxyName = regexp.MustCompile("^[a-zA-Z0-9._-]{1,64}$")
var proxyPass = regexp.MustCompile("^[!-9;-~]{10,128}$")

type ProxyUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	Note     string `json:"note"`
	Enabled  bool   `json:"enabled"`
}

// The first active account is also used for the panel's internal proxy requests.
func (s *Settings) SetProxyUsers(enabled bool, users []ProxyUser) error {
	var primary ProxyUser
	names, ids := map[string]bool{}, map[string]bool{}
	for _, u := range users {
		if !proxyName.MatchString(u.Username) {
			return errors.New("用户名须为 1 至 64 位字母、数字、点、下划线或短横线")
		}
		if !proxyPass.MatchString(u.Password) {
			return errors.New("密码须为 10 至 128 位可打印 ASCII 字符，不含冒号或空格")
		}
		if len([]rune(u.Note)) > 80 || strings.ContainsAny(u.Note, "\r\n") {
			return errors.New("备注不能换行或超过 80 个字")
		}
		if !proxyName.MatchString(u.ID) || ids[u.ID] || names[u.Username] {
			return errors.New("代理用户重复")
		}
		names[u.Username], ids[u.ID] = true, true
		if enabled && u.Enabled && primary.ID == "" {
			primary = u
		}
	}
	if enabled && primary.ID == "" {
		return errors.New("开启认证时至少须保留一个启用的代理用户")
	}
	s.ProxyUsers = slices.Clone(users)
	s.ProxyUsername, s.ProxyPassword = primary.Username, primary.Password
	s.ProxyAuthEnabled, s.ProxyAuthManaged, s.ProxyPasswordSet = enabled, true, enabled
	return nil
}

// Preserve the old single-account API until the administrator confirms the new setup.
func (s *Settings) SetProxyAuth(enabled bool, username, password string) error {
	if !enabled {
		return s.SetProxyUsers(false, nil)
	}
	id := rand.Text()
	if len(s.ProxyUsers) == 1 {
		id = s.ProxyUsers[0].ID
		if password == "" {
			password = s.ProxyPassword
		}
	}
	return s.SetProxyUsers(true, []ProxyUser{{ID: id, Username: username, Password: password, Enabled: true}})
}

// state.json points to a fully written private file. Only a successful commit
// retires the previous file, so an interrupted save cannot replace its password.
type proxySecret struct {
	Username string      `json:",omitempty"`
	Password string      `json:",omitempty"`
	Users    []ProxyUser `json:"users,omitempty"`
}

func (s *Store) readProxySecret(st *AppState) {
	cfg := &st.Settings
	cfg.ProxyPasswordSet = false
	if !cfg.ProxyAuthEnabled && st.ProxyFile == "" {
		return
	}
	cfg.ProxyAuthManaged = true
	name := st.ProxyFile
	if !secretName.MatchString(name) {
		return
	}
	path := filepath.Join(filepath.Dir(s.path), name)
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	sum := sha256.Sum256(data)
	var sec proxySecret
	if hex.EncodeToString(sum[:]) != st.ProxyDigest || json.Unmarshal(data, &sec) != nil {
		return
	}
	if len(sec.Users) == 0 {
		if !cfg.ProxyAuthEnabled || sec.Username != cfg.ProxyUsername {
			return
		}
		// Derive a stable opaque ID without changing the file during an upgrade.
		sec.Users = []ProxyUser{{ID: name, Username: sec.Username, Password: sec.Password, Enabled: true}}
	}
	_ = cfg.SetProxyUsers(cfg.ProxyAuthEnabled, sec.Users)
}

func (s *Store) stageProxySecret(next *AppState) (string, error) {
	cfg := next.Settings
	next.ProxyFile, next.ProxyDigest = s.state.ProxyFile, s.state.ProxyDigest
	if slices.Equal(cfg.ProxyUsers, s.state.Settings.ProxyUsers) && cfg.ProxyAuthEnabled == s.state.Settings.ProxyAuthEnabled {
		return "", nil
	}
	if len(cfg.ProxyUsers) == 0 {
		if cfg.ProxyAuthEnabled {
			return "", errors.New("请重新设置代理凭据")
		}
		next.ProxyFile, next.ProxyDigest = "", ""
		return "", nil
	}
	data, err := json.Marshal(proxySecret{Users: cfg.ProxyUsers})
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), "proxy-auth-*")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	sum := sha256.Sum256(data)
	next.ProxyFile, next.ProxyDigest = filepath.Base(f.Name()), hex.EncodeToString(sum[:])
	return f.Name(), nil
}
