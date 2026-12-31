export interface SubscriptionInfo {
  upload: number
  download: number
  total: number
  expire: number
}

export type ProfileTemplate = 'acl4ssr' | 'regional-auto'

interface ProfileInput {
  name: string
  description?: string
  type: 'remote' | 'local'
  url?: string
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
  rawContent?: string
}

export interface Profile extends ProfileInput {

  fileOverrides?: string
  prependRules?: string[]
  appendRules?: string[]
  id: string
  updateInterval: number
  fixedOnly?: boolean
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
  proxyHostIP?: string
  proxyHostPort?: number
  proxyHostConfirmed?: boolean
  proxyAuthEnabled?: boolean
  proxyUsername?: string
  proxyPasswordSet?: boolean
  legacyProxyAuth?: boolean
  directUpdates: boolean
  autoGeo: boolean
  geoDays: number
  geoTime: string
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

export interface Maintenance {
  builtin: string
  downloaded: boolean
  canSwitch: boolean
  databases: { name: string; size: number; modified: number }[]
}

export type Sample = { at: number; up: number; down: number; tcp: number; udp: number }
export type Snapshot = { now: number; points: Sample[]; memory: number; upload: number; download: number }
export type ExitIP = { checkedAt: number; ageMs?: number; ip: string; country: string; region: string; city: string; isp: string; asn: number; timezone: string }

export interface SystemStatus {
  exitRevision: number
  coreVersions?: string[] | null
  coreUpdate?: string
  panelUpdate?: string
  summary?: Pick<Profile, 'nodeCount' | 'sourceUsage' | 'userInfo' | 'lastUpdated' | 'createdAt'>
  arch: string
  appVersion?: string
  mihomo: {
    uptime: number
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
    if (res.status === 401 && !path.startsWith('/api/auth/')) window.dispatchEvent(new Event('session-expired'))
    throw new Error(data.error || data.message || `请求失败 (HTTP ${res.status})`)
  }
  return data as T
}

export interface Progress {
  stage: string
  file?: string
  index?: number
  count?: number
  bytes: number
  total: number
  speed: number
}

type Result = { ok: boolean; message: string; versions?: string[]; error?: string }

export async function readUpdates(response: Response, report: (p: Progress) => void): Promise<Result> {
  if (!response.ok || !response.body) {
    const error = await response.json().catch(() => ({}))
    throw new Error(error.error || '更新请求失败 ' + response.status)
  }
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
  let buffer = ''
  try {
    while (true) {
      const { done, value } = await reader.read()
      buffer += value || ''
      const lines = buffer.split('\n')
      buffer = done ? '' : lines.pop()!
      for (const line of lines) {
        if (!line.trim()) continue
        const event: Result | Progress = JSON.parse(line)
        if ('stage' in event) report(event)
        else if (event.ok) return event
        else throw new Error(event.error || '更新失败')
      }
      if (done) throw new Error('更新连接中断，请检查当前版本和运行状态')
    }
  } finally {
    reader.releaseLock()
  }
}

export interface TrafficSettings {
  enabled: boolean
  retentionDays: number
  bytes: number
  persistent: boolean
}

export interface TrafficRanking {
  enabled: boolean
  retentionDays: number
  rows: { name: string; up: number; down: number }[]
  page: number
  pages: number
  count: number
  total: number
  other: number
  since: number
}

export interface ProxyUser {
  id: string
  username: string
  enabled: boolean
  note: string
  password?: string
}
export interface ProxyDirectory {
  revision: number
  enabled: boolean
  legacy: boolean
  broken: boolean
  saved: number
  ip: string
  port: number
  mixedPort: number
  confirmed: boolean
  allowLan: boolean
  traffic: Pick<TrafficSettings, 'enabled' | 'retentionDays'>
  users: (ProxyUser & { active: number; today: number; recent: number })[]
}
export type UserChange = {
  action: 'enable' | 'disable' | 'address' | 'create' | 'edit' | 'toggle' | 'delete'
  ip?: string
  port?: number
  customPort?: boolean
  takeover?: boolean
  user?: Partial<ProxyUser>
}
export type CheckResult = { name: string; ok: boolean; message: string }

export const api = {
  proxyUsers: () => request<ProxyDirectory>('/api/proxy-users'),
  proxyUser: (id: string) => request<ProxyUser>('/api/proxy-users?' + new URLSearchParams({ id })),
  changeUsers: (revision: number, change: UserChange) => request<{ ok: boolean; firstActivation: boolean }>('/api/proxy-users', {
    method: 'PATCH', body: JSON.stringify({ revision, ...change }),
  }),
  selfCheck: (id: string) => request<CheckResult[]>('/api/system/self-check', {
    method: 'POST', body: JSON.stringify({ id }),
  }),
  trafficSettings: () => request<TrafficSettings>('/api/settings/traffic'),
  saveTraffic: (enabled: boolean, retentionDays: number) =>
    request<TrafficSettings>('/api/settings/traffic', { method: 'PATCH', body: JSON.stringify({ enabled, retentionDays }) }),
  clearTraffic: () => request<TrafficSettings>('/api/settings/traffic?confirm=clear', { method: 'DELETE' }),
  trafficDetail: (by: string, detail: string, period: string, order: string, search: string, page: number) =>
    request<Pick<TrafficRanking, 'rows' | 'page' | 'pages' | 'count'> & { up: number; down: number; linked: number }>(
      '/api/system/ranking?' + new URLSearchParams({ by, detail, period, order, search, page: String(page) })),
  // Auth
  authStatus: () => request<{ authRequired: boolean; authenticated: boolean; setup: boolean; username?: string }>('/api/auth/status'),
  authenticate: (setup: boolean, payload: { username: string; password: string; remember: boolean }) =>
    request<{ ok: boolean }>(setup ? '/api/auth/setup' : '/api/auth/login', { method: 'POST', body: JSON.stringify(payload) }),
  account: (payload: { current: string; username: string; password: string }) =>
    request<{ ok: boolean }>('/api/auth/account', { method: 'POST', body: JSON.stringify(payload) }),
  revoke: (current: string) => request<{ ok: boolean }>('/api/auth/revoke', { method: 'POST', body: JSON.stringify({ current }) }),
  logout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),

