package mihomo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run this test binary as a child with Mihomo's flags to exercise the process
// supervisor on hosts without Docker or an installed native core.
func TestMain(m *testing.M) {
	if dir := os.Getenv("CLASH_ONE_TEST_CHILD_DIR"); dir != "" {
		args := os.Args[1:]
		if len(args) == 1 && args[0] == "-v" {
			fmt.Println("Mihomo Meta v1.19.35 linux amd64")
			return
		}
		test := len(args) > 0 && args[0] == "-t"
		if test {
			args = args[1:]
		}
		if len(args) != 4 || args[0] != "-d" || args[1] != filepath.Join(dir, "geodata") || args[2] != "-f" || args[3] != filepath.Join(dir, "config.yaml") || os.Getenv("SAFE_PATHS") != dir || os.Getenv("WEB_PASSWORD") != "" {
			os.Exit(2)
		}
		if test {
			return
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "geodata", "geoip.dat")); string(b) == "reject" {
			os.Exit(3)
		}
		time.Sleep(45 * time.Second)
		return
	}
	os.Exit(m.Run())
}

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline")
}

func TestDatabasePathsAndRollback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLASH_ONE_TEST_CHILD_DIR", dir)
	t.Setenv("WEB_PASSWORD", "never-forward")
	t.Setenv("MIHOMO_BIN", "")
	ctl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"version":"v1.19.35"}`) }))
	defer ctl.Close()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(path, dir, strings.TrimPrefix(ctl.URL, "http://"))
	mgr.geoArchive = filepath.Join(dir, "unused")
	if err = mgr.Start(); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
	if mgr.builtinVersion != "v1.19.35" {
		t.Fatal("version", mgr.builtinVersion)
	}
	mgr.geoMu.Lock()
	err = mgr.activateCore(context.Background(), path, mgr.builtinVersion, func() error { return errors.New("simulated disk error") })
	mgr.geoMu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "已回滚") || !strings.Contains(err.Error(), "simulated disk error") {
		t.Fatal("persistence failure must reactivate previous working core", err)
	}
	if err = mgr.SwitchCore(context.Background(), nil, "builtin"); err == nil {
		t.Fatal("passwordless switch allowed")
	}
	file := filepath.Join(mgr.geoDir(), "geoip.dat")
	if err = os.WriteFile(file, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = mgr.UpdateGeo(context.Background(), &http.Client{Transport: offlineTransport{}}, "geoip.dat", false); err == nil {
		t.Fatal("offline update accepted")
	}
	for _, next := range []string{"reject", "new"} {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		stage := t.TempDir()
		candidate := filepath.Join(stage, "geoip.dat")
		if err = os.WriteFile(candidate, []byte(next), 0600); err != nil {
			t.Fatal(err)
		}
		mgr.geoMu.Lock()
		mgr.verifiedGeo = map[string]os.FileInfo{"geoip.dat": info}
		err = mgr.replaceGeo(context.Background(), stage, map[string]string{"geoip.dat": candidate})
		mgr.geoMu.Unlock()
		want := next
		if next == "reject" {
			if err == nil || !strings.Contains(err.Error(), "已回滚") {
				t.Fatalf("rollback: %v", err)
			}
			want = "old"
		} else if err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Fatalf("got %q want %q: %v", got, want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "geoip.dat")); !os.IsNotExist(err) {
		t.Fatal("database leaked into /config")
	}
}

func TestGeoScheduleAndSelection(t *testing.T) {
	m := NewManager("", t.TempDir(), "")
	if err := os.MkdirAll(m.geoDir(), 0755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 12, 4, 1, 0, 0, time.UTC)
	if !m.GeoDue(now, 7, "04:00") || m.GeoDue(now.Add(time.Hour), 7, "04:00") {
		t.Fatal("update window")
	}
	if !m.GeoDue(now, 3, "04:01") || m.GeoDue(now, 3, "04:02") {
		t.Fatal("custom clock")
	}
	if err := m.markGeoSync(); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(m.geoDir(), ".geo-updated")
	prev := now.AddDate(0, 0, -6)
	if err := os.Chtimes(f, prev, prev); err != nil {
		t.Fatal(err)
	}
	if m.GeoDue(now, 7, "04:00") || !m.GeoDue(now.AddDate(0, 0, 2), 7, "04:00") {
		t.Fatal("seven day interval")
	}
	if err := os.MkdirAll(filepath.Dir(m.selectionFile()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.selectionFile(), []byte(`{"Slot":"../a","Version":"v1.19.35"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.readSelection(); err == nil {
		t.Fatal("unauthorized path")
	}
	if err := os.WriteFile(filepath.Join(m.configDir, "core", "a"), []byte("fake"), 0600); err != nil {
		t.Fatal(err)
	}
	m.installKey = []byte("test")
	if _, err := m.prepare(&selection{Version: "v1.19.35", Slot: "a", MAC: "00"}, ""); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatal(err)
	}
}
