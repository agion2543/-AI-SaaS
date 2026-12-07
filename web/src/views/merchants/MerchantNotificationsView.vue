<template>
  <div class="notifications-page">
    <section class="page-card hero">
      <div><div class="eyebrow">通知中心</div><h1>站内通知</h1><p>平台公告、订单提醒、工单进展与订阅提醒集中查看。</p></div>
      <el-button type="primary" plain @click="load">刷新</el-button>
    </section>
    <section class="page-card">
      <div v-if="loading" class="empty">加载中…</div>
      <div v-else-if="!rows.length" class="empty">暂无通知。</div>
      <button v-for="row in rows" :key="row.id" type="button" class="notice" @click="open(row)">
        <span class="kind">{{ merchantNotificationKindLabel(row.kind) }}</span>
        <span class="copy"><strong>{{ row.title }}</strong><small>{{ row.body }}</small></span>
        <time>{{ formatLocalDateTime(row.created_at, '') }}</time>
      </button>
    </section>
  </div>
</template>
<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { fetchMerchantNotifications } from '../../api/modules'
import { markMerchantNotificationsRead, merchantNotificationKindLabel } from '../../utils/merchantNotifications'
import { formatLocalDateTime } from '../../utils/visibleDisplay'
const router = useRouter(); const rows = ref([]); const loading = ref(false)
const load = async () => { loading.value = true; try { rows.value = (await fetchMerchantNotifications())?.data?.items || []; markMerchantNotificationsRead(rows.value, window.localStorage) } catch (e) { ElMessage.error(e?.response?.data?.message || '加载通知失败') } finally { loading.value = false } }
const open = (row) => row.pc_path && router.push(row.pc_path)
onMounted(load)
</script>
<style scoped>
.notifications-page{display:grid;gap:16px}.page-card{padding:20px;border:1px solid #e5eaf2;border-radius:12px;background:#fff}.hero{display:flex;justify-content:space-between;align-items:center;gap:16px}.eyebrow{color:#2563eb;font-size:12px;font-weight:700}.hero h1{margin:6px 0;font-size:24px}.hero p{margin:0;color:#64748b;font-size:13px}.notice{display:flex;width:100%;gap:12px;align-items:flex-start;padding:14px 0;border:0;border-top:1px solid #e2e8f0;background:#fff;text-align:left;cursor:pointer}.notice:first-child{border-top:0}.kind{flex:none;padding:3px 8px;border-radius:999px;background:#eff6ff;color:#2563eb;font-size:12px}.copy{flex:1;min-width:0;display:grid;gap:5px}.copy small{color:#64748b;line-height:1.55;white-space:pre-wrap}.notice time{flex:none;color:#94a3b8;font-size:12px}.empty{padding:24px;color:#94a3b8;text-align:center}@media(max-width:640px){.notice time{display:none}}
</style>
