import type { Settings } from './api'

export function isLanIPv4(host: string) {
  const parts = host.split('.')
  if (parts.length !== 4 || !parts.every(p => /^(0|[1-9][0-9]{0,2})$/.test(p) && Number(p) <= 255)) return false
  const [a, b] = parts.map(Number)
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168)
}

export function proxyEnvironment(host: string, settings?: Settings & { proxyPassword?: string }) {
  if (!isLanIPv4(host) || !settings?.allowLan || settings.legacyProxyAuth) return null
  const { proxyAuthEnabled, proxyUsername, proxyPassword, mixedPort } = settings
  let auth = ''
  if (proxyAuthEnabled) {
    if (!proxyUsername || !proxyPassword) return null
    auth = encodeURIComponent(proxyUsername) + ':' + encodeURIComponent(proxyPassword) + '@'
  }
  const url = 'http://' + auth + host + ':' + mixedPort
  return {
    HTTP_PROXY: url,
    HTTPS_PROXY: url,
    NO_PROXY: 'localhost,127.0.0.1,::1,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12',
  }
}
