package server

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/store"
)

func (s *Server) handleNewPassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var buf [10]byte
	for i := range buf {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "生成密码失败"})
			return
		}
		buf[i] = alphabet[n.Int64()]
	}
	writeJSON(w, 200, map[string]string{"password": string(buf[:])})
}

func proxyAddress(cfg store.Settings) *url.URL {
	port := cfg.MixedPort
	if port <= 0 {
		port = 7890
	}
	u := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
	if cfg.ProxyAuthEnabled {
		u.User = url.UserPassword(cfg.ProxyUsername, cfg.ProxyPassword)
	}
	return u
}

func legacyAuth(next store.AppState) bool {
	if next.Settings.ProxyAuthManaged {
		return false
	}
	for i := range next.Profiles {
		if next.Profiles[i].ID == next.ActiveProfileID {
			return generator.HasProfileAuth(&next.Profiles[i])
		}
	}
	return false
}

// Only the mode and other non-credential settings may reach the dashboard.
func filterCoreSettings(res *http.Response) error {
	if strings.TrimRight(res.Request.URL.Path, "/") != "/configs" || res.Request.Method != "GET" || res.StatusCode != 200 {
		return nil
	}
	defer res.Body.Close()
	var data map[string]json.RawMessage
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		return err
	}
	delete(data, "authentication")
	delete(data, "secret")
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	res.Body = io.NopCloser(bytes.NewReader(b))
	res.ContentLength = int64(len(b))
	res.Header.Del("Content-Length")
	return nil
}
