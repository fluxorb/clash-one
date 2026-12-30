// 在内存中运行视图的 setup 逻辑，使用模拟接口，不启动面板或内核。
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { parse } from 'vue/compiler-sfc'
import { computed, ref, shallowRef, watch, reactive, nextTick } from 'vue'
import ts from 'typescript'

const read = name => readFileSync(new URL('../src/' + name, import.meta.url), 'utf8')
const transpile = source => ts.transpileModule(source, { compilerOptions: {
  target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS,
} }).outputText
const monitor = {}
new Function('exports', transpile(read('lib/monitor.ts')))(monitor)
const api = {}
const logs = shallowRef([])
const snapshot = shallowRef({ active: [], closed: [] })
const imports = {
  vue: { defineAsyncComponent() {}, onBeforeUnmount() {}, computed, ref, shallowRef, watch, reactive, onMounted() {}, onUnmounted() {} },
  '@/lib/live': { logs, snapshot },
  '@/lib/api': { api },
  '@/lib/monitor': monitor,
  '@/lib/toast': { toast: { error(message) { throw Error(message) }, success() {} } },
}
function setup(name, bindings) {
  const source = parse(read('views/' + name + 'View.vue')).descriptor.scriptSetup.content
  const run = new Function('require', 'exports', 'defineProps', 'defineEmits', 'localStorage',
    transpile(source) + '\nreturn { ' + bindings + ' }')
  return run(key => imports[key] || {}, {}, () => ({}), () => () => {}, { getItem: () => null })
}

// Fail before a socket exists, then reconnect and stop without leaving timers.
{
  const live = {}
  let attempts = 0, pending, socket
  class MockSocket {
    constructor() {
      if (++attempts === 1) throw Error('unavailable')
      socket = this
    }
    close() { this.closed = true }
  }
  const timers = {
    setTimeout(fn, ms) { assert.equal(ms, 4000); pending = fn; return 1 },
    clearTimeout() { pending = undefined },
  }
  const deps = { vue: imports.vue, './monitor': monitor, './api': { wsUrl: path => path } }
  new Function('require', 'exports', 'window', 'WebSocket', transpile(read('lib/live.ts')))(
    key => deps[key], live, timers, MockSocket)
  const status = ref('')
  const stop = live.stream('traffic', status, () => {}, undefined, 4000)
  assert.equal(status.value, '正在重连')
  pending()
  socket.onopen()
  assert.equal(status.value, '实时')
  stop()
  assert.equal(socket.closed, true)
  assert.equal(socket.onclose, null)
  attempts = 0
  const cancel = live.stream('traffic', status, () => {}, undefined, 4000)
  assert.ok(pending)
  cancel()
  assert.equal(pending, undefined)
}

const log = setup('Logs', 'filteredLogs, level, search')
const conn = setup('Connections', 'filtered, level, closed, network, search')
logs.value = monitor.levels.slice(1).map(type => ({ type, payload: 'example.org' }))
snapshot.value = {
  active: [...logs.value.map(l => ({ levels: [l.type], metadata: { network: 'tcp' } })), { metadata: { network: 'udp' } }],
  closed: [{ levels: ['warn'], metadata: { network: 'udp', host: 'example.org' } }],
}
assert.equal(conn.filtered.value.length, 5)
assert.equal(log.filteredLogs.value.length, 4)
for (const level of monitor.levels.slice(1)) {
  conn.level.value = log.level.value = level
  assert.equal(conn.filtered.value.length, 1)
  assert.deepEqual(conn.filtered.value[0].levels, [level])
  assert.deepEqual(log.filteredLogs.value.map(l => l.type), [level])
}
conn.closed.value = true
assert.equal(conn.filtered.value.length, 0)
conn.level.value = 'warn'
conn.network.value = 'udp'
conn.search.value = 'example'
assert.equal(conn.filtered.value.length, 1)

api.systemStatus = async () => ({ activeProfileId: 'a', activeProfile: '测试配置', mihomo: { running: true } })
api.runtimeMode = async () => 'Rule'
api.getRules = async () => ({ rules: Array.from({ length: 350 }, (_, i) =>
  ({ type: 'Domain', payload: 'host-' + i, proxy: 'DIRECT' })) })
const rules = setup('Rules', 'loadRules, visible, page, pages, search, profile')
await rules.loadRules()
assert.equal(rules.profile.value, '测试配置')
assert.equal(rules.pages.value, 4)
rules.page.value = 4
assert.equal(rules.visible.value[0].index, 301)
rules.search.value = 'host-349'
await nextTick()
assert.equal(rules.page.value, 1)
assert.equal(rules.visible.value[0].index, 350)

