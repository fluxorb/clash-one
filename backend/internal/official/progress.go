package official

import (
	"context"
	"time"
)

type Progress struct {
	Stage string `json:"stage"`
	File  string `json:"file,omitempty"`
	Index int    `json:"index,omitempty"`
	Count int    `json:"count,omitempty"`
	Bytes int64  `json:"bytes"`
	Total int64  `json:"total"`
	Speed int64  `json:"speed"`
}

type progressKey struct{}

// The callback is synchronous and scoped to one request.
func WithProgress(ctx context.Context, report func(Progress)) context.Context {
	return context.WithValue(ctx, progressKey{}, report)
}

func Report(ctx context.Context, p Progress) {
	if report, ok := ctx.Value(progressKey{}).(func(Progress)); ok {
		report(p)
	}
}

func Stage(ctx context.Context, stage string) { Report(ctx, Progress{Stage: stage}) }

type meter struct {
	ctx      context.Context
	p        Progress
	last     time.Time
	previous int64
}

func (m *meter) Write(b []byte) (int, error) {
	m.p.Bytes += int64(len(b))
	now := time.Now()
	elapsed := now.Sub(m.last)
	if elapsed >= 200*time.Millisecond || m.p.Bytes == m.p.Total {
		if elapsed > 0 {
			m.p.Speed = int64(float64(m.p.Bytes-m.previous) / elapsed.Seconds())
		}
		m.previous, m.last = m.p.Bytes, now
		Report(m.ctx, m.p)
	}
	return len(b), nil
}
