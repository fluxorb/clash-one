package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type trafficPrefs struct {
	Enabled       bool `json:"enabled"`
	RetentionDays int  `json:"retentionDays"`
}

func (p trafficPrefs) valid() bool {
	switch p.RetentionDays {
	case 1, 3, 7, 30:
		return true
	}
	return false
}

// Protected by ranking.mu. Only aggregated counts are stored in SQLite.
type trafficStorage struct {
	db                                 *sql.DB
	dir                                string
	dirty                              map[string]bool
	cutoff                             string
	keep                               int
	disabled, baseline, closed, failed bool
}

func (r *ranking) retention() int {
	if r.keep == 0 {
		return 7
	}
	return r.keep
}

func (r *ranking) settings() trafficPrefs {
	r.mu.Lock()
	defer r.mu.Unlock()
	return trafficPrefs{!r.disabled, r.retention()}
}

func (s *Server) StartTraffic(ctx context.Context, dir string) {
	r := &s.ranking
	if err := r.open(dir, time.Now()); err != nil {
		log.Printf("[traffic] 无法打开流量数据库，仅保留内存统计: %v", err)
		return
	}
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				r.mu.Lock()
				if !r.closed {
					r.save(now)
				}
				r.mu.Unlock()
			}
		}
	}()
}

func (s *Server) CloseTraffic() {
	r := &s.ranking
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	if r.db != nil {
		r.save(time.Now())
		r.db.Close()
	}
}

func (r *ranking) open(dir string, now time.Time) error {
	r.dir = dir
	data, err := os.ReadFile(filepath.Join(dir, "traffic-settings.json"))
	if !errors.Is(err, os.ErrNotExist) {
		var p trafficPrefs
		if err != nil || json.Unmarshal(data, &p) != nil || !p.valid() {
			r.disabled = true
			log.Print("[traffic] 统计偏好读取失败，暂停采集")
		} else {
			r.disabled, r.keep = !p.Enabled, p.RetentionDays
		}
	}
	path := filepath.Join(dir, "traffic.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	file.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	defer func() {
		if r.db == nil {
			db.Close()
		}
	}()
	if _, err = db.Exec(`PRAGMA busy_timeout=1500;
 CREATE TABLE IF NOT EXISTS daily_traffic (
 day TEXT NOT NULL, kind INTEGER NOT NULL, name TEXT NOT NULL,
 up INTEGER NOT NULL, down INTEGER NOT NULL, PRIMARY KEY(day,kind,name)
 ) WITHOUT ROWID;
 CREATE TABLE IF NOT EXISTS daily_pairs (day TEXT NOT NULL,source TEXT NOT NULL,target TEXT NOT NULL,up INTEGER NOT NULL,down INTEGER NOT NULL,PRIMARY KEY(day,source,target)) WITHOUT ROWID`); err != nil {
		return err
	}
	cutoff := now.AddDate(0, 0, 1-r.retention()).Format(time.DateOnly)
	if _, err = db.Exec("DELETE FROM daily_traffic WHERE day < ?", cutoff); err != nil {
		return err
	}
	if _, err = db.Exec("DELETE FROM daily_pairs WHERE day < ?", cutoff); err != nil {
		return err
	}
	rows, err := db.Query("SELECT day,kind,name,up,down FROM daily_traffic WHERE day BETWEEN ? AND ?", cutoff, now.Format(time.DateOnly))
	if err != nil {
		return err
	}
	defer rows.Close()
	days := make(map[string]*dailyUsage)
	for rows.Next() {
		var day, name string
		var kind int
		var b usageBytes
		if err = rows.Scan(&day, &kind, &name, &b.Up, &b.Down); err != nil {
			return err
		}
		if kind < 0 || kind > 3 || b.Up < 0 || b.Down < 0 {
			return errors.New("无效流量记录")
		}
		if days[day] == nil {
			days[day] = newDailyUsage()
		}
		days[day].tables()[kind][name] = b
	}
	if err = rows.Err(); err != nil {
		return err
	}
	pairs, err := db.Query("SELECT day,source,target,up,down FROM daily_pairs WHERE day BETWEEN ? AND ?", cutoff, now.Format(time.DateOnly))
	if err != nil {
		return err
	}
	defer pairs.Close()
	for pairs.Next() {
		var day string
		var key trafficPair
		var b usageBytes
		if err = pairs.Scan(&day, &key.source, &key.target, &b.Up, &b.Down); err != nil {
			return err
		}
		if days[day] != nil {
			days[day].pairs[key] = b
		}
	}
	if err = pairs.Err(); err != nil {
		return err
	}
	r.db, r.days, r.cutoff, r.dirty = db, days, cutoff, map[string]bool{}
	r.since = now
	return nil
}

