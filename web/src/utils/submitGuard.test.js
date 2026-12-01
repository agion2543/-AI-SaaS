import test from 'node:test'
import assert from 'node:assert/strict'
import { createSubmitGuard } from './submitGuard.js'

const deferred = () => {
  let resolve
  const promise = new Promise((r) => { resolve = r })
  return { promise, resolve }
}

test('快速连点只提交一次：进行中时后续调用被拦截', async () => {
  const state = { value: false }
  const guard = createSubmitGuard(state)
  let calls = 0
  const gate = deferred()
  const task = async () => {
    calls += 1
    await gate.promise
  }
  const first = guard.run(task)
  assert.equal(state.value, true)
  assert.equal(guard.busy, true)
  // 请求未结束前再点两次，均被拦截且不执行任务。
  assert.equal(await guard.run(task), false)
  assert.equal(await guard.run(task), false)
  assert.equal(calls, 1)
  gate.resolve()
  assert.equal(await first, true)
  assert.equal(state.value, false)
  assert.equal(guard.busy, false)
})

test('请求结束后可再次提交', async () => {
  const state = { value: false }
  const guard = createSubmitGuard(state)
  let calls = 0
  const task = async () => { calls += 1 }
  assert.equal(await guard.run(task), true)
  assert.equal(await guard.run(task), true)
  assert.equal(calls, 2)
})

test('请求失败后标志复位，允许重试', async () => {
  const state = { value: false }
  const guard = createSubmitGuard(state)
  let calls = 0
  const failing = async () => {
    calls += 1
    throw new Error('boom')
  }
  await assert.rejects(guard.run(failing), /boom/)
  assert.equal(state.value, false)
  assert.equal(guard.busy, false)
  assert.equal(await guard.run(async () => { calls += 1 }), true)
  assert.equal(calls, 2)
})

test('三个操作各用独立 guard 时互不阻塞', async () => {
  const confirmState = { value: false }
  const acceptState = { value: false }
  const confirmGuard = createSubmitGuard(confirmState)
  const acceptGuard = createSubmitGuard(acceptState)
  const gate = deferred()
  const confirmRun = confirmGuard.run(async () => { await gate.promise })
  assert.equal(await acceptGuard.run(async () => {}), true)
  assert.equal(confirmState.value, true)
  gate.resolve()
  assert.equal(await confirmRun, true)
})
