import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/merchants/MerchantDetailView.vue', import.meta.url), 'utf8')

test('UI V1 admin merchant detail contains seven wide tables and responsive dialogs', () => {
  assert.equal((page.match(/class="table-scroll"/g) || []).length, 7)
  assert.ok(page.includes('.table-scroll {\n  max-width: 100%;\n  overflow-x: auto;\n}'))
  for (const width of ['760px', '520px', '560px']) {
    assert.ok(page.includes(`width="min(${width},calc(100vw-32px))"`))
  }
  assert.doesNotMatch(page, /border-radius: (?!12px)/)
  assert.doesNotMatch(page, /box-shadow: (?!none)/)
  assert.ok(page.includes('overflow-wrap: anywhere'))
})

test('admin merchant detail keeps full phone display and existing action guards', () => {
  assert.ok(page.includes('prop="customer_phone" label="顾客手机号"'))
  assert.ok(page.includes('paymentConfig.contact_phone'))
  assert.ok(page.includes("authStore.hasPermission('finance')"))
  assert.ok(page.includes("authStore.hasPermission('operations')"))
  assert.ok(page.includes("authStore.hasPermission('system_admin')"))
})

const section = (start, end) => {
  const from = page.indexOf(start)
  assert.ok(from >= 0, `missing section start: ${start}`)
  const to = end ? page.indexOf(end, from) : page.length
  assert.ok(to > from, `missing section end: ${end}`)
  return page.slice(from, to)
}

test('1-2D diagnosis suggestions are super-admin only in nav, section and requests', () => {
  assert.ok(page.includes("const canViewSuggestions = computed(() => authStore.isSuperAdmin)"))
  assert.ok(page.includes('<el-menu-item v-if="canViewSuggestions" index="suggestions">'))
  assert.ok(page.includes('<div v-if="canViewSuggestions" v-show="activeTab === \'suggestions\'">'))
  const load = section('const loadSuggestions', 'const createSuggestion')
  assert.ok(load.indexOf('if (!canViewSuggestions.value) return') < load.indexOf('fetchAdminSuggestionExecutions'))
  const create = section('const createSuggestion', 'const publishSuggestion')
  assert.ok(create.indexOf('if (!canViewSuggestions.value) return') < create.indexOf('recordAdminSuggestionExecution'))
  const publish = section('const publishSuggestion', 'onMounted')
  assert.ok(publish.indexOf('if (!canViewSuggestions.value) return') < publish.indexOf('updateAdminSuggestionExecution'))
  assert.ok(page.includes('onMounted(() => { load(); if (canViewSuggestions.value) loadSuggestions() })'))
})

test('1-2D non-finance roles get no finance summary zeros or risk conclusions', () => {
  const summary = section('const summaryCards', 'const load =')
  assert.ok(summary.includes('...(canFinance.value ? ['))
  assert.ok(summary.indexOf("'近期订单'") > summary.indexOf('canFinance.value ?'))
  assert.ok(summary.includes("{ label: '打开跟进'"))
  const level = section('const riskLevel =', 'const riskLevelType')
  assert.ok(level.includes("if (!canFinance.value) return subscriptionValid.value ? '部分可见' : '关注'"))
  const summaryText = section('const riskSummary', 'const riskMetricCards')
  assert.ok(summaryText.includes('财务风险未评估'))
  assert.ok(summaryText.indexOf('财务风险未评估') < summaryText.indexOf('当前未发现明显风险'))
  const cards = section('const riskMetricCards', 'const riskTasks')
  assert.ok(cards.startsWith('const riskMetricCards = computed(() => canFinance.value ? ['))
  const nonFinanceCards = cards.slice(cards.indexOf('] : ['))
  for (const label of ['退款率', '取消率', '待结算', '支付异常']) {
    assert.ok(!nonFinanceCards.includes(`label: '${label}'`), label)
  }
  assert.ok(nonFinanceCards.includes("label: '商家状态'"))
  const tasks = section('const riskTasks', 'const openFollowUps')
  for (const cond of ['refundRate.value >= 0.2', 'cancelRate.value >= 0.15', 'waitingAcceptCount.value > 0', 'failedPayCount.value > 0', 'pendingSettlementCount.value > 0']) {
    assert.ok(tasks.includes(`canFinance.value && (${cond}`), cond)
  }
})

test('1-2D settlement export requires finance and export permission together', () => {
  const gate = section('const canExportSettlement', 'const loading')
  assert.ok(gate.includes("authStore.hasPermission('finance') && authStore.hasPermission('customer_order_export')"))
  assert.ok(page.includes('<el-button v-if="canExportSettlement" size="small" @click="downloadSettlement(row)">导出</el-button>'))
})

test('1-2D amount labels use system-recorded wording in finance sections', () => {
  const settlements = section("activeTab === 'settlements'", "activeTab === 'orders'")
  assert.ok(settlements.includes('<span>系统记录订单金额</span>'))
  assert.ok(settlements.includes('<span>系统记录退款金额</span>'))
  assert.ok(settlements.includes('仅归集具有系统支付记录且符合结算条件的门店订单'))
  assert.ok(settlements.includes('非渠道实际到账金额，也不等于商家完整经营净收入'))
  const orders = section("activeTab === 'orders'", "activeTab === 'refunds'")
  assert.ok(orders.includes('label="系统记录订单金额"'))
  assert.ok(orders.includes('label="系统记录退款后净额"'))
  const summary = section('const summaryCards', 'const load =')
  assert.ok(summary.includes("{ label: '系统记录订单金额'"))
  assert.ok(summary.includes("{ label: '系统记录退款金额'"))
  const cards = section('const riskMetricCards', 'const riskTasks')
  assert.ok(cards.includes("hint: '系统记录已支付，等待商家处理'"))
})
