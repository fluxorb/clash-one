package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var secretName = regexp.MustCompile("^proxy-auth-[0-9]+$")
var proxyName = regexp.MustCompile("^[a-zA-Z0-9._-]{1,64}$")
var proxyPass = regexp.MustCompile("^[!-9;-~]{10,128}$")

func (s *Settings) SetProxyAuth(enabled bool, username, password string) error {
	if !enabled {
		s.ProxyUsername, s.ProxyPassword = "", ""
	} else {
		if !proxyName.MatchString(username) {
			return errors.New("代理用户名须为 1 至 64 位字母、数字、点、下划线或短横线")
		}
		if password == "" && s.ProxyAuthEnabled {
			password = s.ProxyPassword
		}
		if !proxyPass.MatchString(password) {
			return errors.New("代理密码须为 10 至 128 位可打印 ASCII 字符，不含冒号或空格")
		}
		s.ProxyUsername, s.ProxyPassword = username, password
	}
	s.ProxyAuthEnabled, s.ProxyAuthManaged, s.ProxyPasswordSet = enabled, true, enabled
	return nil
}

// state.json points to a fully written private file. Only a successful commit
// retires the previous file, so an interrupted save cannot replace its password.
type proxySecret struct{ Username, Password string }

func (s *Store) readProxySecret(st *AppState) {
	cfg := &st.Settings
	cfg.ProxyPasswordSet = false
	if !cfg.ProxyAuthEnabled {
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
	if hex.EncodeToString(sum[:]) != st.ProxyDigest || json.Unmarshal(data, &sec) != nil || sec.Username != cfg.ProxyUsername {
		return
	}
	_ = cfg.SetProxyAuth(true, sec.Username, sec.Password)
}

func (s *Store) stageProxySecret(next *AppState) (string, error) {
	cfg := next.Settings
	next.ProxyFile, next.ProxyDigest = s.state.ProxyFile, s.state.ProxyDigest
	if !cfg.ProxyAuthEnabled {
		next.ProxyFile, next.ProxyDigest = "", ""
		return "", nil
	}
	if cfg.ProxyPassword == s.state.Settings.ProxyPassword && cfg.ProxyUsername == s.state.Settings.ProxyUsername {
		return "", nil
	}
	if !proxyName.MatchString(cfg.ProxyUsername) || !proxyPass.MatchString(cfg.ProxyPassword) {
		return "", errors.New("请重新设置代理凭据")
	}
	data, err := json.Marshal(proxySecret{cfg.ProxyUsername, cfg.ProxyPassword})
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
