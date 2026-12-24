package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

const AppVersion = "v1.1.0"

func (s *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	st := s.mihomo.GetStatus(r.Context())
	settings := s.store.GetSettings()
	profiles, activeID := s.store.ListProfiles()
	var activeName string
	for _, p := range profiles {
		if p.ID == activeID {
			activeName = p.Name
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"appVersion":      AppVersion,
		"mihomo":          st,
		"settings":        settings,
		"activeProfileId": activeID,
		"activeProfile":   activeName,
		"profileCount":    len(profiles),
	})
}

func (s *Server) handleSystemReload(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	if err := s.ApplyAndReload(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"error":      err.Error(),
			"durationMs": time.Since(start).Milliseconds(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"message":    "配置已重新生成并热重载到 mihomo 内核",
		"durationMs": time.Since(start).Milliseconds(),
	})
}

func (s *Server) handleSystemRestart(w http.ResponseWriter, r *http.Request) {
	if err := s.mihomo.Restart(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "mihomo 内核已重启"})
}

func (s *Server) handleGeoUpdate(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	warning, err := s.mihomo.UpdateGeo(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"error":      err.Error(),
			"durationMs": time.Since(start).Milliseconds(),
		})
		return
	}
	result := map[string]any{"ok": warning == "", "durationMs": time.Since(start).Milliseconds()}
	if warning != "" {
		result["warning"] = warning
	} else {
		result["message"] = "Geo 数据库更新成功"
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, activeID := s.store.ListProfiles()
	writeJSON(w, http.StatusOK, map[string]any{
		"activeProfileId": activeID,
		"profiles":        profiles,
	})
}

