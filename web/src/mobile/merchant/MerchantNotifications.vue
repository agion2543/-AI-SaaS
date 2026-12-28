<template>
  <main class="notifications-mobile">
    <header><h1>站内通知</h1><p>公告、订单、工单与订阅提醒</p></header>
    <van-loading v-if="loading" class="state">加载中…</van-loading>
    <van-empty v-else-if="loadError" description="通知加载失败">
      <van-button type="primary" size="small" @click="load">重试</van-button>
    </van-empty>
    <van-empty v-else-if="!rows.length" description="暂无通知" />
    <section v-else class="list">
      <button v-for="row in rows" :key="row.id" type="button" class="notice" :class="{ static: !merchantNotificationMobilePath(row) }" :disabled="!merchantNotificationMobilePath(row)" @click="open(row)">
        <span class="kind">{{ merchantNotificationKindLabel(row.kind) }}</span>
        <strong>{{ row.title }}</strong><small>{{ row.body }}</small>
        <time>{{ formatLocalDateTime(row.created_at, '') }}</time>
      </button>
    </section>
  </main>
</template>
<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { fetchMerchantNotifications } from '@/api/modules'
import { markMerchantNotificationsRead, merchantNotificationKindLabel, merchantNotificationMobilePath } from '@/utils/merchantNotifications'
import { formatLocalDateTime } from '@/utils/visibleDisplay'
const router = useRouter(); const rows = ref([]); const loading = ref(false); const loadError = ref(false)
const open = (row) => { const path = merchantNotificationMobilePath(row); if (path) router.push(path) }
const load = async () => { loading.value = true; loadError.value = false; try { rows.value = (await fetchMerchantNotifications())?.data?.items || []; markMerchantNotificationsRead(rows.value, window.localStorage) } catch { loadError.value = true; showToast('加载通知失败') } finally { loading.value = false } }
onMounted(load)
</script>
<style scoped>
.notifications-mobile{min-height:calc(100vh - 50px);padding:12px 12px 72px;background:#f5f7fa;box-sizing:border-box}header{padding:14px;border:1px solid #e5eaf2;border-radius:12px;background:#fff}h1{margin:0;font-size:19px}header p{margin:5px 0 0;color:#64748b;font-size:12px}.list{margin-top:12px;padding:4px 14px;border:1px solid #e5eaf2;border-radius:12px;background:#fff}.notice{display:grid;width:100%;gap:5px;padding:13px 0;border:0;border-top:1px solid #e2e8f0;background:#fff;text-align:left}.notice:first-child{border-top:0}.notice.static{cursor:default;opacity:1;color:inherit}.kind{justify-self:start;padding:2px 7px;border-radius:999px;background:#eff6ff;color:#2563eb;font-size:11px}.notice small{color:#64748b;line-height:1.5;white-space:pre-wrap}.notice time{color:#94a3b8;font-size:11px}.state{display:block;margin:40px auto;text-align:center}
</style>
