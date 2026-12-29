package server

import (
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type connectionSample struct {
	ID               string
	Upload, Download int64
	Metadata         struct {
		Network, SourceIP, DestinationIP, Host string
	}
}

type usageBytes struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

func (b usageBytes) plus(other usageBytes) usageBytes {
	return usageBytes{b.Up + other.Up, b.Down + other.Down}
}

type usageTable map[string]usageBytes

// Bound memory on busy routers. Empty key accounts for unavailable or excess names.
func (t usageTable) add(key string, delta usageBytes, limit int) {
	if _, ok := t[key]; !ok && len(t) >= limit {
		key = ""
	}
	t[key] = t[key].plus(delta)
}

type trafficPair struct{ source, target string }
type dailyUsage struct {
	pairs                       map[trafficPair]usageBytes
	changed                     map[trafficPair]bool
	source, domain, destination usageTable
}

func newDailyUsage() *dailyUsage {
	return &dailyUsage{source: usageTable{}, domain: usageTable{}, destination: usageTable{}, pairs: make(map[trafficPair]usageBytes), changed: make(map[trafficPair]bool)}
}

type ranking struct {
	mu sync.Mutex
	trafficStorage
	previous map[string]usageBytes
	days     map[string]*dailyUsage
	since    time.Time
}

func (r *ranking) expire(now time.Time) {
	oldest := now.AddDate(0, 0, 1-r.retention()).Format(time.DateOnly)
	today := now.Format(time.DateOnly)
	for day := range r.days {
		if day < oldest || day > today {
			delete(r.days, day)
		}
	}
}

func ipKey(raw string) string {
	if addr, err := netip.ParseAddr(raw); err == nil {
		return addr.Unmap().String()
	}
	return ""
}

func (r *ranking) observe(now time.Time, rows []connectionSample) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disabled || r.closed {
		return
	}
	if r.days == nil {
		r.days = make(map[string]*dailyUsage)
		r.since = now
	}
	r.expire(now)
	day := now.Format(time.DateOnly)
	bucket := r.days[day]
	if bucket == nil {
		bucket = newDailyUsage()
		r.days[day] = bucket
	}
	next := make(map[string]usageBytes, len(rows))
	for _, c := range rows {
		if c.ID == "" || c.Upload < 0 || c.Download < 0 {
			continue
		}
		if _, duplicate := next[c.ID]; duplicate {
			continue
		}
		next[c.ID] = usageBytes{c.Upload, c.Download}
		if r.baseline {
			continue
		}
		old := r.previous[c.ID]
		// Counters are cumulative for the lifetime of each connection.
		delta := usageBytes{c.Upload - old.Up, c.Download - old.Down}
		if delta.Up < 0 {
			delta.Up = c.Upload
		}
		if delta.Down < 0 {
			delta.Down = c.Download
		}
		if delta == (usageBytes{}) {
			continue
		}
		m := c.Metadata
		host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(m.Host)), ".")
		dest := ipKey(m.DestinationIP)
		if ip := ipKey(host); ip != "" {
			if dest == "" {
				dest = ip
			}
			host = ""
		}
		if len(host) > 253 || strings.ContainsAny(host, "/?#@:\\ \n\r\t") {
			host = ""
		}
		if r.db != nil {
			r.dirty[day] = true
		}
		source := ipKey(m.SourceIP)
		bucket.source.add(source, delta, 1024)
		target := host
		if target == "" {
			target = dest
		}
		if source != "" && target != "" {
			key := trafficPair{source, target}
			// Keep existing pairs even after reaching the daily memory limit.
			if b, ok := bucket.pairs[key]; ok || len(bucket.pairs) < 8192 {
				bucket.pairs[key] = b.plus(delta)
				if r.db != nil {
					bucket.changed[key] = true
				}
			}
		}
		bucket.domain.add(host, delta, 4096)
		bucket.destination.add(dest, delta, 4096)
	}
	r.previous = next
	r.baseline = false
}

type rankRow struct {
	Name string `json:"name"`
	usageBytes
}

