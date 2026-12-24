package mihomo

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/oschwald/maxminddb-golang"
	"google.golang.org/protobuf/encoding/protowire"
)

const maxGeoSize = 128 << 20

var geoNames = []string{"geoip.dat", "geosite.dat", "geoip.metadb", "ASN.mmdb"}

func geoFailure(err error) bool {
	message := strings.ToLower(err.Error())
	for _, key := range []string{"geoip", "geosite", "mmdb", "metadb", "geodata", "geo-site", "geo-ip"} {
		if strings.Contains(message, key) {
			return true
		}
	}
	return false
}

// UpdateGeo lets the core perform its native update and cache refresh.
// Return a warning separately so an offline recovery never looks like an update.
func (m *Manager) UpdateGeo(ctx context.Context) (string, error) {
	m.geoMu.Lock()
	defer m.geoMu.Unlock()
	updateErr := m.updateGeo(ctx)
	changed, err := m.repairGeo(true)
	if err != nil {
		return "", errors.Join(updateErr, fmt.Errorf("Geo 数据库恢复失败，请检查内置备份和目录权限: %w", err))
	}
	if changed {
		if err := m.reload(ctx); err != nil {
			return "", fmt.Errorf("已恢复内置数据库，但热重载失败: %w", err)
		}
		log.Printf("[mihomo] 在线更新未完成，已恢复内置数据库: %v", updateErr)
		return "在线更新未完成，已从镜像恢复缺失或损坏的数据库", nil
	}
	if updateErr != nil {
		if !geoFailure(updateErr) && !strings.Contains(updateErr.Error(), "HTTP 500") {
			return "", updateErr
		}
		log.Printf("[mihomo] %v", updateErr)
		return "在线更新失败，已保留可用的本地数据库", nil
	}
	return "", nil
}

// repairGeo is serialized with core updates and reloads. A missing archive is
// allowed in a source checkout. Never treat permission errors as corruption.
// Startup, updates and error recovery force a fresh check. Normal reloads
// reuse validation only for the same file with unchanged size and mtime.
func (m *Manager) repairGeo(force bool) (bool, error) {
	if _, err := os.Stat(m.geoArchive); errors.Is(err, os.ErrNotExist) && os.Getenv("MIHOMO_BIN") != "/mihomo" {
		return false, nil
	} else if err != nil {
		return false, err
	}
	files, err := os.ReadDir(m.configDir)
	if err != nil {
		return false, err
	}
	if force || m.verifiedGeo == nil {
		m.verifiedGeo = make(map[string]os.FileInfo, len(geoNames))
	}
	needed := make(map[string]string)
	for _, name := range geoNames {
		var existing os.DirEntry
		for _, f := range files {
			if strings.EqualFold(f.Name(), name) || (name == "geoip.metadb" &&
				(strings.EqualFold(f.Name(), "country.mmdb") || strings.EqualFold(f.Name(), "geoip.db"))) {
				existing = f
				break
			}
		}
		if existing == nil {
			delete(m.verifiedGeo, name)
			needed[name] = filepath.Join(m.configDir, name)
			continue
		}
		info, err := existing.Info()
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() || info.Size() > maxGeoSize {
			return false, fmt.Errorf("无法安全检查 %s，已保留原文件", existing.Name())
		}
		path := filepath.Join(m.configDir, existing.Name())
		prev := m.verifiedGeo[name]
		if prev != nil && prev.Name() == info.Name() && prev.Size() == info.Size() &&
			prev.ModTime().Equal(info.ModTime()) && os.SameFile(prev, info) {
			continue
		}
		delete(m.verifiedGeo, name)
		b, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		if !validGeo(name, b) {
			needed[name] = path
		} else {
			m.verifiedGeo[name] = info
		}
	}
	if len(needed) == 0 {
		return false, nil
	}
	changed, err := restoreGeo(m.geoArchive, needed)
	if err != nil {
		return false, err
	}
	// The archive reader validated these bytes before replacing the files.
	for name, dst := range needed {
		info, err := os.Lstat(dst)
		if err != nil {
			return changed, err
		}
		m.verifiedGeo[name] = info
	}
	return changed, nil
}

// Only write to selected local paths, never paths supplied by the archive.
// Stage the entire repair before replacing any files, including the gzip CRC check.
func restoreGeo(archive string, needed map[string]string) (bool, error) {
	file, err := os.Open(archive)
	if err != nil {
		return false, err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return false, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	staged := make(map[string]string)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return false, err
		}
		dst, ok := needed[h.Name]
		if !ok {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > maxGeoSize || staged[dst] != "" {
			return false, fmt.Errorf("备份条目异常: %s", h.Name)
		}
		b := make([]byte, h.Size)
		if _, err := io.ReadFull(tr, b); err != nil {
			return false, err
		}
		if !validGeo(h.Name, b) {
			return false, fmt.Errorf("内置 %s 校验失败", h.Name)
		}
		tmp, err := os.CreateTemp(filepath.Dir(dst), ".geo-*")
		if err != nil {
			return false, err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(b)
		if err = errors.Join(err, tmp.Close()); err != nil {
			return false, err
		}
		staged[dst] = tmp.Name()
	}
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return false, err
	}
	if len(staged) != len(needed) {
		return false, errors.New("内置 Geo 备份不完整")
	}
	for dst, tmp := range staged {
		if err := os.Rename(tmp, dst); err != nil {
			return false, err
		}
		log.Printf("[mihomo] 已从镜像恢复 %s", filepath.Base(dst))
	}
	return true, nil
}

func validGeo(name string, data []byte) bool {
	if !strings.HasSuffix(name, ".dat") {
		db, err := maxminddb.FromBytes(data)
		if err != nil {
			return false
		}
		defer db.Close()
		// MetaDB omits the optional description. Verify() rejects this valid
		// format, so exercise the reader and its search tree directly.
		if db.Metadata.NodeCount == 0 || db.Metadata.BinaryFormatMajorVersion != 2 {
			return false
		}
		if strings.Contains(strings.ToLower(db.Metadata.DatabaseType), "asn") != (name == "ASN.mmdb") {
			return false
		}
		for _, ip := range []string{"1.1.1.1", "8.8.8.8", "223.5.5.5"} {
			var record any
			if err := db.Lookup(net.ParseIP(ip), &record); err != nil {
				return false
			}
		}
		return true
	}
	// Both DAT formats use a protobuf list of tagged groups. Check framing,
	// group labels and nested records without constructing a full object tree.
	if len(data) == 0 {
		return false
	}
	for len(data) > 0 {
		if data[0] != 0x0a {
			return false
		}
		group, n := protowire.ConsumeBytes(data[1:])
		if n < 0 || !validGroup(group) {
			return false
		}
		data = data[n+1:]
	}
	return true
}

func validGroup(b []byte) bool {
	label := false
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return false
		}
		b = b[n:]
		size := protowire.ConsumeFieldValue(num, typ, b)
		if size < 0 {
			return false
		}
		if num == 1 || num == 2 {
			if typ != protowire.BytesType {
				return false
			}
			value, _ := protowire.ConsumeBytes(b)
			if num == 1 {
				label = len(value) > 0
			} else {
				for len(value) > 0 {
					_, _, consumed := protowire.ConsumeField(value)
					if consumed < 0 {
						return false
					}
					value = value[consumed:]
				}
			}
		}
		b = b[size:]
	}
	return label
}
