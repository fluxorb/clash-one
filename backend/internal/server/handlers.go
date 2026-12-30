package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"runtime"
	"strconv"
	"strings"
	"time"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/parser"
	"mihomo-verge/internal/store"
)

const AppVersion = "v1.8.0"

func (s *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	st := s.mihomo.GetStatus(r.Context())
	settings := s.store.GetSettings()
	profiles, activeID := s.store.ListProfiles()
	var activeName string
	var summary map[string]any
	versions, coreUpdate, panelUpdate := s.releases.status(st.Version)
	for _, p := range profiles {
		if p.ID == activeID {
			activeName = p.Name
			summary = map[string]any{
				"nodeCount":   p.NodeCount,
				"userInfo":    p.UserInfo,
				"sourceUsage": p.SourceUsage,
				"lastUpdated": p.LastUpdated,
				"createdAt":   p.CreatedAt,
			}
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"exitRevision":    s.exitCache.revision.Load(),
		"arch":            runtime.GOARCH,
		"appVersion":      AppVersion,
		"coreVersions":    versions,
		"coreUpdate":      coreUpdate,
		"panelUpdate":     panelUpdate,
		"summary":         summary,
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
		store.Profile
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求参数错误"})
		return
	}
	preview := req.Profile
	var res *parser.ParseResult
	var err error
	if preview.Type == "remote" {
		preview.URL = req.Content
		var warnings []string
		warnings, err = s.fetchRemoteProfile(r.Context(), &preview)
		if err == nil {
			res, err = parser.ParseContent(preview.RawContent, preview.Prefix)
			if err == nil {
				res.Format, res.Warnings = preview.SourceFormat, warnings
			}
		}
	} else {
		preview.RawContent = req.Content
		res, err = s.parsePaste(r.Context(), &preview)
	}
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

type profileFields struct {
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

func assignIfPresent[T any](dest *T, input *T) {
	if input != nil {
		*dest = *input
	}
}

func (f profileFields) apply(p *store.Profile) {
	if f.Name != nil && strings.TrimSpace(*f.Name) != "" {
		p.Name = strings.TrimSpace(*f.Name)
	}
	if f.Template != nil && strings.TrimSpace(*f.Template) != "" {
		p.Template = strings.TrimSpace(*f.Template)
	}
	if f.Type != nil && (*f.Type == "remote" || *f.Type == "local") {
		p.Type = *f.Type
	}
	trim := func(dst *string, src *string) {
		if src != nil {
			*dst = strings.TrimSpace(*src)
		}
	}
	trim(&p.Description, f.Description)
	trim(&p.URL, f.URL)
	trim(&p.Prefix, f.Prefix)
	trim(&p.UserAgent, f.UserAgent)
	assignIfPresent(&p.UseTemplate, f.UseTemplate)
	assignIfPresent(&p.HTTPTimeout, f.HTTPTimeout)
	assignIfPresent(&p.UpdateInterval, f.UpdateInterval)
	assignIfPresent(&p.UseSystemProxy, f.UseSystemProxy)
	assignIfPresent(&p.UseCoreProxy, f.UseCoreProxy)
	assignIfPresent(&p.AllowInsecure, f.AllowInsecure)
	assignIfPresent(&p.AutoUpdate, f.AutoUpdate)
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		profileFields
		Activate bool `json:"activate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	now := time.Now()
	p := store.Profile{ID: randomHex(8), Name: "未命名配置", UseTemplate: true,
		Template: store.TemplateACL4SSR, LastStatus: "idle", CreatedAt: now}
	req.apply(&p)
	assignIfPresent(&p.RawContent, req.RawContent)
	if p.Type == "" {
		p.Type = "local"
		if p.URL != "" {
			p.Type = "remote"
		}
	}
	if req.UpdateInterval == nil && p.Type == "remote" {
		p.UpdateInterval = 1440
	}
	if req.AutoUpdate == nil {
		p.AutoUpdate = p.Type == "remote" && p.UpdateInterval > 0
	}
	var warnings []string
	if p.Type == "remote" {
		if p.URL == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请填写订阅地址或节点链接"})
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
		res, err := s.parsePaste(r.Context(), &p)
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

	shouldActivate, err := s.saveProfile(r.Context(), nil, &p, req.Activate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"profile":     p,
		"activated":   shouldActivate,
		"reloadOk":    true,
		"reloadError": "",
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
		profileFields
		EditedFile   *string   `json:"editedFile"`
		RuleRevision string    `json:"ruleRevision"`
		FileRevision string    `json:"fileRevision"`
		PrependRules *[]string `json:"prependRules"`
		AppendRules  *[]string `json:"appendRules"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}

	before := existing
	if req.PrependRules != nil || req.AppendRules != nil {
		current, err := generator.ProfileRules(&existing)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if req.RuleRevision != current.Revision {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "规则或策略已变更，请先复制当前修改，重新打开编辑规则后再保存。"})
			return
		}
	}
	assignIfPresent(&existing.PrependRules, req.PrependRules)
	assignIfPresent(&existing.AppendRules, req.AppendRules)
	req.apply(&existing)
	if existing.Type == "remote" && req.URL != nil && existing.URL != before.URL {
		if _, err := s.fetchRemoteProfile(r.Context(), &existing); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	} else if req.RawContent != nil {
		existing.RawContent = *req.RawContent
		res, err := s.parsePaste(r.Context(), &existing)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		now := time.Now()
		existing.SourceFormat = res.Format
		existing.NodeCount = len(res.Proxies)
		existing.LastUpdated = &now
		existing.LastStatus = "success"
		existing.LastError = ""
	}

	if req.EditedFile != nil {
		if err := generator.SaveEditableFile(&existing, *req.EditedFile, req.FileRevision); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	if existing.SourceFormat == "merged" {
		existing.UseTemplate = true
	}
	if req.EditedFile == nil && (existing.Template != before.Template || existing.UseTemplate != before.UseTemplate) {
		existing.FileOverrides = ""
	}
	if _, err := s.saveProfile(r.Context(), &before, &existing, false); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": existing, "reloadOk": true})
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.removeProfile(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleActivateProfile(w http.ResponseWriter, r *http.Request) {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	start := time.Now()
	id := r.PathValue("id")
	p, ok := s.store.GetProfile(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "配置不存在"})
		return
	}
	next := s.store.Snapshot()
	next.ActiveProfileID = id
	if err := s.publish(r.Context(), next, &p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": p, "reloadOk": true, "durationMs": time.Since(start).Milliseconds()})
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

	warnings, err := s.refresh(r.Context(), &p)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "reloadOk": false, "profile": p, "error": err.Error(), "durationMs": p.LastDuration})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reloadOk": true, "profile": p, "warnings": warnings, "durationMs": p.LastDuration,
		"message": fmt.Sprintf("更新成功，共 %d 个节点", p.NodeCount)})
}

