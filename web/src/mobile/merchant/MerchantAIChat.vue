<template>
  <div class="ai-chat">
    <van-nav-bar title="AI经营助手" left-arrow fixed placeholder @click-left="router.back()">
      <template #right>
        <button type="button" class="nav-link" @click="router.push('/m/merchant/tasks')">任务</button>
      </template>
    </van-nav-bar>
    <AiFirstNotice />
    <p class="scope-note">只读问答：数字来自系统记录，AI 只做归纳建议，不会自动改价、发券、发消息或确认收款。建议确认有用后，可整理为任务跟进。</p>

    <div class="quick" aria-label="快捷问题">
      <button v-for="q in quickQuestions" :key="q" type="button" :disabled="sending" @click="send(q)">{{ q }}</button>
    </div>

    <div ref="listRef" class="messages">
      <van-empty v-if="!messages.length" description="问问今天的经营情况，或点上方快捷问题" />
      <article v-for="(msg, index) in messages" :key="index" class="bubble" :class="msg.role">
        <small>{{ msg.role === 'user' ? '我' : 'AI经营助手' }}</small>
        <p>{{ msg.content }}</p>
        <small v-if="msg.asOf" class="as-of">数据时点 {{ msg.asOf }} · 系统记录</small>
        <div v-if="msg.role === 'assistant'" class="bubble-actions">
          <van-button size="small" type="primary" plain :disabled="!!msg.savedTaskId" @click="openTaskEditor(msg, index)">
            {{ msg.savedTaskId ? '已存为任务' : '整理为任务' }}
          </van-button>
          <van-button v-if="msg.savedTaskId" size="mini" plain @click="router.push('/m/merchant/tasks')">去任务中心</van-button>
        </div>
      </article>
      <div v-if="sending" class="bubble assistant"><small>AI经营助手</small><p>正在看系统记录并整理…</p></div>
      <div v-if="errorText" class="error-card" role="alert">
        <p>{{ errorText }}</p>
        <van-button v-if="lastPayload" size="small" type="primary" :loading="sending" @click="retryLast">使用原编号确认结果</van-button>
      </div>
    </div>

    <form class="composer" @submit.prevent="send()">
      <van-field
        v-model="draft"
        rows="1"
        autosize
        type="textarea"
        maxlength="500"
        placeholder="问经营问题，如：今天先处理什么？"
        :disabled="sending"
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
import { nextTick, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import { chatMerchantAI, createMerchantTask } from '@/api/modules'
import AiFirstNotice from '@/components/AiFirstNotice.vue'
import { describeAIError } from '@/utils/aiContract'
import { runAIRequest } from '@/utils/aiRequestKey'
import { aiTaskTitleFromAnswer } from '@/utils/aiTaskCenter'

const router = useRouter()
const route = useRoute()
const quickQuestions = ['今天先处理什么？', '近7天经营怎么样？', '制定拉新计划', '规划老客回访', '优化商品组合']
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
.ai-chat { min-height: 100vh; background: #f7f8fa; padding: 12px 12px 92px; box-sizing: border-box; display: flex; flex-direction: column; }
.nav-link { border: 0; background: transparent; color: #2563eb; font-size: 14px; }
.scope-note { margin: 0 2px 10px; color: #64748b; font-size: 12px; line-height: 1.6; }
.quick { display: flex; gap: 8px; overflow-x: auto; padding-bottom: 10px; scrollbar-width: none; }
.quick::-webkit-scrollbar { display: none; }
.quick button { flex: 0 0 auto; border: 1px solid #dbeafe; background: #eff6ff; color: #1d4ed8; border-radius: 999px; padding: 7px 12px; font-size: 13px; }
.messages { display: grid; gap: 10px; align-content: start; }
.bubble { max-width: 92%; border-radius: 14px; padding: 10px 12px; display: grid; gap: 5px; background: #fff; justify-self: start; }
.bubble.user { background: #2563eb; color: #fff; justify-self: end; }
.bubble small { color: #94a3b8; font-size: 11px; }
.bubble.user small { color: #bfdbfe; }
.bubble p { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 14px; line-height: 1.65; }
.as-of { color: #94a3b8; }
.bubble-actions { display: flex; gap: 8px; }
.error-card { background: #fff7e8; border: 1px solid #f3dfb8; border-radius: 12px; padding: 12px; display: grid; gap: 8px; }
.error-card p { margin: 0; color: #8a5b13; font-size: 13px; line-height: 1.6; }
.composer { position: fixed; left: 0; right: 0; bottom: 50px; display: flex; gap: 8px; align-items: flex-end; padding: 8px 12px calc(8px + env(safe-area-inset-bottom)); background: rgba(255,255,255,.96); border-top: 1px solid #e2e8f0; z-index: 10; }
.composer .van-field { flex: 1; border: 1px solid #e2e8f0; border-radius: 12px; }
.task-editor { max-height:80vh; padding:16px 14px calc(14px + env(safe-area-inset-bottom)); }
.editor-head { display:flex; justify-content:space-between; align-items:flex-start; gap:12px; margin-bottom:10px; }
.editor-head strong { color:#123573; font-size:18px; }
.editor-head p { margin:4px 0 0; color:#64748b; font-size:12px; line-height:1.5; }
.editor-footer { margin-top:14px; }
.bubble.assistant { border:1px solid #dce6f5; box-shadow:0 4px 14px rgba(15,42,107,.05); }
.bubble-actions { flex-wrap:wrap; margin-top:4px; }
</style>