func (d *dailyUsage) tables() [4]usageTable {
	return [4]usageTable{d.source, d.domain, d.destination, d.users}
}

func (r *ranking) save(now time.Time) {
	err := r.flush(now)
	if err != nil && !r.failed {
		log.Printf("[traffic] 写入失败，将重试: %v", err)
	}
	r.failed = err != nil
}

// Write absolute totals, so retrying a failed transaction cannot double count.
func (r *ranking) flush(now time.Time) error {
	r.expire(now)
	cutoff := now.AddDate(0, 0, 1-r.retention()).Format(time.DateOnly)
	if r.db == nil || (len(r.dirty) == 0 && cutoff == r.cutoff) {
		return nil
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if cutoff != r.cutoff {
		if _, err = tx.Exec("DELETE FROM daily_pairs WHERE day < ?", cutoff); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM daily_traffic WHERE day < ?", cutoff); err != nil {
			return err
		}
	}
	stmt, err := tx.Prepare(`INSERT INTO daily_traffic(day,kind,name,up,down) VALUES(?,?,?,?,?)
 ON CONFLICT(day,kind,name) DO UPDATE SET up=excluded.up,down=excluded.down
 WHERE up!=excluded.up OR down!=excluded.down`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	pairStmt, err := tx.Prepare(`INSERT INTO daily_pairs(day,source,target,up,down) VALUES(?,?,?,?,?)
 ON CONFLICT(day,source,target) DO UPDATE SET up=excluded.up,down=excluded.down`)
	if err != nil {
		return err
	}
	defer pairStmt.Close()
	for day := range r.dirty {
		d := r.days[day]
		if d == nil {
			continue
		}
		for key := range d.changed {
			b := d.pairs[key]
			if _, err = pairStmt.Exec(day, key.source, key.target, b.Up, b.Down); err != nil {
				return err
			}
		}
		for kind, table := range d.tables() {
			for name, b := range table {
				if _, err = stmt.Exec(day, kind, name, b.Up, b.Down); err != nil {
					return err
				}
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for day := range r.dirty {
		if d := r.days[day]; d != nil {
			clear(d.changed)
		}
	}
	clear(r.dirty)
	r.cutoff = cutoff
	return nil
}

func (r *ranking) configure(p trafficPrefs, now time.Time) error {
	f, err := os.CreateTemp(r.dir, ".traffic-settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(p)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(r.dir, "traffic-settings.json")); err != nil {
		return err
	}
	if r.disabled == p.Enabled {
		r.previous = nil
		r.baseline = true
	}
	r.disabled, r.keep = !p.Enabled, p.RetentionDays
	r.save(now)
	return nil
}

func (s *Server) handleTrafficSettings(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var p trafficPrefs
	if req.Method == http.MethodPatch {
		var input struct {
			Enabled       *bool `json:"enabled"`
			RetentionDays int   `json:"retentionDays"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, req.Body, 1024)).Decode(&input) != nil || input.Enabled == nil {
			writeJSON(w, 400, map[string]string{"error": "统计设置无效"})
			return
		}
		p = trafficPrefs{*input.Enabled, input.RetentionDays}
		if !p.valid() {
			writeJSON(w, 400, map[string]string{"error": "保留时间无效"})
			return
		}
	}
	r := &s.ranking
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		writeJSON(w, 503, map[string]string{"error": "服务正在关闭"})
		return
	}
	switch req.Method {
	case http.MethodPatch:
		if err := r.configure(p, time.Now()); err != nil {
			writeJSON(w, 500, map[string]string{"error": "保存统计设置失败"})
			return
		}
	case http.MethodDelete:
		if r.db == nil || req.URL.Query().Get("confirm") != "clear" {
			writeJSON(w, 400, map[string]string{"error": "无法清空统计"})
			return
		}
		if err := r.clearTables(); err != nil {
			writeJSON(w, 500, map[string]string{"error": "清空统计失败"})
			return
		}
		clear(r.days)
		clear(r.dirty)
		r.since = time.Now()
	}
	var size int64
	if info, err := os.Stat(filepath.Join(r.dir, "traffic.db")); err == nil {
		size = info.Size()
	}
	writeJSON(w, 200, map[string]any{"enabled": !r.disabled, "retentionDays": r.retention(), "bytes": size, "persistent": r.db != nil && !r.failed})
}

func (r *ranking) clearTables() error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM daily_pairs; DELETE FROM daily_traffic"); err != nil {
		return err
	}
	return tx.Commit()
}
