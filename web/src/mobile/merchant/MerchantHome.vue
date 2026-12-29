<template>
  <div class="merchant-home" :class="{ 'growth-home': canUseGrowth }">
    <header class="merchant-header assistant-hero">
      <div class="hero-glow" aria-hidden="true"></div>
      <div class="hero-top">
        <div class="hero-greeting">
          <p>{{ greeting }}，今天门店怎么样？</p>
          <span v-if="canUseGrowth">我为你整理了今日经营简报<template v-if="alertConfirmed">和 {{ alertTotal }} 项待处理</template></span>
          <span v-else>今日经营与待处理事项都在这里</span>
        </div>
        <div class="hero-robot" aria-hidden="true"><i></i><b></b></div>
      </div>
      <div class="merchant-identity">
        <van-image round width="28" height="28" :src="merchantInfo.avatar || defaultAvatar" />
        <div class="merchant-copy">
          <h1>{{ merchantInfo.name || '商家' }}</h1>
          <van-tag :type="subscriptionStatus.type" plain>{{ subscriptionStatus.text }}</van-tag>
          <p v-if="isStaff" class="staff-subscription">{{ staffSubscription.expiryText || '订阅状态只读' }}</p>
        </div>
      </div>
      <button v-if="!isStaff && !isBasicFree" type="button" class="subscription-link" @click="router.push('/m/merchant/subscription')">订阅 / 续费 ›</button>
    </header>

    <section v-if="maintenanceNotice" class="layout-notice" role="status">
      <strong>{{ maintenanceNotice.title }}</strong>
      <span>{{ maintenanceNotice.expected_impact }}</span>
    </section>

    <div v-if="loading" class="loading-container"><van-loading type="spinner" size="36px">加载中...</van-loading></div>

    <main v-else class="home-sections">
      <section v-if="onboardingGuide" class="home-card onboarding-guide" data-testid="home-onboarding-guide">
        <div>
          <strong>先完成门店开通</strong>
          <p>{{ onboardingGuide.text }}</p>
        </div>
        <van-button size="small" type="primary" @click="router.push(onboardingGuide.path)">去快速开通</van-button>
      </section>
      <section class="home-card brief-card" data-home-section="orders" aria-labelledby="home-orders-title">
        <div class="card-head brief-head">
          <h2 id="home-orders-title">📊 今日经营简报</h2><span class="brief-date">{{ todayLabel }}</span><span class="scope-tag">全部门店</span>
          <button type="button" class="text-link" aria-label="统计口径说明" @click="showCaliber = !showCaliber">ⓘ</button>
          <button type="button" class="text-link" @click="router.push('/m/merchant/orders')">全部订单</button>
        </div>

        <p v-if="!canUseGrowth && todayMetricStatus === 'ready' && alertConfirmed" class="brief-line">{{ briefPendingText(alertTotal) }}</p>
        <p v-else-if="!canUseGrowth && todayMetricStatus === 'ready'" class="brief-line">订单提醒数据暂不可用，不能确认待处理订单情况。</p>
        <p v-else-if="!canUseGrowth && todayMetricStatus !== 'loading'" class="brief-line">经营数据暂时不足，不生成结论。</p>
        <p v-if="showCaliber" class="brief-line">统计口径：今日自然日、全部门店系统记录；系统确认交易按系统记录统计，不代表渠道实际到账。</p>
        <div v-if="homeDataStale" class="inline-error" role="alert"><span>首页数据刷新失败，当前显示上一次数据，可能已过期</span><button type="button" @click="refreshHome">重试</button></div>
        <button v-if="alertConfirmed && alertTotal > 0" type="button" class="pending-strip" data-testid="merchant-order-alert-banner" @click="openLatestAlert">
          <strong>待处理 {{ alertTotal }} 单</strong>
          <span>{{ alertCategoryText }}</span>
          <van-icon name="arrow" />
        </button>
        <div v-else-if="alertConnectionError" class="inline-error" role="alert">
          <span>订单提醒暂时无法读取</span>
          <button type="button" :disabled="alertRefreshing" @click="refreshAlerts">{{ alertRefreshing ? '重试中…' : '重试' }}</button>
        </div>
        <div v-else-if="alertConfirmed && !canUseGrowth" class="quiet-strip">当前没有待处理订单</div>
        <div v-else class="quiet-strip">订单提醒数据暂不可用</div>

        <div class="metric-grid" :aria-busy="todayMetricStatus === 'loading'">
          <div><strong>{{ todayDisplay.ordersText }}</strong><span>今日订单</span></div>
          <div v-if="!isStaff"><strong v-if="todayDisplay.revenueCents !== null">{{ formatCents(stats.todayRevenue) }}</strong><strong v-else>—</strong><span>系统确认交易</span></div><div v-else><strong>{{ alertConfirmed ? '已同步' : '暂不可用' }}</strong><span>订单提醒</span></div>
          <div><strong>{{ paymentConfirmationText }}</strong><span>待核对</span></div>
          <div><strong>{{ acceptanceFulfillmentText }}</strong><span>待接/制作</span></div>
        </div>
        <div v-if="todayDisplay.note" class="inline-error" role="alert">
          <span>{{ todayDisplay.note }}</span>
          <button v-if="!isStaff" type="button" @click="loadTodaySummary">重试</button>
        </div>
        <div v-if="orderSummaryStatus === 'error'" class="inline-error" role="alert">
          <span>订单摘要加载失败{{ orders.length ? '，显示上一次数据' : '' }}</span>
          <button type="button" @click="loadOrders">重试</button>
        </div>

        <div v-if="isBasicFree && basicDiagnostics" class="basic-line">
          <span>近30天 {{ basicDiagnostics.recent_30d_order_count }} 单 · {{ formatCents(basicDiagnostics.recent_30d_sales_amount) }}</span>
          <span>已积累顾客 {{ basicDiagnostics.accumulated_customer_count }} 人</span>
          <span v-if="basicDiagnostics.dormant_customer_count">沉睡 {{ basicDiagnostics.dormant_customer_count }} 人</span>
        </div>
        <div v-if="growthHook" class="growth-hook" data-testid="growth-hook">
          <button type="button" class="growth-hook-main" @click="openGrowthHook">
            <strong>{{ growthHook.title }}</strong><span>{{ growthHook.text }}</span>
          </button>
          <button type="button" aria-label="关闭升级提示" @click="closeGrowthHook">×</button>
        </div>

        <div v-if="pendingOrders.length && !canUseGrowth" class="pending-list">
          <article v-for="order in pendingOrders" :key="order.id" class="pending-row" @click="viewOrder(order.id)">
            <div class="pending-main">
              <strong>{{ order.table_label || (order.table_no ? `${order.table_no}号桌` : '扫码订单') }}</strong>
              <span>{{ getStatusText(order.status) }} · {{ order.items?.length || 0 }} 件</span>
            </div>
            <strong class="pending-amount">{{ formatCents(order.total_amount ?? order.amount ?? 0) }}</strong>
            <div class="pending-actions" @click.stop>
              <van-button v-if="canWrite && canConfirmMerchantPayment(order)" size="mini" type="warning" :loading="orderGuard.busy(order.id)" :disabled="orderGuard.busy(order.id)" @click="confirmPayment(order)">确认收款</van-button>
              <button v-if="actions.orders.reject && canRejectMerchantOrder(order)" type="button" class="reject-link" :disabled="orderGuard.busy(order.id)" @click="rejectOrder(order.id)">拒单</button>
              <van-button v-if="canWrite && ['submitted', 'received'].includes(order.status) && (order.status === 'submitted' || isConfirmedPaid(order) || Number(order.total_amount ?? order.amount ?? 0) === 0)" size="mini" type="primary" :loading="orderGuard.busy(order.id)" :disabled="orderGuard.busy(order.id)" @click="acceptOrder(order.id)">接单</van-button>
              <van-icon v-if="!canWrite || (!canConfirmMerchantPayment(order) && !['submitted', 'received'].includes(order.status))" name="arrow" />
            </div>
          </article>
        </div>
      </section>

      <section v-if="canUseGrowth" class="home-card" data-home-section="ai">
        <div class="goal-card">
          <div class="goal-head"><strong>◎ 本月营业额目标</strong><button type="button" class="text-link" aria-label="目标口径说明" @click="showGoalCaliber = !showGoalCaliber">ⓘ</button><button type="button" class="text-link" @click="openGoalEditor">{{ monthlyGoal?.has_goal ? '修改目标' : '设置目标' }} ›</button></div>
          <p v-if="showGoalCaliber">口径：按本月系统记录净额（系统确认交易减系统记录退款）计算完成进度，不代表渠道实际到账，也不是利润。</p>
          <template v-if="goalStatus === 'ready' && monthlyGoal">
            <div class="goal-metrics">
              <span>本月已完成<strong>{{ formatCents(monthlyGoal.month_net_cents) }}</strong></span>
              <span v-if="monthlyGoal.has_goal">本月目标<strong>{{ formatCents(monthlyGoal.target_amount_cents) }}</strong></span>
              <span v-else>本月有效订单<strong>{{ monthlyGoal.month_order_count }} 单</strong></span>
            </div>
            <template v-if="monthlyGoal.has_goal">
              <div class="goal-progress" role="progressbar" :aria-valuenow="monthlyGoal.progress_percent" aria-valuemin="0" aria-valuemax="100"><i :style="{ width: goalProgressBarWidth(monthlyGoal.progress_percent) + '%' }"></i></div>
              <p>已完成 {{ monthlyGoal.progress_percent }}%<template v-if="monthlyGoal.remaining_cents > 0">，还差 {{ formatCents(monthlyGoal.remaining_cents) }}</template><template v-else>，本月目标已达成</template>（按系统记录）。</p>
            </template>
            <p v-else>尚未设置本月目标，因此不显示完成百分比；设置后按系统记录跟进差距。</p>
          </template>
          <p v-else-if="goalStatus === 'error'">本月目标数据暂时无法读取，不生成目标进度。<button type="button" class="text-link" @click="loadMonthlyGoal">重试</button></p>
          <p v-else>正在读取本月系统记录…</p>
        </div>
        <div class="ai-suggestion">
          <div class="card-head"><h2>✦ AI经营助手</h2><span class="scope-tag">今日行动 · 系统记录</span></div>
          <p v-if="homeActionLoading" role="status">正在读取今日事项…</p>
          <template v-else>
            <strong class="next-action-title">{{ nextAction.label }}</strong>
            <p>{{ nextAction.reason }}</p>
            <div class="next-action-buttons">
              <button type="button" class="next-action-primary" @click="openNextAction">{{ nextAction.action }} ›</button>
              <button v-if="nextAction.kind !== 'assistant'" type="button" class="text-link" @click="askAssistant('今天先处理什么？请说明依据')">询问 AI 助手</button>
            </div>
          </template>
        </div>
        <h3 class="quick-title">你可以这样做</h3>
        <div class="assistant-quick">
          <button type="button" @click="askAssistant('分析今天和近7天经营情况，指出最值得先处理的问题')"><van-icon name="bar-chart-o" /><strong>分析经营情况</strong><span>看数据 · 找问题</span></button>
          <button type="button" @click="askAssistant('请结合已有门店数据，帮我制定一个低预算的新客拉新方案，说明依据、预算和如何记录效果')"><van-icon name="volume-o" /><strong>制定拉新计划</strong><span>新客 · 活动</span></button>
          <button type="button" @click="askAssistant('请根据已有顾客记录，分析是否适合开展老客回访，并给出可由我确认的回访计划')"><van-icon name="friends-o" /><strong>规划老客回访</strong><span>复购 · 回访</span></button>
        </div>
        <div class="recent-tasks">
          <div class="card-head"><h3>最近任务</h3><button type="button" class="text-link" @click="router.push('/m/merchant/tasks')">全部任务 ›</button></div>
          <p v-if="recentTasksStatus === 'loading'" class="card-note">正在读取任务…</p>
          <p v-else-if="recentTasksStatus === 'error'" class="card-note">任务暂时无法读取。<button type="button" class="text-link" @click="loadRecentTasks">重试</button></p>
          <p v-else-if="recentTasksStatus === 'stale'" class="card-note">刷新失败，以下为上次任务记录。<button type="button" class="text-link" @click="loadRecentTasks">重试</button></p>
          <p v-else-if="!recentTasks.length" class="card-note">暂无任务，可把 AI 建议确认后存为任务。</p>
          <button v-for="task in recentTasks.slice(0, 1)" :key="task.id" type="button" class="recent-task" @click="router.push('/m/merchant/tasks')">
            <span><strong>{{ task.title }}</strong><small>{{ aiTaskSourceLabel(task.source) }} · {{ String(task.created_at || '').replace('T', ' ').slice(5, 16) }}<template v-if="aiTaskDueLabel(task)"> · {{ aiTaskDueLabel(task) }}</template></small><small v-if="task.completion_note" class="task-result">结果：{{ task.completion_note }}</small></span>
            <em>{{ aiTaskStatusLabel(task.status) }}</em>
          </button>
        </div>
        <form class="assistant-composer" @submit.prevent="submitAssistantQuestion">
          <input v-model="assistantQuestion" maxlength="500" placeholder="你可以直接告诉我经营目标…" aria-label="问 AI 经营助手" />
          <button type="submit" aria-label="发送给 AI 经营助手">↑</button>
        </form>
      </section>
      <section v-if="!isStaff && !canUseGrowth" class="home-card" data-home-section="overview" aria-labelledby="home-overview-title">
        <div class="card-head">
          <h2 id="home-overview-title">经营概览</h2>
          <button type="button" class="text-link" :disabled="overviewLoading" @click="loadOverview">刷新</button>
        </div>
        <div class="overview-filters">
          <select v-model="overviewStoreId" aria-label="门店" @change="loadOverview">
            <option :value="0">全部门店</option>
            <option v-for="store in overviewStores" :key="store.id" :value="store.id">{{ store.name }}</option>
          </select>
          <div class="overview-periods" role="group" aria-label="日期">
            <button v-for="opt in overviewPeriodOptions" :key="opt.value" type="button"
              :class="{ active: overviewPeriod === opt.value }" @click="setOverviewPeriod(opt.value)">{{ opt.label }}</button>
          </div>
        </div>
        <div v-if="overviewPeriod === 'custom'" class="overview-custom">
          <input v-model="overviewStart" type="date" aria-label="开始日期" @change="loadOverview" />
          <span>至</span>
          <input v-model="overviewEnd" type="date" aria-label="结束日期" @change="loadOverview" />
        </div>
        <p v-if="storeScope?.dropdownIncomplete" class="card-note">门店较多，下拉可选范围不完整：{{ storeTruncationText(storeScope) }}</p>
        <p v-if="overviewLoading" class="card-note" role="status">正在读取{{ overviewTargetScope }}…<template v-if="overviewAppliedScope">下方仍为{{ overviewAppliedScope }}数据</template></p>
        <p v-else-if="overviewAppliedScope && overview && overviewDataVisible" class="card-note">数据范围：{{ overviewAppliedScope }}</p>
        <div v-if="overviewError" class="inline-error" role="alert"><span>{{ overviewError }}</span><button type="button" @click="loadOverview">重试</button></div>
        <template v-if="overview && overviewDataVisible">
          <div class="overview-grid" :class="{ 'overview-stale': overviewLoading }">
            <div v-if="!overviewIsTodayAll"><span>订单金额</span><strong>{{ formatCents(overview.summary.trade_cents) }}</strong><small>系统确认交易 L1</small></div>
            <div v-if="!overviewIsTodayAll"><span>有效订单数</span><strong>{{ overview.summary.order_count }} 单</strong><small>客单价 {{ overview.summary.order_count ? formatCents(overview.summary.avg_order_cents) : '暂无' }}</small></div>
            <div v-if="overviewIsTodayAll"><span>客单价</span><strong>{{ overview.summary.order_count ? formatCents(overview.summary.avg_order_cents) : '暂无' }}</strong><small>今日订单与交易见上方简报</small></div>
            <div v-if="overviewIsTodayAll"><span>退款笔数</span><strong>{{ overview.summary.refund_count }} 笔</strong><small>系统记录</small></div>
            <div><span>系统记录退款</span><strong>{{ formatCents(overview.summary.refund_cents) }}</strong><small>{{ overview.summary.refund_count }} 笔</small></div>
            <div><span>系统记录净额</span><strong>{{ formatCents(overview.summary.net_cents) }}</strong><small>非渠道到账</small></div>
          </div>
          <div class="overview-trend" aria-label="近七日订单金额走势">
            <div v-for="d in overviewTrendBars" :key="d.date" class="overview-bar" :title="`${d.date} ${formatCents(d.trade_cents)}`">
              <i :style="{ height: d.height + '%' }"></i><span>{{ d.date.slice(5) }}</span>
            </div>
          </div>
          <p v-if="!overviewTrendHasData" class="card-note">近 7 日暂无系统确认交易。</p>
          <ul v-if="overview.reminders.length" class="overview-reminders">
            <li v-for="r in overview.reminders" :key="r.key">
              <span><strong>{{ r.title }} · {{ r.count }}</strong><small>{{ r.detail }}</small></span>
              <button type="button" class="text-link" @click="goOverviewTarget(r.target)">去处理</button>
            </li>
          </ul>
          <p v-if="overview.updated_at" class="card-note">更新于 {{ overview.updated_at.slice(11) }} · 渠道验证未接入</p>
        </template>
        <div v-else-if="!overviewError" class="quiet-strip">正在读取经营概览...</div>
      </section>

      <section v-if="!canUseGrowth" class="home-card" data-home-section="entries" aria-labelledby="home-entries-title">
        <div class="card-head"><h2 id="home-entries-title">常用功能</h2></div>
        <div class="entry-grid">
          <button v-for="item in homeEntries" :key="item.key" type="button" class="entry-item" @click="router.push(item.to)">
            <van-icon :name="item.icon" /><span>{{ item.title }}</span>
          </button>
        </div>
      </section>

      <section v-if="!canUseGrowth" class="home-card" data-home-section="tables" aria-labelledby="home-tables-title">
        <div class="card-head">
          <h2 id="home-tables-title">桌台</h2><span class="scope-tag">全部门店</span>
          <button type="button" class="text-link" @click="router.push('/m/merchant/table-board')">桌台看板</button>
        </div>
        <div v-if="tableOverviewStatus === 'loading'" class="quiet-strip">正在读取桌台状态...</div>
        <div v-else-if="tableOverviewStatus === 'error'" class="inline-error" role="alert">
          <span>桌台状态加载失败</span><button type="button" @click="loadTableOverview">重试</button>
        </div>
        <template v-else>
        <div v-if="tableOverviewStatus === 'partial'" class="inline-error" role="alert">
          <span>{{ tablePartialText(tableScopeCounts) }}，当前数字不完整</span><button type="button" @click="loadTableOverview">重试</button>
        </div>
        <div v-if="tableStale" class="inline-error" role="alert">
          <span>桌台刷新失败，显示上一次统计，可能已过期</span><button type="button" @click="loadTableOverview">重试</button>
        </div>
        <p v-if="storeScope?.incomplete" class="card-note">{{ storeTruncationText(storeScope) }}</p>
        <button type="button" class="table-overview" @click="router.push('/m/merchant/table-board')">
          <span><strong>{{ tableCounts.all || 0 }}</strong><small>全部桌台</small></span>
          <span><strong>{{ tableCounts.available || 0 }}</strong><small>空闲</small></span>
          <span><strong>{{ occupiedTableCount }}</strong><small>使用中</small></span>
          <span :class="{ attention: tableCounts.attention }"><strong>{{ tableCounts.attention || 0 }}</strong><small>待处理</small></span>
        </button>
        </template>
        <p v-if="tableOverviewStatus === 'ready' && !tableCounts.all" class="card-note">尚未配置桌台，可在门店管理中添加桌台和桌码。</p>
      </section>

    </main>

    <van-dialog v-model:show="showGoalDialog" title="设置本月目标" show-cancel-button confirm-button-text="保存目标" :before-close="beforeGoalClose">
      <div class="goal-editor">
        <van-field v-model="goalInputYuan" type="number" inputmode="decimal" label="目标金额" placeholder="例如 50000" :disabled="goalSaving">
          <template #button>元</template>
        </van-field>
        <p>按本月系统记录净额计算进度，不代表渠道实际到账。只对本月有效，下月需重新设置。</p>
        <button v-if="monthlyGoal?.has_goal" type="button" class="goal-clear" :disabled="goalSaving" @click="clearGoal">清除本月目标</button>
      </div>
    </van-dialog>

    <van-dialog v-model:show="showRejectDialog" title="拒单原因" show-cancel-button :before-close="beforeRejectClose">
      <van-field v-model="rejectReason" type="textarea" placeholder="请输入拒单原因" rows="3" />
    </van-dialog>
  </div>
