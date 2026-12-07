<template>
  <section class="auth-panel">
    <h3>第三方与营销授权</h3>
    <p>抖音、美团目前仅商家自填链接跳转，订单数据未接入、无数据同步；营销消息未开通。撤销后停用对应团购链接并留存撤销记录。</p>
    <ul class="auth-panel__list">
      <li v-for="item in rows" :key="item.channel">
        <div>
          <strong>{{ item.label }}</strong>
          <span>{{ syncLabel(item) }}</span>
          <small>{{ item.note }}</small>
        </div>
        <button type="button" :disabled="acting || item.sync_status === 'stopped'" @click="revoke(item)">
          {{ item.sync_status === 'stopped' ? '已撤销' : '撤销授权' }}
        </button>
      </li>
    </ul>
    <p v-if="message" class="auth-panel__msg">{{ message }}</p>
  </section>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { fetchMerchantAuthorizations, revokeMerchantAuthorization } from '../api/modules'

const rows = ref([])
const acting = ref(false)
const message = ref('')
const syncLabel = (item) => ({
  link_enabled: '链接已启用（未接入数据同步）',
  stopped: '已撤销，同步已停止',
  not_connected: '未接入',
  not_opened: '未开通'
}[item.sync_status] || '其他状态')
const load = async () => {
  try {
    const res = await fetchMerchantAuthorizations()
    rows.value = res.data?.list || []
  } catch { rows.value = [] }
}
const revoke = async (item) => {
  const text = window.prompt(`撤销${item.label}授权：请输入“撤销授权”确认`)
  if (text !== '撤销授权') return
  acting.value = true
  message.value = ''
  try {
    await revokeMerchantAuthorization({ channel: item.channel, confirm_text: text })
    message.value = '授权已撤销，记录已留存。'
    await load()
  } catch (err) {
    message.value = err?.response?.data?.message || '撤销失败，请重试'
  } finally { acting.value = false }
}
onMounted(load)
</script>

<style scoped>
.auth-panel{background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:18px;color:#172b4d;box-sizing:border-box;margin-top:16px}
.auth-panel h3{margin:0 0 8px;font-size:16px}
.auth-panel p{color:#475569;line-height:1.7;font-size:13px}
.auth-panel__list{list-style:none;margin:12px 0 0;padding:0;display:grid;gap:10px}
.auth-panel__list li{display:flex;justify-content:space-between;gap:12px;align-items:flex-start;border:1px solid #e2e8f0;border-radius:12px;padding:12px}
.auth-panel__list strong{display:block;font-size:14px}
.auth-panel__list span{display:block;color:#2563eb;font-size:13px;margin:2px 0}
.auth-panel__list small{display:block;color:#64748b;line-height:1.6}
.auth-panel button{border:1px solid #cbd5e1;border-radius:8px;background:#fff;color:#b91c1c;padding:8px 14px;cursor:pointer;white-space:nowrap}
.auth-panel button:disabled{color:#94a3b8;cursor:not-allowed}
</style>
