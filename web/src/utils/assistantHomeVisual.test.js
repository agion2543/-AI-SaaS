import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
const chat = readFileSync(new URL('../mobile/merchant/MerchantAIChat.vue', import.meta.url), 'utf8')

test('assistant home uses deep-blue hero and brief with real pending state', () => {
  assert.match(home, /assistant-hero/)
  assert.match(home, /brief-card/)
  assert.match(home, /alertConfirmed/)
  assert.doesNotMatch(home, /2,486|预计带来 15%|64%|本月营业额 5 万元/)
})

test('goal card shows month system records without inventing target progress', () => {
  assert.match(home, /fetchMerchantMonthlyGoal/)
  assert.match(home, /validatedMonthlyGoal/)
  assert.match(home, /尚未设置本月目标，因此不显示完成百分比/)
  assert.match(home, /不代表渠道实际到账/)
  assert.doesNotMatch(home, /和 AI 定目标/)
})

test('quick actions, recent tasks and composer route to existing features', () => {
  assert.match(home, /fetchMerchantSuggestionExecutions\(\{ page_size: 3 \}\)/)
  assert.match(home, /query: \{ q: question \}/)
  assert.match(home, /\/m\/merchant\/customers/)
  assert.match(home, /\/m\/merchant\/coupons/)
  assert.match(chat, /route\.query\.q/)
})

test('AI section remains growth-only', () => {
  assert.match(home, /v-if="canUseGrowth" class="home-card" data-home-section="ai"/)
})