func inPeriod(day string, now time.Time, period string) bool {
	switch period {
	case "today":
		return day == now.Format(time.DateOnly)
	case "yesterday":
		return day == now.AddDate(0, 0, -1).Format(time.DateOnly)
	case "week":
		return day >= now.AddDate(0, 0, -6).Format(time.DateOnly)
	default:
		return period == "retained"
	}
}

func (r *ranking) list(now time.Time, period, dimension string) ([]rankRow, usageBytes, time.Time) {
	totals := usageTable{}
	r.mu.Lock()
	r.expire(now)
	for day, bucket := range r.days {
		if !inPeriod(day, now, period) {
			continue
		}
		table := bucket.source
		switch dimension {
		case "domain":
			table = bucket.domain
		case "destination":
			table = bucket.destination
		}
		for key, b := range table {
			totals[key] = totals[key].plus(b)
		}
	}
	since := r.since
	r.mu.Unlock()
	other := totals[""]
	delete(totals, "")
	rows, _ := totals.sorted("", "")
	return rows, other, since
}

func (r *ranking) details(now time.Time, period, by, selected string) (usageTable, usageBytes) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expire(now)
	totals := usageTable{}
	var all usageBytes
	for day, b := range r.days {
		if !inPeriod(day, now, period) {
			continue
		}
		if by == "source" {
			all = all.plus(b.source[selected])
		} else {
			all = all.plus(b.domain[selected])
		}
		for key, value := range b.pairs {
			match, label := key.source, key.target
			if by == "domain" {
				match, label = key.target, key.source
			}
			if match == selected {
				totals[label] = totals[label].plus(value)
			}
		}
	}
	return totals, all
}

func (totals usageTable) sorted(search, order string) ([]rankRow, int64) {
	rows := make([]rankRow, 0, len(totals))
	var linked int64
	for name, b := range totals {
		linked += b.Up + b.Down
		if strings.Contains(name, search) {
			rows = append(rows, rankRow{name, b})
		}
	}
	metric := func(row rankRow) int64 {
		switch order {
		case "up":
			return row.Up
		case "down":
			return row.Down
		}
		return row.Up + row.Down
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := metric(rows[i]), metric(rows[j])
		if a == b {
			return rows[i].Name < rows[j].Name
		}
		return a > b
	})

	return rows, linked
}

func (s *Server) handleRanking(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	period, dimension := q.Get("period"), q.Get("by")
	if (period != "today" && period != "yesterday" && period != "week" && period != "retained") ||
		(dimension != "source" && dimension != "domain" && dimension != "destination") {
		writeJSON(w, 400, map[string]string{"error": "统计参数无效"})
		return
	}
	var rows []rankRow
	data := map[string]any{}
	now := time.Now()
	if q.Has("detail") {
		selected, order := q.Get("detail"), q.Get("order")
		if dimension == "destination" || selected == "" || len(selected) > 253 || (order != "" && order != "total" && order != "up" && order != "down") {
			writeJSON(w, 400, map[string]string{"error": "明细参数无效"})
			return
		}
		totals, all := s.ranking.details(now, period, dimension, selected)
		rows, data["linked"] = totals.sorted(strings.ToLower(strings.TrimSpace(q.Get("search"))), order)
		data["up"], data["down"] = all.Up, all.Down
	} else {
		settings := s.ranking.settings()
		var other usageBytes
		var since time.Time
		rows, other, since = s.ranking.list(now, period, dimension)
		var total int64
		for _, row := range rows {
			total += row.Up + row.Down
		}
		data["total"], data["other"], data["since"] = total, other.Up+other.Down, since.Unix()
		data["enabled"], data["retentionDays"] = settings.Enabled, settings.RetentionDays
	}
	const size = 5
	page, _ := strconv.Atoi(q.Get("page"))
	pages := max(1, (len(rows)+size-1)/size)
	page = min(max(page, 1), pages)
	start := (page - 1) * size
	w.Header().Set("Cache-Control", "no-store")

	data["rows"] = rows[start:min(start+size, len(rows))]
	data["page"], data["pages"], data["count"] = page, pages, len(rows)
	writeJSON(w, 200, data)
}
