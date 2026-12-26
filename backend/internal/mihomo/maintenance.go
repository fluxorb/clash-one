package mihomo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mihomo-verge/internal/official"
)

func matchesGeo(file, name string) bool {
	return strings.EqualFold(file, name) || name == "geoip.metadb" && (strings.EqualFold(file, "country.mmdb") || strings.EqualFold(file, "geoip.db"))
}

type Database struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

type Maintenance struct {
	Builtin    string     `json:"builtin"`
	Downloaded bool       `json:"downloaded"`
	Databases  []Database `json:"databases"`
	CanSwitch  bool       `json:"canSwitch"`
}

func (m *Manager) Maintenance() Maintenance {
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	result := Maintenance{Builtin: m.builtinVersion, Downloaded: m.binaryPath != m.builtin, CanSwitch: len(m.installKey) > 0}
	entries, _ := os.ReadDir(m.geoDir())
	for _, name := range geoNames {
		db := Database{Name: name}
		for _, entry := range entries {
			if matchesGeo(entry.Name(), name) {
				if fi, err := entry.Info(); err == nil && fi.Mode().IsRegular() {
					db.Size = fi.Size()
					db.Modified = fi.ModTime().Unix()
				}
				break
			}
		}
		result.Databases = append(result.Databases, db)
	}
	return result
}

// Download to a different directory on the same filesystem. Leave the live
// files and the proxy alone until every selected file has passed validation.
func (m *Manager) UpdateGeo(ctx context.Context, c *http.Client, name string, restore bool) error {
	if name != "" {
		if _, ok := official.GeoFiles[name]; !ok {
			return errors.New("未知数据库")
		}
	}
	stage, err := os.MkdirTemp(m.configDir, ".geodata-")
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			os.RemoveAll(stage)
		}
	}()
	targets := map[string]string{}
	for _, item := range geoNames {
		if name == "" || item == name {
			targets[item] = filepath.Join(stage, item)
		}
	}
	if restore {
		if _, err = restoreGeo(m.geoArchive, targets); err != nil {
			return err
		}
	} else {
		r, err := official.Lookup(ctx, c, official.Geo, "latest")
		if err != nil {
			return err
		}
		index := 0
		for _, item := range geoNames {
			dst, ok := targets[item]
			if !ok {
				continue
			}
			index++
			fileCtx := official.WithProgress(ctx, func(p official.Progress) {
				p.File, p.Index, p.Count = item, index, len(targets)
				official.Report(ctx, p)
			})
			official.Stage(fileCtx, "正在连接下载源")
			if err = r.Database(fileCtx, c, item, dst); err != nil {
				return fmt.Errorf("%s 更新失败：%w", item, err)
			}
			data, err := os.ReadFile(dst)
			if err != nil {
				return err
			}
			if !validGeo(item, data) {
				return fmt.Errorf("%s 格式校验失败", item)
			}
		}
	}
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	if err = ctx.Err(); err != nil {
		return err
	}
	if _, err = m.repairGeo(true); err != nil {
		return err
	}
	if err = m.replaceGeo(ctx, stage, targets); err != nil {
		keepBackup = errors.Is(err, errGeoRollback)
		return err
	}
	if !restore && name == "" {
		if err = m.markGeoSync(); err != nil {
			return fmt.Errorf("数据库已更新，无法记录更新时间：%w", err)
		}
	}
	return nil
}

var errGeoRollback = errors.New("数据库回滚失败")

func backupFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// Reloading YAML alone can leave DAT caches and open MMDB mappings stale.
// Restart just the child, with the old files available until health checks pass.
func (m *Manager) replaceGeo(ctx context.Context, stage string, targets map[string]string) error {
	official.Stage(ctx, "正在替换数据库")
	old := map[string]string{}
	undo := func(cause error) error {
		official.Stage(ctx, "正在回滚数据库")
		m.verifiedGeo = nil
		for dst, bak := range old {
			if err := os.Rename(bak, dst); err != nil {
				cause = errors.Join(cause, fmt.Errorf("%w，备份保留在 %s：%w", errGeoRollback, bak, err))
			}
		}
		if len(old) > 0 && !errors.Is(cause, errGeoRollback) {
			return fmt.Errorf("%w，已回滚至原数据库", cause)
		}
		return cause
	}
	for _, name := range geoNames {
		src, ok := targets[name]
		if !ok {
			continue
		}
		fi := m.verifiedGeo[name]
		if fi == nil {
			return undo(fmt.Errorf("无法定位 %s", name))
		}
		dst := filepath.Join(m.geoDir(), fi.Name())
		bak := filepath.Join(stage, name+".bak")
		if err := backupFile(dst, bak); err != nil {
			return undo(err)
		}
		if err := os.Rename(src, dst); err != nil {
			return undo(err)
		}
		old[dst] = bak
	}
	m.verifiedGeo = nil
	official.Stage(ctx, "正在校验配置")
	if err := m.check(m.binaryPath); err != nil {
		return undo(err)
	}
	path, ver := m.binaryPath, m.activeVersion
	official.Stage(ctx, "正在重启内核")
	m.stopLocked()
	official.Stage(ctx, "正在检查内核运行状态")
	if err := m.startHealthy(path, ver); err != nil {
		return m.fallback(path, ver, undo(err))
	}
	return nil
}

// The marker is only written after a successful full online update.
func (m *Manager) markGeoSync() error {
	tmp, err := os.CreateTemp(m.geoDir(), ".sync-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(m.geoDir(), ".geo-updated"))
}

func (m *Manager) GeoDue(now time.Time, days int, at string) bool {
	scheduled, err := time.Parse("15:04", at)
	if err != nil || days < 1 {
		return false
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), scheduled.Hour(), scheduled.Minute(), 0, 0, now.Location())
	if now.Before(start) || now.Sub(start) >= 5*time.Minute {
		return false
	}
	fi, err := os.Stat(filepath.Join(m.geoDir(), ".geo-updated"))
	return os.IsNotExist(err) || err == nil && fi.ModTime().Before(start.AddDate(0, 0, -days).Add(5*time.Minute))
}
