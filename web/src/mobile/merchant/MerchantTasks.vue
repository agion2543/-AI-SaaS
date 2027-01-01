<template>
  <div class="merchant-tasks">
    <header class="tasks-hero">
      <div>
        <h1>任务</h1>
        <p>跟进经营计划，记录每次行动的结果</p>
      </div>
      <button type="button" class="hero-new" @click="showCreate = true">新建</button>
    </header>
    <details class="scope-note"><summary>任务如何使用</summary>这里跟进经营建议与手动事项。订单请在订单页处理。采纳建议后，由你执行并确认完成。</details>
    <SqCard v-for="item in experiencePending" :key="item.key" class="card experience-todo">
      <span class="task-icon tone-orange"><van-icon name="comment-o" size="22" /></span>
      <div class="card-main">
        <header><strong>{{ item.title }}</strong><SqStatusPill tone="warning">种草卡待处理</SqStatusPill></header>
        <p>{{ item.detail }}</p>
        <div class="actions"><van-button size="small" type="primary" @click="router.push(item.to)">去处理</van-button></div>
      </div>
    </SqCard>
    <div class="filters" role="tablist" aria-label="任务状态">
      <button
        v-for="item in AI_TASK_TABS"
        :key="item.key"
        type="button"
        role="tab"
        :aria-selected="tab === item.key"
        :class="{ active: tab === item.key }"
        @click="tab = item.key"
      >{{ item.label }}<span v-if="tabCounts[item.key]" class="tab-count">{{ tabCounts[item.key] }}</span></button>
    </div>

