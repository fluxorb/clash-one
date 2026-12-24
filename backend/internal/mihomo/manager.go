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
	"sync"
	"time"
)

type Status struct {
	Running    bool   `json:"running"`
	Version    string `json:"version"`
	BinaryPath string `json:"binaryPath"`
	ConfigPath string `json:"configPath"`
	LastError  string `json:"lastError,omitempty"`
}

type Manager struct {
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
	stopCh         chan struct{}
}

func NewManager(binaryPath, configDir, controllerAddr string) *Manager {
	return &Manager{
		geoArchive:     "/opt/clash-one/geo-backup.tar.gz",
		binaryPath:     binaryPath,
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
	tmp := m.ConfigPath() + ".tmp"
	if err := os.WriteFile(tmp, content, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, m.ConfigPath())
}

// Start launches the mihomo process and supervises it in the background.
// If the binary does not exist (e.g. local dev without mihomo), it records the error cleanly without crashing.
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}
	if _, err := exec.LookPath(m.binaryPath); err != nil {
		// Fallback check for official metacubex/mihomo image path
		if _, statErr := os.Stat("/mihomo"); statErr == nil {
			m.binaryPath = "/mihomo"
		} else {
			m.lastError = fmt.Sprintf("未找到 mihomo 可执行文件 (%s)，内核处于待机状态", m.binaryPath)
			log.Printf("[mihomo] %s", m.lastError)
			return err
		}
	}

	m.stopCh = make(chan struct{})
	go m.supervise(m.stopCh)
	return nil
}

func (m *Manager) supervise(stopCh chan struct{}) {
	for {
		select {
		case <-stopCh:
			return
		default:
		}

		m.geoMu.Lock()
		if _, err := m.repairGeo(true); err != nil {
			log.Printf("[mihomo] 启动前恢复 Geo 数据失败: %v", err)
		}
		m.geoMu.Unlock()
		select {
		case <-stopCh:
			return
		default:
		}
		cmd := exec.Command(m.binaryPath, "-d", m.configDir, "-f", m.ConfigPath())
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		m.mu.Lock()
		m.cmd = cmd
		if err := cmd.Start(); err != nil {
			m.running = false
			m.lastError = fmt.Sprintf("启动 mihomo 失败: %v", err)
			m.mu.Unlock()
			log.Printf("[mihomo] %s", m.lastError)
			time.Sleep(3 * time.Second)
			continue
		}
		m.running = true
		m.lastError = ""
		m.mu.Unlock()
		log.Printf("[mihomo] started pid=%d config=%s", cmd.Process.Pid, m.ConfigPath())

		err := cmd.Wait()
		m.mu.Lock()
		m.running = false
		if err != nil {
			m.lastError = fmt.Sprintf("mihomo 退出: %v", err)
		}
		m.mu.Unlock()

		select {
		case <-stopCh:
			return
		case <-time.After(2 * time.Second):
			log.Printf("[mihomo] restarting...")
		}
	}
}

func (m *Manager) Stop() {
	m.mu.Lock()
	if m.stopCh != nil {
		close(m.stopCh)
		m.stopCh = nil
	}
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
	}
	m.running = false
	m.mu.Unlock()
}

func (m *Manager) Restart() error {
	m.Stop()
	time.Sleep(300 * time.Millisecond)
	return m.Start()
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

// UpdateGeo triggers mihomo's built-in POST /configs/geo endpoint.
func (m *Manager) updateGeo(ctx context.Context) error {
	m.mu.Lock()
	secret := m.secret
	running := m.running
	m.mu.Unlock()

	if !running {
		return errors.New("mihomo 内核当前未运行")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://%s/configs/geo", m.controllerAddr), nil)
	if err != nil {
		return err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("更新 Geo 数据库失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("更新 Geo 数据库失败 (HTTP %d): %s", resp.StatusCode, string(body))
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
