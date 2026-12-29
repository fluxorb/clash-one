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
