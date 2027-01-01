<template>
  <main class="operations-page">
    <header class="ops-hero">
      <div>
        <h1>经营</h1>
        <p>全盘掌握门店经营，助力持续增长</p>
      </div>
      <button type="button" class="hero-bell" aria-label="站内通知" @click="router.push('/m/merchant/notifications')">
        <van-icon name="bell" size="20" />
      </button>
    </header>

    <SqCard v-if="!isStaff" large id="ops-overview" aria-labelledby="ops-overview-title">
      <div class="ops-head">
        <h2 id="ops-overview-title"><van-icon name="bar-chart-o" /> {{ period === 'today' ? '今日经营概览' : '昨日经营概览' }}</h2>
        <div class="ops-periods" role="group" aria-label="日期">
          <button type="button" :class="{ active: period === 'today' }" @click="setPeriod('today')">今日</button>
          <button type="button" :class="{ active: period === 'yesterday' }" @click="setPeriod('yesterday')">昨日</button>
        </div>
        <button type="button" class="text-link" :disabled="overviewLoading" @click="loadOverview">刷新</button>
      </div>
      <p class="ops-note">全部门店 · 系统记录，不代表渠道实际到账</p>
      <SqState v-if="overviewError" type="error" :text="overviewError" @retry="loadOverview" />
      <template v-if="overview">
        <div class="ops-metrics" :class="{ stale: overviewLoading }">
          <SqMetric label="有效订单（单）" :value="overview.summary.order_count" />
          <SqMetric label="系统确认交易" :value="formatCents(overview.summary.trade_cents)" />
          <SqMetric label="客单价" :value="overview.summary.order_count ? formatCents(overview.summary.avg_order_cents) : '暂无'" />
        </div>
        <div class="ops-secondary" :class="{ stale: overviewLoading }">
          <span>系统记录退款 {{ formatCents(overview.summary.refund_cents) }} · {{ overview.summary.refund_count }} 笔</span>
          <span>系统记录净额 {{ formatCents(overview.summary.net_cents) }}（非渠道到账）</span>
        </div>
        <SqNoticeBanner icon="bulb-o"><strong>经营小提示：</strong>{{ opsTip }}</SqNoticeBanner>
        <h3 class="ops-sub">近 7 日走势</h3>
        <div class="ops-trend" aria-label="近七日系统确认交易走势">
          <div v-for="d in trendBars" :key="d.date" class="ops-bar" :title="`${d.date} ${formatCents(d.trade_cents)}`">
            <i :style="{ height: d.height + '%' }"></i><span>{{ d.date.slice(5) }}</span>
          </div>
        </div>
        <p v-if="!trendHasData" class="ops-note">近 7 日暂无系统确认交易。</p>
      </template>
      <SqState v-else-if="!overviewError" type="loading" text="正在读取经营概览…" />
    </SqCard>

    <section v-for="group in groups" :key="group.title" class="operations-group">
      <div class="group-head"><h2><van-icon name="apps-o" /> {{ group.title === '日常经营' ? '常用功能' : group.title }}</h2></div>
      <div class="operations-grid">
        <button v-for="item in group.items" :key="item.to" type="button" @click="router.push(item.to)">
          <span class="tile-icon" :class="tileTone(item.title)"><van-icon :name="item.icon" size="22" /></span>
          <span class="tile-title">{{ item.title }}</span>
          <small>{{ tileDesc(item.title) }}</small>
        </button>
      </div>
    </section>

    <section v-if="!isStaff && !isBasicFree" class="growth-entry" aria-labelledby="growth-entry-title">
      <div class="growth-entry-head">
        <span class="growth-entry-icon"><van-icon name="chart-trending-o" size="23" /></span>
        <div><h2 id="growth-entry-title">获客与经营增长</h2><p>从已有记录出发，规划拉新、复购与商品优化</p></div>
      </div>
      <div class="growth-entry-actions">
          <button type="button" @click="router.push('/m/merchant/experience-share')">
            <van-icon name="comment-o" /><span>种草卡配置与统计</span><van-icon name="arrow" />
          </button>
        <button v-for="entry in growthEntries" :key="entry.title" type="button" @click="openGrowthQuestion(entry.question)">
          <van-icon :name="entry.icon" /><span>{{ entry.title }}</span><van-icon name="arrow" />
        </button>
      </div>
    </section>

    <button v-if="!isStaff && !isBasicFree" type="button" class="analysis-card" @click="router.push('/m/merchant/finance')">
      <span class="analysis-icon"><van-icon name="chart-trending-o" size="24" /></span>
      <span class="analysis-copy">
        <strong>经营分析 <em>订单汇总</em></strong>
        <small>看懂数据，发现增长机会</small>
        <small>交易趋势 · 金额证据分级 · 退款记录</small>
      </span>
      <span class="analysis-cta">进入分析 ›</span>
    </button>

    <SqCard large aria-labelledby="ops-live-title">
      <div class="ops-head">
        <h2 id="ops-live-title"><van-icon name="clock-o" /> 实时动态</h2>
        <button v-if="!isStaff" type="button" class="text-link" @click="router.push('/m/merchant/notifications')">全部动态 ›</button>
      </div>
      <ul v-if="!isStaff && overview?.reminders?.length" class="ops-reminders">
        <li v-for="r in overview.reminders" :key="r.key">
          <span><strong>{{ r.title }} · {{ r.count }}</strong><small>{{ r.detail }}</small></span>
          <button type="button" class="text-link" @click="goTarget(r.target)">去处理</button>
        </li>
      </ul>
      <p v-else class="ops-note live-note">{{ isStaff ? '订单待处理请在订单页查看。' : '当前没有待处理动态，经营记录已同步。' }}</p>
    </SqCard>

    <SqCard large aria-labelledby="ops-tables-title">
      <div class="ops-head">
        <h2 id="ops-tables-title">桌台状态</h2>
        <button type="button" class="text-link" @click="router.push('/m/merchant/table-board')">桌台看板 ›</button>
      </div>
      <SqState v-if="tableStatus === 'loading'" type="loading" text="正在读取桌台状态…" />
      <SqState v-else-if="tableStatus === 'error'" type="error" text="桌台状态加载失败" @retry="loadTables" />
      <button v-else type="button" class="table-overview" @click="router.push('/m/merchant/table-board')">
        <span><strong>{{ tableCounts.all || 0 }}</strong><small>全部桌台</small></span>
        <span><strong>{{ tableCounts.available || 0 }}</strong><small>空闲</small></span>
        <span><strong>{{ occupiedCount }}</strong><small>使用中</small></span>
        <span :class="{ attention: tableCounts.attention }"><strong>{{ tableCounts.attention || 0 }}</strong><small>待处理</small></span>
      </button>
      <p v-if="tableStatus === 'ready' && !tableCounts.all" class="ops-note">尚未配置桌台，可在门店管理中添加桌台和桌码。</p>
    </SqCard>
  </main>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchMerchantOverview, fetchMerchantStores, fetchMerchantTableBoard } from '@/api/modules'
