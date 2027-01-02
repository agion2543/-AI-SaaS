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

    <SqNoticeBanner v-if="maintenanceNotice" class="layout-notice" icon="info-o"><strong>{{ maintenanceNotice.title }}</strong><span>{{ maintenanceNotice.expected_impact }}</span></SqNoticeBanner>

    <div v-if="loading" class="loading-container"><van-loading type="spinner" size="36px">加载中...</van-loading></div>

    <main v-else class="home-sections">
      <SqCard v-if="onboardingGuide" class="home-card onboarding-guide" data-testid="home-onboarding-guide">
        <div>
          <strong>先完成门店开通</strong>
          <p>{{ onboardingGuide.text }}</p>
        </div>
        <van-button size="small" type="primary" @click="router.push(onboardingGuide.path)">去快速开通</van-button>
      </SqCard>
      <SqCard large class="home-card brief-card" data-home-section="orders" aria-labelledby="home-orders-title">
        <div class="card-head brief-head">
          <h2 id="home-orders-title">今日经营简报</h2><span class="brief-date">{{ todayLabel }}</span><SqStatusPill class="scope-tag">全部门店</SqStatusPill>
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

        <button v-if="experienceSummary?.enabled && !isBasicFree" type="button" class="experience-strip" data-testid="home-experience-summary" @click="router.push('/m/merchant/experience-share')">
          <span>{{ experienceYesterdayLine(experienceSummary) }}<template v-if="experienceSummary.pendingFeedback"> · 私下反馈待处理 {{ experienceSummary.pendingFeedback }} 条</template></span>
          <van-icon name="arrow" />
        </button>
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
          <SqOrderCard
            v-for="order in pendingOrders" :key="order.id" class="pending-row"
            :status-text="getStatusText(order.status)" status-tone="warning"
            :title="order.table_label || (order.table_no ? `${order.table_no}号桌` : '扫码订单')"
            :amount="formatCents(order.total_amount ?? order.amount ?? 0)"
            :summary="`${order.items?.length || 0} 件`"
            @click="viewOrder(order.id)"
          >
            <template #actions><SqOrderActions :actions="pendingActions(order)" @action="(key) => onPendingAction(order, key)" /></template>
          </SqOrderCard>
        </div>
      </SqCard>

      <SqCard v-if="canUseGrowth" class="home-card" data-home-section="ai">
        <div class="goal-card">
          <div class="goal-head"><strong>本月营业额目标</strong><button type="button" class="text-link" aria-label="目标口径说明" @click="showGoalCaliber = !showGoalCaliber">ⓘ</button><button type="button" class="text-link" @click="openGoalEditor">{{ monthlyGoal?.has_goal ? '修改目标' : '设置目标' }} ›</button></div>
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
          <div class="card-head"><h2>✦ AI经营助手</h2><SqStatusPill class="scope-tag">今日行动 · 系统记录</SqStatusPill></div>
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
      </SqCard>
      <SqCard v-if="!isStaff && !canUseGrowth" class="home-card" data-home-section="overview" aria-labelledby="home-overview-title">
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
      </SqCard>

      <SqCard v-if="!canUseGrowth" class="home-card" data-home-section="entries" aria-labelledby="home-entries-title">
        <div class="card-head"><h2 id="home-entries-title">常用功能</h2></div>
        <div class="entry-grid">
          <button v-for="item in homeEntries" :key="item.key" type="button" class="entry-item" @click="router.push(item.to)">
            <van-icon :name="item.icon" /><span>{{ item.title }}</span>
          </button>
        </div>
      </SqCard>

      <SqCard v-if="!canUseGrowth" class="home-card" data-home-section="tables" aria-labelledby="home-tables-title">
        <div class="card-head">
          <h2 id="home-tables-title">桌台</h2><SqStatusPill class="scope-tag">全部门店</SqStatusPill>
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
      </SqCard>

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
  clearMerchantMonthlyGoal,
  fetchExperienceShareSummary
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
import SqCard from '@/components/mobile/SqCard.vue'
import SqOrderCard from '@/components/mobile/SqOrderCard.vue'
import SqOrderActions from '@/components/mobile/SqOrderActions.vue'
import SqStatusPill from '@/components/mobile/SqStatusPill.vue'
import SqNoticeBanner from '@/components/mobile/SqNoticeBanner.vue'
import { normalizeExperienceSummary, experienceYesterdayLine, experiencePendingItems } from '@/utils/experienceSummary'
import { briefPendingText, decideTableOverview, greetingForHour, overviewScopeLabel, storeScopeCompleteness, storeTruncationText, tablePartialText, TABLE_STORE_CAP } from '@/utils/merchantHomeCredibility'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const experienceSummary = ref(null)
async function loadExperienceSummary() { try { const res = await fetchExperienceShareSummary(); experienceSummary.value = normalizeExperienceSummary(res?.data) } catch { experienceSummary.value = null } }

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