</template>

<script setup>
import { ref, computed, inject, onMounted, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast, showConfirmDialog } from 'vant'
import {
  fetchMerchantBasicDiagnostics,
  recordMerchantAnalyticsEvent,
  fetchMerchantInfo,
  fetchMerchantSubscription,
  fetchMerchantOrders,
  acceptMerchantOrder,
  confirmMerchantOrderPayment,
  closeMerchantOrder,
  fetchMerchantOverview,
  fetchMerchantStores,
  fetchMerchantTableBoard,
  fetchMerchantSuggestionExecutions,
  fetchMerchantQuickOnboarding,
  fetchMerchantMonthlyGoal,
  setMerchantMonthlyGoal,
  clearMerchantMonthlyGoal
} from '@/api/modules'
import { mobileMerchantSubscriptionState, mobileSubscriptionActions, mobileSubscriptionState, setMobileMerchantSubscriptionError, setMobileMerchantSubscriptionMerchant } from '@/utils/mobileMerchantSubscription'
import { formatCents } from '@/utils/productPricing'
import { createLatestRequestGuard } from '@/utils/latestRequest'
import { aiTodaySummarySource, overviewScopeMatches, todayMetricDisplay, validatedTodaySummary } from '@/utils/merchantHomeMetrics'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'
import { tableBoardCounts } from '@/utils/tableBoard'
import { growthHookFromDiagnostics, hookDismissedRecently, dismissGrowthHook } from '@/utils/growthHook'
import { isMerchantStaffByToken, merchantMobileActionVisibility, merchantMobileRole, merchantStaffSubscriptionSummary } from '@/utils/merchantStaff'
import { merchantMobileHomeEntries } from '@/utils/merchantMobileIA'
import { canConfirmMerchantPayment, canRejectMerchantOrder, merchantConfirmPaymentDialog } from '@/utils/merchantConfirmPayment'
import { createKeyedSubmitGuard } from '@/utils/submitGuard'
import { createDirtyRefreshRunner, createForegroundRefresher, isMerchantAlertConfirmed } from '@/utils/merchantRefreshSync'
import { merchantHomePendingParams } from '@/utils/merchantOrderQuery'
import { aiTaskDueLabel, aiTaskSourceLabel, aiTaskStatusLabel, aiTaskIsOpen } from '@/utils/aiTaskCenter'
import { homeNextAction } from '@/utils/homeNextAction'
import { merchantHomeOnboardingGuide } from '@/utils/merchantQuickOnboarding'
import { parseGoalYuanToCents, goalYuanText, validatedMonthlyGoal, goalProgressBarWidth } from '@/utils/merchantGoal'
import { briefPendingText, decideTableOverview, greetingForHour, overviewScopeLabel, storeScopeCompleteness, storeTruncationText, tablePartialText, TABLE_STORE_CAP } from '@/utils/merchantHomeCredibility'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)