const proxy = setup('Proxies', 'proxiesMap, testGroup, getDelay, target')
const requests = []
api.testProxyDelay = async (name, url) => {
  requests.push([name, url])
  return { delay: 15 }
}
proxy.proxiesMap.value = {
  group: { all: ['DIRECT', 'node', 'directGroup'] },
  DIRECT: { type: 'Direct', history: [{ delay: 0 }] },
  directGroup: { now: 'DIRECT' }, node: { type: 'Other' },
}
assert.equal(proxy.getDelay('DIRECT'), null)
await proxy.testGroup('group')
assert.deepEqual(requests, [
  ['DIRECT', 'https://www.baidu.com/'],
  ['node', 'https://www.gstatic.com/generate_204'],
  ['directGroup', 'https://www.baidu.com/'],
])
assert.equal(proxy.getDelay('DIRECT'), 15)
proxy.proxiesMap.value.directGroup.now = 'node'
assert.equal(proxy.getDelay('directGroup'), null)
console.log('日志与连接视图筛选、规则分页与混合分组测速测试通过')

const profiles = setup('Profiles', 'form, openCreate, openEdit, handleSubmit, menuActions, contextMenu, activeId')
let saved
api.createProfile = async payload => {
  saved = JSON.parse(JSON.stringify(payload))
  return { profile: { name: saved.name, nodeCount: 1 } }
}
api.updateProfile = async (id, payload) => {
  saved = JSON.parse(JSON.stringify(payload))
  return { reloadOk: true }
}
api.listProfiles = async () => ({ profiles: [] })
profiles.openCreate('remote')
Object.assign(profiles.form, { name: 'test', url: 'https://example.org/list' })
await profiles.handleSubmit()
assert.equal(saved.updateInterval, 1440)
assert.equal(saved.autoUpdate, true)
assert.equal(saved.activate, true)
assert.equal('rawContent' in saved, false)
const existing = { id: 'one', type: 'local', name: 'saved', useTemplate: false, updateInterval: 0 }
profiles.openEdit(existing)
await profiles.handleSubmit()
assert.equal(saved.useTemplate, false)
assert.equal('rawContent' in saved, false)
assert.equal('url' in saved, false)
assert.equal('activate' in saved, false)
profiles.contextMenu.profile = existing
profiles.activeId.value = existing.id
assert.deepEqual(profiles.menuActions.value.map(a => a.label), ['编辑配置','编辑文件','编辑规则','查看最终 YAML'])
profiles.openCreate('local')
assert.equal(profiles.form.updateInterval, 0)
assert.equal(profiles.form.name, '')
assert.equal(profiles.form.useTemplate, true)
console.log('订阅表单、编辑字段与右键菜单测试通过')

{
  const script = parse(read('components/ProxyAuth.vue')).descriptor.scriptSetup.content
  const run = new Function('require', 'exports', 'defineProps', 'defineExpose', 'window',
    transpile(script) + '\nreturn { toggle, password, username, changes, generate, dirty }')
  const proxy = saved => run(key => imports[key] || {}, {}, () => ({ saved }), () => {}, { confirm: () => true })
  let calls = 0
  api.newProxyPassword = async () => ({ password: 'Example00' + ++calls })
  const draft = proxy({})
  draft.toggle(true)
  await nextTick()
  assert.equal(draft.username.value, 'clash')
  assert.equal(draft.changes().proxyPassword.length, 10)
  await draft.generate()
  assert.equal(draft.password.value, 'Example002')
  draft.password.value = 'short'
  assert.equal(draft.changes(), null)
  draft.password.value = 'Custom!123'
  draft.username.value = 'nas'
  assert.equal(draft.changes().proxyPassword, 'Custom!123')
  const saved = proxy({ proxyAuthEnabled: true, proxyUsername: 'nas', proxyPasswordSet: true, proxyPassword: 'Custom!123' })
  assert.equal(saved.password.value, 'Custom!123')
  assert.equal(saved.dirty.value, false)
  assert.deepEqual(saved.changes(), {})
  saved.username.value = 'media'
  assert.equal(saved.changes().proxyPassword, undefined)
  saved.toggle(false)
  assert.deepEqual(saved.changes(), { proxyAuthEnabled: false })
  saved.toggle(true)
  assert.equal(calls, 2)
  console.log('代理认证预填、手动生成、自定义、保存后回显和关闭测试通过')
}

