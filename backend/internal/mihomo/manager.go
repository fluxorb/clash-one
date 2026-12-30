package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Status struct {
	Uptime     int64  `json:"uptime"`
	Running    bool   `json:"running"`
	Version    string `json:"version"`
	BinaryPath string `json:"binaryPath"`
	ConfigPath string `json:"configPath"`
	LastError  string `json:"lastError,omitempty"`
}

type Manager struct {
	started        time.Time
	geoMu          sync.Mutex
	geoArchive     string
	verifiedGeo    map[string]os.FileInfo // guarded by geoMu
	mu             sync.Mutex
	binaryPath     string
	configDir      string
	controllerAddr string
	secret         string
	cmd            *exec.Cmd
	running        bool
	lastError      string
	done           chan struct{}
	builtin        string
	builtinVersion string
	activeVersion  string
	installKey     []byte
	activeTemp     string
}

func NewManager(binaryPath, configDir, controllerAddr string) *Manager {
	return &Manager{
		geoArchive:     "/opt/clash-one/geo-backup.tar.gz",
		binaryPath:     binaryPath,
		builtin:        binaryPath,
		configDir:      configDir,
		controllerAddr: controllerAddr,
	}
}

func (m *Manager) ControllerAddr() string {
	return m.controllerAddr
}

func (m *Manager) ConfigPath() string {
	return filepath.Join(m.configDir, "config.yaml")
}

func (m *Manager) SetSecret(secret string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secret = secret
}

func (m *Manager) WriteConfig(content []byte) error {
	if err := os.MkdirAll(m.configDir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(m.configDir, ".runtime-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(content)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), m.ConfigPath())
}

// geoMu serializes config changes, restarts and resource replacements.
// Wait closes done before taking geoMu so Stop can wait for the port to drain.
func (m *Manager) Start() error {
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	if m.done != nil {
		return nil
	}
	if _, err := exec.LookPath(m.builtin); err != nil {
		if _, e := os.Stat("/mihomo"); e != nil {
			return m.recordError(fmt.Errorf("未找到 Mihomo 内核：%w", err))
		}
		m.builtin = "/mihomo"
	}
	m.builtinVersion = binaryVersion(m.builtin)
	if _, err := m.repairGeo(true); err != nil {
		return m.recordError(err)
	}
	if err := m.resumeCore(); err != nil {
		log.Printf("[mihomo] 无法使用已下载版本，回退内置内核: %v", err)
	}
	if m.done != nil {
		return nil
	}
	return m.launch(m.builtin, m.builtinVersion)
}

func (m *Manager) recordError(err error) error {
	m.mu.Lock()
	m.lastError = err.Error()
	m.mu.Unlock()
	log.Printf("[mihomo] %v", err)
	return err
}

// The controller must still be able to reload config.yaml and temporary
// candidates one level above the Geo/cache directory.
func (m *Manager) command(ctx context.Context, path, config string, test bool) *exec.Cmd {
	args := []string{"-d", m.geoDir(), "-f", config}
	if test {
		args = append([]string{"-t"}, args...)
	}
	cmd := exec.CommandContext(ctx, path, args...)
	root, _ := filepath.Abs(m.configDir)
	cmd.Env = append(coreEnv(), "SAFE_PATHS="+root)
	return cmd
}

func coreEnv() []string {
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "WEB_PASSWORD=") && !strings.HasPrefix(v, "SAFE_PATHS=") {
			env = append(env, v)
		}
	}
	return env
}