func (s *Server) handleProfileYAML(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := s.store.GetProfile(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "配置不存在"})
		return
	}
	if r.URL.Query().Get("file") == "1" {
		data, revision, err := generator.EditableFile(&p)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"yaml": string(data), "revision": revision})
		return
	}
	if r.URL.Query().Get("rules") == "1" {
		view, err := generator.ProfileRules(&p)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, view)
		return
	}
	preview := s.store.GetSettings()
	preview.ProxyAuthManaged = true
	preview.ProxyAuthEnabled = false
	preview.ProxyPassword = ""
	yml, err := generator.GenerateConfig(&p, preview, s.mihomo.ControllerAddr())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"yaml": string(yml)})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	next := s.store.Snapshot()
	view := struct {
		store.Settings
		Legacy   bool   `json:"legacyProxyAuth"`
		Password string `json:"proxyPassword,omitempty"`
	}{Settings: next.Settings, Legacy: legacyAuth(next)}
	// Only older single-account editors request this compatibility field.
	if next.Settings.ProxyRevision == 0 && r.URL.Query().Get("proxyDetails") == "1" {
		if next.Settings.ProxyAuthEnabled {
			view.Password = next.Settings.ProxyPassword
		}
	}
	writeJSON(w, 200, view)
}

func validProxyHost(host string) bool {
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Is4() && addr.IsPrivate()
}

