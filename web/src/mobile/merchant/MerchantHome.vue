<template>
  <div class="merchant-home">
    <!-- 顶部区域 -->
    <div class="header">
      <div class="header-content">
        <div class="user-info">
          <van-image
            round
            width="48"
            height="48"
            :src="merchantInfo.avatar || defaultAvatar"
          />
          <div class="user-detail">
            <div class="user-name">{{ merchantInfo.name || '商家' }}</div>
            <div class="subscription-status">
              <van-tag :type="subscriptionStatus.type">
                {{ subscriptionStatus.text }}
              </van-tag>
            </div>
          </div>
        </div>
        <div class="header-actions">
          <van-button size="small" plain type="primary" @click="router.push('/m/merchant/subscription')">{{ isBasicFree ? '升级增长版' : '订阅状态 / 续费' }}</van-button>
            <van-icon v-if="canWrite" name="setting-o" size="24" @click="$router.push('/m/merchant/settings')" />
        </div>
      </div>
    </div>

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-container">
      <van-loading type="spinner" size="40px">加载中...</van-loading>
    </div>

    <template v-else>

      <van-cell-group v-if="canWrite" class="ai-entry">
        <van-cell
          title="商擎 AI 运营助手"
          label="经营洞察、营销文案与活动策划 · 增长版 · AI 服务尚未接入"
          icon="chat-o"
          is-link
          value="增长版"
          @click="router.push('/m/merchant/ai')"
        />
      </van-cell-group>

      <section v-if="isBasicFree" class="basic-diagnostic" aria-label="基础免费版经营诊断">
        <div class="basic-diagnostic-head">
          <div>
            <strong>基础经营诊断</strong>
            <p v-if="basicDiagnostics">系统记录的真实聚合数据；顾客仅显示累计人数，不展示名单。</p>
            <p v-else>诊断数据暂时无法读取，未用估算数字代替。</p>
          </div>
          <van-button size="small" type="primary" @click="router.push('/m/merchant/subscription')">升级增长版</van-button>
        </div>
        <div v-if="basicDiagnostics" class="basic-diagnostic-grid">
          <div><span>待核对收款</span><strong>{{ basicDiagnostics.pending_payment_confirmation_count }} 单</strong></div>
          <div><span>近30天有效订单</span><strong>{{ basicDiagnostics.recent_30d_order_count }} 单</strong></div>
          <div><span>近30天销售额</span><strong>{{ formatCents(basicDiagnostics.recent_30d_sales_amount) }}</strong></div>
          <div><span>已积累顾客</span><strong>{{ basicDiagnostics.accumulated_customer_count }} 人</strong></div>
        </div>
        <p v-if="basicDiagnostics" class="basic-diagnostic-note">{{ basicDiagnostics.range?.start }} 至 {{ basicDiagnostics.range?.end }}；销售额为已确认收款且金额大于 0，未扣退款。顾客名单、沉睡唤醒和经营分析属于增长版。</p>
      </section>

      <!-- 订单统计卡片 -->
      <section class="stats-section" aria-labelledby="order-stats-title">
        <div class="stats-heading">
          <div id="order-stats-title" class="section-title">订单与收款速览</div>
          <span class="stats-scope">快捷参考</span>
        </div>
        <p class="stats-note">按商家全部门店当前读取的最多 20 笔订单记录汇总（非全量）；订单数按创建时间，收款按付款确认时间统计且未扣退款；不含外部团购平台订单与核销数据。</p>
        <div v-if="orderSummaryStatus === 'loading'" class="skeleton-grid" role="status" aria-label="正在加载订单摘要">
          <div class="motion-skeleton skeleton-bar"></div>
          <div class="motion-skeleton skeleton-bar"></div>
          <div class="motion-skeleton skeleton-bar"></div>
          <div class="motion-skeleton skeleton-bar"></div>
        </div>
        <div v-else-if="orderSummaryStatus === 'error'" class="order-summary-state order-summary-error" role="alert">
          <span>订单摘要加载失败，暂时无法确认统计数据。</span>
          <van-button size="small" plain type="primary" @click="loadOrders">重试</van-button>
        </div>
        <van-grid v-else :column="2" :border="false">
          <van-grid-item>
            <div class="stat-item">
              <div class="stat-value">{{ stats.todayOrders }}</div>
              <div class="stat-label">今日订单</div>
            </div>
          </van-grid-item>
          <van-grid-item>
            <div class="stat-item">
              <div class="stat-value text-primary">{{ formatCents(stats.todayRevenue) }}</div>
              <div class="stat-label">今日确认收款</div>
            </div>
          </van-grid-item>
          <van-grid-item>
            <div class="stat-item">
              <div class="stat-value text-warning">{{ stats.pendingOrders }}</div>
              <div class="stat-label">待处理</div>
            </div>
          </van-grid-item>
          <van-grid-item>
            <div class="stat-item">
              <div class="stat-value text-danger">{{ stats.refundRequests }}</div>
              <div class="stat-label">有退款金额</div>
            </div>
          </van-grid-item>
        </van-grid>
        <button type="button" class="group-buy-link" @click="router.push('/m/merchant/group-buy')">
          <span>{{ isBasicFree ? '团购运营 · 增长版' : '团购链接与点击 · 仅统计外部跳转，不代表订单或收入' }}</span>
          <van-icon name="arrow" />
        </button>
      </section>

      <section v-if="canUseGrowth" class="period-section" aria-labelledby="mobile-period-title">
        <div class="period-heading">
          <div>
            <div id="mobile-period-title" class="section-title">经营同环比</div>
            <p>与上一等长周期对比；交易按确认收款时间，退款单列，净额已扣退款。</p>
          </div>
          <van-button size="small" plain type="primary" :loading="periodLoading" @click="loadPeriodComparisons">重试</van-button>
        </div>
        <div v-if="periodError" class="period-error" role="alert">{{ periodError }}</div>
        <div v-if="periodComparisons?.periods?.length" class="period-list">
          <article v-for="period in periodComparisons.periods" :key="period.key" class="period-card">
            <header><strong>{{ period.label }}</strong><span>{{ period.current_start_date }} 至 {{ period.current_end_date }}</span></header>
            <dl>
              <div><dt>交易额</dt><dd>{{ formatCents(period.trade_amount_cents.current) }}</dd><small :class="opsPeriodComparisonTone(period.trade_amount_cents)">{{ opsPeriodComparisonText(period.trade_amount_cents) }}</small></div>
              <div><dt>净额</dt><dd>{{ formatCents(period.net_amount_cents.current) }}</dd><small :class="opsPeriodComparisonTone(period.net_amount_cents)">{{ opsPeriodComparisonText(period.net_amount_cents) }}</small></div>
              <div><dt>订单</dt><dd>{{ period.order_count.current }} 单</dd><small :class="opsPeriodComparisonTone(period.order_count)">{{ opsPeriodComparisonText(period.order_count) }}</small></div>
              <div><dt>新顾客</dt><dd>{{ period.new_customers.current }} 人</dd><small :class="opsPeriodComparisonTone(period.new_customers)">{{ opsPeriodComparisonText(period.new_customers) }}</small></div>
              <div><dt>退款</dt><dd>{{ formatCents(period.refund_amount_cents.current) }}</dd><small :class="opsPeriodComparisonTone(period.refund_amount_cents, { lowerIsBetter: true })">{{ opsPeriodComparisonText(period.refund_amount_cents) }}</small></div>
            </dl>
          </article>
        </div>
        <div v-else-if="!periodLoading" class="period-empty">同环比数据暂未加载，可点击重试。</div>
      </section>

      <!-- 快捷入口 -->
      <div class="quick-section">
        <div class="section-title">日常管理</div>
        <van-grid :column="3" :gutter="10" icon-size="18">
          <van-grid-item icon="apps-o" text="桌台看板" @click="$router.push('/m/merchant/table-board')" />
          <van-grid-item icon="orders-o" text="订单" @click="$router.push('/m/merchant/orders')" />
          <van-grid-item icon="shop-o" text="商品" @click="$router.push('/m/merchant/products')" />
          <van-grid-item icon="coupon-o" :text="isBasicFree ? '优惠券·增长版' : '优惠券'" @click="$router.push('/m/merchant/coupons')" />
          <van-grid-item icon="friends-o" :text="isBasicFree ? '顾客·增长版' : '顾客'" @click="$router.push('/m/merchant/customers')" />
          <van-grid-item icon="wap-home-o" text="门店管理" @click="$router.push('/m/merchant/stores')" />
          <van-grid-item icon="passed" text="快速开通" @click="$router.push('/m/merchant/quick-onboarding')" />
          <van-grid-item v-if="canWrite" icon="setting-o" text="商家设置" @click="$router.push('/m/merchant/settings')" />
        </van-grid>
      </div>

      <!-- 待处理订单 -->
      <div class="pending-section">
        <div class="section-header">
          <span class="section-title">待处理订单</span>
          <van-tag v-if="orderSummaryStatus === 'ready' && pendingOrders.length" type="danger" size="medium">
            {{ stats.pendingOrders }} 单（当前读取记录）
          </van-tag>
        </div>

        <van-list v-if="orderSummaryStatus === 'ready'" finished>
          <div v-if="pendingOrders.length === 0" class="empty-pending">
            <van-empty description="暂无待处理订单" />
          </div>
          <van-card
            v-for="(order, index) in pendingOrders"
            :key="order.id"
            :title="`订单号: ${order.order_no}`"
            :desc="`${order.items?.length || 0} 件商品`"
            class="order-card motion-stagger-item"
            :style="{ '--motion-i': Math.min(index, 5) }"
            @click="viewOrder(order.id)"
          >
            <template #tags>
              <van-tag :type="getOrderType(order.status)">
                {{ getStatusText(order.status) }}
              </van-tag>
            </template>
            <template #num>
              <div class="order-price">{{ formatCents(order.total_amount ?? order.amount ?? 0) }}</div>
            </template>
            <template #footer>
              <van-button
                v-if="canWrite && order.status === 'payment_confirming'"
                size="mini"
                type="warning"
                @click.stop="confirmPayment(order.id)"
              >
                确认收款
              </van-button>
              <van-button
                v-if="canWrite && ['submitted', 'received'].includes(order.status) && (order.status === 'submitted' || isConfirmedPaid(order) || Number(order.total_amount ?? order.amount ?? 0) === 0)"
                size="mini"
                type="primary"
                @click.stop="acceptOrder(order.id)"
              >
                接单
              </van-button>
              <van-button
                v-if="canWrite && ['submitted', 'received', 'payment_confirming'].includes(order.status)"
                size="mini"
                type="danger"
                plain
                @click.stop="rejectOrder(order.id)"
              >
                拒单
              </van-button>
            </template>
          </van-card>
        </van-list>
        <div v-else-if="orderSummaryStatus === 'loading'" class="skeleton-list" role="status" aria-label="正在加载待处理订单">
          <div class="motion-skeleton skeleton-row"></div>
          <div class="motion-skeleton skeleton-row"></div>
        </div>
        <div v-else class="pending-order-state" role="alert">
          订单加载失败，无法确认是否有待处理订单。
        </div>

        <van-button
          v-if="orderSummaryStatus === 'ready' && pendingOrders.length > 0"
          block
          plain
          class="view-more"
          @click="$router.push('/m/merchant/orders')"
        >
          查看全部订单
        </van-button>
      </div>

      <!-- 本月订单与收款概览 -->
      <div class="overview-section">
        <div class="section-title">本月订单与收款</div>
        <div v-if="orderSummaryStatus === 'loading'" class="skeleton-grid" role="status" aria-label="正在加载本月订单与收款">
          <div class="motion-skeleton skeleton-bar"></div>
          <div class="motion-skeleton skeleton-bar"></div>
        </div>
        <div v-else-if="orderSummaryStatus === 'error'" class="order-summary-state order-summary-error" role="alert">
          订单摘要加载失败，请点击上方重试。
        </div>
        <van-grid v-else :column="2" :gutter="10">
          <van-grid-item>
            <div class="overview-card">
              <div class="overview-value">{{ stats.monthOrders }}</div>
              <div class="overview-label">本月订单</div>
            </div>
          </van-grid-item>
          <van-grid-item>
            <div class="overview-card">
              <div class="overview-value text-primary">{{ formatCents(stats.monthRevenue) }}</div>
              <div class="overview-label">本月确认收款</div>
            </div>
          </van-grid-item>
        </van-grid>
      </div>

    </template>

    <!-- 退款弹窗 -->
    <van-dialog
      v-model:show="showRejectDialog"
      title="拒单原因"
      show-cancel-button
      @confirm="confirmReject"
    >
      <van-field
        v-model="rejectReason"
        type="textarea"
        placeholder="请输入拒单原因"
        rows="3"
      />
    </van-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast } from 'vant'