func (m *Manager) launch(path, version string) error {
	cmd := m.command(context.Background(), path, m.ConfigPath(), false)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return m.recordError(err)
	}
	done := make(chan struct{})
	m.mu.Lock()
	m.binaryPath, m.activeVersion = path, version
	m.started = time.Now()
	m.cmd, m.done, m.running, m.lastError = cmd, done, true, ""
	m.mu.Unlock()
	go func() {
		err := cmd.Wait()
		m.mu.Lock()
		m.running = false
		if err != nil {
			m.lastError = err.Error()
		}
		m.mu.Unlock()
		close(done)
		time.Sleep(2 * time.Second)
		m.geoMu.Lock()
		defer m.geoMu.Unlock()
		// An intentional stop or version switch supersedes this child.
		if m.done != done {
			return
		}
		m.done = nil
		if _, err := m.repairGeo(true); err != nil {
			m.recordError(err)
			return
		}
		if err := m.launch(path, version); err != nil && path != m.builtin {
			_ = m.launch(m.builtin, m.builtinVersion)
		}
	}()
	return nil
}

func (m *Manager) stopLocked() {
	if m.done == nil {
		return
	}
	_ = m.cmd.Process.Kill()
	<-m.done
	m.done = nil
}

func (m *Manager) Stop() {
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	m.stopLocked()
	m.cleanTemp()
}

func (m *Manager) Restart() error {
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	if _, err := m.repairGeo(true); err != nil {
		return err
	}
	m.stopLocked()
	return m.launch(m.binaryPath, m.activeVersion)
}

// ReloadConfig asks the running mihomo instance to hot-reload config.yaml via its REST API.
func (m *Manager) ReloadConfig(ctx context.Context) error {
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	return m.reloadChecked(ctx, m.ConfigPath())
}

func (m *Manager) reloadChecked(ctx context.Context, path string) error {
	// The core may serve cached rules even if the disk file is corrupt.
	if _, err := m.repairGeo(false); err != nil {
		return fmt.Errorf("重载前检查或恢复 Geo 数据库失败: %w", err)
	}
	err := m.reloadPath(ctx, path)
	if err == nil || ctx.Err() != nil || !geoFailure(err) {
		return err
	}
	changed, repairErr := m.repairGeo(true)
	if repairErr != nil {
		return fmt.Errorf("%w，Geo 恢复失败: %v", err, repairErr)
	}
	if !changed {
		return err
	}
	return m.reloadPath(ctx, path)
}

func (m *Manager) reload(ctx context.Context) error {
	return m.reloadPath(ctx, m.ConfigPath())
}

func (m *Manager) reloadPath(ctx context.Context, path string) error {
	m.mu.Lock()
	secret := m.secret
	running := m.running
	m.mu.Unlock()

	if !running {
		return errors.New("mihomo 内核当前未运行")
	}

	payload, _ := json.Marshal(map[string]string{"path": path})
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, fmt.Sprintf("http://%s/configs?force=true", m.controllerAddr), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("连接 mihomo 控制接口失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("mihomo 热重载失败 (HTTP %d): %s", resp.StatusCode, string(body))
	}
	return nil
}

func (m *Manager) GetStatus(ctx context.Context) Status {
	m.mu.Lock()
	st := Status{
		Running:    m.running,
		BinaryPath: m.binaryPath,
		ConfigPath: m.ConfigPath(),
		LastError:  m.lastError,
	}
	if st.Running && !m.started.IsZero() {
		st.Uptime = int64(time.Since(m.started).Seconds())
	}
	secret := m.secret
	m.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://%s/version", m.controllerAddr), nil)
	if err == nil {
		if secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
		}
		client := &http.Client{Timeout: 2 * time.Second}
		if resp, err := client.Do(req); err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var v struct {
					Version string `json:"version"`
				}
				if json.NewDecoder(resp.Body).Decode(&v) == nil {
					st.Version = v.Version
					st.Running = true
					st.LastError = ""
				}
			}
		}
	}
	return st
}

// ResidentBytes reads only the managed child process, never the host total.
func (m *Manager) ResidentBytes() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running || m.cmd == nil || m.cmd.Process == nil {
		return 0
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/statm", m.cmd.Process.Pid))
	if err != nil {
		return 0
	}
	var size, rss int64
	if _, err = fmt.Sscan(string(data), &size, &rss); err != nil {
		return 0
	}
	return rss * int64(os.Getpagesize())
}