// Compatibility endpoint for v1.7.1 clients before multi-user setup.
func (s *Server) handleProxyHost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP         *string `json:"proxyHostIP"`
		Initialize bool    `json:"initialize"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.IP == nil {
		writeJSON(w, 400, map[string]string{"error": "请提供宿主机 IP"})
		return
	}
	host := strings.TrimSpace(*req.IP)
	if (host != "" || req.Initialize) && !validProxyHost(host) {
		writeJSON(w, 400, map[string]string{"error": "请填写宿主机的局域网 IPv4 地址"})
		return
	}
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	next := s.store.Snapshot()
	if next.Settings.ProxyRevision > 0 {
		writeJSON(w, 409, map[string]string{"error": "请在代理用户页修改地址"})
		return
	}
	current := next.Settings.ProxyHostIP
	if host != current && (!req.Initialize || current == "") {
		next.Settings.ProxyHostIP = host
		if err := s.store.Commit(next); err != nil {
			writeJSON(w, 500, map[string]string{"error": "宿主机 IP 保存失败"})
			return
		}
	}
	writeJSON(w, 200, map[string]string{"proxyHostIP": next.Settings.ProxyHostIP})
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var incoming struct {
		store.Settings
		HostIP   *string `json:"proxyHostIP"`
		Enabled  *bool   `json:"proxyAuthEnabled"`
		Password string  `json:"proxyPassword"`
		Takeover bool    `json:"takeOverProxyAuth"`
	}
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "设置参数格式错误"})
		return
	}
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	next := s.store.Snapshot()
	cur := &next.Settings
	cur.DirectUpdates = incoming.DirectUpdates
	cur.AutoGeo = incoming.AutoGeo
	if incoming.GeoDays != 0 || incoming.GeoTime != "" {
		if _, err := time.Parse("15:04", incoming.GeoTime); err != nil || len(incoming.GeoTime) != 5 || incoming.GeoDays < 1 || incoming.GeoDays > 30 {
			writeJSON(w, 400, map[string]string{"error": "请设置有效的更新时间和 1 至 30 天的周期"})
			return
		}
		cur.GeoDays, cur.GeoTime = incoming.GeoDays, incoming.GeoTime
	}
	if r.Method == http.MethodPatch {
		if err := s.store.Commit(next); err != nil {
			writeJSON(w, 500, map[string]string{"error": "更新设置保存失败"})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if incoming.MixedPort < 1 || incoming.MixedPort > 65535 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "混合端口必须为 1 至 65535 之间的整数"})
		return
	}
	if cur.ProxyRevision > 0 && (incoming.Enabled != nil || incoming.HostIP != nil && *incoming.HostIP != cur.ProxyHostIP) {
		writeJSON(w, 409, map[string]string{"error": "请在代理用户页管理认证和地址"})
		return
	}
	if incoming.HostIP != nil {
		host := strings.TrimSpace(*incoming.HostIP)
		if host != "" && !validProxyHost(host) {
			writeJSON(w, 400, map[string]string{"error": "请填写宿主机的局域网 IPv4 地址"})
			return
		}
		cur.ProxyHostIP = host
	}
	if incoming.Enabled != nil && (*incoming.Enabled || cur.ProxyAuthEnabled) {
		if !cur.ProxyAuthManaged && legacyAuth(next) && !incoming.Takeover {
			writeJSON(w, 409, map[string]string{"error": "当前配置已包含代理认证，请确认由面板接管"})
			return
		}
		if err := cur.SetProxyAuth(*incoming.Enabled, incoming.ProxyUsername, incoming.Password); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	cur.MixedPort = incoming.MixedPort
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
	if err := s.publish(r.Context(), next, nil); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": next.Settings, "reloadOk": true})
}

func (s *Server) fetchOne(ctx context.Context, p *store.Profile, title *string) (*parser.ParseResult, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		p.LastStatus = "error"
		p.LastError = "订阅链接格式无效"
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
		s.useProxy(transport, proxyAddress(s.store.GetSettings()))
	} else if p.UseSystemProxy {
		transport.Proxy = http.ProxyFromEnvironment
	}

	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		p.LastStatus = "error"
		p.LastError = "拉取订阅失败，请检查网络、证书或超时设置"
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

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxImportBytes+1))
	if len(bodyBytes) > maxImportBytes {
		return nil, fmt.Errorf("订阅超过 16 MiB")
	}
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
	p.UserInfo = parseSubscriptionUserInfo(resp.Header.Get("Subscription-Userinfo"))
	if title != nil {
		*title = subscriptionTitle(resp.Header)
	}
	return parsed, nil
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