import {
  fetchMerchantBasicDiagnostics,
  fetchMerchantInfo,
  fetchMerchantSubscription,
  fetchMerchantOrders,
  acceptMerchantOrder,
  confirmMerchantOrderPayment,
  closeMerchantOrder,
  fetchOpsPeriodComparisons
} from '@/api/modules'
import { mobileMerchantSubscriptionState, mobileSubscriptionActions } from '@/utils/mobileMerchantSubscription'
import { formatCents } from '@/utils/productPricing'
import { animateCountUp } from '@/utils/countUp'
import { opsPeriodComparisonText, opsPeriodComparisonTone } from '@/utils/opsDashboard'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'

const router = useRouter()

const loading = ref(true)
const merchantInfo = ref({})
const subscription = ref(null)
const orders = ref([])
const orderSummaryStatus = ref('loading')
const periodComparisons = ref(null)
const periodLoading = ref(false)
const periodError = ref('')
const basicDiagnostics = ref(null)
const confirmingPaymentIds = ref(new Set())
const stats = ref({
  todayOrders: 0,
  todayRevenue: 0,
  pendingOrders: 0,
  refundRequests: 0,
  monthOrders: 0,
  monthRevenue: 0,
  totalProducts: 0
})
const showRejectDialog = ref(false)
const currentRejectOrderId = ref(null)
const rejectReason = ref('')

