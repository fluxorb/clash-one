import { ref, shallowRef } from 'vue'
import { wsUrl } from './api'
import { correlate, nextSnapshot, parseLog, type Connection, type LogLine, type Snapshot } from './monitor'

const empty = (): Snapshot => ({ active: [], closed: [], at: 0 })
export const snapshot = shallowRef(empty())
export const logs = shallowRef<LogLine[]>([])
export const downloadTotal = ref(0)
export const uploadTotal = ref(0)
export const logStatus = ref('连接中')
export const connectionStatus = ref('连接中')

export function stream(path: string, status: typeof logStatus, receive: (data: any) => void, reset?: () => void, retryMs = 3000) {
  let socket: WebSocket
  let timer: number | undefined
  let stopped = false
  function retry() {
    if (stopped) return
    status.value = '正在重连'
    reset?.()
    timer = window.setTimeout(connect, retryMs)
  }
  function connect() {
    try { socket = new WebSocket(wsUrl('/api/mihomo/' + path)) }
    catch { return retry() }
    socket.onopen = () => { status.value = '实时' }
    socket.onmessage = e => {
      if (stopped) return
      let data
      try { data = JSON.parse(e.data) } catch { return }
      if (data) receive(data)
    }
    socket.onclose = retry
  }
  connect()
  return () => {
    stopped = true
    window.clearTimeout(timer)
    if (socket) {
      socket.onclose = socket.onopen = null
      socket.close()
    }
    status.value = '连接中'
  }
}

let stopLogs: (() => void) | undefined
let stopConnections: (() => void) | undefined
let serial = 0
let pending: LogLine[] = []
let flush: number | undefined
let recent: LogLine[] = []

export function clearLogs() {
  window.clearTimeout(flush)
  flush = undefined
  pending = []
  logs.value = []
}

// 首次打开页面才订阅，切页保留有限的会话历史，退出立即释放。
export function startLogs() {
  stopLogs ??= stream('logs?level=debug', logStatus, data => {
    const entry = parseLog(data)
    if (!entry) return
    const line = { ...entry, id: ++serial, at: Date.now() }
    if (entry.route) {
      recent.push(line)
      if (recent.length > 1000) recent.splice(0, 200)
    }
    pending.push(line)
    if (pending.length > 1000) pending.splice(0, 200)
    flush ??= window.setTimeout(() => {
      logs.value = [...pending.reverse(), ...logs.value].slice(0, 1000)
      pending = []
      flush = undefined
    }, 200)
  })
}

export function clearClosed() {
  snapshot.value = { ...snapshot.value, closed: [] }
}

export function startConnections() {
  startLogs()
  stopConnections ??= stream('connections', connectionStatus, data => {
    if (data.connections !== null && (!Array.isArray(data.connections) ||
        data.connections.some((c: Partial<Connection>) => !c?.id || !c.metadata?.network))) return
    const now = Date.now()
    const prev = snapshot.value
    const next = nextSnapshot(prev, data.connections || [], now)
    const lines = recent.filter(l => l.at >= now - 3000)
    next.active = correlate(next.active, lines)
    // 处理日志比连接快照晚到一帧的情况。
    const removed = next.closed.filter(c => c.closedAt === now)
    if (removed.length) next.closed.splice(0, removed.length, ...correlate(removed, lines))
    recent = lines.filter(l => l.at > prev.at)
    snapshot.value = next
    downloadTotal.value = data.downloadTotal || 0
    uploadTotal.value = data.uploadTotal || 0
  }, () => {
    // 断线不能说明所有连接已关闭。
    snapshot.value = { ...empty(), closed: snapshot.value.closed }
    recent = []
  })
}

export function stopMonitoring() {
  stopConnections?.()
  stopLogs?.()
  stopConnections = stopLogs = undefined
  recent = []
  clearLogs()
  snapshot.value = empty()
  downloadTotal.value = uploadTotal.value = 0
}
