package mihomo

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"mihomo-verge/internal/official"
)

// A writable /config must never be sufficient to authorize an executable.
// Authenticate the selection and binary digest with a key outside that volume.
func (m *Manager) EnableCoreUpdates(password string) {
	if password != "" && runtime.GOOS == "linux" {
		m.installKey = []byte(password)
	}
}

// Keep executable verification independent of editable panel data and credentials.
func (m *Manager) LoadInstallKey(dir, legacy string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	if dir == "" {
		home, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, "clash-one-keys")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file := filepath.Join(dir, "core.key")
	key, err := os.ReadFile(file)
	first := os.IsNotExist(err)
	if os.IsNotExist(err) {
		key = make([]byte, 32)
		rand.Read(key)
		out, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = out.Write(key)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	} else if err != nil {
		return err
	}
	if len(key) != 32 {
		return errors.New("内核密钥格式无效")
	}
	m.installKey = key
	if first && legacy != "" {
		sel, err := m.readSelection()
		if err == nil {
			return m.migrateSelection(sel, legacy)
		}
	}
	return nil
}

// Re-sign only a legacy slot authenticated by the previous deployment secret.
func (m *Manager) migrateSelection(sel selection, legacy string) error {
	path := m.selectionFile()
	dir := filepath.Dir(path)
	slot := filepath.Join(dir, sel.Slot)
	info, err := os.Lstat(slot)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 160<<20 {
		return nil
	}
	f, err := os.Open(slot)
	if err != nil {
		return nil
	}
	defer f.Close()
	old := hmac.New(sha256.New, []byte(legacy))
	current := hmac.New(sha256.New, m.installKey)
	both := io.MultiWriter(old, current)
	writeIdentity(both, &sel)
	if _, err = io.Copy(both, io.LimitReader(f, 160<<20)); err != nil {
		return err
	}
	sig, err := hex.DecodeString(sel.MAC)
	if err != nil || !hmac.Equal(old.Sum(nil), sig) {
		return nil
	}
	sel.MAC = hex.EncodeToString(current.Sum(nil))
	tmp, err := os.CreateTemp(dir, ".selection-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(sel)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func writeIdentity(w io.Writer, s *selection) {
	fmt.Fprintf(w, "clash-one-core/v1\n%s\n%s\n%s\n%s\n", runtime.GOARCH, s.Image, s.Version, s.Slot)
}

type selection struct {
	Version string
	Image   string
	Slot    string
	MAC     string
}

var versionPattern = regexp.MustCompile(`(?i)\bmihomo\s+(?:meta\s+)?(v[0-9]+\.[0-9]+\.[0-9]+)\b`)

func binaryVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-v")
	cmd.Env = coreEnv()
	b, err := cmd.Output()
	if err == nil {
		if v := versionPattern.FindSubmatch(b); len(v) > 1 {
			return string(v[1])
		}
	}
	return ""
}

func (m *Manager) check(path string) error {
	return m.validateConfig(context.Background(), path, m.ConfigPath())
}
func (m *Manager) validateConfig(ctx context.Context, path, config string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := m.command(ctx, path, config, true).Run(); err != nil {
		return fmt.Errorf("内核无法通过当前配置校验：%w", err)
	}
	return nil
}

func (m *Manager) startHealthy(path, version string) error {
	if err := m.launch(path, version); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ready := false
	for {
		select {
		case <-m.done:
			m.stopLocked()
			return errors.New("内核启动后异常退出")
		case <-ctx.Done():
			m.stopLocked()
			return errors.New("等待内核控制接口超时")
		case <-time.After(200 * time.Millisecond):
			st := m.GetStatus(ctx)
			ok := st.Version != "" && (version == "" || st.Version == version)
			if ok && ready {
				return nil
			}
			ready = ok
		}
	}
}

func (m *Manager) fallback(path, version string, cause error) error {
	m.stopLocked()
	if err := m.startHealthy(path, version); err == nil {
		return fmt.Errorf("%w，已回滚至原内核", cause)
	} else {
		cause = errors.Join(cause, err)
	}
	if path != m.builtin {
		if err := m.startHealthy(m.builtin, m.builtinVersion); err == nil {
			m.cleanTemp()
			return fmt.Errorf("%w，已回退到内置内核", cause)
		} else {
			cause = errors.Join(cause, err)
		}
	}
	return fmt.Errorf("回滚失败，请检查配置和端口：%w", cause)
}

func (m *Manager) cleanTemp() {
	if m.activeTemp != "" {
		os.Remove(m.activeTemp)
		m.activeTemp = ""
	}
}

func (m *Manager) selectionFile() string { return filepath.Join(m.configDir, "core", "active.json") }

