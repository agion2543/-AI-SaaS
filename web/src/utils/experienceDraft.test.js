import test from 'node:test'
import assert from 'node:assert/strict'
import { makeExperienceDraft } from './experienceDraft.js'

test('draft includes quantity above one and omits zero-quantity intent', () => {
  const draft = makeExperienceDraft([{ name: '拿铁', quantity: 2 }, { name: '蛋糕', quantity: 1 }], ['口味满意'], '')
  assert.match(draft, /拿铁×2/)
  assert.match(draft, /蛋糕/)
  assert.doesNotMatch(draft, /蛋糕×/)
})
test('neutral and negative feelings are kept honestly', () => {
  const draft = makeExperienceDraft([{ name: '面条', quantity: 1 }], ['口味一般', '等待较久'], '')
  assert.match(draft, /中规中矩/)
  assert.match(draft, /等得有点久/)
})
test('own words are appended verbatim', () => {
  const draft = makeExperienceDraft([], [], '下次想试试新品')
  assert.equal(draft, '下次想试试新品')
})
