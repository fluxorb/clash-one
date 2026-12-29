export interface Connection {
  id: string
  metadata: {
    network: string
    host?: string
    destinationIP?: string
    destinationPort?: string
    sourceIP?: string
    sourcePort?: string
    process?: string
    type?: string
  }
  chains: string[]
  rule: string
  rulePayload?: string
  download: number
  upload: number
}

export type Row = Connection & { downRate: number; upRate: number; closedAt?: number; levels?: string[] }
export interface Snapshot { active: Row[]; closed: Row[]; at: number }

export function nextSnapshot(prev: Snapshot, items: Connection[], at: number): Snapshot {
  const old = new Map(prev.active.map(c => [c.id, c]))
  const seconds = (at - prev.at) / 1000
  const ids = new Set<string>()
  const active = items.map(c => {
    ids.add(c.id)
    const last = old.get(c.id)
    old.delete(c.id)
    return {
      ...c,
      levels: last?.levels,
      downRate: last && seconds > 0 ? Math.max(0, c.download - last.download) / seconds : 0,
      upRate: last && seconds > 0 ? Math.max(0, c.upload - last.upload) / seconds : 0,
    }
  })
  const removed = Array.from(old.values(), c => ({ ...c, closedAt: at, downRate: 0, upRate: 0 }))
  const closed = [...removed, ...prev.closed.filter(c => !ids.has(c.id))].slice(0, 500)
  return { active, closed, at }
}

export function parseLog(data: { type?: string; payload?: string }) {
  if (typeof data.payload !== 'string' || !data.payload) return
  const type = data.type?.toLowerCase() || 'unknown'
  return {
    type: type === 'warning' ? 'warn' : type === 'err' ? 'error' : type,
    payload: data.payload,
    route: /\[(TCP|UDP)\]/i.test(data.payload),
  }
}

export function isDirect(name: string, map: Record<string, { type?: string; now?: string }>) {
  const seen = new Set<string>()
  while (name && !seen.has(name)) {
    seen.add(name)
    if (name === 'DIRECT' || map[name]?.type === 'Direct') return true
    name = map[name]?.now || ''
  }
  return false
}

export const levels = ['all', 'debug', 'info', 'warn', 'error']
export type LogLine = NonNullable<ReturnType<typeof parseLog>> & { id: number; at: number }

function endpoint(host: string, port: string) {
  return (host.includes(':') ? '[' + host + ']' : host).toLowerCase() + ':' + port
}

// Mihomo 的连接快照没有级别。只关联协议、源和目标端点均匹配的日志。
export function correlate(rows: Row[], lines: LogLine[]) {
  const index = new Map<string, Set<string>>()
  for (const line of lines) {
    const protocol = line.payload.match(/^\[(tcp|udp)\]/i)?.[1]
    if (!protocol) continue
    const pair = line.payload.match(/\s(\[[\da-f:%.]+\]:\d+|[\d.]+:\d+)(?:\(.*?\))?\s+-->\s+(\S+:\d+)(?:\s|$)/i)
    if (!pair) continue
    const key = [protocol, pair[1], pair[2]].join(' ').toLowerCase()
    if (!index.has(key)) index.set(key, new Set())
    index.get(key)!.add(line.type)
  }
  return rows.map(row => {
    const m = row.metadata
    if (!m.sourceIP || !m.sourcePort || !m.destinationPort) return row
    const key = m.network.toLowerCase() + ' ' + endpoint(m.sourceIP, m.sourcePort) + ' '
    const found = new Set(row.levels)
    for (const host of [m.host, m.destinationIP]) {
      if (host) index.get(key + endpoint(host, m.destinationPort))?.forEach(t => found.add(t))
    }
    return found.size === (row.levels?.length || 0) ? row : { ...row, levels: [...found] }
  })
}
