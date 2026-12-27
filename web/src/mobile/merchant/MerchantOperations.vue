<template>
  <main class="operations-page">
    <h1>经营</h1>

    <section v-if="!isStaff" class="ops-card" aria-labelledby="ops-overview-title">
      <div class="ops-head">
        <h2 id="ops-overview-title">经营概览</h2>
        <div class="ops-periods" role="group" aria-label="日期">
          <button type="button" :class="{ active: period === 'today' }" @click="setPeriod('today')">今日</button>
          <button type="button" :class="{ active: period === 'yesterday' }" @click="setPeriod('yesterday')">昨日</button>
        </div>
        <button type="button" class="text-link" :disabled="overviewLoading" @click="loadOverview">刷新</button>
      </div>
      <p class="ops-note">全部门店 · 系统记录，不代表渠道实际到账</p>
      <div v-if="overviewError" class="inline-error" role="alert"><span>{{ overviewError }}</span><button type="button" @click="loadOverview">重试</button></div>
      <template v-if="overview">
        <div class="ops-grid" :class="{ stale: overviewLoading }">
          <div><span>系统确认交易</span><strong>{{ formatCents(overview.summary.trade_cents) }}</strong></div>
          <div><span>有效订单</span><strong>{{ overview.summary.order_count }} 单</strong></div>
          <div><span>客单价</span><strong>{{ overview.summary.order_count ? formatCents(overview.summary.avg_order_cents) : '暂无' }}</strong></div>
          <div><span>系统记录退款</span><strong>{{ formatCents(overview.summary.refund_cents) }}</strong><small>{{ overview.summary.refund_count }} 笔</small></div>
          <div><span>系统记录净额</span><strong>{{ formatCents(overview.summary.net_cents) }}</strong><small>非渠道到账</small></div>
        </div>
        <h3 class="ops-sub">近 7 日走势</h3>
        <div class="ops-trend" aria-label="近七日系统确认交易走势">
          <div v-for="d in trendBars" :key="d.date" class="ops-bar" :title="`${d.date} ${formatCents(d.trade_cents)}`">
            <i :style="{ height: d.height + '%' }"></i><span>{{ d.date.slice(5) }}</span>
          </div>
        </div>
        <p v-if="!trendHasData" class="ops-note">近 7 日暂无系统确认交易。</p>
        <ul v-if="overview.reminders?.length" class="ops-reminders">
          <li v-for="r in overview.reminders" :key="r.key">
            <span><strong>{{ r.title }} · {{ r.count }}</strong><small>{{ r.detail }}</small></span>
            <button type="button" class="text-link" @click="goTarget(r.target)">去处理</button>
          </li>
        </ul>
      </template>
      <div v-else-if="!overviewError" class="quiet-strip">正在读取经营概览…</div>
    </section>

    <section class="ops-card" aria-labelledby="ops-tables-title">
      <div class="ops-head">
        <h2 id="ops-tables-title">桌台状态</h2>
        <button type="button" class="text-link" @click="router.push('/m/merchant/table-board')">桌台看板 ›</button>
      </div>
      <div v-if="tableStatus === 'loading'" class="quiet-strip">正在读取桌台状态…</div>
      <div v-else-if="tableStatus === 'error'" class="inline-error" role="alert"><span>桌台状态加载失败</span><button type="button" @click="loadTables">重试</button></div>
      <button v-else type="button" class="table-overview" @click="router.push('/m/merchant/table-board')">
        <span><strong>{{ tableCounts.all || 0 }}</strong><small>全部桌台</small></span>
        <span><strong>{{ tableCounts.available || 0 }}</strong><small>空闲</small></span>
        <span><strong>{{ occupiedCount }}</strong><small>使用中</small></span>
        <span :class="{ attention: tableCounts.attention }"><strong>{{ tableCounts.attention || 0 }}</strong><small>待处理</small></span>
      </button>
      <p v-if="tableStatus === 'ready' && !tableCounts.all" class="ops-note">尚未配置桌台，可在门店管理中添加桌台和桌码。</p>
    </section>

    <section v-for="group in groups" :key="group.title" class="operations-group">
      <h2>{{ group.title }}</h2>
      <div class="operations-grid">
        <button v-for="item in group.items" :key="item.to" type="button" @click="router.push(item.to)">
          <van-icon :name="item.icon" size="24" />
          <span>{{ item.title }}</span>
        </button>
      </div>
    </section>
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

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const isBasicFree = computed(() => !isStaff && mobileSubscriptionState.value === 'free')
const groups = computed(() => isStaff ? [
  { title: '日常工作', items: [
    { title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { title: '优惠券核销', icon: 'coupon-o', to: '/m/merchant/coupons' }
  ] }
] : [
  { title: '日常经营', items: [
    { title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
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
].map(g => ({ ...g, items: g.items.filter(i => !isBasicFree.value || ['/m/merchant/orders','/m/merchant/products','/m/merchant/table-board'].includes(i.to)) })).filter(g => g.items.length))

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
  else if (target === 'payment') router.push('/m/merchant/quick-onboarding#payment')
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
.operations-page { padding: 14px 12px 68px; background: #f5f7fa; min-height: calc(100vh - 50px); box-sizing: border-box; }
.operations-page h1 { font-size: 20px; margin: 0 0 12px; }
.ops-card { padding: 12px; margin-bottom: 12px; border: 1px solid #e5eaf2; border-radius: 16px; background: #fff; }
.ops-head { display: flex; align-items: center; gap: 10px; }
.ops-head h2 { margin: 0; font-size: 15px; flex: 1; }
.text-link { flex: none; padding: 4px 0; border: 0; background: none; color: #2563eb; font-size: 13px; }
.ops-periods { display: flex; border: 1px solid #e5eaf2; border-radius: 10px; overflow: hidden; }
.ops-periods button { border: 0; background: #fff; padding: 6px 12px; color: #64748b; font-size: 13px; }
.ops-periods button.active { background: #2563eb; color: #fff; }
.ops-note { margin: 8px 0 0; color: #94a3b8; font-size: 11px; }
.ops-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; margin-top: 10px; }
.ops-grid.stale { opacity: .45; }
.ops-grid > div { padding: 10px; border: 1px solid #eef2f7; border-radius: 12px; min-width: 0; }
.ops-grid span, .ops-grid small { display: block; color: #64748b; font-size: 11px; }
.ops-grid strong { display: block; margin: 5px 0 3px; font-size: 17px; color: #0f172a; font-variant-numeric: tabular-nums; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ops-sub { margin: 14px 0 0; font-size: 13px; color: #334155; }
.ops-trend { display: flex; align-items: flex-end; gap: 8px; height: 84px; margin-top: 10px; border-bottom: 1px solid #e2e8f0; }
.ops-bar { flex: 1; height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 5px; color: #94a3b8; font-size: 10px; min-width: 0; }
.ops-bar i { display: block; width: min(28px, 80%); background: #93c5fd; border-radius: 4px 4px 0 0; }
.ops-bar:last-child i { background: #2563eb; }
.ops-reminders { list-style: none; margin: 8px 0 0; padding: 0; }
.ops-reminders li { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 9px 0; border-bottom: 1px solid #eef2f7; }
.ops-reminders strong { display: block; font-size: 14px; color: #0f172a; }
.ops-reminders small { color: #64748b; }
.table-overview { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; width: 100%; padding: 0; margin-top: 10px; border: 0; background: none; color: inherit; }
.table-overview span { padding: 10px 4px; border-radius: 10px; background: #f8fafc; text-align: center; }
.table-overview span.attention { background: #fff7f7; color: #991b1b; }
.table-overview strong, .table-overview small { display: block; }
.table-overview strong { font-size: 18px; font-variant-numeric: tabular-nums; }
.table-overview small { margin-top: 4px; color: #64748b; font-size: 11px; }
.quiet-strip { padding: 9px 12px; margin-top: 10px; border-radius: 12px; background: #f8fafc; color: #64748b; font-size: 13px; }
.inline-error { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-top: 10px; padding: 9px 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 12px; }
.inline-error button { flex: none; border: 0; background: none; color: #2563eb; }
.operations-group { margin-bottom: 20px; }
.operations-group h2 { font-size: 14px; color: #666; margin: 0 0 10px; }
.operations-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 10px; }
.operations-grid button { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 14px 4px; border: 1px solid #eee; border-radius: 12px; background: #fff; font-size: 13px; }
</style>