func (s *Server) handlePreviewContent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
		Prefix  string `json:"prefix"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求参数错误"})
		return
	}
	res, err := parser.ParseContent(req.Content, req.Prefix)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}
	type nodeSummary struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		Server string `json:"server"`
		Port   any    `json:"port"`
	}
	nodes := make([]nodeSummary, 0, len(res.Proxies))
	for _, p := range res.Proxies {
		name, _ := p["name"].(string)
		typ, _ := p["type"].(string)
		srv, _ := p["server"].(string)
		nodes = append(nodes, nodeSummary{Name: name, Type: typ, Server: srv, Port: p["port"]})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"format":    res.Format,
		"nodeCount": len(res.Proxies),
		"nodes":     nodes,
		"warnings":  res.Warnings,
	})
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string `json:"name"`
		Description    string `json:"description"`
		Type           string `json:"type"` // "remote" | "local"
		URL            string `json:"url"`
		RawContent     string `json:"rawContent"`
		UseTemplate    *bool  `json:"useTemplate"`
		Template       string `json:"template"`
		Prefix         string `json:"prefix"`
		UserAgent      string `json:"userAgent"`
		HTTPTimeout    int    `json:"httpTimeout"`
		UpdateInterval *int   `json:"updateInterval"`
		UseSystemProxy bool   `json:"useSystemProxy"`
		UseCoreProxy   bool   `json:"useCoreProxy"`
		AllowInsecure  bool   `json:"allowInsecure"`
		AutoUpdate     *bool  `json:"autoUpdate"`
		Activate       bool   `json:"activate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		req.Name = "未命名配置"
	}
	if req.Type != "remote" && req.Type != "local" {
		if strings.TrimSpace(req.URL) != "" {
			req.Type = "remote"
		} else {
			req.Type = "local"
		}
	}

	// Local node import defaults to using local template; remote subscription defaults to preserving airport rules.
	useTpl := req.Type == "local"
	if req.UseTemplate != nil {
		useTpl = *req.UseTemplate
	}
	tpl := strings.TrimSpace(req.Template)
	if tpl == "" {
		tpl = store.TemplateACL4SSR
	}
	updateInterval := 0
	if req.UpdateInterval != nil {
		updateInterval = *req.UpdateInterval
	} else if req.Type == "remote" {
		updateInterval = 1440
	}
	autoUpdate := req.Type == "remote" && updateInterval > 0
	if req.AutoUpdate != nil {
		autoUpdate = *req.AutoUpdate
	}

	now := time.Now()
	p := store.Profile{
		ID:             randomHex(8),
		Name:           req.Name,
		Description:    strings.TrimSpace(req.Description),
		Type:           req.Type,
		URL:            strings.TrimSpace(req.URL),
		UseTemplate:    useTpl,
		Template:       tpl,
		Prefix:         strings.TrimSpace(req.Prefix),
		UserAgent:      strings.TrimSpace(req.UserAgent),
		HTTPTimeout:    req.HTTPTimeout,
		UpdateInterval: updateInterval,
		UseSystemProxy: req.UseSystemProxy,
		UseCoreProxy:   req.UseCoreProxy,
		AllowInsecure:  req.AllowInsecure,
		AutoUpdate:     autoUpdate,
		RawContent:     req.RawContent,
		LastStatus:     "idle",
		CreatedAt:      now,
	}

	var warnings []string
	if p.Type == "remote" {
		if p.URL == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "远程订阅必须填写订阅链接"})
			return
		}
		var fetchErr error
		warnings, fetchErr = s.fetchRemoteProfile(r.Context(), &p)
		if fetchErr != nil {
			// Save the profile with explicit error status so user can see and retry, or return error clearly
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":      fetchErr.Error(),
				"durationMs": p.LastDuration,
			})
			return
		}
	} else {
		start := time.Now()
		res, err := parser.ParseContent(p.RawContent, p.Prefix)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		p.SourceFormat = res.Format
		p.NodeCount = len(res.Proxies)
		p.LastUpdated = &now
		p.LastStatus = "success"
		p.LastError = ""
		p.LastDuration = time.Since(start).Milliseconds()
		warnings = res.Warnings
	}

	if err := s.store.UpsertProfile(p); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	profiles, activeID := s.store.ListProfiles()
	shouldActivate := req.Activate || activeID == "" || len(profiles) == 1
	reloadOk := true
	reloadErr := ""
	if shouldActivate {
		_ = s.store.SetActiveProfile(p.ID)
		if err := s.ApplyAndReload(r.Context()); err != nil {
			reloadOk = false
			reloadErr = err.Error()
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profile":     p,
		"activated":   shouldActivate,
		"reloadOk":    reloadOk,
		"reloadError": reloadErr,
		"warnings":    warnings,
	})
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, ok := s.store.GetProfile(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "配置不存在"})
		return
	}

	var req struct {
		Name           *string `json:"name"`
		Description    *string `json:"description"`
		Type           *string `json:"type"`
		URL            *string `json:"url"`
		RawContent     *string `json:"rawContent"`
		UseTemplate    *bool   `json:"useTemplate"`
		Template       *string `json:"template"`
		Prefix         *string `json:"prefix"`
		UserAgent      *string `json:"userAgent"`
		HTTPTimeout    *int    `json:"httpTimeout"`
		UpdateInterval *int    `json:"updateInterval"`
		UseSystemProxy *bool   `json:"useSystemProxy"`
		UseCoreProxy   *bool   `json:"useCoreProxy"`
		AllowInsecure  *bool   `json:"allowInsecure"`
		AutoUpdate     *bool   `json:"autoUpdate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}

	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		existing.Description = strings.TrimSpace(*req.Description)
	}
	if req.Type != nil && (*req.Type == "remote" || *req.Type == "local") {
		existing.Type = *req.Type
	}
	if req.URL != nil {
		existing.URL = strings.TrimSpace(*req.URL)
	}
	if req.UseTemplate != nil {
		existing.UseTemplate = *req.UseTemplate
	}
	if req.Template != nil && strings.TrimSpace(*req.Template) != "" {
		existing.Template = strings.TrimSpace(*req.Template)
	}
	if req.Prefix != nil {
		existing.Prefix = strings.TrimSpace(*req.Prefix)
	}
	if req.UserAgent != nil {
		existing.UserAgent = strings.TrimSpace(*req.UserAgent)
	}
	if req.HTTPTimeout != nil {
		existing.HTTPTimeout = *req.HTTPTimeout
	}
	if req.UpdateInterval != nil {
		existing.UpdateInterval = *req.UpdateInterval
	}
	if req.UseSystemProxy != nil {
		existing.UseSystemProxy = *req.UseSystemProxy
	}
	if req.UseCoreProxy != nil {
		existing.UseCoreProxy = *req.UseCoreProxy
	}
	if req.AllowInsecure != nil {
		existing.AllowInsecure = *req.AllowInsecure
	}
	if req.AutoUpdate != nil {
		existing.AutoUpdate = *req.AutoUpdate
	}
	if req.RawContent != nil {
		res, err := parser.ParseContent(*req.RawContent, existing.Prefix)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		now := time.Now()
		existing.RawContent = *req.RawContent
		existing.SourceFormat = res.Format
		existing.NodeCount = len(res.Proxies)
		existing.LastUpdated = &now
		existing.LastStatus = "success"
		existing.LastError = ""
	}

	if err := s.store.UpsertProfile(existing); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	_, activeID := s.store.ListProfiles()
	reloadOk := true
	reloadErr := ""
	if activeID == id {
		if err := s.ApplyAndReload(r.Context()); err != nil {
			reloadOk = false
			reloadErr = err.Error()
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profile":     existing,
		"reloadOk":    reloadOk,
		"reloadError": reloadErr,
	})
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, prevActive := s.store.ListProfiles()
	if err := s.store.DeleteProfile(id); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "配置不存在"})
		return
	}
	if prevActive == id {
		_ = s.ApplyAndReload(r.Context())
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleActivateProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := s.store.GetProfile(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "配置不存在"})
		return
	}
	if err := s.store.SetActiveProfile(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	start := time.Now()
	reloadErr := s.ApplyAndReload(r.Context())
	resp := map[string]any{
		"profile":    p,
		"reloadOk":   reloadErr == nil,
		"durationMs": time.Since(start).Milliseconds(),
	}
	if reloadErr != nil {
		resp["reloadError"] = reloadErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleRefreshProfile fetches a remote subscription and returns rich feedback
// (status, nodeCount, duration, userinfo, warnings, reload status).
func (s *Server) handleRefreshProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := s.store.GetProfile(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "配置不存在"})
		return
	}
	if p.Type != "remote" || p.URL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "本地节点配置无需从远程拉取更新"})
		return
	}

	warnings, err := s.fetchRemoteProfile(r.Context(), &p)
	_ = s.store.UpsertProfile(p)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"profile":    p,
			"error":      err.Error(),
			"durationMs": p.LastDuration,
		})
		return
	}

	_, activeID := s.store.ListProfiles()
	reloadOk := true
	reloadErr := ""
	if activeID == p.ID {
		if rErr := s.ApplyAndReload(r.Context()); rErr != nil {
			reloadOk = false
			reloadErr = rErr.Error()
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"profile":     p,
		"warnings":    warnings,
		"durationMs":  p.LastDuration,
		"reloadOk":    reloadOk,
		"reloadError": reloadErr,
		"message":     fmt.Sprintf("更新成功：解析 %d 个节点（格式：%s，耗时 %dms）", p.NodeCount, p.SourceFormat, p.LastDuration),
	})
}

func (s *Server) handleProfileYAML(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := s.store.GetProfile(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "配置不存在"})
		return
	}
	yml, err := generator.GenerateConfig(&p, s.store.GetSettings(), s.mihomo.ControllerAddr())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"yaml": string(yml)})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.GetSettings())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var incoming store.Settings
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "设置参数格式错误"})
		return
	}
	updated, err := s.store.UpdateSettings(func(cur *store.Settings) {
		if incoming.MixedPort > 0 && incoming.MixedPort <= 65535 {
			cur.MixedPort = incoming.MixedPort
		}
		cur.AllowLan = incoming.AllowLan
		cur.IPv6 = incoming.IPv6
		if incoming.Mode != "" {
			cur.Mode = incoming.Mode
		}
		if incoming.LogLevel != "" {
			cur.LogLevel = incoming.LogLevel
		}
		cur.TunEnable = incoming.TunEnable
		if incoming.TunStack != "" {
			cur.TunStack = incoming.TunStack
		}
		cur.UnifiedDelay = incoming.UnifiedDelay
		cur.TCPConcurrent = incoming.TCPConcurrent
		cur.FakeIP = incoming.FakeIP
		cur.ControllerSecret = incoming.ControllerSecret
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.mihomo.SetSecret(updated.ControllerSecret)
	reloadErr := s.ApplyAndReload(r.Context())
	resp := map[string]any{
		"settings": updated,
		"reloadOk": reloadErr == nil,
	}
	if reloadErr != nil {
		resp["reloadError"] = reloadErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// ApplyAndReload generates config.yaml for the active profile and hot-reloads mihomo.
func (s *Server) ApplyAndReload(ctx context.Context) error {
	profiles, activeID := s.store.ListProfiles()
	var active *store.Profile
	for i := range profiles {
		if profiles[i].ID == activeID {
			active = &profiles[i]
			break
		}
	}
	settings := s.store.GetSettings()
	s.mihomo.SetSecret(settings.ControllerSecret)
	yml, err := generator.GenerateConfig(active, settings, s.mihomo.ControllerAddr())
	if err != nil {
		return err
	}
	if err := s.mihomo.WriteConfig(yml); err != nil {
		return fmt.Errorf("写入 config.yaml 失败: %w", err)
	}
	return s.mihomo.ReloadConfig(ctx)
}

// RefreshRemoteProfile is exposed for scheduled background auto-updates too.
func (s *Server) RefreshRemoteProfile(ctx context.Context, id string) error {
	p, ok := s.store.GetProfile(id)
	if !ok || p.Type != "remote" || p.URL == "" {
		return nil
	}
	_, err := s.fetchRemoteProfile(ctx, &p)
	_ = s.store.UpsertProfile(p)
	if err != nil {
		return err
	}
	_, activeID := s.store.ListProfiles()
	if activeID == p.ID {
		_ = s.ApplyAndReload(ctx)
	}
	return nil
}

func (s *Server) fetchRemoteProfile(ctx context.Context, p *store.Profile) ([]string, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		p.LastStatus = "error"
		p.LastError = fmt.Sprintf("订阅链接格式无效: %v", err)
		p.LastDuration = time.Since(start).Milliseconds()
		return nil, fmt.Errorf("%s", p.LastError)
	}
	// Use custom User-Agent if specified, otherwise default to Clash Verge UA
	ua := strings.TrimSpace(p.UserAgent)
	if ua == "" {
		ua = "clash-verge/v2.2.0 mihomo"
	}
	req.Header.Set("User-Agent", ua)

	timeout := 25 * time.Second
	if p.HTTPTimeout > 0 {
		timeout = time.Duration(p.HTTPTimeout) * time.Second
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: p.AllowInsecure},
	}
	if p.UseCoreProxy {
		port := s.store.GetSettings().MixedPort
		if port <= 0 {
			port = 7890
		}
		if proxyURL, parseErr := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port)); parseErr == nil {
			transport.Proxy = http.ProxyURL(proxyURL)
		}
	} else if p.UseSystemProxy {
		transport.Proxy = http.ProxyFromEnvironment
	}

	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
	resp, err := client.Do(req)
	if err != nil {
		p.LastStatus = "error"
		p.LastError = fmt.Sprintf("拉取订阅失败（网络或超时）: %v", err)
		p.LastDuration = time.Since(start).Milliseconds()
		return nil, fmt.Errorf("%s", p.LastError)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		p.LastStatus = "error"
		p.LastError = fmt.Sprintf("订阅服务器返回异常状态码 HTTP %d", resp.StatusCode)
		p.LastDuration = time.Since(start).Milliseconds()
		return nil, fmt.Errorf("%s", p.LastError)
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		p.LastStatus = "error"
		p.LastError = fmt.Sprintf("读取订阅响应失败: %v", err)
		p.LastDuration = time.Since(start).Milliseconds()
		return nil, fmt.Errorf("%s", p.LastError)
	}

	raw := string(bodyBytes)
	parsed, err := parser.ParseContent(raw, p.Prefix)
	if err != nil {
		p.LastStatus = "error"
		p.LastError = fmt.Sprintf("订阅内容解析失败: %v", err)
		p.LastDuration = time.Since(start).Milliseconds()
		return nil, fmt.Errorf("%s", p.LastError)
	}

	now := time.Now()
	p.RawContent = raw
	p.SourceFormat = parsed.Format
	p.NodeCount = len(parsed.Proxies)
	p.LastUpdated = &now
	p.LastStatus = "success"
	p.LastError = ""
	p.LastDuration = time.Since(start).Milliseconds()
	if ui := parseSubscriptionUserInfo(resp.Header.Get("Subscription-Userinfo")); ui != nil {
		p.UserInfo = ui
	}
	return parsed.Warnings, nil
}

func parseSubscriptionUserInfo(header string) *store.SubscriptionInfo {
	if strings.TrimSpace(header) == "" {
		return nil
	}
	info := &store.SubscriptionInfo{}
	found := false
	for _, part := range strings.Split(header, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		val, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
			continue
		}
		found = true
		switch strings.ToLower(strings.TrimSpace(kv[0])) {
		case "upload":
			info.Upload = val
		case "download":
			info.Download = val
		case "total":
			info.Total = val
		case "expire":
			info.Expire = val
		}
	}
	if !found {
		return nil
	}
	return info
}
