import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const view = readFileSync(new URL('../views/system/FollowUpTodosView.vue', import.meta.url), 'utf8')

test('follow-up todos page uses UI V1 summary strip without raw codes', () => {
  assert.ok(view.includes('summary-strip'))
  assert.ok(view.includes('table-scroll'))
  assert.ok(!view.includes('OPS TODO'))
  assert.ok(!view.includes('PageHero'))
  assert.ok(view.includes('其他状态'))
  assert.ok(view.includes('其他来源'))
})
