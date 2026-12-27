<template>
  <div class="merchant-tasks">
    <van-nav-bar title="任务中心" fixed placeholder>
      <template #right>
        <button type="button" class="nav-link" @click="showCreate = true">新建</button>
      </template>
    </van-nav-bar>
    <p class="scope-note">这里跟进经营建议与手动事项；订单待处理仍在订单页。AI 建议不会自动执行，采纳后由你确认完成。</p>
    <div class="filters" role="tablist" aria-label="任务状态">
      <button
        v-for="item in AI_TASK_FILTERS"
        :key="item.key || 'all'"
        type="button"
        :class="{ active: filter === item.key }"
        @click="setFilter(item.key)"
      >{{ item.label }}</button>
    </div>

    <van-loading v-if="loading" type="spinner" class="loading">加载中…</van-loading>
    <van-empty v-else-if="loadError" description="任务暂时加载失败">
      <van-button type="primary" size="small" @click="load">重新加载</van-button>
    </van-empty>
    <van-empty v-else-if="!tasks.length" description="暂无任务，可在 AI 对话里把建议存为任务">
      <van-button type="primary" size="small" @click="router.push('/m/merchant/ai/chat')">去问 AI 助手</van-button>
    </van-empty>
    <template v-else>
      <article v-for="task in tasks" :key="task.id" class="card">
        <header>
          <strong>{{ task.title }}</strong>
          <van-tag :type="tagType(task.status)">{{ aiTaskStatusLabel(task.status) }}</van-tag>
        </header>
        <p v-if="task.content_snapshot">{{ task.content_snapshot }}</p>
        <small>{{ aiTaskSourceLabel(task.source) }} · {{ formatTime(task.created_at) }}</small>
        <small v-if="aiTaskDueLabel(task)" :class="{ overdue: aiTaskIsOverdue(task) }">{{ aiTaskDueLabel(task) }}</small>
        <p v-if="task.completion_note" class="completion-note">结果：{{ task.completion_note }}</p>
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
      </article>
    </template>

    <van-dialog v-model:show="showCreate" title="新建任务" show-cancel-button @confirm="createTask">
      <van-field v-model="form.title" label="标题" maxlength="200" placeholder="如：核对待确认订单" />
      <van-field v-model="form.content" label="说明" type="textarea" rows="3" maxlength="2000" placeholder="要做什么、做到什么算完成" />
      <van-field v-model="form.due" label="截止" type="datetime-local" placeholder="可选" />
    </van-dialog>

    <van-dialog v-model:show="showComplete" title="标记完成" show-cancel-button @confirm="confirmComplete">
      <van-field v-model="completeNote" label="完成说明" type="textarea" rows="3" maxlength="1000" placeholder="结果如何（可选），会显示在任务和助手首页" />
    </van-dialog>

    <van-dialog v-model:show="showDue" title="设置截止时间" show-cancel-button @confirm="confirmDue">
      <van-field v-model="dueValue" label="截止" type="datetime-local" />
      <div class="due-clear"><van-button size="small" plain @click="clearDue">清除截止</van-button></div>
    </van-dialog>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { createMerchantTask, fetchMerchantSuggestionExecutions, updateMerchantSuggestionExecution } from '@/api/modules'
import { AI_TASK_FILTERS, aiTaskActions, aiTaskDueLabel, aiTaskIsOpen, aiTaskIsOverdue, aiTaskSourceLabel, aiTaskStatusLabel } from '@/utils/aiTaskCenter'

const router = useRouter()
const tasks = ref([])
const filter = ref('')
const loading = ref(false)
const loadError = ref(false)
const busyId = ref(0)
const showCreate = ref(false)
const form = ref({ title: '', content: '', due: '' })
const showComplete = ref(false)
const completeNote = ref('')
const completingTask = ref(null)
const showDue = ref(false)
const dueValue = ref('')
const dueTask = ref(null)

function tagType(status) {
  if (status === 'completed' || status === 'executed') return 'success'
  if (status === 'in_progress' || status === 'adopted') return 'primary'
  if (status === 'ignored' || status === 'rejected') return 'default'
  return 'warning'
}

function formatTime(value) {
  return value ? String(value).replace('T', ' ').slice(0, 16) : ''
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const params = { page_size: 50 }
    if (filter.value) params.status = filter.value
    const res = await fetchMerchantSuggestionExecutions(params)
    tasks.value = res?.data?.rows || []
  } catch {
    loadError.value = true
    tasks.value = []
  } finally {
    loading.value = false
  }
}

function setFilter(key) {
  filter.value = key
  load()
}

function onAction(task, status) {
  if (status === 'completed') {
    completingTask.value = task
    completeNote.value = task.completion_note || ''
    showComplete.value = true
    return
  }
  updateStatus(task, status)
}

async function confirmComplete() {
  const task = completingTask.value
  if (!task || busyId.value) return
  busyId.value = task.id
  try {
    await updateMerchantSuggestionExecution(task.id, { status: 'completed', completion_note: completeNote.value.trim() })
    showToast('任务已完成')
    await load()
  } catch {
    showToast('更新失败，请刷新后重试')
  } finally {
    busyId.value = 0
    completingTask.value = null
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
    filter.value = ''
    await load()
  } catch {
    showToast('创建失败，请稍后再试')
  }
}

onMounted(load)
</script>

<style scoped>
.merchant-tasks { min-height: 100vh; background: #f7f8fa; padding: 12px 12px 24px; box-sizing: border-box; }
.nav-link { border: 0; background: transparent; color: #2563eb; font-size: 14px; }
.scope-note { margin: 0 2px 10px; color: #64748b; font-size: 12px; line-height: 1.6; }
.filters { display: flex; gap: 8px; overflow-x: auto; padding-bottom: 10px; scrollbar-width: none; }
.filters::-webkit-scrollbar { display: none; }
.filters button { flex: 0 0 auto; border: 1px solid #e2e8f0; background: #fff; border-radius: 999px; padding: 7px 12px; color: #334155; font-size: 13px; }
.filters button.active { border-color: #2563eb; background: #2563eb; color: #fff; }
.card { background: #fff; border-radius: 12px; padding: 14px; margin-bottom: 10px; display: grid; gap: 7px; }
.card header { display: flex; gap: 8px; align-items: flex-start; justify-content: space-between; }
.card header strong { font-size: 15px; line-height: 1.45; overflow-wrap: anywhere; }
.card p { margin: 0; color: #475569; font-size: 13px; line-height: 1.65; white-space: pre-wrap; overflow-wrap: anywhere; }
.card small { color: #94a3b8; font-size: 12px; }
.actions { display: flex; gap: 8px; flex-wrap: wrap; }
.card small.overdue { color: #dc2626; font-weight: 600; }
.completion-note { color: #166534 !important; }
.due-clear { padding: 10px 16px 14px; }
.loading { text-align: center; padding: 40px; }
</style>