const defaultAvatar = computed(() => merchantAvatarDataUri(merchantInfo.value.name))

const subscriptionStatus = computed(() => {
  const state = mobileMerchantSubscriptionState(subscription.value)
  if (state === 'active') return { type: 'success', text: '增长版服务中' }
  if (state === 'free') return { type: 'primary', text: '基础免费版' }
  if (state === 'expired') return { type: 'warning', text: '已过期 · 只读' }
  if (state === 'paused') return { type: 'danger', text: '业务已暂停' }
  return { type: 'default', text: '状态待确认' }
})
const subscriptionState = computed(() => mobileMerchantSubscriptionState(subscription.value))
const canWrite = computed(() => mobileSubscriptionActions(subscriptionState.value).canWriteBusiness)
const isBasicFree = computed(() => mobileSubscriptionActions(subscriptionState.value).isBasicFree)
const canUseGrowth = computed(() => mobileSubscriptionActions(subscriptionState.value).canUseGrowth)

const pendingOrders = computed(() => {
  return orders.value.filter(o => ['pending', 'failed', 'payment_confirming', 'submitted', 'received'].includes(o.status)).slice(0, 5)
})

// Count Up：六个看板数字 300ms 内从当前值滚动到新值（Ease Out）。
// 刷新（接单/确认收款后重算）也一样滚动；减少动态设置时 animateCountUp 直接跳到目标值。
const statCancelFns = []
function animateStatsTo(targets) {
  statCancelFns.forEach((cancel) => cancel())
  statCancelFns.length = 0
  for (const [key, target] of Object.entries(targets)) {
    const from = Number(stats.value[key]) || 0
    statCancelFns.push(animateCountUp({
      from,
      to: target,
      onUpdate: (value) => { stats.value[key] = Math.round(value) }
    }))
  }
}
const isConfirmedPaid = (order) => Boolean(order?.paid_at) && Number(order.total_amount ?? order.amount ?? 0) > 0