const loading = ref(true)
const merchantInfo = ref({})
const subscription = ref(null)
const orders = ref([])
const orderSummaryStatus = ref('loading')
const todaySummary = ref(null)
const todayMetricStatus = ref('loading')
const showCaliber = ref(false)
const todayGuard = createLatestRequestGuard()
const ordersGuard = createLatestRequestGuard()
const tableGuard = createLatestRequestGuard()
const homeDataStale = ref(false)
let homeLoadedOnce = false
const overviewGuard = createLatestRequestGuard()
const overview = ref(null)
const overviewLoading = ref(false)
const overviewError = ref('')
const overviewDataVisible = ref(true)
const overviewStores = ref([])
const overviewStoreId = ref(0)
const overviewPeriod = ref('today')
const overviewStart = ref('')
const overviewEnd = ref('')
const overviewPeriodOptions = [{ label: '今日', value: 'today' }, { label: '昨日', value: 'yesterday' }, { label: '自定义', value: 'custom' }]
const overviewTrendHasData = computed(() => (overview.value?.trend || []).some((d) => Number(d.trade_cents || 0) > 0))
const overviewTrendBars = computed(() => {
  const rows = overview.value?.trend || []
  const max = Math.max(...rows.map((d) => Number(d.trade_cents || 0)), 1)
  return rows.map((d) => ({ ...d, height: Math.max(4, Math.round(Number(d.trade_cents || 0) / max * 100)) }))
})
const basicDiagnostics = ref(null)
const hookDismissed = ref(false)
const growthHook = computed(() => {
  const hook = isBasicFree.value ? growthHookFromDiagnostics(basicDiagnostics.value) : null
  return hook && !hookDismissed.value && !hookDismissedRecently(window.localStorage, hook.source) ? hook : null
})
const openGrowthHook = () => { recordMerchantAnalyticsEvent('hook_click', growthHook.value.source); router.push({ path: '/m/merchant/subscription', query: { source: growthHook.value.source } }) }
const closeGrowthHook = () => { dismissGrowthHook(window.localStorage, growthHook.value.source); recordMerchantAnalyticsEvent('hook_dismiss', growthHook.value.source); hookDismissed.value = true }
const tableCounts = ref({ all: 0, available: 0, attention: 0 })
const tableOverviewStatus = ref('loading')
const tableStale = ref(false)
const storeScope = ref(null)
const tableScopeCounts = ref({ succeeded: 0, failed: 0, participating: 0 })
let hasTableData = false
const greeting = computed(() => greetingForHour(new Date().getHours()))
const todayLabel = computed(() => {
  const d = new Date()
  return `${d.getMonth() + 1}月${d.getDate()}日 ${'周日周一周二周三周四周五周六'.slice(d.getDay() * 2, d.getDay() * 2 + 2)}`
})
const assistantQuestion = ref('')
const monthlyGoal = ref(null)
const goalStatus = ref('loading')
const showGoalCaliber = ref(false)
const showGoalDialog = ref(false)
const goalInputYuan = ref('')
const goalSaving = ref(false)
const onboardingGuide = ref(null)
const recentTasks = ref([])
const recentTasksStatus = ref('loading')
const homeActionLoading = computed(() => !alertConfirmed.value && todayMetricStatus.value === 'loading')
const nextAction = computed(() => homeNextAction({
  alertsConfirmed: alertConfirmed.value,
  alertTotal: alertTotal.value,
  alertText: alertCategoryText.value,
  taskStatus: recentTasksStatus.value,
  openTask: recentTasks.value.find(task => aiTaskIsOpen(task.status)),
  metricsReady: todayMetricStatus.value === 'ready' && !!todaySummary.value && !homeDataStale.value,
}))
function openNextAction() {
  if (nextAction.value.kind === 'orders') return router.push('/m/merchant/orders')
  if (nextAction.value.kind === 'tasks') return router.push('/m/merchant/tasks')
  return askAssistant('请根据已有经营记录分析今天值得采取的行动，说明依据和复盘方式')
}
const askAssistant = (question) => router.push({ path: '/m/merchant/ai/chat', query: { q: question } })
const submitAssistantQuestion = () => askAssistant(assistantQuestion.value.trim() || '今天先处理什么？')
const overviewAppliedScope = ref('')
const overviewAppliedIsTodayAll = ref(false)
const overviewIsTodayAll = computed(() => overviewAppliedIsTodayAll.value)
const overviewTargetScope = computed(() => overviewScopeLabel({ storeId: overviewStoreId.value || 0, storeName: overviewStores.value.find((st) => st.id === overviewStoreId.value)?.name || '', period: overviewPeriod.value, startDate: overviewStart.value, endDate: overviewEnd.value }))
const orderAlerts = inject('merchantOrderAlerts', null)
const layoutNotices = inject('merchantLayoutNotices', {})
const maintenanceNotice = computed(() => layoutNotices.maintenanceNotice?.value || null)
const alertSummary = computed(() => orderAlerts?.summary?.value || { total: 0, payment_confirmation: 0, acceptance: 0, fulfillment: 0 })
const alertTotal = computed(() => Number(orderAlerts?.total?.value || alertSummary.value.total || 0))
const alertConnectionError = computed(() => orderAlerts?.connectionError?.value || '')
// refreshing 期间保留上一次成功汇总为已确认，不再每轮轮询闪「暂不可用」。
const alertConfirmed = computed(() => isMerchantAlertConfirmed({ generatedAt: alertSummary.value.generated_at, connectionError: alertConnectionError.value, rawDataValid: orderAlerts?.rawDataValid?.value, total: alertSummary.value.total }))
const validRawCount = (v) => typeof v === 'number' && Number.isFinite(v) && v >= 0
const paymentConfirmationText = computed(() => alertConfirmed.value && validRawCount(orderAlerts?.rawCategories?.value?.payment_confirmation) ? orderAlerts.rawCategories.value.payment_confirmation : '—')
const acceptanceFulfillmentText = computed(() => alertConfirmed.value && validRawCount(orderAlerts?.rawCategories?.value?.acceptance) && validRawCount(orderAlerts?.rawCategories?.value?.fulfillment) ? orderAlerts.rawCategories.value.acceptance + orderAlerts.rawCategories.value.fulfillment : '—')
const alertCategoryText = computed(() => [
  alertSummary.value.payment_confirmation ? `待核对 ${alertSummary.value.payment_confirmation}` : '',
  alertSummary.value.acceptance ? `待接单 ${alertSummary.value.acceptance}` : '',
  alertSummary.value.fulfillment ? `制作中 ${alertSummary.value.fulfillment}` : ''
].filter(Boolean).join(' · '))
const occupiedTableCount = computed(() => Math.max(0, Number(tableCounts.value.all || 0) - Number(tableCounts.value.available || 0)))
const todayDisplay = computed(() => todayMetricDisplay({ isStaff, status: todayMetricStatus.value, summary: todaySummary.value }))
const aiSummaryText = computed(() => {
  const a = aiTodaySummarySource({ isStaff, status: todayMetricStatus.value, summary: todaySummary.value })
  return a ? `今日系统确认交易 ${formatCents(a.tradeCents)}（商家确认 ${formatCents(a.merchantConfirmedCents)} · 来源未核实 ${formatCents(a.unverifiedCents)} · 渠道验证未接入），点击查看分析与建议` : '查看经营分析、商品检查与活动建议'
})
const alertRefreshing = computed(() => Boolean(orderAlerts?.refreshing?.value))
const refreshAlerts = () => { if (!alertRefreshing.value) orderAlerts?.refresh?.() }
const openLatestAlert = () => orderAlerts?.openLatest ? orderAlerts.openLatest() : router.push('/m/merchant/orders')
const busyOrderIds = ref(new Set())
const orderGuard = createKeyedSubmitGuard(busyOrderIds)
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

