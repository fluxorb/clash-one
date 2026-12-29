package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRankingPeriods(t *testing.T) {
	var r ranking
	start := time.Date(2026, 12, 29, 23, 59, 58, 0, time.Local)
	var c connectionSample
	if err := json.Unmarshal([]byte(`{"id":"a","upload":10,"download":100,"metadata":{"sourceIP":"::ffff:192.0.2.1","host":"EXAMPLE.org.","destinationIP":"192.0.2.10"}}`), &c); err != nil {
		t.Fatal(err)
	}
	r.observe(start, []connectionSample{c, c})
	r.observe(start.Add(time.Second), []connectionSample{c})
	now := start.Add(5 * time.Second)
	c.Download += 40
	r.observe(now, []connectionSample{c})
	r.observe(now, nil)
	check := func(at time.Time, period, dimension, name string, bytes usageBytes) {
		t.Helper()
		rows, _, _ := r.list(at, period, dimension)
		if len(rows) != 1 || rows[0].Name != name || rows[0].usageBytes != bytes {
			t.Fatalf("%s/%s: %+v", period, dimension, rows)
		}
	}
	check(now, "today", "domain", "example.org", usageBytes{0, 40})
	check(now, "yesterday", "source", "192.0.2.1", usageBytes{10, 100})
	check(now, "week", "destination", "192.0.2.10", usageBytes{10, 140})
	check(now.AddDate(0, 0, 6), "week", "domain", "example.org", usageBytes{0, 40})
	if rows, _, _ := r.list(now.AddDate(0, 0, 7), "week", "source"); len(rows) != 0 {
		t.Fatal(rows)
	}
}

func TestRankingPages(t *testing.T) {
	s := new(Server)
	var samples []connectionSample
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "192.0.2.1"} {
		c := connectionSample{ID: name, Download: int64(len(samples) + 1)}
		c.Metadata.Host = name
		samples = append(samples, c)
	}
	s.ranking.observe(time.Now(), samples)
	w := httptest.NewRecorder()
	s.handleRanking(w, httptest.NewRequest("GET", "/api/system/ranking?by=domain&period=week&page=2", nil))
	var body struct {
		Page, Pages, Count, Total, Other int
		Rows                             []rankRow
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Page != 2 || body.Pages != 2 || body.Total != 21 || body.Other != 7 || body.Count != 6 || len(body.Rows) != 1 || body.Rows[0].Name != "a" || body.Rows[0].Down != 1 {
		t.Fatal(w.Body.String(), err)
	}
}
