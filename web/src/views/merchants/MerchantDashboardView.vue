<template>
  <div class="merchant-dashboard">
    <!-- 区1 顶部：标题/门店/日期/更新/刷新 -->
    <PageHeader title="经营概览" description="实时了解门店经营情况">
      <template #actions>
        <el-select v-model="storeId" class="store-select" placeholder="全部门店" @change="load">
          <el-option label="全部门店" :value="0" />
          <el-option v-for="s in stores" :key="s.id" :label="s.name" :value="s.id" />
        </el-select>
        <el-segmented v-model="period" :options="periodOptions" @change="onPeriod" />
        <el-date-picker v-if="period === 'custom'" v-model="customRange" type="daterange" value-format="YYYY-MM-DD"
          start-placeholder="开始日期" end-placeholder="结束日期" class="range-picker" @change="load" />
        <span v-if="data?.updated_at" class="updated">更新于 {{ data.updated_at.slice(11) }}</span>
        <el-button type="primary" plain :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="error" type="error" :closable="false" show-icon title="经营数据加载失败" :description="error">
      <template #default><el-button size="small" @click="load">重试</el-button></template>
    </el-alert>

    <el-skeleton :loading="firstLoading" animated :rows="8">
      <template v-if="data">
        <!-- 区2 核心指标四卡 + 客单次级 -->
        <section class="core-grid" aria-label="核心经营指标">
          <article class="core-card">
            <span>订单金额</span><strong>{{ money(summary.trade_cents) }}</strong>
            <small>系统确认交易 L1，渠道验证未接入</small>
          </article>
          <article class="core-card">
            <span>有效订单数</span><strong>{{ summary.order_count }} 单</strong>
            <small>客单价 {{ summary.order_count ? money(summary.avg_order_cents) : '暂无' }}</small>
          </article>
          <article class="core-card">
            <span>系统记录退款金额</span><strong>{{ money(summary.refund_cents) }}</strong>
            <small>{{ summary.refund_count }} 笔 · 商家登记与来源未核实</small>
          </article>
          <article class="core-card">
            <span>系统记录净额</span><strong>{{ money(summary.net_cents) }}</strong>
            <small>L1 扣除 R1，非渠道到账</small>
          </article>
        </section>

        <!-- 区3 趋势主空间 + 区4 运营状态辅助 -->
        <section class="main-row">
          <article class="panel trend-panel">
            <header><h2>近 7 日订单金额走势</h2>
              <el-button v-if="canUseGrowth" text type="primary" @click="router.push('/merchant/ops-dashboard?tab=daily')">查看经营分析</el-button>
            </header>
            <div v-if="trendHasData" class="trend-chart">
              <svg viewBox="0 0 640 200" preserveAspectRatio="none" role="img" aria-label="近七日订单金额折线图">
                <polyline :points="trendPoints" fill="none" stroke="#2563eb" stroke-width="2.5" />
                <circle v-for="(p, i) in trendDots" :key="i" :cx="p.x" :cy="p.y" :r="i === trendDots.length - 1 ? 5 : 3"
                  :fill="i === trendDots.length - 1 ? '#2563eb' : '#93c5fd'"><title>{{ p.title }}</title></circle>
              </svg>
              <div class="trend-labels"><span v-for="d in data.trend" :key="d.date">{{ d.date.slice(5) }}</span></div>
            </div>
            <p v-else class="empty">近 7 日暂无系统确认交易，产生订单后这里会显示走势。</p>
          </article>

          <article class="panel ops-panel">
            <header><h2>门店运营状态</h2></header>
            <button type="button" class="ops-row" @click="router.push('/merchant/table-board')">
              <span>使用中桌台</span><strong>{{ ops.tables_in_use }} / {{ ops.tables_total }}</strong>
            </button>
            <button type="button" class="ops-row" @click="router.push('/merchant/orders')">
              <span>待处理订单</span><strong>{{ ops.pending_orders }} 单</strong>
            </button>
            <p v-if="!ops.tables_total" class="empty">尚未配置桌台，可在门店管理中添加。</p>
            <div class="ops-links">
              <el-button text type="primary" @click="router.push('/merchant/table-board')">桌台看板</el-button>
              <el-button text type="primary" @click="router.push('/merchant/orders')">订单管理</el-button>
            </div>
          </article>
        </section>

        <!-- 区5 经营提醒 + 近期动态 -->
        <section class="panel remind-panel">
          <header><h2>经营提醒</h2></header>
          <ul v-if="data.reminders.length" class="remind-list">
            <li v-for="r in data.reminders" :key="r.key">
              <div><strong>{{ r.title }} · {{ r.count }}</strong><small>{{ r.detail }}</small></div>
              <el-button size="small" plain type="primary" @click="goTarget(r.target)">去处理</el-button>
            </li>
          </ul>
          <p v-else class="empty">当前没有需要处理的提醒。</p>
          <template v-if="data.recent.length">
            <h3 class="recent-title">近期动态</h3>
            <ul class="recent-list">
              <li v-for="(r, i) in data.recent" :key="i"><span>{{ r.title }}</span><small>{{ r.detail }}</small><time>{{ r.time }}</time></li>
            </ul>
          </template>
        </section>

        <section v-if="growthHook" class="growth-hook" data-testid="growth-hook">
          <button type="button" class="growth-hook-main" @click="openGrowthHook"><strong>{{ growthHook.title }}</strong><span>{{ growthHook.text }}</span></button>
          <button type="button" aria-label="关闭升级提示" @click="closeGrowthHook">×</button>
        </section>
      </template>
    </el-skeleton>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchMerchantBasicDiagnostics, fetchMerchantOverview, fetchMerchantStores, recordMerchantAnalyticsEvent } from '../../api/modules'