const staffSubscription = computed(() => merchantStaffSubscriptionSummary(merchantInfo.value))
const subscriptionStatus = computed(() => {
  const state = mobileMerchantSubscriptionState(subscription.value)
  if (isStaff) {
    const type = state === 'active' ? 'success' : state === 'expired' || state === 'pending' ? 'warning' : state === 'paused' ? 'danger' : 'primary'
    return { type, text: `店员账号 · ${staffSubscription.value.planText} · ${staffSubscription.value.statusText}` }
  }
  if (state === 'active') return { type: 'success', text: '增长版服务中' }
  if (state === 'free') return { type: 'primary', text: '基础免费版' }
  if (state === 'expired') return { type: 'warning', text: '已过期 · 只读' }
  if (state === 'pending') return { type: 'warning', text: '账号待审核' }
  if (state === 'paused') return { type: 'danger', text: '业务已暂停' }
  return { type: 'default', text: '状态待确认' }
})
const subscriptionState = computed(() => mobileMerchantSubscriptionState(subscription.value))
const actions = computed(() => merchantMobileActionVisibility(merchantMobileRole(window.localStorage), mobileSubscriptionState.value))
const canWrite = computed(() => actions.value.canWrite)
const isBasicFree = computed(() => !isStaff && mobileSubscriptionActions(subscriptionState.value).isBasicFree)
const canUseGrowth = computed(() => !isStaff && mobileSubscriptionActions(subscriptionState.value).canUseGrowth)
const homeEntries = computed(() => merchantMobileHomeEntries(subscriptionState.value, isStaff))

