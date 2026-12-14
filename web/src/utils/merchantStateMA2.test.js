import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const read = (name) => readFile(new URL(`../views/merchants/${name}`, import.meta.url), 'utf8')
const [finance, payment, subscription, stores] = await Promise.all([
  read('MerchantFinanceView.vue'), read('MerchantPaymentSettingsView.vue'),
  read('MerchantSubscriptionView.vue'), read('MerchantStoresView.vue')
])

test('M-A2 finance: modules independent via allSettled, first failure never zero, brief gated', () => {
  assert.ok(finance.includes('Promise.allSettled([loadSummary(), loadStores(), loadIncome(), loadExceptions(), loadRefunds(), loadSettlements()])'))
  assert.ok(!finance.includes('await Promise.all([loadIncome()'))
  for (const key of ['summary', 'income', 'exception', 'refund', 'settlement']) {
    assert.ok(finance.includes(`runModule('${key}'`), key)
  }
  assert.ok(finance.includes("value: moduleState.summary.loaded ? formatMoney(netIncome.value) : '—'"))
  assert.ok(finance.includes("if (!moduleState.summary.loaded) return { title: '财务汇总暂不可用'"))
  assert.ok(finance.includes('刷新失败，以下为上次成功数据（${state.at}），不是最新数据，请重试。'))
  assert.ok(finance.includes('@click="retryModule(item.key)">重试</el-button>'))
  // 真实零值：成功后 loaded=true，汇总与空态正常渲染
  assert.ok(finance.includes('moduleState[key].loaded = true'))
  assert.ok(finance.includes("'暂无已支付扫码订单，调整日期或门店筛选后重试'"))
  assert.doesNotMatch(finance, /catch[\s\S]{0,200}(incomeOrders|exceptionOrders|refunds|settlements)\.value = \[\]/)
})

test('M-A2 finance exports: failure提示, income summary fresh same-scope, settlement date-scoped', () => {
  assert.ok(finance.includes('const summaryRes = await fetchMerchantFinanceSummary(params)'))
  assert.ok(finance.includes('const fresh = normalizeMerchantFinanceSummary(summaryRes.data.summary)'))
  assert.ok(finance.includes("ElMessage.error(error?.response?.data?.message || '收入导出失败，未生成文件，请重试。')"))
  assert.ok(finance.includes("ElMessage.error(error?.response?.data?.message || '结算导出失败，未生成文件，请重试。')"))
  assert.ok(finance.includes("ElMessage.error(error?.response?.data?.message || '对账导出失败，未生成文件，请重试。')"))
  assert.ok(finance.includes('String(row.settlement_period_start).slice(0, 10) <= endDate'))
  assert.ok(finance.includes('结算记录无门店维度，本次导出未按门店筛选'))
})

test('M-A2 payment: load failure disables save, unopened modes disabled, legacy preserved', () => {
  assert.ok(payment.includes('收款配置加载失败，无法确认当前是否已配置；保存已禁用，请重试。'))
  assert.ok(payment.includes(":disabled=\"!canWrite || !hasLoaded\""))
  assert.ok(payment.includes("Boolean(loadError) || form.mode !== 'direct'"))
  assert.ok(payment.includes('value="platform" disabled'))
  assert.ok(payment.includes('value="service_provider" disabled'))
  assert.ok(payment.includes('存量配置为尚未开放的收款模式，可正常查看；再次保存前请调整为商家收款码模式，原配置不会被静默覆盖。'))
  assert.ok(payment.includes("if (!hasLoaded.value || loadError.value)"))
  assert.doesNotMatch(payment, /catch[\s\S]{0,200}Object\.assign\(form/)
})

test('M-A2 subscription: failure not unopened, polling failure distinct from waiting arrival', () => {
  assert.ok(subscription.includes('订阅状态加载失败，无法确认是否已开通，请重试。'))
  assert.ok(subscription.includes("{{ !hasLoaded ? '加载失败'"))
  assert.ok(subscription.includes("pollingText.value = '状态查询失败，正在重试...'"))
  assert.ok(!subscription.includes("pollingText.value = '正在等待平台确认到账...'"))
  assert.ok(subscription.includes('订阅已开通，但详情刷新失败，当前展示可能不是最新状态，请重试。'))
  assert.ok(subscription.includes('刷新失败，以下为上次成功数据（${lastSuccessAt.value}），不是最新状态，请重试。'))
})

test('M-A2 stores: failure not zero stores, real empty normal, refresh keeps old', () => {
  assert.ok(stores.includes('门店加载失败，无法确认当前是否有门店，请重试。'))
  assert.ok(stores.includes("'暂无门店，可新增门店后开始营业'"))
  assert.ok(stores.includes('{{ hasLoaded ? item.value : \'—\' }}'))
  assert.ok(stores.includes('门店刷新失败，以下为上次成功数据（${lastSuccessAt.value}），不是最新门店状态，请重试。'))
  assert.doesNotMatch(stores, /catch[\s\S]{0,200}stores\.value = \[\]/)
  assert.ok(stores.includes('if (!(await load())) page.value = previous'))
})

test('M-A2补修 finance: settlement summary validated, stale brief protected', () => {
  // summary 缺失/null/数组/字段异常均进错误态，不用空对象冒充零值
  assert.ok(!finance.includes('settlementSummary.value = res.data.summary || {}'))
  assert.ok(finance.includes("if (!summary || typeof summary !== 'object' || Array.isArray(summary)"))
  for (const field of ['pending_order_count', 'pending_order_amount', 'pending_refund_amount', 'pending_net_amount', 'settlement_count', 'pending_settlement_count', 'paid_settlement_count', 'paid_settlement_amount']) {
    assert.ok(finance.includes(`'${field}'`), field)
  }
  assert.ok(finance.includes("typeof summary[field] !== 'number' || !Number.isFinite(summary[field])"))
  assert.ok(finance.includes("throw new Error('结算汇总响应格式异常')"))
  // 校验在赋值前：刷新异常保留上次成功数据；真实零值（全 0 数字）通过校验正常显示
  assert.ok(finance.indexOf('assertSettlementSummary(res.data.summary)') < finance.indexOf('settlementSummary.value = res.data.summary'))
  assert.ok(finance.includes("value: moduleState.settlement.loaded ? formatMoney(settlementSummary.value.pending_net_amount) : '—'"))
  // 简报旧数据保护：刷新失败不冒充当前筛选结论，结算失败不下确定性结论
  assert.ok(finance.includes("if (moduleState.summary.error) return { title: '当前查询失败，以下为上次成功数据'"))
  assert.ok(finance.includes('不是当前筛选条件下的最新经营结果；请重试成功后再查看简报。'))
  assert.ok(finance.includes("if (moduleState.settlement.error || !moduleState.settlement.loaded)"))
  assert.ok(finance.includes('不能据此判断当前待结算情况；请重试成功后再查看简报。'))
  assert.ok(finance.indexOf('moduleState.settlement.error || !moduleState.settlement.loaded') < finance.indexOf('financeSummary.value.pending_settlement_count > 0) {\n    return {\n      title: `${financeSummary.value.pending_settlement_count} 笔订单待进入结算`'))
  // 重试成功清错误后恢复正常简报（runModule 成功路径）
  assert.ok(finance.includes("moduleState[key].error = ''"))
})
