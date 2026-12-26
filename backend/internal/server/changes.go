package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/store"
)

// Callers hold changeMu. A snapshot is private until the final commit.
func (s *Server) publish(ctx context.Context, next store.AppState, candidate *store.Profile) error {
	if candidate == nil {
		for i := range next.Profiles {
			if next.Profiles[i].ID == next.ActiveProfileID {
				candidate = &next.Profiles[i]
				break
			}
		}
	}
	active := candidate == nil || candidate.ID == next.ActiveProfileID
	data, err := generator.GenerateConfig(candidate, next.Settings, s.mihomo.ControllerAddr())
	if err != nil {
		return err
	}
	err = s.applyConfig(ctx, data, active, func() error { return s.store.Commit(next) })
	if err == nil && active {
		s.mihomo.SetSecret(next.Settings.ControllerSecret)
		s.exitCache.invalidate()
	}
	return err
}

func normalizeSchedule(p *store.Profile) {
	p.FixedOnly = false
	if p.Type == "remote" {
		sources, err := splitSources(p.URL)
		if err == nil && len(sources) > 0 {
			p.FixedOnly = true
			for _, src := range sources {
				if src.remote {
					p.FixedOnly = false
					break
				}
			}
		}
	}
	if p.Type != "remote" || p.FixedOnly || p.UpdateInterval <= 0 {
		p.AutoUpdate = false
		p.UpdateInterval = 0
	}
}

func (s *Server) saveProfile(ctx context.Context, before *store.Profile, p *store.Profile, activate bool) (bool, error) {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	next := s.store.Snapshot()
	normalizeSchedule(p)
	if before == nil {
		next.Profiles = append(next.Profiles, *p)
		if activate || next.ActiveProfileID == "" {
			next.ActiveProfileID = p.ID
		}
	} else {
		found := false
		for i, current := range next.Profiles {
			if current.Equal(*before) {
				next.Profiles[i] = *p
				found = true
				break
			}
		}
		if !found {
			return false, errors.New("配置已变更，请重新加载后再试")
		}
	}
	return next.ActiveProfileID == p.ID, s.publish(ctx, next, p)
}

func (s *Server) refresh(ctx context.Context, p *store.Profile) ([]string, error) {
	before := *p
	start := time.Now()
	normalizeSchedule(p)
	if p.FixedOnly {
		return nil, errors.New("此配置仅包含固定节点，无需更新")
	}
	warnings, err := s.fetchRemoteProfile(ctx, p)
	if err == nil {
		_, err = s.saveProfile(ctx, &before, p, false)
	}
	if err != nil {
		// Retain the last working content, timestamps, node names and quota.
		*p = before
		p.LastStatus = "error"
		p.LastError = err.Error()
		p.LastDuration = time.Since(start).Milliseconds()
		s.changeMu.Lock()
		saveErr := s.store.SaveRefresh(before, *p)
		s.changeMu.Unlock()
		if saveErr != nil {
			return nil, errors.Join(err, saveErr)
		}
		return nil, err
	}
	return warnings, nil
}

func (s *Server) RefreshRemoteProfile(ctx context.Context, id string) error {
	p, ok := s.store.GetProfile(id)
	if !ok || p.Type != "remote" || p.URL == "" || p.FixedOnly {
		return nil
	}
	_, err := s.refresh(ctx, &p)
	return err
}

func (s *Server) ApplyAndReload(ctx context.Context) error {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	return s.publish(ctx, s.store.Snapshot(), nil)
}

func (s *Server) removeProfile(ctx context.Context, id string) error {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	next := s.store.Snapshot()
	for i, p := range next.Profiles {
		if p.ID != id {
			continue
		}
		next.Profiles = append(next.Profiles[:i], next.Profiles[i+1:]...)
		if id != next.ActiveProfileID {
			return s.store.Commit(next)
		}
		next.ActiveProfileID = ""
		if len(next.Profiles) > 0 {
			next.ActiveProfileID = next.Profiles[0].ID
		}
		return s.publish(ctx, next, nil)
	}
	return fmt.Errorf("配置不存在")
}