import { isMerchantStaffByToken } from '@/utils/merchantStaff'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { formatCents } from '@/utils/productPricing'
import { overviewScopeMatches } from '@/utils/merchantHomeMetrics'
import { tableBoardCounts } from '@/utils/tableBoard'
import { createLatestRequestGuard } from '@/utils/latestRequest'
import SqCard from '@/components/mobile/SqCard.vue'
import SqMetric from '@/components/mobile/SqMetric.vue'
import SqState from '@/components/mobile/SqState.vue'
import SqNoticeBanner from '@/components/mobile/SqNoticeBanner.vue'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const isBasicFree = computed(() => !isStaff && mobileSubscriptionState.value === 'free')
const growthEntries = [
  { title: '制定拉新计划', icon: 'volume-o', question: '请结合门店已有数据，帮我制定一个低预算的新客拉新计划，说明依据、预算和效果记录方式。' },
  { title: '规划老客回访', icon: 'friends-o', question: '请根据已有顾客记录，分析是否适合开展老客回访，并给出可由我确认的回访计划。' },
  { title: '优化商品组合', icon: 'shop-o', question: '请根据已有商品和订单记录，建议如何优化餐品组合，说明依据及需要我补充的成本信息。' }
]
function openGrowthQuestion(question) {
  router.push({ path: '/m/merchant/ai/chat', query: { q: question } })
}
const groups = computed(() => isStaff ? [
  { title: '日常工作', items: [
    { title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { title: '代客点单', icon: 'edit', to: '/m/merchant/counter-order' },
    { title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { title: '优惠券核销', icon: 'coupon-o', to: '/m/merchant/coupons' }
  ] }
] : [
  { title: '日常经营', items: [
    { title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { title: '代客点单', icon: 'edit', to: '/m/merchant/counter-order' },
    { title: '商品', icon: 'shop-o', to: '/m/merchant/products' },
    { title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { title: '顾客', icon: 'friends-o', to: '/m/merchant/customers' }
  ] },
  { title: '营销与分析', items: [
    { title: '优惠券', icon: 'coupon-o', to: '/m/merchant/coupons' },
    { title: '团购营销', icon: 'gift-o', to: '/m/merchant/group-buy' },
    { title: '营销工具', icon: 'volume-o', to: '/m/merchant/ai' },
    { title: '财务', icon: 'balance-o', to: '/m/merchant/finance' }
  ] }
].map(g => ({ ...g, items: g.items.filter(i => !isBasicFree.value || ['/m/merchant/orders','/m/merchant/counter-order','/m/merchant/products','/m/merchant/table-board'].includes(i.to)) })).filter(g => g.items.length))

// Batch H: tile subtitles/tints mirror the reference layout; wording only
// describes what each existing page actually does.
const TILE_META = {
  '订单': ['接单 · 处理', 'blue'], '代客点单': ['代下单 · 收款', 'green'], '商品': ['管理 · 上下架', 'purple'],
  '桌台': ['查看 · 管理', 'cyan'], '顾客': ['名单 · 记录', 'pink'],
  '优惠券': ['发放 · 核销', 'orange'], '优惠券核销': ['扫码 · 核销', 'orange'],
  '团购营销': ['渠道 · 入口', 'green'], '营销工具': ['活动方案 · 复盘', 'indigo'],
  '财务': ['汇总 · 对账', 'yellow'],
}
const tileDesc = (title) => TILE_META[title]?.[0] || ''
const tileTone = (title) => `tone-${TILE_META[title]?.[1] || 'blue'}`

const period = ref('today')
const overview = ref(null)
const overviewLoading = ref(false)
const overviewError = ref('')
const overviewGuard = createLatestRequestGuard()
const trendHasData = computed(() => (overview.value?.trend || []).some(d => Number(d.trade_cents || 0) > 0))
const trendBars = computed(() => {
  const rows = overview.value?.trend || []
  const max = Math.max(1, ...rows.map(d => Number(d.trade_cents || 0)))
  return rows.map(d => ({ ...d, height: Math.max(4, Math.round(Number(d.trade_cents || 0) / max * 100)) }))
})
// Rule-based tip from real overview facts only; no invented growth claims.
const opsTip = computed(() => {
  const o = overview.value
  if (!o) return '正在整理经营记录…'
  const reminder = (o.reminders || []).find(r => Number(r.count) > 0)
  if (reminder) return `${reminder.title} ${reminder.count} 项待处理，先处理再看其他数据。`
  if (!Number(o.summary?.order_count || 0)) return '暂无有效订单记录，可检查桌码与商品是否已配置。'
  if (Number(o.summary?.refund_count || 0) > 0) return `有 ${o.summary.refund_count} 笔系统记录退款，可在财务页核对。`
  return '待处理已清零，可查看近 7 日走势安排备货与活动。'
})

async function loadOverview() {
  if (isStaff) return
  overviewLoading.value = true
  const token = overviewGuard.begin()
  const requestPeriod = period.value
  try {
    const res = await fetchMerchantOverview({ period: requestPeriod })
    if (!overviewGuard.isCurrent(token)) return
    const data = res?.data || null
    if (!data || !overviewScopeMatches(data.summary, { period: requestPeriod, storeId: 0 })) throw new Error('经营概览响应范围无法确认')
    overview.value = data
    overviewError.value = ''
  } catch {
    if (!overviewGuard.isCurrent(token)) return
    overviewError.value = overview.value ? '经营概览刷新失败，下方为上一次成功数据。' : '经营概览加载失败，请重试。'
  } finally {
    if (overviewGuard.isCurrent(token)) overviewLoading.value = false
  }
}
function setPeriod(value) { period.value = value; loadOverview() }
function goTarget(target) {
  if (target === 'finance') router.push(isBasicFree.value ? '/m/merchant/subscription' : '/m/merchant/finance')
  else if (target === 'payment') router.push('/m/merchant/payment-config')
  else if (target === 'tables') router.push('/m/merchant/table-board')
  else router.push('/m/merchant/orders')
}

const tableCounts = ref({ all: 0, available: 0, attention: 0 })
const tableStatus = ref('loading')
const occupiedCount = computed(() => Math.max(0, Number(tableCounts.value.all || 0) - Number(tableCounts.value.available || 0)))
async function loadTables() {
  tableStatus.value = 'loading'
  try {
    const storesRes = await fetchMerchantStores({ page: 1, page_size: 100 })
    const stores = (storesRes.data?.list || []).filter(s => s.status !== 'disabled').slice(0, 20)
    const boards = await Promise.allSettled(stores.map(s => fetchMerchantTableBoard(s.id)))
    const ok = boards.filter(b => b.status === 'fulfilled')
    if (stores.length && !ok.length) throw new Error('table board failed')
    tableCounts.value = tableBoardCounts(ok.flatMap(b => b.value.data?.tables || []))
    tableStatus.value = 'ready'
  } catch {
    tableStatus.value = 'error'
  }
}

onMounted(() => { loadOverview(); loadTables() })
</script>

<style scoped>
.operations-page { padding: 0 12px 76px; background: linear-gradient(180deg, var(--sq-soft-blue-bg) 0, var(--sq-page-bg) 320px); min-height: calc(100vh - 50px); box-sizing: border-box; }
.growth-entry { margin-bottom:12px; padding:14px; border:1px solid #cfddff; border-radius:18px; background:linear-gradient(125deg,#fff,#e7efff); box-shadow:0 6px 18px rgba(15,42,107,.06); }
.growth-entry-head { display:flex; align-items:center; gap:10px; }
.growth-entry-icon { flex:none; display:grid; place-items:center; width:42px; height:42px; border-radius:13px; color:#fff; background:linear-gradient(135deg,#2468ec,#6559df); }
.growth-entry h2 { margin:0; font-size:17px; color:#123573; }
.growth-entry p { margin:4px 0 0; color:#526687; font-size:12px; line-height:1.5; }
.growth-entry-actions { display:grid; gap:6px; margin-top:12px; }
.growth-entry-actions button { display:flex; align-items:center; gap:8px; min-height:40px; padding:8px 10px; border:1px solid #dce6fb; border-radius:10px; background:#ffffffbd; color:#2455b2; text-align:left; font-size:14px; }
.growth-entry-actions button span { flex:1; }
.growth-entry-actions button:active { background:#dce9ff; }
.ops-hero { position: relative; display: flex; align-items: flex-start; justify-content: space-between; margin: 0 -12px 12px; padding: 16px 16px 22px; background: var(--sq-hero-gradient); color: #fff; border-radius: 0 0 22px 22px; }
.ops-hero h1 { margin: 0; font-size: 26px; line-height: 1.2; }
.ops-hero p { margin: 5px 0 0; font-size: 12px; color: rgba(255,255,255,.82); }
.hero-bell { position: absolute; top: 14px; right: 16px; flex: none; width: 36px; height: 36px; border: 0; border-radius: 50%; background: rgba(255,255,255,.16); color: #fff; display: grid; place-items: center; }
#ops-overview { margin-top: -6px; }
.ops-head { display: flex; align-items: center; gap: 8px; }
.ops-head h2 { margin: 0; font-size: 16px; flex: 1; display: flex; align-items: center; gap: 6px; color: var(--sq-navy); }
.text-link { flex: none; padding: 4px 0; border: 0; background: none; color: var(--sq-primary); font-size: 13px; }
.ops-periods { display: flex; border: 1px solid var(--sq-border); border-radius: 10px; overflow: hidden; }
.ops-periods button { border: 0; background: #fff; padding: 6px 12px; color: var(--sq-text-secondary); font-size: 13px; }
.ops-periods button.active { background: var(--sq-primary); color: #fff; }
.ops-note { margin: 8px 0 0; color: var(--sq-text-weak); font-size: 11px; }
.live-note { font-size: 13px; color: var(--sq-text-secondary); }
.ops-metrics { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); margin-top: 14px; }
.ops-metrics.stale, .ops-secondary.stale { opacity: .45; }
.ops-metrics > div { padding: 0 10px; min-width: 0; }
.ops-metrics > div:first-child { padding-left: 0; }
.ops-metrics > div + div { border-left: 1px solid #eef2f7; }
.ops-metrics span { display: block; color: var(--sq-text-secondary); font-size: 12px; }
.ops-metrics strong { display: block; margin-top: 6px; font-size: 20px; color: var(--sq-navy); font-variant-numeric: tabular-nums; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ops-secondary { display: flex; flex-wrap: wrap; gap: 6px 16px; margin-top: 12px; color: var(--sq-text-secondary); font-size: 12px; }
.ops-tip { display: flex; gap: 7px; align-items: flex-start; margin: 12px 0 0; padding: 10px 12px; border-radius: 12px; background: #eef4ff; color: #1e3a8a; font-size: 13px; line-height: 1.55; }
.ops-tip .van-icon { margin-top: 2px; color: var(--sq-primary); }
.ops-sub { margin: 14px 0 0; font-size: 13px; color: #334155; }
.ops-trend { display: flex; align-items: flex-end; gap: 8px; height: 76px; margin-top: 10px; border-bottom: 1px solid #e2e8f0; }
.ops-bar { flex: 1; height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 5px; color: var(--sq-text-weak); font-size: 10px; min-width: 0; }
.ops-bar i { display: block; width: min(28px, 80%); background: #93c5fd; border-radius: 4px 4px 0 0; }
.ops-bar:last-child i { background: var(--sq-primary); }
.ops-reminders { list-style: none; margin: 4px 0 0; padding: 0; }
.ops-reminders li { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 9px 0; border-bottom: 1px solid #eef2f7; }
.ops-reminders li:last-child { border-bottom: 0; }
.ops-reminders strong { display: block; font-size: 14px; color: #0f172a; }
.ops-reminders small { color: var(--sq-text-secondary); }
.table-overview { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; width: 100%; padding: 0; margin-top: 10px; border: 0; background: none; color: inherit; }
.table-overview span { padding: 10px 4px; border-radius: 10px; background: #f8fafc; text-align: center; }
.table-overview span.attention { background: #fff7f7; color: #991b1b; }
.table-overview strong, .table-overview small { display: block; }
.table-overview strong { font-size: 18px; font-variant-numeric: tabular-nums; }
.table-overview small { margin-top: 4px; color: var(--sq-text-secondary); font-size: 11px; }
.quiet-strip { padding: 9px 12px; margin-top: 10px; border-radius: 12px; background: #f8fafc; color: var(--sq-text-secondary); font-size: 13px; }
.inline-error { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-top: 10px; padding: 9px 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 12px; }
.inline-error button { flex: none; border: 0; background: none; color: var(--sq-primary); }
.operations-group { margin-bottom: 12px; padding: 14px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card-lg); background: #fff; box-shadow: var(--sq-shadow-card); }
.group-head h2 { display: flex; align-items: center; gap: 6px; font-size: 16px; color: var(--sq-navy); margin: 0 0 12px; }
.operations-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.operations-grid button { display: flex; flex-direction: column; align-items: center; gap: 5px; padding: 10px 2px; border: 0; border-radius: 14px; background: none; color: #1e293b; }
.operations-grid button:active { background: var(--sq-soft-blue-bg); }
.tile-icon { width: 46px; height: 46px; border-radius: 14px; display: grid; place-items: center; }
.tile-title { font-size: 13px; font-weight: 600; }
.operations-grid small { font-size: 10px; color: var(--sq-text-weak); white-space: nowrap; }
.tone-blue { background: #dbeafe; color: var(--sq-primary); } .tone-purple { background: #ede9fe; color: #7c3aed; }
.tone-cyan { background: #cffafe; color: #0891b2; } .tone-pink { background: #fce7f3; color: #db2777; }
.tone-orange { background: #ffedd5; color: #ea580c; } .tone-green { background: #dcfce7; color: #16a34a; }
.tone-indigo { background: linear-gradient(135deg, #3b82f6, #8b5cf6); color: #fff; } .tone-yellow { background: #fef9c3; color: #ca8a04; }
.analysis-card { display: flex; align-items: center; gap: 12px; width: 100%; margin-bottom: 12px; padding: 16px 14px; border: 0; border-radius: var(--sq-radius-card-lg); background: var(--sq-hero-gradient); color: #fff; text-align: left; box-shadow: 0 8px 20px rgba(21,89,199,.28); }
.analysis-icon { flex: none; width: 46px; height: 46px; border-radius: 14px; background: rgba(255,255,255,.16); display: grid; place-items: center; }
.analysis-copy { flex: 1; min-width: 0; display: grid; gap: 3px; }
.analysis-copy strong { font-size: 17px; }
.analysis-copy em { font-style: normal; font-size: 10px; padding: 2px 7px; border-radius: 999px; background: rgba(255,255,255,.2); vertical-align: 2px; }
.analysis-copy small { font-size: 12px; color: rgba(255,255,255,.85); }
.analysis-cta { flex: none; padding: 8px 13px; border-radius: 999px; background: #fff; color: var(--sq-primary-dark); font-size: 13px; font-weight: 600; }
</style>
