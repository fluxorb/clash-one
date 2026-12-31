import type { ProxyUser, Settings } from './api'

export function isLanIPv4(host: string) {
  const parts = host.split('.')
  if (parts.length !== 4 || !parts.every(p => /^(0|[1-9][0-9]{0,2})$/.test(p) && Number(p) <= 255)) return false
  const [a, b] = parts.map(Number)
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168)
}

// A LAN address belongs to this browser visit. Never persist it as a manual override.
export function proxyHost(ip: string | undefined, confirmed: boolean | undefined, hostname: string) {
  if (confirmed) return ip && isLanIPv4(ip) ? ip : ''
  return isLanIPv4(hostname) ? hostname : ''
}

export function proxyParameters(host: string, port: number, user: ProxyUser) {
  if (!isLanIPv4(host) || !user.username || !user.password || !Number.isInteger(port) || port < 1 || port > 65535) return null
  const server = host + ':' + port
  const auth = encodeURIComponent(user.username) + ':' + encodeURIComponent(user.password) + '@' + server
  const http = 'http://' + auth
  return {
    基础连接参数: { 代理服务器: 'http://' + server, 服务器IP: host, 端口: String(port), 用户名: user.username, 密码: user.password },
    完整代理地址: { HTTP: http, SOCKS5: 'socks5://' + auth },
    'Docker 容器环境变量': dockerVariables(http),
  }
}

function dockerVariables(http: string) {
  return {
    HTTP_PROXY: http,
    HTTPS_PROXY: http,
    NO_PROXY: 'localhost,127.0.0.1,::1,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12',
  }
}

export function guestVariables(settings: Settings, hostname: string) {
  if (settings.proxyAuthEnabled || settings.legacyProxyAuth || !settings.allowLan) return null
  const host = proxyHost(settings.proxyHostIP, settings.proxyHostConfirmed, hostname)
  const port = settings.proxyHostPort || settings.mixedPort
  if (!host || !Number.isInteger(port) || port < 1 || port > 65535) return null
  return dockerVariables('http://' + host + ':' + port)
}
