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