<van-loading v-if="loading" type="spinner" class="loading">加载中…</van-loading>
    <van-empty v-else-if="loadError" description="任务暂时加载失败">
      <van-button type="primary" size="small" @click="load">重新加载</van-button>
    </van-empty>
    <van-empty v-else-if="!visibleTasks.length && !(tab === 'processing' && monthlyGoal?.has_goal)" :description="emptyDescription">
      <van-button type="primary" size="small" @click="router.push('/m/merchant/ai/chat')">去问AI经营助手</van-button>
    </van-empty>
    <template v-else>
      <SqCard v-if="tab === 'processing' && monthlyGoal?.has_goal" class="card goal-card">
        <span class="task-icon tone-blue"><van-icon name="aim" size="22" /></span>
        <div class="card-main">
          <header><strong>本月营业额目标</strong><SqStatusPill tone="primary">进行中</SqStatusPill></header>
          <div class="goal-nums"><span>{{ formatCents(monthlyGoal.target_amount_cents) }}<small>目标</small></span><span class="goal-arrow">→</span><span class="goal-done">{{ formatCents(monthlyGoal.month_net_cents) }}<small>已完成（系统记录）</small></span><span class="goal-pct">{{ monthlyGoal.progress_percent }}%<small>完成进度</small></span></div>
          <div class="goal-progress" role="progressbar" :aria-valuenow="monthlyGoal.progress_percent" aria-valuemin="0" aria-valuemax="100"><i :style="{ width: goalProgressBarWidth(monthlyGoal.progress_percent) + '%' }"></i></div>
          <small>{{ monthlyGoal.remaining_cents > 0 ? `还差 ${formatCents(monthlyGoal.remaining_cents)}（按系统记录净额）` : '本月目标已达成（按系统记录）' }}</small>
        </div>
      </SqCard>
      <SqCard v-for="task in visibleTasks" :key="task.id" class="card">
        <span class="task-icon" :class="taskTone(task)"><van-icon :name="taskIcon(task)" size="22" /></span>
        <div class="card-main">
        <header>
          <strong>{{ task.title }}</strong>
          <SqStatusPill :tone="taskPillTone(task.status)">{{ aiTaskStatusLabel(task.status) }}</SqStatusPill>
        </header>
        <p v-if="task.content_snapshot">{{ task.content_snapshot }}</p>
        <small>{{ aiTaskSourceLabel(task.source) }} · {{ formatTime(task.created_at) }}</small>
        <small v-if="aiTaskDueLabel(task)" :class="{ overdue: aiTaskIsOverdue(task) }">{{ aiTaskDueLabel(task) }}</small>
        <div v-if="task.completion_note" class="review-result">
          <strong>执行复盘</strong>
          <p v-if="parseGrowthTaskReview(task.completion_note).note">{{ parseGrowthTaskReview(task.completion_note).note }}</p>
          <dl v-if="parseGrowthTaskReview(task.completion_note).metrics.length">
            <div v-for="(metric, index) in parseGrowthTaskReview(task.completion_note).metrics" :key="index">
              <dt>{{ metric.label }}</dt><dd>{{ metric.value }}</dd>
            </div>
          </dl>
          <small>商家记录的数据，关联金额不代表活动带来的新增收入。</small>
        </div>
        <div v-if="aiTaskActions(task.status).length" class="actions">
          <van-button
            v-for="action in aiTaskActions(task.status)"
            :key="action.status"
            size="small"
            :type="action.type === 'primary' ? 'primary' : 'default'"
            :loading="busyId === task.id"
            @click="onAction(task, action.status)"
          >{{ action.label }}</van-button>
          <van-button v-if="aiTaskIsOpen(task.status)" size="small" plain @click="openDueEditor(task)">{{ task.due_at ? '改截止' : '设截止' }}</van-button>
        </div>
        </div>
      </SqCard>
    </template>

    <van-dialog v-model:show="showCreate" title="新建任务" show-cancel-button @confirm="createTask">
      <div class="task-templates">
        <span>选择经营任务模板（可修改）</span>
        <div>
          <button v-for="template in taskTemplates" :key="template.key" type="button" @click="applyTemplate(template)">{{ template.label }}</button>
        </div>
      </div>
      <van-field v-model="form.title" label="标题" maxlength="200" placeholder="如：核对待确认订单" />
      <van-field v-model="form.content" label="说明" type="textarea" rows="3" maxlength="2000" placeholder="要做什么、做到什么算完成" />
      <van-field v-model="form.due" label="截止" type="datetime-local" placeholder="可选" />
    </van-dialog>

    <van-dialog v-model:show="showComplete" title="标记完成" show-cancel-button @confirm="confirmComplete">
    <van-field v-model="completeNote" label="完成说明" type="textarea" rows="4" maxlength="1000" placeholder="可记录执行情况、活动投入、关联订单和顾客反馈；暂无数据可先写待补充" />
      <details class="review-fields">
        <summary>填写活动数据（选填）</summary>
        <p>按实际记录填写。没有数据请留空，金额不代表活动带来的新增收入。</p>
        <van-field v-model="reviewFields.cost" label="活动投入" type="number" placeholder="元" />
        <van-field v-model="reviewFields.revenue" label="关联金额" type="number" placeholder="元" />
        <van-field v-model="reviewFields.orders" label="关联订单" type="digit" placeholder="单数" />
        <van-field v-model="reviewFields.newCustomers" label="来源新客" type="digit" placeholder="人数" />
        <van-field v-model="reviewFields.source" label="数据来源" maxlength="100" placeholder="如：门店活动记录" />
      </details>
    </van-dialog>

    <van-dialog v-model:show="showDue" title="设置截止时间" show-cancel-button @confirm="confirmDue">
      <van-field v-model="dueValue" label="截止" type="datetime-local" />
      <div class="due-clear"><van-button size="small" plain @click="clearDue">清除截止</van-button></div>
    </van-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showConfirmDialog, showToast } from 'vant'
import { createMerchantTask, fetchExperienceShareSummary, fetchMerchantMonthlyGoal, fetchMerchantSuggestionExecutions, updateMerchantSuggestionExecution } from '@/api/modules'
import { normalizeExperienceSummary, experiencePendingItems } from '@/utils/experienceSummary'
import { AI_TASK_TABS, aiTaskActions, aiTaskDueLabel, aiTaskInTab, aiTaskIsOpen, aiTaskIsOverdue, aiTaskSourceLabel, aiTaskStatusLabel, aiTaskTabKey } from '@/utils/aiTaskCenter'
import { validatedMonthlyGoal, goalProgressBarWidth } from '@/utils/merchantGoal'
import { formatCents } from '@/utils/productPricing'
import { buildGrowthTaskReview, parseGrowthTaskReview, editGrowthTaskReview } from '@/utils/growthTaskReview'
import { GROWTH_PLANS, growthPlanContent } from '@/utils/growthPlans'
import SqCard from '@/components/mobile/SqCard.vue'
import SqStatusPill from '@/components/mobile/SqStatusPill.vue'

