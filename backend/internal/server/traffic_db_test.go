package server

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrafficPersistence(t *testing.T) {
	dir := t.TempDir()
	today := time.Now()
	yesterday := today.AddDate(0, 0, -1)
	var s Server
	r := &s.ranking
	if err := r.open(dir, yesterday); err != nil {
		t.Fatal(err)
	}
	if p := r.settings(); !p.Enabled || p.RetentionDays != 7 {
		t.Fatal(p)
	}
	c := connectionSample{ID: "one", Upload: 10, Download: 100}
	c.Metadata.SourceIP = "192.0.2.1"
	c.Metadata.Host = "demo.test"
	r.observe(yesterday, []connectionSample{c})
	if err := r.flush(yesterday); err != nil {
		t.Fatal(err)
	}
	c.Download = 130
	r.observe(today, []connectionSample{c})
	s.CloseTraffic()
	var restored Server
	r = &restored.ranking
	if err := r.open(dir, today); err != nil {
		t.Fatal(err)
	}
	check := func(up, down int64) {
		t.Helper()
		rows, _, _ := r.list(today, "retained", "domain")
		if len(rows) != 1 || rows[0].Name != "demo.test" || rows[0].Up != up || rows[0].Down != down {
			t.Fatal(rows)
		}
	}
	check(10, 130)
	if err := r.configure(trafficPrefs{false, 1}, today); err != nil {
		t.Fatal(err)
	}
	c.Download = 180
	r.observe(today, []connectionSample{c})
	check(0, 30)
	restored.CloseTraffic()
	var again Server
	r = &again.ranking
	if err := r.open(dir, today); err != nil {
		t.Fatal(err)
	}
	defer again.CloseTraffic()
	if p := r.settings(); p.Enabled || p.RetentionDays != 1 {
		t.Fatal(p)
	}
	check(0, 30)
	if err := r.configure(trafficPrefs{true, 30}, today); err != nil {
		t.Fatal(err)
	}
	r.observe(today, []connectionSample{c})
	c.Download = 185
	r.observe(today, []connectionSample{c})
	check(0, 35)
	if err := r.flush(today); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := r.db.QueryRow("SELECT count(*) FROM daily_pairs WHERE day < ?", today.Format(time.DateOnly)).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	for _, body := range []string{`{"enabled":true,"retentionDays":9}`, `{"retentionDays":7}`} {
		w := httptest.NewRecorder()
		again.handleTrafficSettings(w, httptest.NewRequest("PATCH", "/api/settings/traffic", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
	w := httptest.NewRecorder()
	again.handleTrafficSettings(w, httptest.NewRequest("DELETE", "/api/settings/traffic?confirm=clear", nil))
	if w.Code != 200 || len(r.days) != 0 {
		t.Fatal(w.Code)
	}
	if err := r.db.QueryRow("SELECT (SELECT count(*) FROM daily_traffic)+(SELECT count(*) FROM daily_pairs)").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestTrafficInvalidDatabase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "traffic.db"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	var r ranking
	if err := r.open(dir, time.Now()); err == nil {
		t.Fatal("expected invalid database")
	}
	c := connectionSample{ID: "one", Download: 7}
	c.Metadata.Host = "test.example"
	r.observe(time.Now(), []connectionSample{c})
	if rows, _, _ := r.list(time.Now(), "today", "domain"); len(rows) != 1 || rows[0].Down != 7 {
		t.Fatal(rows)
	}
}

func TestTrafficPairLookup(t *testing.T) {
	dir := t.TempDir()
	var s Server
	now := time.Now()
	if err := s.ranking.open(dir, now); err != nil {
		t.Fatal(err)
	}
	sample := func(id, ip, host string, up, down int64) connectionSample {
		c := connectionSample{ID: id, Upload: up, Download: down}
		c.Metadata.SourceIP = ip
		c.Metadata.Host = host
		c.Metadata.DestinationIP = "2001:db8::9"
		return c
	}
	rows := []connectionSample{sample("a", "192.0.2.1", "Demo.test.", 2, 400), sample("b", "192.0.2.2", "demo.test", 80, 4), sample("c", "192.0.2.1", "", 150, 1), sample("d", "", "demo.test", 1, 1)}
	s.ranking.observe(now, rows)
	if err := s.ranking.flush(now); err != nil {
		t.Fatal(err)
	}
	rows[0].Download += 10
	s.ranking.observe(now, rows)
	s.CloseTraffic()
	var restored Server
	if err := restored.ranking.open(dir, now); err != nil {
		t.Fatal(err)
	}
	defer restored.CloseTraffic()
	forward, all := restored.ranking.details(now, "today", "source", "192.0.2.1")
	if len(forward) != 2 || forward["demo.test"].Down != 410 || forward["2001:db8::9"].Up != 150 || all.Down != 411 {
		t.Fatal(forward, all)
	}
	reverse, all := restored.ranking.details(now, "week", "domain", "demo.test")
	if len(reverse) != 2 || reverse["192.0.2.2"].Up != 80 || all.Up != 83 {
		t.Fatal(reverse, all)
	}
	w := httptest.NewRecorder()
	restored.handleRanking(w, httptest.NewRequest("GET", "/api/system/ranking?period=week&by=source&detail=192.0.2.1&order=up&search=DEMO", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "demo.test") || strings.Contains(w.Body.String(), "2001:db8") {
		t.Fatal(w.Body.String())
	}
}
