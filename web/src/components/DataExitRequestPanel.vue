<template>
  <section class="data-exit-panel">
    <h3>注销与数据退出</h3>
    <p>提交后由平台审核处理，不会立即删除数据；实际删除须超管预览确认后执行。注销或删除前可先申请导出；依法须保留的审计、同意与交易记录会隔离保存并限制使用，处理结果在申请记录中回复。</p>
    <label>申请类型
      <select v-model="form.request_type" @change="form.confirm_text = ''">
        <option value="account_cancellation">商家注销</option>
        <option value="data_export">数据导出</option>
        <option value="data_deletion">数据删除</option>
      </select>
    </label>
    <label>确认文字（请输入“{{ confirmText }}”）
      <input v-model="form.confirm_text" type="text" :placeholder="confirmText" />
    </label>
    <label>说明（可选）
      <textarea v-model="form.reason" rows="2" maxlength="500" placeholder="可填写原因或导出范围"></textarea>
    </label>
    <button type="button" :disabled="submitting || form.confirm_text !== confirmText" @click="submit">{{ submitting ? '提交中…' : '提交申请' }}</button>
    <p v-if="message" class="data-exit-panel__msg">{{ message }}</p>
    <ul v-if="requests.length" class="data-exit-panel__list">
      <li v-for="item in requests" :key="item.id">{{ item.title }} · {{ statusLabel(item.status) }}<span v-if="item.reply"> · {{ item.reply }}</span></li>
    </ul>
    <AuthorizationPanel v-if="showAuthorizationPanel" />
  </section>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { createMerchantDataExitRequest, fetchMerchantDataExitRequests } from '../api/modules'
import AuthorizationPanel from './AuthorizationPanel.vue'

// M-C-B-PATCH-1: callers that only approved the data-exit request (expired
// merchant admins on mobile settings) hide the authorization-revocation
// panel; default keeps the original behaviour everywhere else.
defineProps({ showAuthorizationPanel: { type: Boolean, default: true } })

const confirmTexts = { account_cancellation: '申请注销', data_export: '申请导出', data_deletion: '申请删除' }
const form = reactive({ request_type: 'account_cancellation', confirm_text: '', reason: '' })
const confirmText = computed(() => confirmTexts[form.request_type])
const submitting = ref(false)
const message = ref('')
const requests = ref([])
const statusLabel = (s) => ({ open: '待处理', in_progress: '处理中', resolved: '已处理', closed: '已关闭' }[s] || '其他状态')
const load = async () => {
  try {
    const res = await fetchMerchantDataExitRequests()
    requests.value = res.data?.list || []
  } catch { requests.value = [] }
}
const submit = async () => {
  submitting.value = true
  message.value = ''
  try {
    await createMerchantDataExitRequest({ ...form })
    message.value = '申请已提交，平台处理结果将在此处回复。'
    form.confirm_text = ''
    form.reason = ''
    await load()
  } catch (err) {
    message.value = err?.response?.data?.message || '提交失败，请重试'
  } finally { submitting.value = false }
}
onMounted(load)
</script>

<style scoped>
.data-exit-panel{background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:18px;color:#172b4d;box-sizing:border-box}
.data-exit-panel h3{margin:0 0 8px;font-size:16px}
.data-exit-panel p{color:#475569;line-height:1.7;font-size:13px}
.data-exit-panel label{display:block;font-size:13px;margin:12px 0}
.data-exit-panel select,.data-exit-panel input,.data-exit-panel textarea{display:block;width:100%;box-sizing:border-box;margin-top:6px;padding:9px 10px;border:1px solid #cbd5e1;border-radius:8px;font:inherit}
.data-exit-panel button{border:0;border-radius:8px;background:#2563eb;color:#fff;padding:10px 18px;cursor:pointer}
.data-exit-panel button:disabled{background:#94a3b8;cursor:not-allowed}
.data-exit-panel__list{margin:14px 0 0;padding-left:18px;color:#475569;font-size:13px;line-height:1.8}
</style>