  // System
  history: (since: number) => request<Snapshot>('/api/system/history?since=' + since),
  probe: (name: string) => request<{ ms: number; status: number }>('/api/system/probe/' + encodeURIComponent(name), { method: 'POST' }),
  exitIP: (auto = false) => request<ExitIP>('/api/system/probe/ip' + (auto ? '?auto=1' : ''), { method: 'POST' }),
  dns: (name: string, type: string) => request<{ Answer?: { data: string; type: number }[]; Status?: number }>(
    '/api/mihomo/dns/query?' + new URLSearchParams({ name, type }), { signal: AbortSignal.timeout(10000) }),
  systemStatus: () => request<SystemStatus>('/api/system/status'),
  reloadCore: () => request<{ ok: boolean; message?: string; error?: string; durationMs: number }>('/api/system/reload', { method: 'POST' }),
  restartCore: () => request<{ ok: boolean; message?: string; error?: string }>('/api/system/restart', { method: 'POST' }),
  maintenance: () => request<Maintenance>('/api/system/maintenance'),
  maintain: (action: 'core-versions' | 'core-update' | 'geo-update', options: {
    direct: boolean; name?: string; version?: string; restore?: boolean
  }, report: (p: Progress) => void) => fetch(`/api/system/${action}`, {
    method: 'POST', credentials: 'include', body: JSON.stringify(options),
    headers: { 'Content-Type': 'application/json', Accept: 'application/x-ndjson' },
  }).then(response => readUpdates(response, report)),

  // Profiles
  listProfiles: () => request<{ activeProfileId: string; profiles: Profile[] }>('/api/profiles'),
  previewContent: (content: string, options: Partial<Profile>) =>
    request<PreviewResult>('/api/profiles/preview', { method: 'POST', body: JSON.stringify({ content, ...options }) }),
  createProfile: (payload: ProfileInput & { activate?: boolean }) =>
    request<{ profile: Profile; activated: boolean; reloadOk: boolean; reloadError?: string; warnings?: string[] }>(
      '/api/profiles',
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  updateProfile: (id: string, payload: Partial<Profile> & { ruleRevision?: string; editedFile?: string; fileRevision?: string }) =>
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
  getProfileFile: (id: string) => request<{ yaml: string; revision: string }>(`/api/profiles/${id}/yaml?file=1`),
  getProfileRules: (id: string) => request<{ revision: string; prependRules: string[]; appendRules: string[]; rules: string[]; targets: string[]; groups: string[]; nodes: string[]; source: string }>(`/api/profiles/${id}/yaml?rules=1`),
  getProfileYaml: (id: string) => request<{ yaml: string }>(`/api/profiles/${id}/yaml`),

  // Settings
  saveUpdates: (prefs: Pick<Settings, 'directUpdates' | 'autoGeo' | 'geoDays' | 'geoTime'>) =>
    request<{ ok: boolean }>('/api/settings/updates', { method: 'PATCH', body: JSON.stringify(prefs) }),
  getSettings: () => request<Settings>('/api/settings'),
  newProxyPassword: () => request<{ password: string }>('/api/settings/proxy-password', { method: 'POST' }),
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
  runtimeMode: async () => (await request<{ mode: string }>('/api/mihomo/configs')).mode,
  getRules: () => request<{ rules: Array<{ type: string; payload: string; proxy: string }> }>('/api/mihomo/rules'),
  closeConnection: (id: string) => request<void>(`/api/mihomo/connections/${id}`, { method: 'DELETE' }),
  closeAllConnections: () => request<void>('/api/mihomo/connections', { method: 'DELETE' }),
}

export function wsUrl(path: string): string {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${proto}//${location.host}${path}`
}