function getOrderType(status) {
  const typeMap = {
    pending: 'warning',
    failed: 'danger',
    payment_confirming: 'warning',
    submitted: 'primary',
    received: 'primary',
    accepted: 'primary',
    preparing: 'primary',
    completed: 'success',
    closed: 'default'
  }
  return typeMap[status] || 'default'
}

function getStatusText(status) {
  const textMap = {
    pending: '待付款',
    failed: '支付失败',
    payment_confirming: '待确认收款',
    submitted: '已提交/后结算',
    received: '已收款待接单',
    accepted: '已接单',
    preparing: '制作中',
    completed: '已完成',
    closed: '已关闭'
  }
  return textMap[status] || status
}

function viewOrder(id) {
  router.push(`/m/merchant/orders/${id}`)
}

async function acceptOrder(id) {
  try {
    await acceptMerchantOrder(id)
    showSuccessToast('已接单')
    loadOrders()
  } catch (e) {
    showFailToast(e.response?.data?.message || '操作失败')
  }
}

async function confirmPayment(order) {
  const id = order?.id
  if (!id || confirmingPaymentIds.value.has(id)) return
  confirmingPaymentIds.value = new Set([...confirmingPaymentIds.value, id])
  try {
    await confirmMerchantOrderPayment(id)
    showSuccessToast('已按门店核对结果确认收款')
    await loadOrders()
  } catch (e) {
    showFailToast(e.response?.data?.message || '确认收款失败，请刷新订单状态后重试')
  } finally {
    const next = new Set(confirmingPaymentIds.value)
    next.delete(id)
    confirmingPaymentIds.value = next
  }
}

