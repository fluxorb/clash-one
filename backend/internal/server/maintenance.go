package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"mihomo-verge/internal/official"
)

func (s *Server) updateClient(direct bool) *http.Client {
	if direct {
		return official.Client(0)
	}
	client := official.Client(0)
	client.Transport.(*http.Transport).Proxy = http.ProxyURL(proxyAddress(s.store.GetSettings()))
	return client
}

func (s *Server) handleMaintenance(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		writeJSON(w, 200, s.mihomo.Maintenance())
		return
	}
	var req struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Restore bool   `json:"restore"`
		Direct  *bool  `json:"direct"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, 400, map[string]string{"error": "更新参数无效"})
		return
	}
	if r.URL.Path == "/api/system/core-update" && !s.mihomo.Maintenance().CanSwitch {
		writeJSON(w, 403, map[string]string{"error": "内核更新密钥不可用"})
		return
	}
	if r.URL.Path == "/api/system/core-update" && !req.Restore && req.Version == "builtin" {
		writeJSON(w, 400, map[string]string{"error": "请使用恢复内置内核操作"})
		return
	}
	if !s.maintenanceMu.TryLock() {
		writeJSON(w, 409, map[string]string{"error": "已有更新任务正在执行"})
		return
	}
	defer s.maintenanceMu.Unlock()
	direct := s.store.GetSettings().DirectUpdates
	if req.Direct != nil {
		direct = *req.Direct
	}
	c := s.updateClient(direct)
	defer c.CloseIdleConnections()
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()
	stream := r.Header.Get("Accept") == "application/x-ndjson"
	enc := json.NewEncoder(w)
	if stream {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		ctx = official.WithProgress(ctx, func(p official.Progress) {
			if enc.Encode(p) != nil || http.NewResponseController(w).Flush() != nil {
				cancel()
			}
		})
		stage := "正在获取官方版本信息"
		if req.Restore {
			stage = "正在读取内置资源"
		}
		official.Stage(ctx, stage)
	}
	var err error
	var versions []string
	message := "内核已切换"
	switch r.URL.Path {
	case "/api/system/core-versions":
		versions, err = s.releases.checkCore(ctx, c)
		message = "已获取官方稳定版"
	case "/api/system/core-update":

		if req.Restore {
			req.Version = "builtin"
		}
		err = s.mihomo.SwitchCore(ctx, c, req.Version)
	case "/api/system/geo-update":
		err = s.mihomo.UpdateGeo(ctx, c, req.Name, req.Restore)
		message = "Geo 数据库已更新"
		if req.Restore {
			message = "已恢复内置数据库"
		}
	}
	if stream {
		if err != nil {
			_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		} else {
			_ = enc.Encode(map[string]any{"ok": true, "message": message, "versions": versions})
		}
		return
	}
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message, "versions": versions, "durationMs": time.Since(start).Milliseconds()})
}

func (s *Server) ScheduleGeo(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	var attempted string
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			settings := s.store.GetSettings()
			day := now.Format("2006-01-02")
			if !settings.AutoGeo || day == attempted || !s.mihomo.GeoDue(now, settings.GeoDays, settings.GeoTime) || !s.maintenanceMu.TryLock() {
				continue
			}
			attempted = day
			c := s.updateClient(settings.DirectUpdates)
			task, cancel := context.WithTimeout(ctx, 6*time.Minute)
			err := s.mihomo.UpdateGeo(task, c, "", false)
			cancel()
			c.CloseIdleConnections()
			s.maintenanceMu.Unlock()
			if err != nil {
				log.Printf("[geo] 自动更新失败：%v", err)
			} else {
				log.Print("[geo] 自动更新完成")
			}
		}
	}
}
