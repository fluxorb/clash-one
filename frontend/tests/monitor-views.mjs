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
  const env = {}
  new Function('exports', transpile(read('lib/proxyEnv.ts')))(env)
  imports['@/lib/proxyEnv'] = env
  const host = '192.168.10.100'
  const browser = { location: { hostname: host } }
  const writes = []
  const directory = { enabled: false, saved: 0, revision: 7, mixedPort: 7890, users: [] }
  api.proxyUsers = async () => directory
  const events = []
  api.changeUsers = async (revision, change) => {
    writes.push({ revision, ...change })
    return { ok: true, firstActivation: writes.length === 1 }
  }
  let count = 0
  api.newProxyPassword = async () => ({ password: 'Example00' + ++count })
  function component(path, props, fields, storage) {
    const script = parse(read(path + '.vue')).descriptor.scriptSetup.content
    const run = new Function('require', 'exports', 'defineProps', 'defineEmits', 'window', 'localStorage',
      transpile(script) + '\nreturn { ' + fields + ' }')
    return run(key => imports[key] || {}, {}, () => props, () => (...args) => events.push(args), browser, storage)
  }
  api.systemStatus = async () => ({ settings: { proxyAuthEnabled: false } })
  const app = component('App', {}, 'loadStatus, status, activeTab, authenticated')
  app.authenticated.value = true
  app.activeTab.value = 'users'
  await app.loadStatus()
  assert.equal(app.activeTab.value, 'settings')
  await app.loadStatus(true)
  assert.equal(app.status.value.settings.proxyHostIP, undefined)
  const welcome = component('App', {}, 'showTour, endTour, activeTab, tourStep')
  welcome.activeTab.value = 'settings'
  for (const [i, page] of ['overview', 'profiles', 'profiles', 'settings', 'overview'].entries()) {
    welcome.showTour(i + 1)
    assert.equal(welcome.activeTab.value, page)
  }
  welcome.showTour(4)
  welcome.endTour()
  assert.equal(welcome.activeTab.value, 'settings')
  assert.equal(welcome.tourStep.value, 0)
  welcome.showTour(1)
  welcome.endTour(true)
  assert.equal(welcome.activeTab.value, 'profiles')
  const prefsTheme = new Map()
  let mounted, onSystemChange
  const scheme = { matches: true, addEventListener(name, cb) { onSystemChange = cb } }
  const fakeDoc = { documentElement: { classList: { toggle() {} } }, querySelector: () => null }
  const mockTheme = new Function('require', 'exports', 'window', 'localStorage', 'document',
    transpile(parse(read('App.vue')).descriptor.scriptSetup.content) +
    '\nreturn { theme, dark, selectTheme, toggleDark }')
  function mountTheme() {
    const state = mockTheme(key => key === 'vue' ? { ...imports.vue, onMounted(cb) { mounted = cb } } : imports[key] || {},
      {}, { matchMedia: () => scheme, addEventListener() {} },
      { getItem: k => prefsTheme.get(k), setItem: (k, v) => prefsTheme.set(k, v) }, fakeDoc)
    mounted()
    return state
  }
  const themeApp = mountTheme()
  assert.equal(themeApp.dark.value, false)
  themeApp.selectTheme('system')
  assert.equal(themeApp.dark.value, true)
  scheme.matches = false
  onSystemChange()
  assert.equal(themeApp.dark.value, false)
  assert.equal(prefsTheme.get('mv_theme'), 'system')
  themeApp.toggleDark()
  assert.equal(mountTheme().dark.value, true)
  console.log('默认浅色、跟随系统、快捷切换、主题记忆和引导导航通过')
  const auth = component('components/ProxyAuth', { saved: {} }, 'toggle, directory, disable')
  assert.equal(auth.directory.value, undefined)
  await auth.toggle()
  assert.equal(auth.directory.value.revision, 7)
  const editor = (options = {}) => component('components/ProxyEditor', { action: 'enable', directory, ...options },
    'generate, save, draft, error, ip, port, account, address, customPort')
  const user = editor()
  assert.equal(user.ip.value, host)
  assert.equal(user.port.value, 7890)
  assert.equal(user.draft.username, 'clash')
  await user.generate()
  assert.equal(user.draft.password.length, 10)
  await user.generate()
  assert.equal(user.draft.password, 'Example002')
  user.draft.password = 'short'
  await user.save()
  assert.match(user.error.value, /密码/)
  user.draft.password = 'demo@#/%123'
  user.draft.username = 'nas'
  for (const invalid of ['auth.localhost','127.0.0.1','nas.example.org','1.1.1.1','172.32.0.1','10.256.1.2','192.168.0.1:80','']) {
    browser.location.hostname = invalid
    assert.equal(editor().ip.value, '')
    assert.equal(env.proxyParameters(invalid, 7890, user.draft), null)
  }
  for (const ip of ['172.19.0.2','10.23.45.67','172.16.0.1','172.31.255.254']) assert.ok(env.isLanIPv4(ip))
  assert.equal(user.address, false)
  user.ip.value = ''
  await user.save()
  assert.deepEqual(events.pop(), ['saved', true])
  assert.equal(writes[0].revision, 7)
  assert.equal(writes[0].action, 'enable')
  assert.equal('ip' in writes[0] || 'port' in writes[0], false)
  assert.equal(writes[0].user.password, user.draft.password)
  const config = env.proxyParameters(host, 17890, user.draft)
  const url = 'http://nas:demo%40%23%2F%25123@192.168.10.100:17890'
  assert.equal(config.基础连接参数.密码, user.draft.password)
  assert.equal(config.基础连接参数.代理服务器, 'http://192.168.10.100:17890')
  assert.equal(config.完整代理地址.SOCKS5, url.replace('http:', 'socks5:'))
  assert.deepEqual(config['Docker 容器环境变量'], {
    HTTP_PROXY: url, HTTPS_PROXY: url,
    NO_PROXY: 'localhost,127.0.0.1,::1,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12',
  })
  const guest = { mixedPort: 7890, allowLan: true, proxyAuthEnabled: false }
  const guestURL = 'http://' + host + ':7890'
  assert.deepEqual(env.guestVariables(guest, host), {
    HTTP_PROXY: guestURL, HTTPS_PROXY: guestURL,
    NO_PROXY: config['Docker 容器环境变量'].NO_PROXY,
  })
  for (const name of ['localhost', '127.0.0.1', 'nas.example.org', '']) assert.equal(env.guestVariables(guest, name), null)
  for (const option of [{ allowLan: false }, { legacyProxyAuth: true }, { proxyAuthEnabled: true }]) {
    assert.equal(env.guestVariables({ ...guest, ...option }, host), null)
  }
  const mapped = { ...guest, proxyHostIP: host, proxyHostConfirmed: true, proxyHostPort: 17890 }
  assert.equal(env.guestVariables(mapped, '10.0.0.1').HTTP_PROXY, 'http://' + host + ':17890')
  const saved = { ...directory, saved: 1, port: 17890, ip: host, confirmed: true, enabled: true, users: [{ id: 'first', enabled: true }] }
  // Exercise the shipped setup functions with fake users, including backtracking and normal use after onboarding.
  const list = component('views/ProxyUsersView', { guide: true }, 'directory, guideUser, guideStep, host')
  list.directory.value = { ...saved, confirmed: false, users: [{ id: 'disabled', enabled: false }, ...saved.users] }
  assert.equal(list.guideStep.value, 2)
  assert.equal(list.guideUser.value.id, 'first')
  assert.equal(list.host.value, '')
  browser.location.hostname = '10.0.0.9'
  list.directory.value = { ...list.directory.value, ip: '' }
  assert.equal(list.guideStep.value, 3)
  assert.equal(list.host.value, '10.0.0.9')
  const autoDetails = component('components/ProxyDetails', { user: user.draft, directory: list.directory.value }, 'sections')
  assert.equal(autoDetails.sections.value.基础连接参数.服务器IP, '10.0.0.9')
  assert.equal(autoDetails.sections.value['Docker 容器环境变量'].HTTP_PROXY, url.replace(host, '10.0.0.9'))
  assert.equal(list.directory.value.confirmed, false)
  assert.equal(writes.length, 1)
  list.directory.value.ip = host
  list.directory.value.confirmed = true
  assert.equal(list.host.value, host)
  assert.deepEqual(autoDetails.sections.value, config)
  for (const hostname of ['127.0.0.1', 'localhost', 'test.example', '8.8.8.8', '::1']) {
    assert.equal(env.proxyHost(host, false, hostname), '')
    assert.equal(env.proxyHost(host, true, hostname), host)
  }
  assert.equal(list.guideStep.value, 3)
  const detail = guide => component('components/ProxyDetails', { user: user.draft, directory: saved, guide },
    'step, tab, shown, move, select')
  const tour = detail(true)
  const clip = { copyText: async () => {} }
  imports['@/lib/clipboard'] = clip
  const fields = component('components/ProxyFields', { guided: true }, 'copy, copied, failed')
  await fields.copy('用户名', 'demo')
  assert.equal(fields.copied.value, '用户名')
  clip.copyText = async () => { throw Error('denied') }
  await fields.copy('密码', 'example')
  assert.equal(fields.copied.value, '')
  assert.ok(fields.failed.value)
  tour.select('流量统计')
  assert.equal(tour.tab.value, '连接配置')
  tour.move(-1)
  assert.deepEqual(events.pop(), ['close'])
  for (const [index, key] of Object.keys(config).entries()) {
    assert.equal(tour.step.value, index + 4)
    assert.deepEqual(tour.shown.value, { [key]: config[key] })
    tour.move(1)
  }
  assert.equal(tour.step.value, 'traffic')
  assert.deepEqual(Object.keys(tour.shown.value), ['Docker 容器环境变量'])
  assert.equal(tour.tab.value, '连接配置')
  tour.move(-1)
  assert.equal(tour.step.value, 6)
  tour.move(1)
  tour.select('流量统计')
  assert.equal(tour.step.value, 7)
  assert.equal(tour.tab.value, '流量统计')
  tour.move(-1)
  assert.equal(tour.tab.value, '连接配置')
  tour.select('流量统计')
  tour.move(1)
  assert.deepEqual(events.pop(), ['finish'])
  const regular = detail(false)
  assert.deepEqual(regular.shown.value, config)
  regular.select('流量统计')
  assert.equal(regular.tab.value, '流量统计')
  regular.select('连接配置')
  assert.equal(regular.tab.value, '连接配置')
  console.log('代理用户引导分步配置、切换流量、返回和普通模式测试通过')

  const data = shallowRef({ page: 2, up: 20, down: 80, linked: 90 })
  imports['@/lib/useTrafficPage'] = { useTrafficPage: () => ({ data }) }
  const traffic = storage => component('components/TrafficDetail', { id: 'demo', days: 7 },
    'view, selectView, share, order, search, period, data', storage)
  const prefs = new Map()
  const storage = { getItem: key => prefs.get(key), setItem: (key, value) => prefs.set(key, value) }
  const stats = traffic(storage)
  assert.equal(stats.view.value, 'chart')
  stats.period.value = 'week'
  stats.order.value = 'up'
  stats.search.value = 'example'
  stats.selectView('table')
  assert.equal(stats.view.value, 'table')
  assert.equal(traffic(storage).view.value, 'table')
  stats.selectView('chart')
  assert.equal(traffic(storage).view.value, 'chart')
  assert.deepEqual([stats.period.value, stats.order.value, stats.search.value, stats.data.value.page],
    ['week', 'up', 'example', 2])
  // 包含未关联流量，分母不随搜索和翻页缩小。
  assert.deepEqual([stats.share(60), stats.share(15), stats.share(75)], [60, 15, 75])
  data.value = { page: 1, up: 0, down: 0, linked: 0 }
  assert.equal(stats.share(0), 0)
  const denied = () => { throw Error('storage disabled') }
  const privateMode = traffic({ getItem: denied, setItem: denied })
  privateMode.selectView('table')
  assert.equal(privateMode.view.value, 'table')
  console.log('流量图表与表格切换、占比、查询保留和存储异常测试通过')
  const address = editor({ directory: saved, action: 'address' })
  assert.equal(address.ip.value, host)
  assert.equal(address.customPort.value, true)
  assert.equal(editor({ action: 'address' }).customPort.value, false)
  address.ip.value = '10.1.1.2'
  address.port.value = 65536
  await address.save()
  assert.equal(writes.length, 1)
  address.port.value = 17890
  await address.save()
  assert.equal(writes[1].port, 17890)
  assert.equal(writes[1].customPort, true)
  assert.equal(writes[1].action, 'address')
  assert.equal(writes[1].user, undefined)
  const edit = editor({ directory: saved, user: user.draft, action: 'edit' })
  assert.equal(edit.draft.password, 'demo@#/%123')
  assert.equal(editor({ directory: saved }).account, false)
  auth.directory.value = saved
  await auth.disable()
  assert.equal(writes[2].action, 'disable')
  api.proxyUsers = async () => ({ ...saved, enabled: false, confirmed: false, users: [] })
  await auth.toggle()
  assert.equal(auth.directory.value, undefined)
  assert.equal(writes[3].action, 'enable')
  assert.equal('ip' in writes[3] || 'port' in writes[3], false)
  assert.deepEqual(events.pop(), ['changed', false])
  address.customPort.value = false
  address.port.value = 0
  await address.save()
  assert.equal(writes[4].customPort, false)
  assert.equal(writes[4].port, undefined)
  assert.equal(env.guestVariables({ ...mapped, proxyHostPort: 0, mixedPort: 8888 }, host).HTTP_PROXY, 'http://' + host + ':8888')
  api.proxyUsers = async () => saved
  api.selfCheck = async id => { assert.equal(id, 'first'); return [{ ok: true }] }
  const test = component('components/ProxyCheck', {}, 'load, run, checks')
  await test.load()
  await test.run()
  assert.equal(test.checks.value[0].ok, true)
  const template = name => parse(read(name + '.vue')).descriptor.template.content
  const overview = template('views/OverviewView')
  const users = template('views/ProxyUsersView')
  assert.match(overview, /<header[^>]*>[\s\S]*?<ProxyCheckButton label="代理自检"[^>]*\/>[\s\S]*?<\/header>/)
  assert.match(users, /<ProxyCheckButton [^>]*label="代理检测"[^>]*\/>\s*<Button [^>]*>.*添加用户/)
  assert.doesNotMatch(template('components/NetworkChecks'), /代理自检|ProxyCheck/)
  assert.match(template('components/ProxyCheckButton'), /<ProxyCheck v-if="open"/)
  assert.equal(component('components/ProxyCheckButton', {}, 'open').open.value, false)
  api.proxyUsers = async () => ({ ...saved, enabled: false, users: [] })
  api.selfCheck = async id => { assert.equal(id, ''); throw Error('检测超时') }
  const guestCheck = component('components/ProxyCheck', {}, 'load, run, checks, busy, error')
  await guestCheck.load()
  await guestCheck.run()
  assert.equal(guestCheck.error.value, '检测超时')
  assert.equal(guestCheck.busy.value, false)
  assert.deepEqual(guestCheck.checks.value, [])
  assert.match(template('views/SettingsView'), /<\/Card>\s*<GuestProxyEnv[^>]*\/>\s*<\/div>\s*<!--[\s\S]*?-->\s*<div[^>]*>\s*<AccountSettings/)
  console.log('代理认证开关、地址确认、账号编辑、凭据编码、环境变量和自检测试通过')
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