import PageHeader from '../../components/design/PageHeader.vue'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantSubscriptionAccessState, merchantSubscriptionActions } from '../../utils/merchantSubscriptionState'
import { growthHookFromDiagnostics, hookDismissedRecently, dismissGrowthHook } from '../../utils/growthHook'

const router = useRouter()
const authStore = useMerchantAuthStore()
const accessState = computed(() => merchantSubscriptionAccessState(authStore.merchant || {}))
const isBasicFree = computed(() => merchantSubscriptionActions(accessState.value).isBasicFree)
const canUseGrowth = computed(() => merchantSubscriptionActions(accessState.value).canUseGrowth)

const loading = ref(false)
const firstLoading = ref(true)
const error = ref('')
const data = ref(null)
const stores = ref([])
const storeId = ref(0)
const period = ref('today')
const customRange = ref(null)
const periodOptions = [
  { label: '今日', value: 'today' },
  { label: '昨日', value: 'yesterday' },
  { label: '自定义', value: 'custom' }
]
const basicDiagnostics = ref(null)
const hookDismissed = ref(false)
const growthHook = computed(() => { const hook = isBasicFree.value ? growthHookFromDiagnostics(basicDiagnostics.value) : null; return hook && !hookDismissed.value && !hookDismissedRecently(window.localStorage, hook.source) ? hook : null })
const openGrowthHook = () => { const hook = growthHook.value; if (hook) recordMerchantAnalyticsEvent('hook_click', hook.source); router.push({ path: '/merchant/subscription', query: { source: hook?.source || 'dashboard' } }) }
const closeGrowthHook = () => { if (!growthHook.value) return; dismissGrowthHook(window.localStorage, growthHook.value.source); recordMerchantAnalyticsEvent('hook_dismiss', growthHook.value.source); hookDismissed.value = true }

const summary = computed(() => data.value?.summary || {})
const ops = computed(() => data.value?.operations || {})
const money = (v) => `¥${(Number(v || 0) / 100).toFixed(2)}`
const trendHasData = computed(() => (data.value?.trend || []).some((d) => Number(d.trade_cents || 0) > 0))
const trendDots = computed(() => {
  const rows = data.value?.trend || []
  const max = Math.max(...rows.map((d) => Number(d.trade_cents || 0)), 1)
  return rows.map((d, i) => ({
    x: rows.length > 1 ? 24 + i * (592 / (rows.length - 1)) : 320,
    y: 176 - (Number(d.trade_cents || 0) / max) * 140,
    title: `${d.date} ${money(d.trade_cents)} · ${d.order_count} 单`
  }))
})
const trendPoints = computed(() => trendDots.value.map((p) => `${p.x},${p.y}`).join(' '))

const goTarget = (target) => {
  if (target === 'finance') router.push(isBasicFree.value ? '/merchant/subscription' : '/merchant/finance')
  else if (target === 'payment') router.push('/merchant/payment-settings')
  else if (target === 'tables') router.push('/merchant/table-board')
  else router.push('/merchant/orders')
}
const onPeriod = () => { if (period.value !== 'custom' || customRange.value) load() }