func (m *Manager) readSelection() (selection, error) {
	var s selection
	path := m.selectionFile()
	fi, err := os.Lstat(path)
	if err != nil {
		return s, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 1024 {
		return s, errors.New("内核选择记录异常")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return s, err
	}
	if s.Slot != "a" && s.Slot != "b" {
		return s, errors.New("无效的内核位置")
	}
	_, err = official.CoreName(s.Version, runtime.GOARCH)
	return s, err
}

// Copy to a private executable file before verification, including on noexec NAS volumes.
func (m *Manager) prepare(s *selection, src string) (string, error) {
	install := src != ""
	if !install {
		src = filepath.Join(m.configDir, "core", s.Slot)
	}
	fi, err := os.Lstat(src)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 160<<20 {
		return "", errors.New("内核文件异常")
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp("", "clash-one-core-*")
	if err != nil {
		return "", err
	}
	path := out.Name()
	keep := false
	defer func() {
		if !keep {
			os.Remove(path)
		}
	}()
	mac := hmac.New(sha256.New, m.installKey)
	writeIdentity(mac, s)
	n, err := io.Copy(io.MultiWriter(mac, out), io.LimitReader(in, 160<<20))
	closeErr := out.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if n != fi.Size() {
		return "", errors.New("内核文件大小变化")
	}
	if install {
		s.MAC = hex.EncodeToString(mac.Sum(nil))
	}
	signature, err := hex.DecodeString(s.MAC)
	if err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		return "", errors.New("内核校验失败，文件或校验密钥不匹配")
	}
	if err = os.Chmod(path, 0700); err != nil {
		return "", err
	}
	if binaryVersion(path) != s.Version {
		return "", errors.New("内核版本校验失败")
	}
	keep = true
	return path, nil
}

func (m *Manager) resumeCore() error {
	if len(m.installKey) == 0 || runtime.GOOS != "linux" {
		return nil
	}
	s, err := m.readSelection()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.Image != m.builtinVersion {
		return errors.New("镜像内置版本已变化")
	}
	path, err := m.prepare(&s, "")
	if err != nil {
		return err
	}
	m.activeTemp = path
	if err = m.check(path); err == nil {
		err = m.startHealthy(path, s.Version)
	}
	if err != nil {
		m.cleanTemp()
	}
	return err
}

// Only commit the new selection after the controller reports the expected version.
func (m *Manager) SwitchCore(ctx context.Context, c *http.Client, version string) error {
	if runtime.GOOS != "linux" || len(m.installKey) == 0 {
		return errors.New("切换内核需要 Linux 和独立校验密钥")
	}
	dir := filepath.Dir(m.selectionFile())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return errors.New("内核目录不可用")
	}
	stage, err := os.MkdirTemp(dir, ".stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	file := filepath.Join(stage, "mihomo")
	if version != "builtin" {
		if err = official.DownloadCore(ctx, c, version, runtime.GOARCH, file); err != nil {
			return err
		}
	}
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	if _, err = m.repairGeo(true); err != nil {
		return err
	}
	if m.builtinVersion == "" {
		return errors.New("无法确认内置内核版本")
	}
	target := m.builtin
	persist := func() error {
		err := os.Remove(m.selectionFile())
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if version == "builtin" {
		version = m.builtinVersion
	} else {
		sel := selection{Version: version, Image: m.builtinVersion, Slot: "a"}
		if old, _ := m.readSelection(); old.Slot == "a" {
			sel.Slot = "b"
		}
		target, err = m.prepare(&sel, file)
		if err != nil {
			return err
		}
		defer func() {
			if m.activeTemp != target {
				os.Remove(target)
			}
		}()
		persist = func() error {
			if err := os.Rename(file, filepath.Join(dir, sel.Slot)); err != nil {
				return err
			}
			b, err := json.Marshal(sel)
			if err != nil {
				return err
			}
			tmp := filepath.Join(stage, "selection")
			if err = os.WriteFile(tmp, b, 0600); err != nil {
				return err
			}
			return os.Rename(tmp, m.selectionFile())
		}
	}
	return m.activateCore(ctx, target, version, persist)
}

// Called under geoMu. The previous executable stays available until persistence succeeds.
func (m *Manager) activateCore(ctx context.Context, target, version string, persist func() error) error {
	official.Stage(ctx, "正在校验配置")
	if err := m.check(target); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	official.Stage(ctx, "正在切换内核")
	prev, prevVer := m.binaryPath, m.activeVersion
	m.stopLocked()
	official.Stage(ctx, "正在检查内核运行状态")
	err := m.startHealthy(target, version)
	if err == nil {
		err = persist()
	}
	if err != nil {
		official.Stage(ctx, "正在回滚内核")
		return m.fallback(prev, prevVer, err)
	}
	m.cleanTemp()
	if target != m.builtin {
		m.activeTemp = target
	}
	return nil
}
