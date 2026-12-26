package mihomo

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestImageArchive(t *testing.T) {
	archive := os.Getenv("GEO_TEST_ARCHIVE")
	if archive == "" {
		t.Skip("requires image database archive")
	}
	dir := t.TempDir()
	// Old layouts are intentionally not imported or removed.
	legacy := filepath.Join(dir, "geoip.dat")
	if err := os.WriteFile(legacy, []byte("leave alone"), 0600); err != nil {
		t.Fatal(err)
	}
	m := NewManager("", dir, "")
	m.geoArchive = archive
	repair := func(want bool) {
		t.Helper()
		if changed, err := m.repairGeo(true); err != nil || changed != want {
			t.Fatalf("changed=%v want=%v err=%v", changed, want, err)
		}
	}
	repair(true)
	repair(false)
	if b, err := os.ReadFile(legacy); err != nil || string(b) != "leave alone" {
		t.Fatal("old data changed")
	}
	if m.geoDir() != filepath.Join(dir, "geodata") {
		t.Fatal(m.geoDir())
	}
	for _, name := range geoNames {
		if _, err := os.Stat(filepath.Join(m.geoDir(), name)); err != nil {
			t.Fatal(err)
		}
	}
	ip := filepath.Join(m.geoDir(), "geoip.dat")
	original, err := os.ReadFile(ip)
	if err != nil {
		t.Fatal(err)
	}
	// Damage with unchanged length must be detected before the first PUT.
	if err := os.WriteFile(ip, make([]byte, len(original)), 0600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(ip, past, past); err != nil {
		t.Fatal(err)
	}
	var puts atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			http.Error(w, "download failed", 500)
			return
		}
		switch puts.Add(1) {
		case 1:
			if got, err := os.ReadFile(ip); err != nil || !bytes.Equal(got, original) {
				t.Error("first reload reached core before disk repair")
			}
		case 2:
			// Simulate damage after the preflight check.
			if err := os.WriteFile(ip, []byte("bad"), 0600); err != nil {
				t.Error(err)
			}
			http.Error(w, "can't download GeoIP.dat: EOF", 400)
		}
	}))
	defer s.Close()
	m.controllerAddr = strings.TrimPrefix(s.URL, "http://")
	m.running = true
	if err := m.ReloadConfig(context.Background()); err != nil || puts.Load() != 1 {
		t.Fatalf("cached reload count=%d err=%v", puts.Load(), err)
	}
	if err := m.ReloadConfig(context.Background()); err != nil || puts.Load() != 3 {
		t.Fatalf("reload count=%d err=%v", puts.Load(), err)
	}
	if err := os.Remove(filepath.Join(m.geoDir(), "ASN.mmdb")); err != nil {
		t.Fatal(err)
	}
	if err := m.ReloadConfig(context.Background()); err != nil || puts.Load() != 4 {
		t.Fatalf("missing ASN database did not recover before reload: %v", err)
	}
	repair(false)
	// A damaged gzip trailer must prevent even a fully decoded entry from
	// replacing the local database.
	b, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-8] ^= 1
	m.geoArchive = filepath.Join(t.TempDir(), "broken.tar.gz")
	if err := os.WriteFile(m.geoArchive, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ip, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if changed, err := m.repairGeo(true); changed || err == nil {
		t.Fatal("damaged backup accepted")
	}
	if got, err := os.ReadFile(ip); err != nil || string(got) != "original" {
		t.Fatal("damaged backup replaced original")
	}
	if err := m.ReloadConfig(context.Background()); err == nil || puts.Load() != 4 {
		t.Fatalf("failed repair must block reload: puts=%d err=%v", puts.Load(), err)
	}
}

func BenchmarkGeoPreflight(b *testing.B) {
	archive := os.Getenv("GEO_TEST_ARCHIVE")
	if archive == "" {
		b.Skip("requires image database archive")
	}
	m := NewManager("", b.TempDir(), "")
	m.geoArchive = archive
	if changed, err := m.repairGeo(true); err != nil || !changed {
		b.Fatalf("setup: %v", err)
	}
	for _, tc := range []struct {
		name  string
		force bool
	}{{"unchanged", false}, {"full", true}} {
		b.Run(tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if changed, err := m.repairGeo(tc.force); err != nil || changed {
					b.Fatalf("unexpected repair: %v", err)
				}
			}
		})
	}
}

func TestRejectBrokenGeo(t *testing.T) {
	for _, name := range geoNames {
		for _, data := range [][]byte{nil, []byte("<html>error</html>"), {10, 6, 10, 1, 65}} {
			if validGeo(name, data) {
				t.Fatalf("accepted corrupt %s", name)
			}
		}
	}
}