const router = useRouter()
const tasks = ref([])
const tab = ref('pending')
const monthlyGoal = ref(null)
const loading = ref(false)
const loadError = ref(false)
const busyId = ref(0)
const showCreate = ref(false)
const form = ref({ title: '', content: '', due: '' })
const taskTemplates = [
  {
    key: 'acquisition', label: '新客拉新', title: '制定新客拉新计划',
    content: '目标客群：\n推广渠道：\n活动商品与优惠：\n预算上限：\n执行时间：\n复盘记录：入口、咨询、关联订单与实际投入'
  },
  {
    key: 'retention', label: '老客回访', title: '规划老客回访',
    content: '回访对象与依据：\n可用的联系渠道：\n回访内容：\n执行时间：\n复盘记录：回访人数、回应和关联复购订单'
  },
  {
    key: 'products', label: '餐品优化', title: '优化餐品组合',
    content: '参考商品与销量：\n拟调整的组合：\n成本与建议售价：\n试行时间：\n复盘记录：组合销量、关联金额与顾客反馈'
  }
]
async function applyTemplate(template) {
  if (form.value.title.trim() || form.value.content.trim()) {
    try {
      await showConfirmDialog({ title: '替换当前内容？', message: '模板将替换已填写的标题和说明，截止时间保留。' })
    } catch { return }
  }
  form.value.title = template.title
  const plan = GROWTH_PLANS.find((item) => item.key === template.key)
  form.value.content = plan ? growthPlanContent(plan) : template.content
}
const showComplete = ref(false)
const completeNote = ref('')
const emptyReviewFields = () => ({ cost: '', revenue: '', orders: '', newCustomers: '', source: '' })
const reviewFields = ref(emptyReviewFields())
const completingTask = ref(null)
const showDue = ref(false)
const dueValue = ref('')
const dueTask = ref(null)

function formatTime(value) {
  return value ? String(value).replace('T', ' ').slice(0, 16) : ''
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const res = await fetchMerchantSuggestionExecutions({ page_size: 50 })
    tasks.value = res?.data?.rows || []
  } catch {
    loadError.value = true
    tasks.value = []
  } finally {
    loading.value = false
  }
}

const visibleTasks = computed(() => tasks.value.filter((t) => aiTaskInTab(t, tab.value)))
const tabCounts = computed(() => Object.fromEntries(AI_TASK_TABS.map((t) => [t.key, tasks.value.filter((x) => aiTaskInTab(x, t.key)).length])))
const emptyDescription = computed(() => ({ pending: '暂无待处理任务，可在 AI 对话里把建议存为任务', processing: '暂无进行中任务，在待处理里点「开始执行」后会出现在这里', done: '暂无已完成任务' }[tab.value]))
const taskIcon = (task) => task.source === 'ai_chat' ? 'chat-o' : task.source === 'task_manual' ? 'edit' : 'bulb-o'
const taskTone = (task) => task.source === 'ai_chat' ? 'tone-purple' : task.source === 'task_manual' ? 'tone-orange' : 'tone-blue'
const taskPillTone = (status) => ({ processing: 'primary', done: 'success' }[aiTaskTabKey(status)] || 'warning')
async function loadGoal() {
  try {
    const res = await fetchMerchantMonthlyGoal()
    monthlyGoal.value = validatedMonthlyGoal(res?.data)
  } catch { monthlyGoal.value = null }
}

function onAction(task, status) {
  if (status === 'completed') {
    completingTask.value = task
    const review = editGrowthTaskReview(task.completion_note)
    completeNote.value = review.note
    reviewFields.value = review.fields
    showComplete.value = true
    return
  }
  updateStatus(task, status)
}

