<template>
  <div class="ai-chat">
    <van-nav-bar title="AI经营助手" left-arrow fixed placeholder @click-left="router.push('/m/merchant/home')">
      <template #right>
        <button type="button" class="nav-link" @click="router.push('/m/merchant/tasks')">任务</button>
      </template>
    </van-nav-bar>
    <AiFirstNotice />
    <SqNoticeBanner class="scope-note" icon="info-o">只读问答：数字来自系统记录，AI 只做归纳建议，不会自动改价、发券、发消息或确认收款。建议确认有用后，可整理为任务跟进。</SqNoticeBanner>

    <div class="quick" aria-label="快捷问题">
      <button v-for="q in quickQuestions" :key="q" type="button" :disabled="sending" @click="send(q)">{{ q }}</button>
    </div>

    <div ref="listRef" class="messages">
      <van-empty v-if="!messages.length" description="问问今天的经营情况，或点上方快捷问题" />
      <article v-for="(msg, index) in messages" :key="index" class="bubble" :class="msg.role">
        <p>{{ msg.content }}</p>
        <small v-if="msg.asOf" class="as-of">数据时点 {{ msg.asOf }} · 系统记录</small>
        <div v-if="msg.role === 'assistant' && msg.suggestedTasks?.length" class="suggested">
          <small>待你确认的任务草稿（不会自动执行）</small>
          <button v-for="(t, ti) in msg.suggestedTasks" :key="ti" type="button" :disabled="!!msg.savedTaskId" @click="openSuggestedTask(msg, index, t)">
            {{ t.title }}<span>{{ t.reason }}</span>
          </button>
        </div>
        <div v-if="msg.role === 'assistant'" class="bubble-actions">
          <van-button size="small" type="primary" plain :disabled="!!msg.savedTaskId" @click="openTaskEditor(msg, index)">
            {{ msg.savedTaskId ? '已存为任务' : '整理为任务' }}
          </van-button>
          <van-button v-if="msg.savedTaskId" size="mini" plain @click="router.push('/m/merchant/tasks')">去任务中心</van-button>
        </div>
      </article>
      <div v-if="sending" class="bubble assistant"><p>正在看系统记录并整理…</p></div>
      <div v-if="errorText" class="error-card" role="alert">
        <p>{{ errorText }}</p>
        <van-button v-if="lastPayload" size="small" type="primary" :loading="sending" @click="retryLast">使用原编号确认结果</van-button>
      </div>
    </div>

    <form class="composer" :style="{ bottom: `calc(50px + ${keyboardInset}px)` }" @submit.prevent="send()">
      <van-field
        v-model="draft"
        rows="1"
        autosize
        type="textarea"
        maxlength="500"
        placeholder="问经营问题，如：今天先处理什么？"
        :disabled="sending"
        @focus="scrollToBottom"
      />
      <van-button type="primary" native-type="submit" :loading="sending" :disabled="!draft.trim()">发送</van-button>
    </form>

    <van-popup v-model:show="showTaskEditor" position="bottom" round :close-on-click-overlay="savingIndex < 0" class="task-editor">
      <form @submit.prevent="saveEditedTask">
        <div class="editor-head">
          <div><strong>整理经营任务</strong><p>核对内容后保存，稍后可在任务中心跟进。</p></div>
          <button type="button" class="nav-link" :disabled="savingIndex >= 0" @click="showTaskEditor = false">关闭</button>
        </div>
        <van-field v-model="taskDraft.title" label="任务标题" maxlength="200" placeholder="填写要做的事" />
        <van-field v-model="taskDraft.content" label="行动说明" type="textarea" rows="5" maxlength="2000" show-word-limit placeholder="填写执行步骤与复盘方式" />
        <van-field v-model="taskDraft.due" label="截止时间" type="datetime-local" />
        <div class="editor-footer">
          <van-button type="primary" block native-type="submit" :loading="savingIndex >= 0" :disabled="!taskDraft.title.trim()">确认保存任务</van-button>
        </div>
      </form>
    </van-popup>
  </div>
</template>