// UI批4：首页待处理动作条件与原模板一致。
function pendingActions(order) {
  const busy = orderGuard.busy(order.id)
  const list = []
  if (canWrite.value && canConfirmMerchantPayment(order)) list.push({ key: 'confirmPayment', label: '确认收款', tone: 'warning', loading: busy, disabled: busy })
  if (actions.value.orders.reject && canRejectMerchantOrder(order)) list.push({ key: 'reject', label: '拒单', tone: 'danger', disabled: busy })
  if (canWrite.value && ['submitted', 'received'].includes(order.status) && (order.status === 'submitted' || isConfirmedPaid(order) || Number(order.total_amount ?? order.amount ?? 0) === 0)) list.push({ key: 'accept', label: '接单', tone: 'primary', loading: busy, disabled: busy })
  if (!list.length) list.push({ key: 'detail', label: '查看 ›', tone: 'plain' })
  return list
}
function onPendingAction(order, key) {
  ({ confirmPayment: () => confirmPayment(order), reject: () => rejectOrder(order.id), accept: () => acceptOrder(order.id), detail: () => viewOrder(order.id) }[key])?.()
}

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
  if (canLoadBusinessData) await Promise.all([loadOrders(), loadTodaySummary(), loadOverview(), loadBasicDiagnostics(), loadTableOverview(), loadMonthlyGoal(), loadRecentTasks(), loadOnboardingGuide(), loadExperienceSummary()])
  loading.value = false
  homeLoadedOnce = canLoadBusinessData
  if (canLoadBusinessData) homeRefresher.start()
})
</script>