async function confirmComplete() {
  const task = completingTask.value
  if (!task || busyId.value) return
  const review = buildGrowthTaskReview(completeNote.value, reviewFields.value)
  if (review.error) {
    showToast(review.error)
    showComplete.value = true
    return
  }
  busyId.value = task.id
  try {
    await updateMerchantSuggestionExecution(task.id, { status: 'completed', completion_note: review.text })
    showToast('任务已完成')
    completingTask.value = null
    await load()
  } catch {
    showToast('更新失败，请刷新后重试')
    showComplete.value = true
  } finally {
    busyId.value = 0
  }
}

function openDueEditor(task) {
  dueTask.value = task
  dueValue.value = task.due_at ? String(task.due_at).slice(0, 16) : ''
  showDue.value = true
}

async function confirmDue() {
  const task = dueTask.value
  if (!task || busyId.value) return
  if (!dueValue.value) { showToast('请选择截止时间，或点清除截止'); showDue.value = true; return }
  busyId.value = task.id
  try {
    await updateMerchantSuggestionExecution(task.id, { status: task.status, due_at: new Date(dueValue.value).toISOString() })
    showToast('截止时间已保存')
    await load()
  } catch {
    showToast('保存失败，请刷新后重试')
  } finally {
    busyId.value = 0
    dueTask.value = null
  }
}

async function clearDue() {
  const task = dueTask.value
  if (!task || busyId.value) return
  busyId.value = task.id
  try {
    await updateMerchantSuggestionExecution(task.id, { status: task.status, clear_due_at: true })
    showToast('截止时间已清除')
    showDue.value = false
    await load()
  } catch {
    showToast('保存失败，请刷新后重试')
  } finally {
    busyId.value = 0
    dueTask.value = null
  }
}

async function updateStatus(task, status) {
  if (busyId.value) return
  busyId.value = task.id
  try {
    await updateMerchantSuggestionExecution(task.id, { status })
    showToast('任务已更新')
    await load()
  } catch {
    showToast('更新失败，请刷新后重试')
  } finally {
    busyId.value = 0
  }
}

async function createTask() {
  const title = form.value.title.trim()
  if (!title) {
    showToast('请填写任务标题')
    showCreate.value = true
    return
  }
  try {
    const payload = { title, content: form.value.content.trim(), source: 'task_manual' }
    if (form.value.due) payload.due_at = new Date(form.value.due).toISOString()
    const res = await createMerchantTask(payload)
    showToast(res?.data?.created === false ? '已有同名待处理任务' : '任务已创建')
    form.value = { title: '', content: '', due: '' }
    tab.value = 'pending'
    await load()
  } catch {
    showToast('创建失败，请稍后再试')
    showCreate.value = true
  }
}

const experiencePending = ref([])
async function loadExperiencePending() { try { const res = await fetchExperienceShareSummary(); experiencePending.value = experiencePendingItems(normalizeExperienceSummary(res?.data)) } catch { experiencePending.value = [] } }
onMounted(() => { load(); loadGoal(); loadExperiencePending() })
</script>