<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import { chatMerchantAI, createMerchantTask } from '@/api/modules'
import AiFirstNotice from '@/components/AiFirstNotice.vue'
import SqNoticeBanner from '@/components/mobile/SqNoticeBanner.vue'
import { describeAIError } from '@/utils/aiContract'
import { runAIRequest } from '@/utils/aiRequestKey'
import { aiTaskTitleFromAnswer } from '@/utils/aiTaskCenter'

const router = useRouter()
const route = useRoute()
const quickQuestions = ['今天先处理什么？', '近7天经营怎么样？', '种草卡和待处理反馈怎么样？', '制定拉新计划', '规划老客回访']
const messages = ref([])
const draft = ref(typeof route.query.q === 'string' ? route.query.q.slice(0, 500) : '')
const sending = ref(false)
const errorText = ref('')
const lastPayload = ref(null)
const savingIndex = ref(-1)
const listRef = ref(null)
const showTaskEditor = ref(false)
const editingIndex = ref(-1)
const taskDraft = ref({ title: '', content: '', due: '' })
// 键盘避让：visualViewport 缩小时把输入条抬到键盘上方（纯视觉，不改发送逻辑）
const keyboardInset = ref(0)
function syncKeyboardInset() {
  const vv = window.visualViewport
  keyboardInset.value = vv ? Math.max(0, Math.round(window.innerHeight - vv.height - vv.offsetTop)) : 0
}
onMounted(() => { window.visualViewport?.addEventListener('resize', syncKeyboardInset); window.visualViewport?.addEventListener('scroll', syncKeyboardInset) })
onBeforeUnmount(() => { window.visualViewport?.removeEventListener('resize', syncKeyboardInset); window.visualViewport?.removeEventListener('scroll', syncKeyboardInset) })

async function scrollToBottom() {
  await nextTick()
  if (listRef.value) listRef.value.scrollTop = listRef.value.scrollHeight
}

async function requestAnswer(payload) {
  sending.value = true
  errorText.value = ''
  try {
    const res = await runAIRequest(
      'merchant-ai-chat',
      payload,
      (key) => chatMerchantAI(payload, key),
      { retryIfUnknown: true, onUnknownConfirm: (m) => showToast(m) },
    )
    const data = res?.data || {}
    messages.value.push({
      role: 'assistant',
      content: data.answer || '暂未生成回答，请稍后再试。',
      asOf: data.as_of ? String(data.as_of).replace('T', ' ').slice(0, 16) : '',
      suggestedTasks: Array.isArray(data.suggested_tasks) ? data.suggested_tasks.slice(0, 3) : [],
    })
    lastPayload.value = null
  } catch (err) {
    lastPayload.value = payload
    errorText.value = err?.message && String(err.message).includes('原请求编号')
      ? err.message
      : describeAIError(err, 'AI 回答失败').message
  } finally {
    sending.value = false
    scrollToBottom()
  }
}

async function send(question) {
  const message = String(question || draft.value || '').trim()
  if (!message || sending.value) return
  const history = messages.value.slice(-6).map((m) => ({
    role: m.role,
    content: String(m.content).slice(0, 500),
  }))
  messages.value.push({ role: 'user', content: message })
  draft.value = ''
  scrollToBottom()
  await requestAnswer({ message, history })
}

async function retryLast() {
  if (!lastPayload.value || sending.value) return
  await requestAnswer(lastPayload.value)
}

function openSuggestedTask(msg, index, task) {
  if (msg.savedTaskId || savingIndex.value >= 0) return
  editingIndex.value = index
  taskDraft.value = { title: String(task.title || '').slice(0, 200), content: String(task.content || '').slice(0, 2000), due: '' }
  showTaskEditor.value = true
}

function openTaskEditor(msg, index) {
  if (msg.savedTaskId || savingIndex.value >= 0) return
  editingIndex.value = index
  taskDraft.value = {
    title: aiTaskTitleFromAnswer(msg.content).slice(0, 200),
    content: String(msg.content).slice(0, 2000),
    due: '',
  }
  showTaskEditor.value = true
}

