package mihomo

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ApplyCandidate keeps the working config in place until mihomo has accepted
// the candidate. Inactive profiles are checked without switching the live core.
func (m *Manager) ApplyCandidate(ctx context.Context, data []byte, active bool, commit func() error) error {
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	f, err := os.CreateTemp(m.configDir, ".candidate-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	path, err := filepath.Abs(f.Name())
	if err != nil {
		return err
	}
	if !active {
		if _, err := m.repairGeo(false); err != nil {
			return err
		}
		m.mu.Lock()
		binary := m.binaryPath
		m.mu.Unlock()
		check, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := exec.CommandContext(check, binary, "-t", "-d", m.configDir, "-f", path).Run(); err != nil {
			return fmt.Errorf("Mihomo 配置校验失败，未替换原配置: %w", err)
		}
		return commit()
	}
	previous, err := os.ReadFile(m.ConfigPath())
	if err != nil {
		return fmt.Errorf("无法备份当前配置: %w", err)
	}
	rollback := func(cause error) error {
		undo, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if err := m.reload(undo); err != nil {
			return errors.Join(cause, fmt.Errorf("重新加载原配置失败: %w", err))
		}
		return cause
	}
	if err := m.reloadChecked(ctx, path); err != nil {
		// A transport timeout can arrive after the core has already applied the change.
		var netErr *url.Error
		if errors.As(err, &netErr) {
			return rollback(err)
		}
		return err
	}
	if err := os.Rename(path, m.ConfigPath()); err != nil {
		return rollback(err)
	}
	if err := commit(); err != nil {
		if restoreErr := m.WriteConfig(previous); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("恢复原配置文件失败: %w", restoreErr))
		}
		return rollback(err)
	}
	return nil
}