// H5-2B2-B: orders already holds only the server-filtered five pending
// states (same set as the alert badge); render everything returned, the
// badge remains the full pending count and 全部订单 is the carry-over entry.
const pendingOrders = computed(() => orders.value)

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
  await orderGuard.run(id, async () => {
    try {
      await acceptMerchantOrder(id)
      showSuccessToast('已接单')
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
    }
    await refreshHome({ includeOverview: true }); refreshAlerts()
  })
}

async function confirmPayment(order) {
  await orderGuard.run(order?.id, async () => {
    try {
      await showConfirmDialog(merchantConfirmPaymentDialog(order, formatCents(order.total_amount ?? order.amount ?? 0)))
    } catch { return }
    try {
      await confirmMerchantOrderPayment(order.id)
      showSuccessToast('已按门店核对结果确认收款')
    } catch (e) {
      showFailToast(e.response?.data?.message || '确认收款失败，请刷新订单状态后重试')
    }
    await refreshHome({ includeOverview: true })
    refreshAlerts()
  })
}

async function loadTodaySummary() {
  if (isStaff) { todayMetricStatus.value = 'ready'; return true }
  if (!todaySummary.value) todayMetricStatus.value = 'loading'
  const token = todayGuard.begin()
  try {
    const params = { period: 'today' }
    const res = await fetchMerchantOverview(params)
    if (!todayGuard.isCurrent(token)) return
    const validated = validatedTodaySummary(res?.data?.summary)
    if (!validated) throw new Error('今日指标响应范围无法确认')
    todaySummary.value = validated
    stats.value.todayOrders = validated.orderCount
    stats.value.todayRevenue = validated.tradeCents
    todayMetricStatus.value = 'ready'
    return true
  } catch {
    if (!todayGuard.isCurrent(token)) return true
    todayMetricStatus.value = todaySummary.value ? 'stale' : 'error'
    return false
  }
}

async function loadOverview() {
  if (isStaff || canUseGrowth.value) return
  if (overviewPeriod.value === 'custom' && (!overviewStart.value || !overviewEnd.value)) {
    overviewGuard.begin()
    overviewLoading.value = false
    overviewError.value = '请选择完整的开始与结束日期。'
    overviewDataVisible.value = false
    return
  }
  const request = {
    period: overviewPeriod.value,
    storeId: overviewStoreId.value || 0,
    startDate: overviewStart.value,
    endDate: overviewEnd.value
  }
  overviewLoading.value = true
  const token = overviewGuard.begin()
  try {
    const params = { period: request.period, store_id: request.storeId || undefined }
    if (request.period === 'custom') { params.start_date = request.startDate; params.end_date = request.endDate }
    const res = await fetchMerchantOverview(params)
    if (!overviewGuard.isCurrent(token)) return
    const data = res?.data || null
    if (!data || !overviewScopeMatches(data.summary, request)) throw new Error('经营概览响应范围无法确认')
    overview.value = data
    overviewAppliedScope.value = overviewScopeLabel({ storeId: request.storeId, storeName: overviewStores.value.find((st) => st.id === request.storeId)?.name || '', period: request.period, startDate: request.startDate, endDate: request.endDate })
    overviewAppliedIsTodayAll.value = request.period === 'today' && !request.storeId
    overviewError.value = ''
    overviewDataVisible.value = true
  } catch {
    if (!overviewGuard.isCurrent(token)) return
    overviewError.value = overview.value ? `经营概览刷新失败，下方为上一次成功数据（${overviewAppliedScope.value || '范围未知'}），不是当前筛选范围。` : '经营概览加载失败，请重试。'
    overviewDataVisible.value = Boolean(overview.value)
  } finally {
    if (overviewGuard.isCurrent(token)) overviewLoading.value = false
  }
}
function setOverviewPeriod(value) {
  overviewPeriod.value = value
  loadOverview()
}
function goOverviewTarget(target) {
  if (target === 'finance') router.push(isBasicFree.value ? '/m/merchant/subscription' : '/m/merchant/finance')
  else if (target === 'payment') router.push('/m/merchant/payment-config')
  else if (target === 'tables') router.push('/m/merchant/table-board')
  else router.push('/m/merchant/orders')
}

function rejectOrder(id) {
  currentRejectOrderId.value = id
  rejectReason.value = ''
  showRejectDialog.value = true
}

async function beforeRejectClose(action) {
  if (action !== 'confirm') return !orderGuard.busy(currentRejectOrderId.value)
  if (!rejectReason.value.trim()) {
    showToast('请输入拒单原因')
    return false
  }
  await orderGuard.run(currentRejectOrderId.value, async () => {
    try {
      await closeMerchantOrder(currentRejectOrderId.value, { action: 'reject', reason: rejectReason.value.trim() })
      showSuccessToast('已拒单')
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
    }
    await refreshHome({ includeOverview: true }); refreshAlerts()
  })
  return true
}

async function loadMerchantInfo() {
  if (isStaff) {
    const infoRes = await fetchMerchantInfo().catch(() => ({ data: {} }))
    merchantInfo.value = infoRes.data?.merchant || infoRes.data || {}
    subscription.value = { merchant: merchantInfo.value }
    if (merchantInfo.value?.id) setMobileMerchantSubscriptionMerchant(merchantInfo.value)
    else setMobileMerchantSubscriptionError()
    return true
  }
  let subRes
  try {
    subRes = await fetchMerchantSubscription()
  } catch {
    setMobileMerchantSubscriptionError()
    await router.replace('/m/merchant/subscription')
    return false
  }
  subscription.value = subRes?.data || null
  setMobileMerchantSubscriptionMerchant(subscription.value?.merchant || null)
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
  if (!orders.value.length) orderSummaryStatus.value = 'loading'
  const token = ordersGuard.begin()
  try {
    const res = await fetchMerchantOrders(merchantHomePendingParams())
    const orderList = Array.isArray(res?.data?.list)
      ? res.data.list
      : (Array.isArray(res?.data?.items) ? res.data.items : (Array.isArray(res?.data) ? res.data : null))
    if (!orderList) throw new Error('订单接口未返回有效列表')
    if (!ordersGuard.isCurrent(token)) return true
    orders.value = orderList
    orderSummaryStatus.value = 'ready'
    return true
  } catch (e) {
    if (!ordersGuard.isCurrent(token)) return true
    console.error('加载订单失败:', e)
    orderSummaryStatus.value = 'error'
    return false
  }
}

async function loadTableOverview() {
  if (canUseGrowth.value) return true
  if (!hasTableData) tableOverviewStatus.value = 'loading'
  const token = tableGuard.begin()
  try {
    const storesRes = await fetchMerchantStores({ page: 1, page_size: 100 })
    const loaded = storesRes.data?.list || []
    const enabledStores = loaded.filter((store) => store.status !== 'disabled')
    const stores = enabledStores.slice(0, TABLE_STORE_CAP)
    const scope = storeScopeCompleteness({ total: storesRes.data?.total, loaded: loaded.length, enabled: enabledStores.length, participating: stores.length })
    if (tableGuard.isCurrent(token)) { overviewStores.value = stores; storeScope.value = scope }
    const boards = await Promise.allSettled(stores.map((store) => fetchMerchantTableBoard(store.id)))
    if (!tableGuard.isCurrent(token)) return true
    const succeeded = boards.filter((result) => result.status === 'fulfilled').length
    const failed = boards.length - succeeded
    tableScopeCounts.value = { succeeded, failed, participating: stores.length }
    const decision = decideTableOverview({ participating: stores.length, succeeded, failed, scopeIncomplete: scope.incomplete, hasPrevious: hasTableData })
    if (decision.keepPrevious) {
      tableOverviewStatus.value = decision.status
      tableStale.value = true
      return false
    }
    if (decision.status === 'error') {
      tableOverviewStatus.value = 'error'
      return false
    }
    const tables = boards.flatMap((result) => result.status === 'fulfilled' ? (result.value.data?.tables || []) : [])
    tableCounts.value = tableBoardCounts(tables)
    hasTableData = true
    tableStale.value = false
    tableOverviewStatus.value = decision.status
    return decision.complete
  } catch {
    if (!tableGuard.isCurrent(token)) return true
    if (hasTableData) {
      tableStale.value = true
      if (tableOverviewStatus.value === 'ready') tableOverviewStatus.value = 'partial'
    } else {
      tableOverviewStatus.value = 'error'
    }
    return false
  }
}

