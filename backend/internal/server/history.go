package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type point struct {
	At   int64 `json:"at"`
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
	TCP  int   `json:"tcp"`
	UDP  int   `json:"udp"`
}

type traffic struct {
	Up, Down  int64
	UpTotal   int64 `json:"upTotal"`
	DownTotal int64 `json:"downTotal"`
}

type history struct {
	mu                       sync.Mutex
	points                   [3600]point
	head, size               int
	memory, upload, download int64
	tcp, udp                 int
	measured                 int64
}

// Keep only samples in the last hour, including across gaps in sampling.
func (h *history) expire(now int64) {
	for h.size > 0 && h.points[h.head].At <= now-3600 {
		h.points[h.head] = point{}
		h.head = (h.head + 1) % len(h.points)
		h.size--
	}
}

func (h *history) record(now int64, t traffic) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.expire(now)
	if h.size > 0 {
		last := h.points[(h.head+h.size-1)%len(h.points)].At
		if now == last {
			h.size--
		} else if now < last {
			h.size = 0
			h.head = 0
		}
	}
	p := point{now, t.Up, t.Down, h.tcp, h.udp}
	if h.measured == 0 || now-h.measured > 35 {
		p.TCP, p.UDP = -1, -1
	}
	h.points[(h.head+h.size)%len(h.points)] = p
	h.size++
	h.upload, h.download = t.UpTotal, t.DownTotal
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	h := &s.history
	now := time.Now().Unix()
	h.mu.Lock()
	h.expire(now)
	points := make([]point, 0, 2)
	if since == 0 {
		points = make([]point, 0, h.size)
	}
	for i := h.size - 1; i >= 0; i-- {
		p := h.points[(h.head+i)%len(h.points)]
		if p.At <= since {
			break
		}
		points = append(points, p)
	}
	data := map[string]any{"now": now, "points": points, "memory": h.memory, "upload": h.upload, "download": h.download}
	h.mu.Unlock()
	for i, j := 0, len(points)-1; i < j; i, j = i+1, j-1 {
		points[i], points[j] = points[j], points[i]
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, data)
}

func (s *Server) controller(ctx context.Context, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+s.mihomo.ControllerAddr()+path, nil)
	if err != nil {
		return nil, err
	}
	if secret := s.store.GetSettings().ControllerSecret; secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, errors.New("内核接口不可用")
	}
	return resp.Body, nil
}

// Share the snapshot with the in-memory traffic ranking. Sample less often on busy devices.
func (s *Server) sampleConnections(ctx context.Context) time.Duration {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	b, err := s.controller(ctx, "/connections")
	if err != nil {
		return 5 * time.Second
	}
	defer b.Close()
	var snapshot struct {
		Memory      int64
		Connections []connectionSample
	}
	if json.NewDecoder(io.LimitReader(b, 16<<20)).Decode(&snapshot) != nil {
		return 30 * time.Second
	}
	s.ranking.observe(time.Now(), snapshot.Connections)
	tcp, udp := 0, 0
	for _, c := range snapshot.Connections {
		switch c.Metadata.Network {
		case "tcp":
			tcp++
		case "udp":
			udp++
		}
	}
	if rss := s.mihomo.ResidentBytes(); rss > 0 {
		snapshot.Memory = rss
	}
	h := &s.history
	h.mu.Lock()
	h.tcp, h.udp, h.memory, h.measured = tcp, udp, snapshot.Memory, time.Now().Unix()
	h.mu.Unlock()
	if tcp+udp > 500 {
		return 30 * time.Second
	}
	return 5 * time.Second
}

func (s *Server) Collect(ctx context.Context) {
	go func() {
		for ctx.Err() == nil {
			delay := s.sampleConnections(ctx)
			s.history.mu.Lock()
			s.history.expire(time.Now().Unix())
			s.history.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}()
	for ctx.Err() == nil {
		stream, cancel := context.WithCancel(ctx)
		watchdog := time.AfterFunc(10*time.Second, cancel)
		b, err := s.controller(stream, "/traffic")
		if err == nil {
			dec := json.NewDecoder(b)
			var t traffic
			for dec.Decode(&t) == nil {
				watchdog.Reset(10 * time.Second)
				s.history.record(time.Now().Unix(), t)
			}
			b.Close()
		}
		watchdog.Stop()
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