<style scoped>
/* UI 批2：单层样式，全部引用设计令牌；增长版紧凑首屏为唯一变体块。 */
.merchant-home { min-height: calc(100dvh - 50px); padding: 12px 12px 72px; box-sizing: border-box; color: var(--sq-text); background: linear-gradient(180deg, var(--sq-soft-blue-border) 0, var(--sq-soft-blue-bg) 280px, var(--sq-page-bg) 520px); }
.growth-home { padding: 8px 12px 120px; }
.assistant-hero { position: relative; overflow: hidden; display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin: -12px -12px 0; padding: calc(20px + var(--sq-safe-top)) 16px 16px; border-radius: 0 0 24px 24px; background: radial-gradient(circle at 88% 8%, var(--sq-primary) 0, transparent 34%), var(--sq-hero-gradient); color: #fff; box-shadow: 0 14px 30px rgba(11, 47, 125, .22); }
.growth-home .assistant-hero { margin: -8px -12px 0; padding: calc(12px + var(--sq-safe-top)) 16px 8px; border-radius: 0 0 var(--sq-radius-hero-bottom) var(--sq-radius-hero-bottom); }
.hero-glow { position: absolute; inset: auto -50px -90px auto; width: 220px; height: 220px; border: 28px solid rgba(147, 197, 253, .16); border-radius: 50%; }
.hero-top { position: relative; z-index: 1; display: flex; width: 100%; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 16px; }
.growth-home .hero-top { align-items: center; margin-bottom: 8px; }
.hero-greeting p { margin: 4px 0 8px; font-size: 24px; font-weight: var(--sq-weight-bold); line-height: 1.35; }
.growth-home .hero-greeting p { margin: 0 0 4px; font-size: 20px; }
.hero-greeting span { color: var(--sq-text-on-hero); font-size: var(--sq-text-md); line-height: 1.55; }
.growth-home .hero-greeting span { font-size: var(--sq-text-sm); }
.hero-robot { position: relative; flex: none; width: 74px; height: 66px; margin-top: 4px; border-radius: 24px 24px 24px 24px; background: linear-gradient(160deg, #fff, var(--sq-text-on-hero)); box-shadow: 0 10px 24px rgba(0, 0, 0, .2); }
.growth-home .hero-robot { width: 46px; height: 40px; }
.hero-robot:before { content: ''; position: absolute; left: 13px; right: 13px; top: 14px; height: 34px; border-radius: 24px; background: var(--sq-navy); }
.growth-home .hero-robot:before { left: 9px; right: 9px; top: 10px; height: 24px; }
.hero-robot i, .hero-robot b { position: absolute; top: 27px; width: 11px; height: 6px; border: 3px solid var(--sq-tone-cyan-bg); border-bottom: 0; border-radius: 12px 12px 0 0; }
.hero-robot i { left: 22px; } .hero-robot b { right: 22px; }
.growth-home .hero-robot i { left: 16px; top: 19px; } .growth-home .hero-robot b { right: 16px; top: 19px; }
.merchant-identity { position: relative; z-index: 1; display: flex; align-items: center; gap: 12px; min-width: 0; }
.growth-home .merchant-identity { gap: 8px; }
.growth-home .merchant-identity .van-image { width: 24px !important; height: 24px !important; }
.merchant-copy { min-width: 0; }
.growth-home .merchant-copy { display: flex; align-items: center; gap: 8px; }
.merchant-copy h1 { margin: 0 0 4px; overflow: hidden; font-size: var(--sq-text-emphasis); line-height: 1.25; text-overflow: ellipsis; white-space: nowrap; color: #fff; }
.growth-home .merchant-copy h1 { margin: 0; font-size: var(--sq-text-md); font-weight: var(--sq-weight-medium); color: var(--sq-text-on-hero); }
.staff-subscription { margin: 4px 0 0; color: var(--sq-text-on-hero); font-size: var(--sq-text-sm); }
.subscription-link { position: relative; z-index: 1; flex: none; margin-left: auto; padding: 4px 0; border: 0; background: none; color: var(--sq-text-on-hero); font-size: var(--sq-text-sm); }
.layout-notice { margin-top: 12px; }
.layout-notice strong { margin-right: 8px; }
.loading-container { display: flex; align-items: center; justify-content: center; min-height: 45dvh; }
.home-sections { display: grid; gap: 12px; margin-top: 12px; }
.growth-home .home-sections { gap: 8px; margin-top: 8px; }
.home-sections .home-card { margin-bottom: 0; padding: 12px; }
.growth-home .home-card { padding: 8px 12px; }
.card-head { display: flex; align-items: center; gap: 8px; margin-bottom: 12px; }
.growth-home .card-head { margin-bottom: 8px; }
.card-head h2 { margin: 0; font-size: var(--sq-text-card-title); line-height: 1.3; }
.text-link { flex: none; padding: 4px 0; border: 0; background: none; color: var(--sq-primary); font-size: var(--sq-text-md); }
.scope-tag { flex: none; }
.brief-card { border: 0; background: var(--sq-brief-gradient); color: #fff; box-shadow: 0 12px 26px rgba(18, 63, 150, .2); }
.brief-head { flex-wrap: nowrap; }
.brief-head h2 { font-size: var(--sq-text-emphasis); white-space: nowrap; }
.growth-home .brief-head h2 { font-size: var(--sq-text-card-title); }
.brief-date { margin-left: auto; color: var(--sq-text-on-hero); font-size: var(--sq-text-sm); white-space: nowrap; }
.growth-home .brief-date { font-size: var(--sq-text-xs); }
.brief-card .scope-tag { background: rgba(255, 255, 255, .14); color: var(--sq-soft-blue-border); }
.growth-home .brief-card .scope-tag { display: none; }
.brief-card .text-link { color: var(--sq-text-on-hero); }
.brief-line { margin: 8px 0; color: var(--sq-text-secondary); font-size: var(--sq-text-md); line-height: 1.6; }
.brief-card .brief-line { color: var(--sq-text-on-hero); }
.pending-strip { display: flex; align-items: center; gap: 8px; width: 100%; padding: 12px 12px; border: 1px solid var(--sq-danger-soft-bg); border-radius: var(--sq-radius-control); background: var(--sq-danger-soft-bg); color: var(--sq-danger-strong); text-align: left; }
.growth-home .pending-strip { margin-top: 8px; padding: 8px 12px; }
.experience-strip { display:flex; align-items:center; gap: 8px; width:100%; margin-top: 12px; padding: 12px 12px; border:1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-control); background:var(--sq-soft-blue-bg); color:var(--sq-primary-dark); text-align:left; font-size: var(--sq-text-sm); line-height:1.5; }
.experience-strip span { flex:1; min-width:0; }
.pending-strip strong { flex: none; font-size: var(--sq-text-base); }
.pending-strip span { flex: 1; min-width: 0; overflow: hidden; font-size: var(--sq-text-sm); text-overflow: ellipsis; white-space: nowrap; }
.quiet-strip { padding: 8px 12px; border-radius: var(--sq-radius-control); background: var(--sq-page-bg); color: var(--sq-text-secondary); font-size: var(--sq-text-md); }
.brief-card .quiet-strip { background: rgba(255, 255, 255, .1); color: var(--sq-text-on-hero); }
.inline-error { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 12px; padding: 8px 12px; border-radius: var(--sq-radius-control); background: var(--sq-warning-bg); color: var(--sq-warning-strong); font-size: var(--sq-text-sm); }
.inline-error button { flex: none; border: 0; background: none; color: var(--sq-primary); }
.metric-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; margin-top: 12px; }
.growth-home .metric-grid { gap: 8px; margin-top: 8px; }
.metric-grid div { min-width: 0; padding: 12px 4px; border-radius: var(--sq-radius-control); background: var(--sq-page-bg); text-align: center; }
.growth-home .metric-grid div { padding: 8px 4px; }
.brief-card .metric-grid div { background: rgba(255, 255, 255, .1); }
.metric-grid strong, .metric-grid span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.metric-grid strong { font-size: 17px; font-variant-numeric: tabular-nums; }
.brief-card .metric-grid strong { font-size: 20px; }
.growth-home .metric-grid strong { font-size: var(--sq-text-emphasis); }
.metric-grid span { margin-top: 4px; color: var(--sq-text-secondary); font-size: var(--sq-text-xs); }
.brief-card .metric-grid span { color: var(--sq-text-on-hero); }
.basic-line { display: flex; flex-wrap: wrap; gap: 8px 16px; margin-top: 12px; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); }
.growth-hook { display: flex; gap: 8px; margin-top: 12px; padding: 12px; border: 1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-control); background: var(--sq-soft-blue-bg); }
.growth-hook-main { flex: 1; display: grid; gap: 4px; border: 0; background: transparent; color: var(--sq-navy); text-align: left; }
.growth-hook > button:last-child { border: 0; background: transparent; color: var(--sq-text-secondary); font-size: 20px; }
.pending-list { margin-top: 12px; border-top: 1px solid var(--sq-border-soft); }
.brief-card .pending-list { border-color: rgba(255, 255, 255, .16); }
.pending-row { display: flex; align-items: center; gap: 12px; padding: 12px 0; border-bottom: 1px solid var(--sq-border-soft); }
.brief-card .pending-row { border-color: rgba(255, 255, 255, .14); }
.pending-row:last-child { border-bottom: 0; padding-bottom: 4px; }
.pending-main { flex: 1; min-width: 0; }
.pending-main strong, .pending-main span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pending-main strong { font-size: var(--sq-text-base); }
.pending-main span { margin-top: 4px; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); }
.brief-card .pending-main span { color: var(--sq-text-on-hero); }
.pending-amount { font-size: var(--sq-text-card-title); font-variant-numeric: tabular-nums; }
.pending-actions { display: flex; flex: none; align-items: center; justify-content: flex-end; gap: 8px; min-width: 28px; color: var(--sq-text-weak); }
.reject-link { padding: 4px 4px; border: 0; background: transparent; color: var(--sq-text-weak); font-size: var(--sq-text-sm); }
.onboarding-guide { display: flex; align-items: center; justify-content: space-between; gap: 12px; border-color: var(--sq-soft-blue-border); background: var(--sq-soft-blue-bg); }
.growth-home .onboarding-guide { padding: 8px 12px; }
.onboarding-guide strong { font-size: var(--sq-text-card-title); color: var(--sq-navy); }
.growth-home .onboarding-guide strong { font-size: var(--sq-text-md); }
.onboarding-guide p { margin: 4px 0 0; color: var(--sq-text-secondary); font-size: var(--sq-text-md); line-height: 1.5; }
.growth-home .onboarding-guide p { margin-top: 4px; font-size: var(--sq-text-sm); }
.onboarding-guide .van-button { flex: none; }
.goal-card { padding: 16px; border-radius: var(--sq-radius-card); background: linear-gradient(135deg, var(--sq-soft-blue-bg), var(--sq-soft-blue-border)); color: var(--sq-navy); }
.growth-home .goal-card { padding: 8px 12px; }
.goal-head { display: flex; align-items: center; gap: 8px; }
.goal-head strong { flex: 1; }
.goal-metrics { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; margin-top: 12px; }
.growth-home .goal-metrics { margin-top: 8px; }
.goal-metrics span { color: var(--sq-text-secondary); font-size: var(--sq-text-sm); }
.goal-metrics strong { display: block; margin-top: 4px; color: var(--sq-navy); font-size: 20px; font-variant-numeric: tabular-nums; }
.growth-home .goal-metrics strong { margin-top: 4px; font-size: var(--sq-text-card-title); }
.goal-card p { margin: 12px 0 0; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); line-height: 1.6; }
.growth-home .goal-card p { margin-top: 8px; }
.goal-progress { height: 8px; margin-top: 12px; border-radius: var(--sq-radius-pill); background: rgba(18, 63, 150, .14); overflow: hidden; }
.growth-home .goal-progress { height: 7px; margin-top: 8px; }
.goal-progress i { display: block; height: 100%; border-radius: var(--sq-radius-pill); background: linear-gradient(90deg, var(--sq-primary), var(--sq-trend-bar)); transition: width .3s; }
.goal-editor { padding: 8px 16px 16px; }
.goal-editor p { margin: 12px 4px 0; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); line-height: 1.6; }
.goal-clear { margin-top: 16px; padding: 8px 0; border: 0; background: none; color: var(--sq-danger); font-size: var(--sq-text-md); }
.ai-suggestion { margin-top: 12px; padding: 16px; border: 1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-card); background: linear-gradient(125deg, var(--sq-card-bg), var(--sq-soft-blue-bg)); }
.growth-home .ai-suggestion { margin-top: 8px; padding: 8px 12px; }
.ai-suggestion h2 { font-size: var(--sq-text-card-title); }
.growth-home .ai-suggestion h2 { font-size: var(--sq-text-base); }
.ai-suggestion p { margin: 0; color: var(--sq-text); font-size: var(--sq-text-base); line-height: 1.65; }
.growth-home .ai-suggestion p { font-size: var(--sq-text-md); line-height: 1.5; }
.next-action-title { display: block; margin: 4px 0; color: var(--sq-navy); font-size: 17px; }
.next-action-buttons { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-top: 8px; }
.next-action-primary { min-height: var(--sq-touch-min); padding: 8px 16px; border: 0; border-radius: var(--sq-radius-pill); background: var(--sq-primary); color: #fff; font-size: var(--sq-text-md); font-weight: var(--sq-weight-medium); }
.next-action-primary:focus-visible { outline: 2px solid var(--sq-primary); outline-offset: 3px; }
.quick-title, .recent-tasks h3 { margin: 16px 0 12px; font-size: var(--sq-text-card-title); }
.growth-home .quick-title { margin: 8px 0 8px; font-size: var(--sq-text-base); }
.assistant-quick { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.assistant-quick button { display: grid; justify-items: center; gap: 4px; min-height: 66px; padding: 16px 8px; border: 1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-card); background: linear-gradient(145deg, var(--sq-card-bg), var(--sq-soft-blue-bg)); color: var(--sq-navy); }
.growth-home .assistant-quick button { gap: 4px; padding: 8px 4px; }
.assistant-quick button:active { background: var(--sq-soft-blue-border); }
.assistant-quick .van-icon { color: var(--sq-primary); font-size: 24px; }
.growth-home .assistant-quick .van-icon { font-size: 20px; }
.assistant-quick strong { font-size: var(--sq-text-md); }
.assistant-quick span { color: var(--sq-text-secondary); font-size: var(--sq-text-xs); }
.recent-tasks .card-head { margin-top: 16px; }
.growth-home .recent-tasks .card-head { margin: 8px 0 4px; }
.recent-tasks h3 { flex: 1; margin: 0; }
.growth-home .recent-tasks h3 { font-size: var(--sq-text-base); }
.recent-task { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 0; border: 0; border-bottom: 1px solid var(--sq-border-soft); background: none; color: inherit; text-align: left; }
.growth-home .recent-task { padding: 4px 0; }
.recent-task span { min-width: 0; }
.recent-task strong, .recent-task small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.recent-task small { margin-top: 4px; color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.recent-task .task-result { color: var(--sq-success); }
.recent-task em { flex: none; color: var(--sq-primary); font-size: var(--sq-text-sm); font-style: normal; }
.card-note { margin: 12px 0 0; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); line-height: 1.5; }
.assistant-composer { display: flex; align-items: center; gap: 8px; margin-top: 16px; padding: 8px 8px 8px 16px; border: 1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-pill); background: var(--sq-card-bg); box-shadow: 0 6px 22px rgba(15, 42, 107, .14); }
.growth-home .assistant-composer{position:fixed;left:10px;right:10px;bottom:calc(58px + env(safe-area-inset-bottom));z-index:30;margin: 0;padding: 6px 6px 6px 14px}
.assistant-composer input { flex: 1; min-width: 0; border: 0; outline: 0; color: var(--sq-text); font-size: 17px; }
.assistant-composer button { flex: none; width: var(--sq-touch-min); height: var(--sq-touch-min); border: 0; border-radius: 50%; background: var(--sq-primary-dark); color: #fff; font-size: 20px; }
.growth-home .assistant-composer button { width: var(--sq-touch-min); height: var(--sq-touch-min); }
.overview-filters { display: flex; align-items: center; gap: 8px; }
.overview-filters select { flex: 1; min-width: 0; height: 44px; padding: 0 8px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); background: var(--sq-card-bg); color: var(--sq-text); font-size: 17px; }
.overview-periods { display: flex; overflow: hidden; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); }
.overview-periods button { min-height: var(--sq-touch-min); padding: 8px 12px; border: 0; background: var(--sq-card-bg); color: var(--sq-text-secondary); font-size: var(--sq-text-md); }
.overview-periods button.active { background: var(--sq-primary); color: #fff; }
.overview-custom { display: flex; align-items: center; gap: 8px; margin-top: 8px; color: var(--sq-text-secondary); }
.overview-custom input { flex: 1; min-width: 0; height: 44px; padding: 0 8px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); color: var(--sq-text); font-size: 17px; }
.overview-grid { display: grid; grid-template-columns:repeat(2, minmax(0, 1fr)); gap: 8px; margin-top: 12px; }
.overview-stale { opacity: .45; }
.overview-grid > div { min-width: 0; padding: 12px; border: 1px solid var(--sq-border-soft); border-radius: var(--sq-radius-control); background: var(--sq-card-bg); }
.overview-grid span, .overview-grid small { display: block; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); }
.overview-grid strong { display: block; margin: 8px 0 4px; overflow: hidden; color: var(--sq-navy); font-size: 20px; font-variant-numeric: tabular-nums; text-overflow: ellipsis; white-space: nowrap; }
.overview-trend { display: flex; align-items: flex-end; gap: 8px; height: 92px; margin-top: 16px; border-bottom: 1px solid var(--sq-border); }
.overview-bar { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 4px; height: 100%; min-width: 0; color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.overview-bar i { display: block; width: min(28px, 80%); border-radius: 4px 4px 0 0; background: var(--sq-trend-bar); }
.overview-bar:last-child i { background: var(--sq-primary); }
.overview-reminders { margin: 12px 0 0; padding: 0; list-style: none; }
.overview-reminders li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 0; border-bottom: 1px solid var(--sq-border-soft); }
.overview-reminders strong { display: block; color: var(--sq-text); font-size: var(--sq-text-base); }
.overview-reminders small { color: var(--sq-text-secondary); }
.entry-grid { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 8px; }
.entry-item { display: flex; min-width: 0; min-height: 62px; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 8px 4px; border: 0; border-radius: var(--sq-radius-control); background: var(--sq-page-bg); color: var(--sq-text); }
.entry-item:active { background: var(--sq-soft-blue-bg); }
.entry-item .van-icon { color: var(--sq-primary); font-size: 24px; }
.entry-item span { max-width: 100%; overflow: hidden; font-size: var(--sq-text-sm); text-overflow: ellipsis; white-space: nowrap; }
.table-overview { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; width: 100%; padding: 0; border: 0; background: none; color: inherit; }
.table-overview span { padding: 12px 4px; border-radius: var(--sq-radius-control); background: var(--sq-page-bg); text-align: center; }
.table-overview span.attention { background: var(--sq-danger-soft-bg); color: var(--sq-danger-strong); }
.table-overview strong, .table-overview small { display: block; }
.table-overview strong { font-size: 20px; font-variant-numeric: tabular-nums; }
.table-overview small { margin-top: 4px; color: var(--sq-text-secondary); font-size: var(--sq-text-xs); }
@media (max-width: 360px) {
  .entry-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .metric-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .hero-robot { width: 58px; height: 54px; }
  .growth-home .hero-robot { width: 46px; height: 40px; }
  .hero-greeting p { font-size: 20px; }
  .assistant-quick strong { font-size: var(--sq-text-sm); }
}
</style>