async function loadPeriodComparisons() {
  if (!canUseGrowth.value || periodLoading.value) return
  periodLoading.value = true
  try {
    const res = await fetchOpsPeriodComparisons()
    periodComparisons.value = res?.data || null
    periodError.value = ''
  } catch {
    periodError.value = periodComparisons.value
      ? '同环比刷新失败，当前显示上一次成功读取的数据，请检查网络后重试。'
      : '同环比加载失败，请检查网络后重试。'
  } finally {
    periodLoading.value = false
  }
}

function rejectOrder(id) {
  currentRejectOrderId.value = id
  rejectReason.value = ''
  showRejectDialog.value = true
}

async function confirmReject() {
  if (!rejectReason.value.trim()) {
    showToast('请输入拒单原因')
    return
  }
  try {
    await closeMerchantOrder(currentRejectOrderId.value)
    showSuccessToast('已拒单')
    loadOrders()
  } catch (e) {
    showFailToast(e.response?.data?.message || '操作失败')
  }
}

async function loadMerchantInfo() {
  let subRes
  try {
    subRes = await fetchMerchantSubscription()
  } catch {
    await router.replace('/m/merchant/subscription')
    return false
  }
  subscription.value = subRes?.data || null
  const state = mobileMerchantSubscriptionState(subscription.value)
  if (!mobileSubscriptionActions(state).canReadBusiness) {
    await router.replace('/m/merchant/subscription')
    return false
  }
  try {
    const infoRes = await fetchMerchantInfo().catch(() => ({ data: {} }))
    merchantInfo.value = infoRes.data?.merchant || infoRes.data || {}
  } catch (e) {
    console.error('加载商家信息失败:', e)
  }
  return true
}