async function loadMonthlyGoal() {
  if (!canUseGrowth.value) return
  if (!monthlyGoal.value) goalStatus.value = 'loading'
  try {
    const res = await fetchMerchantMonthlyGoal()
    const goal = validatedMonthlyGoal(res?.data)
    if (!goal) throw new Error('本月目标响应无法确认')
    monthlyGoal.value = goal
    goalStatus.value = 'ready'
  } catch {
    goalStatus.value = monthlyGoal.value ? 'ready' : 'error'
  }
}

function openGoalEditor() {
  goalInputYuan.value = monthlyGoal.value?.has_goal ? goalYuanText(monthlyGoal.value.target_amount_cents) : ''
  showGoalDialog.value = true
}

async function beforeGoalClose(action) {
  if (action !== 'confirm') return !goalSaving.value
  const cents = parseGoalYuanToCents(goalInputYuan.value)
  if (cents === null) {
    showToast('请输入大于 0 的目标金额（元，最多两位小数）')
    return false
  }
  goalSaving.value = true
  try {
    const res = await setMerchantMonthlyGoal(cents)
    const goal = validatedMonthlyGoal(res?.data)
    if (!goal) throw new Error('目标保存结果无法确认')
    monthlyGoal.value = goal
    goalStatus.value = 'ready'
    showSuccessToast('本月目标已保存')
    return true
  } catch (e) {
    showFailToast(e.response?.data?.message || '目标保存失败，请重试')
    return false
  } finally {
    goalSaving.value = false
  }
}

async function clearGoal() {
  if (goalSaving.value) return
  goalSaving.value = true
  try {
    const res = await clearMerchantMonthlyGoal()
    const goal = validatedMonthlyGoal(res?.data)
    if (!goal) throw new Error('目标清除结果无法确认')
    monthlyGoal.value = goal
    goalStatus.value = 'ready'
    showGoalDialog.value = false
    showSuccessToast('本月目标已清除')
  } catch (e) {
    showFailToast(e.response?.data?.message || '目标清除失败，请重试')
  } finally {
    goalSaving.value = false
  }
}

async function loadRecentTasks() {
  if (!canUseGrowth.value) return
  if (!recentTasks.value.length) recentTasksStatus.value = 'loading'
  try {
    const res = await fetchMerchantSuggestionExecutions({ page_size: 3 })
    if (!Array.isArray(res?.data?.rows)) throw new Error('任务响应无效')
    recentTasks.value = res.data.rows.slice(0, 3)
    recentTasksStatus.value = 'ready'
  } catch {
    recentTasksStatus.value = recentTasks.value.length ? 'stale' : 'error'
  }
}

async function loadOnboardingGuide() {
  if (isStaff) return
  try {
    const res = await fetchMerchantQuickOnboarding()
    onboardingGuide.value = merchantHomeOnboardingGuide(res?.data)
  } catch {
    onboardingGuide.value = null
  }
}

async function loadBasicDiagnostics() {
  if (!isBasicFree.value) return
  try {
    const res = await fetchMerchantBasicDiagnostics()
    basicDiagnostics.value = res?.data || null
    const hook = growthHookFromDiagnostics(basicDiagnostics.value)
    if (hook && !hookDismissedRecently(window.localStorage, hook.source)) recordMerchantAnalyticsEvent('hook_impression', hook.source)
  } catch {
    basicDiagnostics.value = null
  }
}

// 统一首页刷新：今日数据+订单+桌台（操作后含概览），失败保留旧数据并标过期。
const homeRefreshRunner = createDirtyRefreshRunner(async ({ includeOverview = false } = {}) => {
  const jobs = [loadOrders(), loadTodaySummary(), loadTableOverview()]
  if (includeOverview && !isStaff) jobs.push(loadOverview().then(() => !overviewError.value))
  const results = await Promise.all(jobs)
  homeDataStale.value = homeLoadedOnce && results.some((ok) => ok === false)
  return results.every((ok) => ok !== false)
})
const refreshHome = (options) => homeRefreshRunner.run(options)
const homeRefresher = createForegroundRefresher({
  intervalMs: 45000,
  task: () => refreshHome(),
  shouldRun: () => homeLoadedOnce && !loading.value && !showRejectDialog.value && busyOrderIds.value.size === 0
})
onBeforeUnmount(() => homeRefresher.stop())

onMounted(async () => {
  loading.value = true
  const canLoadBusinessData = await loadMerchantInfo()
  if (canLoadBusinessData) await Promise.all([loadOrders(), loadTodaySummary(), loadOverview(), loadBasicDiagnostics(), loadTableOverview(), loadMonthlyGoal(), loadRecentTasks(), loadOnboardingGuide()])
  loading.value = false
  homeLoadedOnce = canLoadBusinessData
  if (canLoadBusinessData) homeRefresher.start()
})
</script>