const load = async () => {
  loading.value = true
  error.value = ''
  try {
    const params = { period: period.value, store_id: storeId.value || undefined }
    if (period.value === 'custom') {
      if (!customRange.value?.length) return
      params.start_date = customRange.value[0]
      params.end_date = customRange.value[1]
    }
    const [res, diagRes] = await Promise.all([
      fetchMerchantOverview(params),
      isBasicFree.value ? fetchMerchantBasicDiagnostics().catch(() => null) : Promise.resolve(null)
    ])
    data.value = res.data
    basicDiagnostics.value = diagRes?.data || null
    const hook = isBasicFree.value ? growthHookFromDiagnostics(basicDiagnostics.value) : null
    if (hook && !hookDismissedRecently(window.localStorage, hook.source)) recordMerchantAnalyticsEvent('hook_impression', hook.source)
  } catch (e) {
    error.value = e?.response?.data?.message || '请稍后重试，或检查网络连接。'
  } finally {
    loading.value = false
    firstLoading.value = false
  }
}

onMounted(async () => {
  try {
    const res = await fetchMerchantStores({ page: 1, page_size: 100 })
    stores.value = res?.data?.list || []
  } catch { stores.value = [] }
  load()
})
</script>

<style scoped>
.merchant-dashboard{display:grid;gap:16px;font-variant-numeric:tabular-nums}
.store-select{width:150px}.range-picker{width:260px}.updated{color:var(--muted);font-size:12px;white-space:nowrap}
.core-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px}
.core-card{background:#fff;border:1px solid var(--border);border-radius:12px;padding:20px}
.core-card span{display:block;color:var(--muted);font-size:13px}
.core-card strong{display:block;margin:10px 0 8px;font-size:30px;line-height:1.1;color:#0f172a;font-weight:650}
.core-card small{color:var(--muted);font-size:12px;line-height:1.5}
.main-row{display:grid;grid-template-columns:minmax(0,2.2fr) minmax(260px,1fr);gap:16px;align-items:stretch}
.panel{background:#fff;border:1px solid var(--border);border-radius:12px;padding:18px 20px}
.panel header{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:12px}
.panel h2{margin:0;font-size:16px;color:#0f172a;font-weight:600}
.trend-chart svg{width:100%;height:200px;display:block}
.trend-labels{display:flex;justify-content:space-between;color:var(--muted);font-size:12px;padding:6px 8px 0}
.ops-row{width:100%;display:flex;justify-content:space-between;align-items:center;padding:14px 2px;background:none;border:0;border-bottom:1px solid #eef2f7;cursor:pointer;font:inherit;color:#334155}
.ops-row strong{font-size:20px;color:#0f172a}
.ops-links{display:flex;gap:4px;margin-top:10px}
.empty{color:var(--muted);font-size:13px;line-height:1.7;margin:8px 0}
.remind-list,.recent-list{list-style:none;margin:0;padding:0;display:grid}
.remind-list li{display:flex;justify-content:space-between;align-items:center;gap:16px;padding:12px 2px;border-bottom:1px solid #eef2f7}
.remind-list strong{display:block;color:#0f172a;font-size:14px}.remind-list small{color:var(--muted)}
.recent-title{margin:16px 0 4px;font-size:14px;color:#0f172a}
.recent-list li{display:grid;grid-template-columns:110px 1fr auto;gap:12px;padding:8px 2px;border-bottom:1px solid #f5f7fa;font-size:13px;color:#334155}
.recent-list small{color:var(--muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.recent-list time{color:var(--muted)}
.growth-hook{display:flex;gap:8px;padding:12px;border:1px solid #bfdbfe;border-radius:12px;background:#eff6ff}
.growth-hook-main{flex:1;text-align:left;border:0;background:transparent;display:grid;gap:4px;color:#1e3a8a;cursor:pointer}
.growth-hook>button:last-child{border:0;background:transparent;font-size:18px;color:#64748b;cursor:pointer}
@media(max-width:1100px){.core-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.main-row{grid-template-columns:1fr}}
@media(max-width:640px){.core-grid{grid-template-columns:1fr}.store-select{width:130px}.range-picker{width:100%}}
</style>