async function loadOrders() {
  orderSummaryStatus.value = 'loading'
  try {
    const res = await fetchMerchantOrders({ status: '', page: 1, page_size: 20 })
    const orderList = Array.isArray(res?.data?.list)
      ? res.data.list
      : (Array.isArray(res?.data?.items) ? res.data.items : (Array.isArray(res?.data) ? res.data : null))
    if (!orderList) throw new Error('订单接口未返回有效列表')
    orders.value = orderList

    // 计算统计数据
    const today = new Date().toDateString()
    const monthStart = new Date(new Date().getFullYear(), new Date().getMonth(), 1)

    let todayOrders = 0
    let todayRevenue = 0
    let pendingOrders = 0
    let refundRequests = 0
    let monthOrders = 0
    let monthRevenue = 0

    orders.value.forEach(order => {
      const orderDate = new Date(order.created_at)
      if (orderDate.toDateString() === today) {
        todayOrders++
      }
      if (orderDate >= monthStart) {
        monthOrders++
      }
      const paidDate = order.paid_at ? new Date(order.paid_at) : null
      const payable = Number(order.total_amount ?? order.amount ?? 0)
      if (paidDate && payable > 0) {
        if (paidDate.toDateString() === today) todayRevenue += payable
        if (paidDate >= monthStart) monthRevenue += payable
      }
      if (['pending', 'failed', 'payment_confirming', 'submitted', 'received'].includes(order.status)) {
        pendingOrders++
      }
      if (Number(order.refunded_amount || 0) > 0) {
        refundRequests++
      }
    })

    animateStatsTo({ todayOrders, todayRevenue, pendingOrders, refundRequests, monthOrders, monthRevenue })
    orderSummaryStatus.value = 'ready'
  } catch (e) {
    console.error('加载订单失败:', e)
    orderSummaryStatus.value = 'error'
  }
}

async function loadBasicDiagnostics() {
  if (!isBasicFree.value) return
  try {
    const res = await fetchMerchantBasicDiagnostics()
    basicDiagnostics.value = res?.data || null
  } catch {
    basicDiagnostics.value = null
  }
}

onMounted(async () => {
  loading.value = true
  const canLoadBusinessData = await loadMerchantInfo()
  if (canLoadBusinessData) await Promise.all([loadOrders(), loadPeriodComparisons(), loadBasicDiagnostics()])
  loading.value = false
})
</script>

<style scoped>
.merchant-home {
  min-height: 100vh;
  background: #f7f8fa;
  padding-bottom: 60px;
}

.header {
  background: #2563eb;
  padding: 20px 16px;
  color: white;
}

