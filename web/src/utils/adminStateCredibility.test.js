import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

// 1-2G-A 子集 B：loading / 空 / 失败三态互不冒充。
// 失败须有错误条+重试且不显 0/空；刷新失败保留旧数据时须明确标注为上次数据。
const read = (rel) => readFile(new URL(rel, import.meta.url), 'utf8')
const dashboard = await read('../views/dashboard/DashboardView.vue')
const todos = await read('../views/system/FollowUpTodosView.vue')
const packages = await read('../views/packages/PackagesView.vue')
const cards = await read('../views/cards/CardsView.vue')
const report = await read('../views/platform/PlatformReportView.vue')

test('待办中心：失败不显 0/暂无，错误条可重试，刷新失败标注旧数据', () => {
  assert.ok(todos.includes('const loadError = ref(false)'))
  assert.ok(todos.includes('const hasLoaded = ref(false)'))
  assert.match(todos, /catch \{\s*loadError\.value = true/)
  assert.ok(todos.includes('<el-skeleton v-if="loading && !hasLoaded"'))
  assert.ok(todos.includes('<template v-if="hasLoaded">'))
  assert.ok(todos.includes('待办刷新失败，以下为上次成功加载的数据'))
  assert.ok(todos.includes('不以 0 或“暂无待办”代替'))
  assert.match(todos, /v-if="loadError"[^>]*>[\s\S]*?@click="load">重试<\/el-button>/)
  // 汇总计数与空态都在 hasLoaded 门控内
  assert.ok(todos.indexOf('<template v-if="hasLoaded">') < todos.indexOf('{{ openRows.length }}'))
  assert.ok(todos.indexOf('<template v-if="hasLoaded">') < todos.indexOf('empty-text="暂无待办记录"'))
})

test('平台套餐：补 loading，失败不显 0/空卡片，错误条可重试', () => {
  assert.ok(packages.includes('const loading = ref(false)'))
  assert.ok(packages.includes('const loadError = ref(false)'))
  assert.match(packages, /catch \{\s*loadError\.value = true/)
  assert.ok(packages.includes('<el-skeleton v-if="loading && !hasLoaded"'))
  assert.ok(packages.includes('<template v-if="hasLoaded">'))
  assert.ok(packages.includes('平台套餐刷新失败，以下为上次成功加载的数据'))
  assert.ok(packages.includes('不以 0 或“暂无平台套餐”代替'))
  assert.match(packages, /v-if="loadError"[^>]*>[\s\S]*?@click="load">重试<\/el-button>/)
  assert.ok(packages.indexOf('<template v-if="hasLoaded">') < packages.indexOf('{{ plans.length }}'))
  assert.ok(packages.indexOf('<template v-if="hasLoaded">') < packages.indexOf('description="暂无平台套餐"'))
})

test('卡密：allSettled 双区块独立成败，各自错误条与块内重试', () => {
  assert.ok(cards.includes('await Promise.allSettled([loadCards(), loadPackages()])'))
  assert.doesNotMatch(cards, /Promise\.all\(\[fetchCards/)
  assert.ok(cards.includes('const cardsError = ref(false)'))
  assert.ok(cards.includes('const packagesError = ref(false)'))
  assert.match(cards, /catch \{\s*cardsError\.value = true/)
  assert.match(cards, /catch \{\s*packagesError\.value = true/)
  assert.ok(cards.includes('@click="loadCards">重试卡密列表</el-button>'))
  assert.ok(cards.includes('@click="loadPackages">重试套餐列表</el-button>'))
  assert.ok(cards.includes('<el-skeleton v-if="cardsLoading && !cardsLoaded"'))
  assert.ok(cards.includes('<template v-if="cardsLoaded">'))
  assert.ok(cards.indexOf('<template v-if="cardsLoaded">') < cards.indexOf('{{ cards.length }}'))
  assert.ok(cards.indexOf('<template v-if="cardsLoaded">') < cards.indexOf('empty-text="暂无卡密"'))
  // 套餐未成功加载时不能生成，避免空下拉冒充无套餐
  assert.ok(cards.includes(':disabled="!packagesLoaded"'))
  assert.ok(cards.includes('套餐加载失败，请先重试'))
  // 失败不清空另一区块已成功数据
  assert.doesNotMatch(cards, /catch \{[^}]*cards\.value = \[\]/)
  assert.doesNotMatch(cards, /catch \{[^}]*packages\.value = \[\]/)
})

test('总览：漏斗与平台销售子块独立 error+块内重试，部分失败不清空成功数据', () => {
  assert.ok(dashboard.includes('const funnelError = ref(false)'))
  assert.ok(dashboard.includes('const salesError = ref(false)'))
  assert.ok(dashboard.includes('@click="loadFunnel">重试转化漏斗</el-button>'))
  assert.ok(dashboard.includes('@click="loadPlatformSales">重试平台销售</el-button>'))
  assert.ok(dashboard.includes('转化漏斗加载失败'))
  assert.ok(dashboard.includes('平台销售加载失败'))
  assert.ok(dashboard.includes('转化漏斗刷新失败，以下为上次成功加载的数据'))
  assert.ok(dashboard.includes('平台销售刷新失败，以下为上次成功加载的'))
  // 子块失败不再清空数组/置 null 冒充暂无
  assert.doesNotMatch(dashboard, /catch \{ funnelStages\.value = \[\]/)
  assert.doesNotMatch(dashboard, /catch \{ platformSales\.value = null \}/)
  assert.doesNotMatch(dashboard, /加载中或暂不可用/)
  // loading / 空 / 失败分开：骨架只在未加载时，空态只在成功无数据时
  assert.ok(dashboard.includes('<el-skeleton v-if="funnelLoading && !funnelLoaded"'))
  assert.ok(dashboard.includes('<template v-if="funnelLoaded">'))
  assert.ok(dashboard.includes('<el-skeleton v-else-if="salesLoading"'))
  assert.ok(dashboard.includes('<el-empty v-else-if="!salesError" description="暂无平台销售数据" />'))
  // 销售标签跟随已加载周期，切换失败不以新周期名义展示旧数据
  assert.ok(dashboard.includes('const salesLoadedPeriod = ref('))
  assert.ok(dashboard.includes("salesLoadedPeriod.value = requestedPeriod"))
  assert.doesNotMatch(dashboard, /\{\{ salesPeriod === 'day'/)
  // 主请求刷新失败保留旧总览并标注，不整页替换
  assert.ok(dashboard.includes('loadError && !Object.keys(dashboard).length'))
  assert.ok(dashboard.includes('运营总览刷新失败，以下为上次成功加载的数据'))
})

test('运营日报/月报：失败错误态可重试，刷新失败旧数据明确标注且周期不冒充', () => {
  assert.ok(report.includes('const loadError = ref(false)'))
  assert.match(report, /loadError\.value = true/)
  assert.ok(report.includes('平台运营报表加载失败'))
  assert.ok(report.includes('报表刷新失败，以下为上次成功加载的数据'))
  assert.match(report, /v-if="loadError"[^>]*>[\s\S]*?@click="load">重试<\/el-button>/)
  assert.ok(report.includes('<el-skeleton v-if="loading && !data"'))
  assert.ok(report.includes('<template v-else-if="data">'))
  // 数据区标题跟随已加载周期，切换失败不把旧日报标成月报（或反之）
  assert.ok(report.includes('const renderPeriod = ref('))
  assert.ok(report.includes("renderPeriod === 'day' ? '近 14 天' : '近 6 个月'"))
  assert.doesNotMatch(report, /period === 'month' && data\.daily/)
  // 成功但无数据也进错误态，不留空白页
  assert.ok(report.includes("if (!res.data) throw new Error('empty report')"))
})
