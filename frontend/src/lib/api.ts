export interface SubscriptionInfo {
  upload: number
  download: number
  total: number
  expire: number
}

export type ProfileTemplate = 'acl4ssr' | 'regional-auto'

export interface Profile {
  id: string
  name: string
  description?: string
  type: 'remote' | 'local'
  url?: string
  useTemplate: boolean
  template?: ProfileTemplate
  prefix?: string
  userAgent?: string
  httpTimeout?: number
  updateInterval: number
  useSystemProxy?: boolean
  useCoreProxy?: boolean
  allowInsecure?: boolean
  autoUpdate?: boolean
  fixedOnly?: boolean
  rawContent?: string
  sourceFormat?: string
  nodeCount: number
  userInfo?: SubscriptionInfo
  sourceUsage?: (SubscriptionInfo & { name: string })[]
  lastUpdated?: string
  lastStatus: 'idle' | 'success' | 'error'
  lastError?: string
  lastDurationMs?: number
  createdAt: string
}

export interface Settings {
  mixedPort: number
  allowLan: boolean
  ipv6: boolean
  mode: 'rule' | 'global' | 'direct'
  logLevel: string
  tunEnable: boolean
  tunStack: 'system' | 'gvisor' | 'mixed'
  unifiedDelay: boolean
  tcpConcurrent: boolean
  fakeIp: boolean
  controllerSecret: string
}

export interface SystemStatus {
  appVersion?: string
  mihomo: {
    running: boolean
    version: string
    binaryPath: string
    configPath: string
    lastError?: string
  }
  settings: Settings
  activeProfileId: string
  activeProfile: string
  profileCount: number
}

export interface PreviewResult {
  ok: boolean
  format?: string
  nodeCount?: number
  nodes?: Array<{ name: string; type: string; server: string; port: number | string }>
  warnings?: string[]
  error?: string
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
    ...init,
  })
  const text = await res.text()
  const data = text ? JSON.parse(text) : {}
  if (!res.ok) {
    throw new Error(data.error || data.message || `请求失败 (HTTP ${res.status})`)
  }
  return data as T
}

export const api = {
  // Auth
  authStatus: () => request<{ authRequired: boolean; authenticated: boolean }>('/api/auth/status'),
  login: (password: string) => request<{ ok: boolean }>('/api/auth/login', { method: 'POST', body: JSON.stringify({ password }) }),
  logout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),

  // System
  systemStatus: () => request<SystemStatus>('/api/system/status'),
  reloadCore: () => request<{ ok: boolean; message?: string; error?: string; durationMs: number }>('/api/system/reload', { method: 'POST' }),
  restartCore: () => request<{ ok: boolean; message?: string; error?: string }>('/api/system/restart', { method: 'POST' }),
  updateGeo: () => request<{ ok: boolean; message?: string; warning?: string; error?: string; durationMs: number }>('/api/system/geo-update', { method: 'POST' }),

  // Profiles
  listProfiles: () => request<{ activeProfileId: string; profiles: Profile[] }>('/api/profiles'),
  previewContent: (content: string, options: Partial<Profile>) =>
    request<PreviewResult>('/api/profiles/preview', { method: 'POST', body: JSON.stringify({ content, ...options }) }),
  createProfile: (payload: {
    name: string
    description?: string
    type: 'remote' | 'local'
    url?: string
    rawContent?: string
    useTemplate: boolean
    template?: ProfileTemplate
    prefix?: string
    userAgent?: string
    httpTimeout?: number
    updateInterval?: number
    useSystemProxy?: boolean
    useCoreProxy?: boolean
    allowInsecure?: boolean
    autoUpdate?: boolean
    activate?: boolean
  }) =>
    request<{ profile: Profile; activated: boolean; reloadOk: boolean; reloadError?: string; warnings?: string[] }>(
      '/api/profiles',
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  updateProfile: (id: string, payload: Partial<Profile>) =>
    request<{ profile: Profile; reloadOk: boolean; reloadError?: string }>(`/api/profiles/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteProfile: (id: string) => request<{ ok: boolean }>(`/api/profiles/${id}`, { method: 'DELETE' }),
  activateProfile: (id: string) =>
    request<{ profile: Profile; reloadOk: boolean; reloadError?: string; durationMs: number }>(
      `/api/profiles/${id}/activate`,
      { method: 'POST' }
    ),
  refreshProfile: (id: string) =>
    request<{
      ok: boolean
      profile: Profile
      message?: string
      error?: string
      warnings?: string[]
      durationMs: number
      reloadOk?: boolean
      reloadError?: string
    }>(`/api/profiles/${id}/update`, { method: 'POST' }),
  getProfileYaml: (id: string) => request<{ yaml: string }>(`/api/profiles/${id}/yaml`),

  // Settings
  getSettings: () => request<Settings>('/api/settings'),
  updateSettings: (settings: Settings) =>
    request<{ settings: Settings; reloadOk: boolean; reloadError?: string }>('/api/settings', {
      method: 'PUT',
      body: JSON.stringify(settings),
    }),

  // Mihomo native REST API (via reverse proxy)
  getProxies: () => request<{ proxies: Record<string, any> }>('/api/mihomo/proxies'),
  selectProxy: (group: string, name: string) =>
    request<void>(`/api/mihomo/proxies/${encodeURIComponent(group)}`, {
      method: 'PUT',
      body: JSON.stringify({ name }),
    }),
  testProxyDelay: (name: string, url = 'https://www.gstatic.com/generate_204', timeout = 5000) =>
    request<{ delay: number }>(
      `/api/mihomo/proxies/${encodeURIComponent(name)}/delay?url=${encodeURIComponent(url)}&timeout=${timeout}`
    ),
  testGroupDelay: (group: string, url = 'https://www.gstatic.com/generate_204', timeout = 5000) =>
    request<Record<string, number>>(
      `/api/mihomo/group/${encodeURIComponent(group)}/delay?url=${encodeURIComponent(url)}&timeout=${timeout}`
    ),
  patchMihomoConfig: (patch: Record<string, any>) =>
    request<void>('/api/mihomo/configs', { method: 'PATCH', body: JSON.stringify(patch) }),
  getRules: () => request<{ rules: Array<{ type: string; payload: string; proxy: string }> }>('/api/mihomo/rules'),
  closeConnection: (id: string) => request<void>(`/api/mihomo/connections/${id}`, { method: 'DELETE' }),
  closeAllConnections: () => request<void>('/api/mihomo/connections', { method: 'DELETE' }),
}

export function wsUrl(path: string): string {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${proto}//${location.host}${path}`
}