{
  const env = {}
  new Function('exports', transpile(read('lib/proxyEnv.ts')))(env)
  imports['@/lib/proxyEnv'] = env
  const browser = { location: { hostname: '' } }
  const app = new Function('require', 'exports', 'window',
    transpile(parse(read('App.vue')).descriptor.scriptSetup.content) + '\nreturn { loadStatus, status }')(
      key => imports[key] || {}, {}, browser)
  let savedIP = ''
  const writes = []
  api.systemStatus = async () => ({ settings: { proxyHostIP: savedIP } })
  api.saveProxyHost = async (ip, initialize) => {
    writes.push([ip, initialize])
    savedIP = ip
    return { proxyHostIP: ip }
  }
  const ips = ['192.168.10.100', '172.19.0.2']
  for (const host of ['auth.localhost', '127.0.0.1', 'nas.example.org', '1.1.1.1', '172.32.0.1', '10.256.1.2', '192.168.0.1:80', '']) {
    browser.location.hostname = host
    await app.loadStatus(true)
    assert.equal(writes.length, 0)
    assert.equal(env.proxyEnvironment(host, { allowLan: true, mixedPort: 7890 }), null)
  }
  for (const ip of [...ips, '10.23.45.67', '172.16.0.1', '172.31.255.254']) {
    browser.location.hostname = ip
    assert.equal(env.isLanIPv4(ip), true)
    await app.loadStatus(true)
    assert.equal(app.status.value.settings.proxyHostIP, ips[0])
  }
  assert.deepEqual(writes, [[ips[0], true]])
  api.getSettingsEditor = async () => ({ mixedPort: 7890, proxyHostIP: savedIP, allowLan: true })
  const settings = setup('Settings', 'hostIp, load, save, proxyAuth, proxyEnv')
  await settings.load()
  settings.proxyAuth.value = { dirty: false, changes: () => ({}) }
  settings.hostIp.value = ips[1]
  await settings.save()
  assert.deepEqual(writes[1], [ips[1], undefined])
  assert.ok(settings.proxyEnv.value.HTTP_PROXY.includes(ips[1]))
  const opts = { allowLan: true, mixedPort: 7890, proxyAuthEnabled: true, proxyUsername: 'nas', proxyPassword: 'demo@#:/%123' }
  const url = 'http://nas:demo%40%23%3A%2F%25123@192.168.10.100:7890'
  assert.deepEqual(env.proxyEnvironment(ips[0], opts), {
    HTTP_PROXY: url, HTTPS_PROXY: url,
    NO_PROXY: 'localhost,127.0.0.1,::1,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12',
  })
  assert.equal(env.proxyEnvironment(ips[0], { ...opts, proxyPassword: '' }), null)
  assert.equal(env.proxyEnvironment(ips[0], { ...opts, allowLan: false }), null)
  assert.equal(env.proxyEnvironment(ips[1], { ...opts, proxyAuthEnabled: false }).HTTPS_PROXY, 'http://172.19.0.2:7890')
  console.log('宿主机地址首次自动保存、单独修改、跨域名保留、端口、凭据编码和免认证模板测试通过')
}

// LAN HTTP has no Clipboard API. Copy synchronously and clean up even on failure.
{
  const clipboard = {}, navigator = {}
  let selected, removed = 0, allowed = true
  const area = { style: {}, focus() {}, select() { selected = this.value }, remove() { removed++ } }
  const document = {
    createElement: () => area, body: { append() {} },
    execCommand(action) { assert.equal(action, 'copy'); return allowed },
  }
  new Function('exports', 'navigator', 'document', 'HTMLElement', transpile(read('lib/clipboard.ts')))(
    clipboard, navigator, document, class {})
  const pending = clipboard.copyText('HTTP_PROXY')
  assert.equal(selected, 'HTTP_PROXY')
  await pending
  navigator.clipboard = { async writeText() { throw Error('denied') } }
  await clipboard.copyText('HTTPS_PROXY')
  assert.equal(selected, 'HTTPS_PROXY')
  allowed = false
  await assert.rejects(clipboard.copyText('NO_PROXY'), /Copy failed/)
  assert.equal(removed, 3)
  navigator.clipboard.writeText = async text => { selected = text }
  await clipboard.copyText('modern')
  assert.equal(selected, 'modern')
  assert.equal(removed, 3)
}