async function saveEditedTask() {
  const index = editingIndex.value
  const msg = messages.value[index]
  const title = taskDraft.value.title.trim()
  if (!msg || msg.savedTaskId || savingIndex.value >= 0 || !title) return
  const due = taskDraft.value.due ? new Date(taskDraft.value.due) : null
  if (due && Number.isNaN(due.getTime())) {
    showToast('截止时间格式不正确')
    return
  }
  savingIndex.value = index
  try {
    const payload = {
      title,
      content: taskDraft.value.content.trim(),
      source: 'ai_chat',
    }
    if (due) payload.due_at = due.toISOString()
    const res = await createMerchantTask(payload)
    msg.savedTaskId = res?.data?.task?.id || true
    showTaskEditor.value = false
    showToast(res?.data?.created === false ? '已有同名待处理任务' : '已存为任务')
  } catch {
    showToast('存为任务失败，请稍后再试')
  } finally {
    savingIndex.value = -1
  }
}
</script>

<style scoped>
/* UI 批2：深蓝头与助手首页衔接，全部引用设计令牌。 */
.ai-chat { display: flex; flex-direction: column; min-height: 100dvh; padding: 0 12px 96px; box-sizing: border-box; background: var(--sq-page-bg); color: var(--sq-text); }
.ai-chat :deep(.van-nav-bar) { background: var(--sq-hero-gradient); }
.ai-chat :deep(.van-nav-bar__title) { color: #fff; font-weight: var(--sq-weight-medium); }
.ai-chat :deep(.van-nav-bar .van-icon) { color: #fff; }
.nav-link { border: 0; background: transparent; color: var(--sq-text-on-hero); font-size: var(--sq-text-base); }
.scope-note { margin: 0 0 12px; }
.quick { display: flex; gap: 8px; overflow-x: auto; padding-bottom: 12px; scrollbar-width: none; }
.quick::-webkit-scrollbar { display: none; }
.quick button { flex: 0 0 auto; min-height: var(--sq-touch-min); padding: 8px 12px; border: 1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-pill); background: var(--sq-soft-blue-bg); color: var(--sq-primary-dark); font-size: var(--sq-text-md); }
.messages { display: grid; align-content: start; gap: 12px; }
.bubble { display: grid; gap: 4px; justify-self: start; max-width: 92%; padding: 12px 12px; border-radius: var(--sq-radius-card); background: var(--sq-card-bg); }
.bubble.assistant { border-top-left-radius: 6px; border: 1px solid var(--sq-soft-blue-border); box-shadow: var(--sq-shadow-card); }
.bubble.user { justify-self: end; border-top-right-radius: 6px; background: var(--sq-primary); color: #fff; }
.bubble .as-of { color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.bubble p { margin: 0; overflow-wrap: anywhere; font-size: var(--sq-text-base); line-height: 1.65; white-space: pre-wrap; }
.suggested { display: grid; gap: 8px; margin-top: 8px; }
.suggested small { color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.suggested button { display: grid; gap: 4px; min-height: var(--sq-touch-min); padding: 8px 12px; border: 1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-control); background: var(--sq-soft-blue-bg); color: var(--sq-primary-dark); font-size: var(--sq-text-md); text-align: left; }
.suggested button span { color: var(--sq-text-secondary); font-size: var(--sq-text-sm); }
.bubble-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 4px; }
.error-card { display: grid; gap: 8px; padding: 12px; border: 1px solid var(--sq-warning-bg); border-radius: var(--sq-radius-control); background: var(--sq-warning-bg); }
.error-card p { margin: 0; color: var(--sq-warning-strong); font-size: var(--sq-text-md); line-height: 1.6; }
.composer { position: fixed; left: 0; right: 0; bottom: 50px; z-index: 10; display: flex; align-items: flex-end; gap: 8px; padding: 8px 12px calc(8px + env(safe-area-inset-bottom)); border-top: 1px solid var(--sq-border); background: rgba(255, 255, 255, .96); }
.composer .van-field { flex: 1; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); }
.composer :deep(.van-field__control) { font-size: 17px; }
.task-editor { max-height: 80dvh; padding: 16px 16px calc(16px + env(safe-area-inset-bottom)); }
.editor-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.editor-head strong { color: var(--sq-navy); font-size: 20px; }
.editor-head p { margin: 4px 0 0; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); line-height: 1.5; }
.editor-head .nav-link { color: var(--sq-primary); }
.editor-footer { margin-top: 16px; }
</style>