.header-content {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.header-actions { display: flex; align-items: center; gap: 10px; }

.ai-entry { margin: 12px 16px; overflow: hidden; border: 1px solid #cfe4ff; border-radius: 12px; }
.ai-entry :deep(.van-cell) { background: #fff; }

.user-info {
  display: flex;
  align-items: center;
  gap: 12px;
}

.user-name {
  font-size: 18px;
  font-weight: 600;
  margin-bottom: 4px;
}

.loading-container {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 50vh;
}

.stats-section {
  background: white;
  margin: 12px 16px;
  border-radius: 12px;
  padding: 16px;
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.05);
}
.stats-heading { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.stats-heading .section-title { margin-bottom: 0; }
.stats-scope { flex: 0 0 auto; color: #969799; font-size: 10px; }
.stats-note { margin: 8px 0 10px; color: #969799; font-size: 11px; line-height: 1.5; }
.group-buy-link { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; margin-top: 12px; padding: 12px 0 0; border: 0; border-top: 1px solid #eef2f3; background: none; color: #646566; font-size: 12px; line-height: 1.5; text-align: left; cursor: pointer; }
.order-summary-state, .pending-order-state { display: flex; align-items: center; justify-content: center; gap: 8px; padding: 16px 8px; color: #969799; font-size: 12px; line-height: 1.5; text-align: center; }
.order-summary-error { flex-wrap: wrap; color: #b44b3d; }

/* 骨架屏占位：与对应内容同尺寸，Shimmer 高光在 mobile.css 的 .motion-skeleton 里。 */
.skeleton-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.skeleton-bar { height: 56px; }
.skeleton-list { display: grid; gap: 12px; }
.skeleton-row { height: 88px; }

.stat-item {
  text-align: center;
}

.stat-value {
  font-size: 20px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  margin-bottom: 4px;
}

.text-primary {
  color: #2563eb;
}

.text-warning {
  color: #ff976a;
}

.text-danger {
  color: #ee0a24;
}

.stat-label {
  font-size: 12px;
  color: #969799;
}

.period-section { background: white; margin: 12px 16px; border-radius: 12px; padding: 16px; box-shadow: 0 2px 10px rgba(0, 0, 0, 0.05); }
.period-heading { display: flex; justify-content: space-between; gap: 12px; align-items: flex-start; }
.period-heading .section-title { margin-bottom: 4px; }
.period-heading p { margin: 0; color: #969799; font-size: 11px; line-height: 1.5; }
.period-error { margin-top: 12px; padding: 10px; border-radius: 8px; background: #fff7e8; color: #8a5b13; font-size: 12px; line-height: 1.5; }
.period-list { display: grid; gap: 12px; margin-top: 12px; }
.period-card { padding: 12px; border-radius: 10px; background: #f7f8fa; }
.period-card header { display: flex; justify-content: space-between; gap: 12px; margin-bottom: 10px; font-size: 13px; }
.period-card header span { color: #969799; font-size: 11px; }
.period-card dl { display: grid; gap: 8px; margin: 0; }
.period-card dl div { display: grid; grid-template-columns: 1fr auto; gap: 2px 12px; }
.period-card dt { color: #646566; font-size: 13px; }
.period-card dd { margin: 0; font-weight: 600; font-variant-numeric: tabular-nums; }
.period-card small { grid-column: 1 / -1; color: #969799; font-size: 11px; }
.period-card .positive { color: #15803d; }
.period-card .negative { color: #dc2626; }
.period-empty { padding: 16px 0 4px; color: #969799; font-size: 12px; text-align: center; }
.quick-section {
  background: white;
  margin: 12px 16px;
  border-radius: 12px;
  padding: 16px;
}

.section-title {
  font-size: 16px;
  font-weight: 600;
  margin-bottom: 12px;
}

.pending-section {
  background: white;
  margin: 12px 16px;
  border-radius: 12px;
  padding: 16px;
}

.section-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}

.empty-pending {
  padding: 20px 0;
}

.order-card {
  margin-bottom: 12px;
  border-radius: 4px;
}

.order-price {
  font-size: 16px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  color: #ee0a24;
}

.view-more {
  margin-top: 12px;
}

.overview-section {
  background: white;
  margin: 12px 16px;
  border-radius: 12px;
  padding: 16px;
}

.overview-card {
  background: #f7f8fa;
  border-radius: 4px;
  padding: 16px;
  text-align: center;
}

.overview-value {
  font-size: 20px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  margin-bottom: 4px;
}

.overview-label {
  font-size: 12px;
  color: #969799;
}
.basic-diagnostic{margin:12px;padding:14px;border:1px solid #bfdbfe;border-radius:14px;background:#eff6ff}.basic-diagnostic-head{display:flex;justify-content:space-between;gap:12px;align-items:flex-start}.basic-diagnostic-head strong{font-size:16px}.basic-diagnostic-head p,.basic-diagnostic-note{margin:5px 0 0;color:#64748b;font-size:12px;line-height:1.55}.basic-diagnostic-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px;margin-top:12px}.basic-diagnostic-grid div{padding:12px;border-radius:10px;background:#fff}.basic-diagnostic-grid span{display:block;color:#64748b;font-size:12px}.basic-diagnostic-grid strong{display:block;margin-top:5px;font-size:18px}
</style>
