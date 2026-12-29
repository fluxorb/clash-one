import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

async function load(name) {
  const source = readFileSync(new URL('../src/lib/' + name + '.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: {
    target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext,
  } })
  return import('data:text/javascript;base64,' + Buffer.from(outputText).toString('base64'))
}

const { visibleVersions } = await load('versions')
const list = Array.from({ length: 19 }, (_, i) => 'v1.19.' + (36 - i))
for (const current of [list[0], list[9], undefined]) {
  assert.deepEqual(visibleVersions(list, current), list.slice(0, 10))
}
for (const current of [list[10], list[18], 'v1.16.0']) {
  assert.deepEqual(visibleVersions(list, current), [...list.slice(0, 9), current])
}
assert.deepEqual(visibleVersions(['a', 'a', 'b'], 'c'), ['a', 'b', 'c'])

const { readUpdates } = await load('api')
const events = []
const progress = { stage: '正在下载', bytes: 1024, total: 2048, speed: 123, index: 2, count: 4 }
const success = { ok: true, message: '更新成功' }
const payload = [progress, success].map(x => JSON.stringify(x)).join('\n')
const response = new Response(new ReadableStream({
  start(controller) {
    for (const byte of new TextEncoder().encode(payload)) controller.enqueue(Uint8Array.of(byte))
    controller.close()
  },
}))
assert.deepEqual(await readUpdates(response, p => events.push(p)), success)
assert.deepEqual(events, [progress])
await assert.rejects(readUpdates(new Response('{"ok":false,"error":"已回滚"}\n'), () => {}), /已回滚/)
await assert.rejects(readUpdates(new Response(JSON.stringify(progress)), () => {}), /连接中断/)
await assert.rejects(readUpdates(new Response('{"error":"已有任务"}', { status: 409 }), () => {}), /已有任务/)
console.log('版本边界及进度流测试通过')

const { yamlEnter } = await load('yamlEnter')
function enter(text, start = text.length, end = start) {
  const edit = yamlEnter(text, start, end)
  return text.slice(0, edit.start) + edit.insert + text.slice(edit.end)
}
const rule = '    - "MATCH,🐟 漏网之鱼"'
assert.equal(enter(rule), rule + '\n    - ')
assert.equal(enter(enter(rule)), rule + '\n    ')
assert.equal(enter('      port: 36113'), '      port: 36113\n      ')
assert.equal(enter('    - name: home'), '    - name: home\n      ')
assert.equal(enter('    - DIRECT'), '    - DIRECT\n    - ')
assert.equal(enter('  # - comment'), '  # - comment\n  ')
assert.equal(enter('rules:\n    - DIRECT', 6), 'rules:\n    - \n    - DIRECT')
assert.equal(enter('rules:'), 'rules:\n  - ')
assert.equal(enter('  port: 36113', 8), '  port: \n  36113')
assert.equal(enter('  - DIRECTxyz', 10, 13), '  - DIRECT\n  - ')
assert.equal(enter('  -12'), '  -12\n  ')
console.log('YAML 缩进与列表续写测试通过')

const { nextSnapshot, correlate, parseLog, levels, isDirect } = await load('monitor')
assert.deepEqual(levels, ['all', 'debug', 'info', 'warn', 'error'])
const metadata = { network: 'tcp', sourceIP: '192.0.2.1', sourcePort: '5678', host: 'example.org', destinationPort: '443' }
const item = { id: 'a', download: 100, upload: 20, metadata }
const start = nextSnapshot({ active: [], closed: [], at: 0 }, [item], 1000)
const lines = ['debug', 'info', 'warning', 'error'].map(type => parseLog({
  type, payload: '[TCP] ' + (type === 'warning' ? 'dial DIRECT ' : '') +
    '192.0.2.1:5678(app.exe) --> example.org:443 match Domain using DIRECT',
}))
start.active = correlate(start.active, lines)
assert.deepEqual(start.active[0].levels, levels.slice(1))
for (const mismatch of [{ sourcePort: '6789' }, { network: 'udp' }, { host: 'example.com' }]) {
  assert.equal(correlate([{ ...item, metadata: { ...metadata, ...mismatch } }], lines)[0].levels, undefined)
}
const v6 = { ...item, metadata: { ...metadata, sourceIP: '::1', network: 'udp' } }
assert.deepEqual(correlate([v6], [parseLog({ type: 'info', payload: '[UDP] [::1]:5678 --> example.org:443 using DIRECT' })])[0].levels, ['info'])
const second = nextSnapshot(start, [{ ...item, download: 300, upload: 60 }], 3000)
assert.equal(second.active[0].downRate, 100)
assert.equal(second.active[0].upRate, 20)
const end = nextSnapshot(second, [], 4000)
assert.equal(end.active.length, 0)
assert.equal(end.closed[0].closedAt, 4000)
assert.deepEqual(end.closed[0].levels, levels.slice(1))
assert.equal(nextSnapshot(end, [], 5000).closed.length, 1)
assert.equal(nextSnapshot(end, [item], 5000).closed.length, 0)
const many = nextSnapshot(start, Array.from({ length: 520 }, (_, i) => ({ ...item, id: String(i) })), 2000)
assert.equal(nextSnapshot(many, [], 3000).closed.length, 500)
const proxies = { group: { now: 'choice' }, choice: { now: 'DIRECT' } }
assert.equal(isDirect('group', proxies), true)
proxies.choice.now = 'proxy'
assert.equal(isDirect('group', proxies), false)
proxies.choice.now = 'group'
assert.equal(isDirect('group', proxies), false)
console.log('日志级别关联、连接快照、关闭历史及直连选择测试通过')