<style scoped>
.merchant-home { min-height: calc(100vh - 50px); padding: 10px 10px 68px; background: #f5f7fa; color: #172033; box-sizing: border-box; }
.merchant-header { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px; border: 1px solid #e5eaf2; border-radius: 12px; background: #fff; }
.merchant-identity { display: flex; align-items: center; gap: 11px; min-width: 0; }
.merchant-copy { min-width: 0; }
.merchant-copy h1 { margin: 0 0 5px; overflow: hidden; font-size: 17px; line-height: 1.25; text-overflow: ellipsis; white-space: nowrap; }
.staff-subscription { margin: 5px 0 0; color: #64748b; font-size: 12px; }
.layout-notice { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-top: 10px; padding: 10px 12px; border: 1px solid #dbeafe; border-radius: 12px; background: #eff6ff; color: #334155; font-size: 12px; line-height: 1.5; }
.layout-notice.warning { border-color: #fde68a; background: #fffbeb; }
.layout-notice button { flex: none; border: 0; background: none; color: #2563eb; font-size: 12px; }
.loading-container { display: flex; align-items: center; justify-content: center; min-height: 45vh; }
.home-sections { display: grid; gap: 10px; margin-top: 10px; }
.home-card { padding: 12px; border: 1px solid #e5eaf2; border-radius: 12px; background: #fff; }
.card-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 10px; }
.card-head h2 { margin: 0; font-size: 15px; line-height: 1.3; }
.text-link { flex: none; padding: 4px 0; border: 0; background: none; color: #2563eb; font-size: 13px; }
.pending-strip { display: flex; align-items: center; gap: 8px; width: 100%; padding: 10px 12px; border: 1px solid #fecaca; border-radius: 12px; background: #fff7f7; color: #991b1b; text-align: left; }
.pending-strip strong { flex: none; font-size: 14px; }
.pending-strip span { flex: 1; min-width: 0; overflow: hidden; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.quiet-strip { padding: 9px 12px; border-radius: 12px; background: #f8fafc; color: #64748b; font-size: 13px; }
.inline-error { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-top: 10px; padding: 9px 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 12px; }
.inline-error button { flex: none; border: 0; background: none; color: #2563eb; }
.metric-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; margin-top: 12px; }
.metric-grid div { min-width: 0; padding: 10px 4px; border-radius: 12px; background: #f8fafc; text-align: center; }
.metric-grid strong, .metric-grid span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.metric-grid strong { font-size: 16px; font-variant-numeric: tabular-nums; }
.metric-grid span { margin-top: 4px; color: #64748b; font-size: 11px; }
.basic-line { display: flex; flex-wrap: wrap; gap: 6px 14px; margin-top: 10px; color: #64748b; font-size: 12px; }
.pending-list { margin-top: 10px; border-top: 1px solid #eef2f7; }
.pending-row { display: flex; align-items: center; gap: 10px; padding: 11px 0; border-bottom: 1px solid #eef2f7; }
.pending-row:last-child { border-bottom: 0; padding-bottom: 2px; }
.pending-main { flex: 1; min-width: 0; }
.pending-main strong, .pending-main span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pending-main strong { font-size: 14px; }
.pending-main span { margin-top: 3px; color: #64748b; font-size: 12px; }
.pending-amount { font-size: 15px; font-variant-numeric: tabular-nums; }
.pending-actions { display: flex; flex: none; align-items: center; gap: 6px; min-width: 28px; justify-content: flex-end; color: #94a3b8; }
.reject-link { padding: 4px 2px; border: 0; background: transparent; color: #94a3b8; font-size: 12px; }
.entry-grid { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 8px; }
.entry-item { display: flex; min-width: 0; min-height: 62px; flex-direction: column; align-items: center; justify-content: center; gap: 6px; padding: 8px 2px; border: 0; border-radius: 12px; background: #f8fafc; color: #334155; }
.entry-item:active { background: #eff6ff; }
.entry-item .van-icon { color: #2563eb; font-size: 22px; }
.entry-item span { max-width: 100%; overflow: hidden; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
@media (max-width: 360px) { .entry-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); } }
.table-overview { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; width: 100%; padding: 0; border: 0; background: none; color: inherit; }
.table-overview span { padding: 10px 4px; border-radius: 10px; background: #f8fafc; text-align: center; }
.table-overview span.attention { background: #fff7f7; color: #991b1b; }
.table-overview strong, .table-overview small { display: block; }
.table-overview strong { font-size: 18px; font-variant-numeric: tabular-nums; }
.table-overview small { margin-top: 4px; color: #64748b; font-size: 11px; }
.card-note { margin: 10px 0 0; color: #64748b; font-size: 12px; line-height: 1.5; }
.ai-row { display: flex; align-items: center; gap: 11px; width: 100%; padding: 12px; border: 1px solid #dbeafe; border-radius: 12px; background: #f8fbff; color: inherit; text-align: left; }
.ai-icon { display: grid; flex: none; width: 34px; height: 34px; place-items: center; border-radius: 10px; background: #dbeafe; color: #2563eb; font-size: 20px; }
.ai-copy { flex: 1; min-width: 0; }
.ai-copy strong, .ai-copy small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ai-copy strong { font-size: 14px; }
.ai-copy small { margin-top: 4px; color: #64748b; font-size: 12px; }
@media (max-width: 360px) { .metric-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } .merchant-header .van-button { padding-inline: 8px; } }
.growth-hook{display:flex;gap:8px;margin-top:10px;padding:12px;border:1px solid #bfdbfe;border-radius:12px;background:#eff6ff}.growth-hook-main{flex:1;text-align:left;border:0;background:transparent;display:grid;gap:4px;color:#1e3a8a}.growth-hook>button:last-child{border:0;background:transparent;font-size:18px;color:#64748b}
.overview-filters{display:flex;gap:8px;align-items:center}.overview-filters select{flex:1;min-width:0;height:34px;border:1px solid #e5eaf2;border-radius:10px;background:#fff;color:#334155;padding:0 8px}
.overview-periods{display:flex;border:1px solid #e5eaf2;border-radius:10px;overflow:hidden}.overview-periods button{border:0;background:#fff;padding:8px 10px;color:#64748b;font-size:13px}.overview-periods button.active{background:#2563eb;color:#fff}
.overview-custom{display:flex;gap:8px;align-items:center;margin-top:8px;color:#64748b}.overview-custom input{flex:1;min-width:0;height:34px;border:1px solid #e5eaf2;border-radius:10px;padding:0 8px;color:#334155}
.overview-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin-top:12px}
.overview-grid>div{padding:12px;border:1px solid #eef2f7;border-radius:12px;background:#fff;min-width:0}
.overview-grid span,.overview-grid small{display:block;color:#64748b;font-size:12px}.overview-grid strong{display:block;margin:6px 0 4px;font-size:19px;color:#0f172a;font-variant-numeric:tabular-nums;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.overview-trend{display:flex;align-items:flex-end;gap:8px;height:92px;margin-top:14px;border-bottom:1px solid #e2e8f0}
.overview-bar{flex:1;height:100%;display:flex;flex-direction:column;align-items:center;justify-content:flex-end;gap:5px;color:#94a3b8;font-size:10px;min-width:0}
.overview-bar i{display:block;width:min(28px,80%);background:#93c5fd;border-radius:4px 4px 0 0}.overview-bar:last-child i{background:#2563eb}
.overview-reminders{list-style:none;margin:10px 0 0;padding:0}.overview-reminders li{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:10px 0;border-bottom:1px solid #eef2f7}
.overview-reminders strong{display:block;font-size:14px;color:#0f172a}.overview-reminders small{color:#64748b}
.assistant-quick{display:flex;gap:8px;flex-wrap:wrap;margin:10px 0}.assistant-input{width:100%;text-align:left;padding:12px;border:1px solid #dbe4f0;border-radius:999px;background:#fff;color:#64748b}
.brief-line{margin:8px 0;color:#475569;font-size:13px;line-height:1.6}
.scope-tag{flex:none;padding:2px 8px;border-radius:999px;background:#f1f5f9;color:#64748b;font-size:11px}
.overview-stale{opacity:.45}
.onboarding-guide{display:flex;align-items:center;justify-content:space-between;gap:12px;border-color:#bfdbfe;background:#eff6ff}
.onboarding-guide strong{font-size:15px;color:#1e3a8a}
.onboarding-guide p{margin:4px 0 0;color:#475569;font-size:13px;line-height:1.5}
.onboarding-guide .van-button{flex:none}

/* Assistant home visual layer (reference-led, real data only) */
.merchant-home{background:linear-gradient(180deg,#dbeafe 0,#eef4ff 280px,#f5f7fa 520px)}
.assistant-hero{position:relative;overflow:hidden;flex-wrap:wrap;padding:18px 16px 16px;border:0;border-radius:0 0 24px 24px;margin:-10px -10px 0;background:radial-gradient(circle at 88% 8%,#3b82f6 0,transparent 34%),linear-gradient(135deg,#071a4d,#0b2f7d 58%,#1557c8);color:#fff;box-shadow:0 14px 30px rgba(11,47,125,.22)}
.hero-glow{position:absolute;inset:auto -50px -90px auto;width:220px;height:220px;border:28px solid rgba(147,197,253,.16);border-radius:50%}
.hero-top{position:relative;z-index:1;display:flex;width:100%;align-items:flex-start;justify-content:space-between;gap:12px;margin-bottom:14px}
.hero-greeting p{margin:4px 0 7px;font-size:21px;font-weight:700;line-height:1.35}
.hero-greeting span{color:#bfdbfe;font-size:13px;line-height:1.55}
.hero-robot{position:relative;flex:none;width:74px;height:66px;margin-top:2px;border-radius:38px 38px 28px 28px;background:linear-gradient(160deg,#fff,#c7dcff);box-shadow:0 10px 24px rgba(0,0,0,.2)}
.hero-robot:before{content:'';position:absolute;left:13px;right:13px;top:14px;height:34px;border-radius:22px;background:#0b245f}
.hero-robot i,.hero-robot b{position:absolute;top:27px;width:11px;height:6px;border:3px solid #67e8f9;border-bottom:0;border-radius:10px 10px 0 0}
.hero-robot i{left:22px}.hero-robot b{right:22px}
.assistant-hero .merchant-identity{position:relative;z-index:1}
.assistant-hero .merchant-copy h1{color:#fff}
.assistant-hero .staff-subscription{color:#bfdbfe}
.assistant-hero>.van-button{position:relative;z-index:1}
.brief-card{border:0;border-radius:18px;background:linear-gradient(145deg,#0a2a72,#123f96);color:#fff;box-shadow:0 12px 26px rgba(18,63,150,.2)}
.brief-head h2{font-size:17px}.brief-date{margin-left:auto;color:#bfdbfe;font-size:12px}
.brief-card .scope-tag{background:rgba(255,255,255,.14);color:#dbeafe}
.brief-card .text-link{color:#bfdbfe}
.brief-card .brief-line{color:#dbeafe}
.brief-card .metric-grid div{background:rgba(255,255,255,.1)}
.brief-card .metric-grid span{color:#bfdbfe}
.brief-card .metric-grid strong{font-size:19px}
.brief-card .quiet-strip{background:rgba(255,255,255,.1);color:#dbeafe}
.brief-card .pending-list{border-color:rgba(255,255,255,.16)}
.brief-card .pending-row{border-color:rgba(255,255,255,.14)}
.brief-card .pending-main span{color:#bfdbfe}
.home-card{border-radius:18px}
.goal-card{padding:14px;border-radius:16px;background:linear-gradient(135deg,#eef4ff,#dbeafe);color:#172554}
.goal-head{display:flex;align-items:center;justify-content:space-between;gap:10px}
.goal-metrics{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin-top:12px}
.goal-metrics span{color:#475569;font-size:12px}.goal-metrics strong{display:block;margin-top:4px;color:#0f2f73;font-size:19px}
.goal-card p{margin:10px 0 0;color:#475569;font-size:12px;line-height:1.6}
.goal-progress{height:8px;margin-top:12px;border-radius:999px;background:rgba(18,63,150,.14);overflow:hidden}.goal-progress i{display:block;height:100%;border-radius:999px;background:linear-gradient(90deg,#2563eb,#38bdf8);transition:width .3s}
.goal-editor{padding:8px 16px 16px}.goal-editor p{margin:10px 4px 0;color:#64748b;font-size:12px;line-height:1.6}.goal-clear{margin-top:14px;padding:6px 0;border:0;background:none;color:#dc2626;font-size:13px}
.ai-suggestion{margin-top:12px;padding:14px;border:1px solid #dbeafe;border-radius:16px;background:#f8fbff}
.ai-suggestion p{margin:0;color:#334155;font-size:14px;line-height:1.65}
.quick-title,.recent-tasks h3{margin:16px 0 10px;font-size:15px}
.assistant-quick{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px;margin:0}
.assistant-quick button{display:grid;gap:5px;justify-items:center;padding:14px 6px;border:1px solid #e5eaf2;border-radius:16px;background:#fff;color:#172033}
.assistant-quick .van-icon{color:#2563eb;font-size:25px}
.assistant-quick strong{font-size:13px}.assistant-quick span{color:#64748b;font-size:11px}
.recent-task{display:flex;width:100%;align-items:center;justify-content:space-between;gap:12px;padding:11px 0;border:0;border-bottom:1px solid #eef2f7;background:none;text-align:left;color:inherit}
.recent-task span{min-width:0}.recent-task .task-result{color:#166534}.recent-task strong,.recent-task small{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.recent-task small{margin-top:3px;color:#94a3b8;font-size:11px}.recent-task em{flex:none;color:#2563eb;font-size:12px;font-style:normal}
.assistant-composer{display:flex;align-items:center;gap:9px;margin-top:14px;padding:7px 7px 7px 14px;border:1px solid #dbe4f0;border-radius:999px;background:#fff;box-shadow:0 6px 18px rgba(15,23,42,.06)}
.assistant-composer input{flex:1;min-width:0;border:0;outline:0;font-size:14px;color:#172033}
.assistant-composer button{flex:none;width:38px;height:38px;border:0;border-radius:50%;background:#123f96;color:#fff;font-size:19px}
@media(max-width:360px){.hero-robot{width:58px;height:54px}.hero-greeting p{font-size:18px}.assistant-quick strong{font-size:12px}}

/* Batch G: growth assistant first screen fits reference layout */
.subscription-link{position:relative;z-index:1;flex:none;border:0;background:none;color:#bfdbfe;font-size:12px;padding:4px 0}
.growth-home{padding:8px 10px 132px}
.growth-home .assistant-hero{padding:12px 14px 10px;margin:-8px -10px 0;border-radius:0 0 20px 20px}
.growth-home .hero-top{margin-bottom:6px;align-items:center}
.growth-home .hero-greeting p{margin:0 0 3px;font-size:19px}
.growth-home .hero-greeting span{font-size:12px}
.growth-home .hero-robot{width:52px;height:46px}
.growth-home .hero-robot:before{left:9px;right:9px;top:10px;height:24px}
.growth-home .hero-robot i{left:16px;top:19px}.growth-home .hero-robot b{right:16px;top:19px}
.growth-home .merchant-identity{gap:7px}
.growth-home .merchant-copy{display:flex;align-items:center;gap:7px}
.growth-home .merchant-copy h1{margin:0;font-size:13px;font-weight:600;color:#dbeafe}
.growth-home .home-sections{gap:8px;margin-top:8px}
.growth-home .home-card{padding:10px 12px}
.growth-home .onboarding-guide{padding:8px 12px}
.growth-home .onboarding-guide strong{font-size:13px}
.growth-home .onboarding-guide p{font-size:12px;margin-top:2px}
.growth-home .card-head{margin-bottom:6px}
.growth-home .brief-head h2{font-size:15px}
.growth-home .pending-strip{padding:7px 10px;margin-top:6px}
.growth-home .metric-grid{margin-top:8px;gap:6px}
.growth-home .metric-grid div{padding:7px 2px}
.growth-home .metric-grid strong{font-size:17px}
.growth-home .goal-card{padding:10px 12px}
.growth-home .goal-metrics{margin-top:7px}
.growth-home .goal-metrics strong{font-size:16px;margin-top:2px}
.growth-home .goal-card p{margin-top:6px}
.growth-home .goal-progress{margin-top:8px;height:7px}
.growth-home .ai-suggestion{margin-top:8px;padding:10px 12px}
.growth-home .ai-suggestion p{font-size:13px;line-height:1.5}
.growth-home .quick-title,.growth-home .recent-tasks h3{margin:10px 0 7px;font-size:14px}
.growth-home .assistant-quick button{padding:9px 4px;gap:3px}
.growth-home .assistant-quick .van-icon{font-size:21px}
.growth-home .recent-task{padding:7px 0}
.growth-home .assistant-composer{position:fixed;left:10px;right:10px;bottom:calc(58px + env(safe-area-inset-bottom));z-index:30;margin:0;padding:6px 6px 6px 14px}
.growth-home .assistant-composer button{width:36px;height:36px}

.growth-home .brief-head{flex-wrap:nowrap;gap:6px}
.growth-home .brief-head h2{white-space:nowrap}
.growth-home .brief-date{white-space:nowrap;font-size:11px}
.growth-home .brief-card .scope-tag{display:none}
.growth-home .home-sections{gap:7px}
.growth-home .goal-metrics strong{font-size:15px}
.growth-home .ai-suggestion .card-head{margin-bottom:4px}
.growth-home .ai-suggestion h2{font-size:14px}
.growth-home .assistant-quick button{padding:7px 4px}
.growth-home .assistant-quick .van-icon{font-size:19px}
.growth-home .quick-title{margin:8px 0 6px}
.growth-home .recent-tasks .card-head{margin:8px 0 2px}
.growth-home .recent-tasks h3{margin:0;font-size:14px}
.growth-home .recent-task{padding:5px 0}
.growth-home .assistant-hero{padding:10px 14px 9px}
.growth-home .hero-greeting p{font-size:18px}

.growth-home .metric-grid div{padding:6px 2px}
.growth-home .goal-card{padding:9px 12px}
.growth-home .ai-suggestion{padding:9px 12px}
.growth-home .home-card{padding:9px 12px}
.growth-home .hero-robot{width:46px;height:40px}
.growth-home .merchant-identity .van-image{width:24px!important;height:24px!important}
.growth-home .assistant-quick button{min-height:66px;border-color:#dbe6fa;background:linear-gradient(145deg,#fff,#f1f6ff);color:#173568}
.growth-home .assistant-quick button:active{background:#e1ecff}
.growth-home .assistant-quick .van-icon{color:#245ee5}
.growth-home .ai-suggestion{border-color:#cbdcff;background:linear-gradient(125deg,#fff,#eaf1ff)}
.growth-home .home-card{border-color:#dce6f5;box-shadow:0 5px 16px rgba(15,42,107,.06)}
.growth-home .assistant-composer{border-color:#c8d9fa;box-shadow:0 6px 22px rgba(15,42,107,.14)}
.next-action-title{display:block;margin:4px 0;color:#173568;font-size:16px}
.next-action-buttons{display:flex;align-items:center;gap:10px;flex-wrap:wrap;margin-top:9px}
.next-action-primary{border:0;border-radius:999px;background:#245ee5;color:white;padding:8px 14px;font-size:13px;font-weight:600}
.next-action-primary:focus-visible{outline:2px solid #245ee5;outline-offset:3px}
</style>