<style scoped>
.merchant-tasks { min-height: 100dvh; background: var(--sq-page-bg); padding: 0 16px 88px; box-sizing: border-box; }
.tasks-hero { display: flex; align-items: flex-start; justify-content: space-between; margin: 0 -16px 12px; padding: 16px 16px 20px; background: var(--sq-card-bg); color: var(--sq-navy); border-bottom: 1px solid var(--sq-border-soft); border-radius: 0 0 var(--sq-radius-card) var(--sq-radius-card); }
.tasks-hero h1 { margin: 0; font-size: 24px; line-height: 1.2; }
.tasks-hero p { margin: 4px 0 0; font-size: 12px; line-height: 18px; color: var(--sq-text-secondary); }
.hero-new { flex: none; min-height: var(--sq-touch-min); padding: 8px 16px; border: 0; border-radius: 999px; background: var(--sq-primary); color: var(--sq-card-bg); font-size: 14px; font-weight: 600; }
.scope-note { margin: 0 4px 12px; color: var(--sq-text-secondary); font-size: 12px; line-height: 1.6; }
.scope-note summary { color:var(--sq-primary-dark); cursor:pointer; width:fit-content; }
.filters { display: flex; gap: 4px; padding: 4px; margin-bottom: 12px; border: 1px solid var(--sq-border); border-radius: 999px; background: var(--sq-card-bg); box-shadow: var(--sq-shadow-card); }
.filters button { flex: 1; display: flex; align-items: center; justify-content: center; gap: 8px; border: 0; background: transparent; border-radius: 999px; padding: 12px 4px; color: var(--sq-text-secondary); font-size: 15px; }
.filters button.active { background: var(--sq-primary); color: var(--sq-card-bg); font-weight: var(--sq-weight-medium); }
.tab-count { min-width: 20px; padding: 4px 4px; border-radius: 999px; background: var(--sq-soft-blue-bg); color: var(--sq-primary); font-size: 12px; line-height: 1.4; }
.filters button.active .tab-count { background: var(--sq-card-bg); color: var(--sq-primary); }
.card { display: flex; gap: 12px; }
.experience-todo { margin-bottom: var(--sq-card-gap); }
.task-icon { flex: none; width: 44px; height: 44px; border-radius: 12px; display: grid; place-items: center; }
.tone-blue { background: var(--sq-tone-blue-bg); color: var(--sq-primary); } .tone-purple { background: var(--sq-tone-purple-bg); color: var(--sq-tone-purple); } .tone-orange { background: var(--sq-tone-orange-bg); color: var(--sq-tone-orange); }
.card-main { flex: 1; min-width: 0; display: grid; gap: 8px; }
.card header { display: flex; gap: 8px; align-items: flex-start; justify-content: space-between; }
.card header strong { font-size: 15px; line-height: 1.45; overflow-wrap: anywhere; color: var(--sq-navy); }
.card p { margin: 0; color: var(--sq-text-secondary); font-size: 14px; line-height: 1.65; white-space: pre-wrap; overflow-wrap: anywhere; }
.card small { color: var(--sq-text-weak); font-size: 12px; }
.actions { display: flex; gap: 8px; flex-wrap: wrap; justify-content: flex-end; }
.card small.overdue { color: var(--sq-danger); font-weight: 600; }
.review-result { padding: 12px; border-radius: 12px; background:var(--sq-success-bg); color:var(--sq-success); display:grid; gap: 4px; }
.review-result > strong { font-size: 14px; }
.review-result dl { margin: 0; display:grid; gap: 4px; }
.review-result dl > div { display:flex; justify-content:space-between; gap: 8px; font-size: 12px; }
.review-result dd { margin: 0; overflow-wrap:anywhere; text-align:right; }
.review-result small { color:var(--sq-success); }
.goal-nums { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; font-size: 20px; font-weight: 700; color: var(--sq-navy); font-variant-numeric: tabular-nums; }
.goal-nums small { display: block; font-size: 12px; font-weight: 400; }
.goal-done { color: var(--sq-primary); } .goal-arrow { color: var(--sq-text-weak); font-size: 14px; } .goal-pct { margin-left: auto; }
.goal-progress { height: 6px; border-radius: 999px; background: var(--sq-border); overflow: hidden; }
.goal-progress i { display: block; height: 100%; border-radius: 999px; background: var(--sq-primary); }
.due-clear { padding: 12px 16px 16px; }
.review-fields { margin: 8px 16px 16px; border:1px solid var(--sq-border); border-radius: 12px; overflow:hidden; }
.review-fields summary { padding: 12px 12px; color:var(--sq-primary-dark); font-size: 14px; cursor:pointer; background:var(--sq-soft-blue-bg); }
.review-fields p { margin: 8px 12px; color:var(--sq-text-secondary); font-size: 12px; line-height:1.5; }
.task-templates { padding: 12px 16px; }
.task-templates > span { color:var(--sq-text-secondary); font-size: 12px; }
.task-templates > div { display:flex; flex-wrap:wrap; gap: 8px; margin-top: 8px; }
.task-templates button { border:1px solid var(--sq-soft-blue-border); border-radius: 16px; padding: 8px 12px; background:var(--sq-soft-blue-bg); color:var(--sq-primary-dark); font-size: 12px; }
.loading { text-align: center; padding: 40px; }
</style>
