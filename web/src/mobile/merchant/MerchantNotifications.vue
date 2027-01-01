<template>
  <main class="notifications-mobile">
    <SqTopBar title="站内通知" />
    <p class="page-note">公告、订单、工单与订阅提醒</p>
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
import SqTopBar from '@/components/mobile/SqTopBar.vue'
const router = useRouter(); const rows = ref([]); const loading = ref(false); const loadError = ref(false)
const open = (row) => { const path = merchantNotificationMobilePath(row); if (path) router.push(path) }
const load = async () => { loading.value = true; loadError.value = false; try { rows.value = (await fetchMerchantNotifications())?.data?.items || []; markMerchantNotificationsRead(rows.value, window.localStorage) } catch { loadError.value = true; showToast('加载通知失败') } finally { loading.value = false } }
onMounted(load)
</script>
<style scoped>
.notifications-mobile { min-height: calc(100vh - 50px); padding: 0 0 72px; background: var(--sq-page-bg); box-sizing: border-box; font-family: var(--sq-font-family); color: var(--sq-text); }
.page-note { margin: var(--sq-space-3) var(--sq-page-padding) 0; color: var(--sq-text-secondary); font-size: var(--sq-font-secondary); line-height: var(--sq-leading-secondary); }
.list { margin: var(--sq-space-3) var(--sq-page-padding) 0; padding: var(--sq-space-1) var(--sq-card-padding); border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); box-shadow: var(--sq-shadow-card); }
.notice { display: grid; width: 100%; min-height: var(--sq-row-min-height); gap: var(--sq-space-1); padding: var(--sq-space-3) 0; border: 0; border-top: 1px solid var(--sq-border-soft); background: var(--sq-card-bg); text-align: left; color: var(--sq-text); }
.notice:first-child { border-top: 0; }
.notice.static { cursor: default; opacity: 1; color: inherit; }
.notice strong { font-size: var(--sq-font-body); line-height: var(--sq-leading-body); font-weight: var(--sq-weight-medium); }
.kind { justify-self: start; padding: 2px var(--sq-space-2); border-radius: var(--sq-radius-pill); background: var(--sq-soft-blue-bg); color: var(--sq-primary-dark); font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); }
.notice small { color: var(--sq-text-secondary); font-size: var(--sq-font-secondary); line-height: var(--sq-leading-secondary); white-space: pre-wrap; }
.notice time { color: var(--sq-text-weak); font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); font-variant-numeric: tabular-nums; }
.state { display: block; margin: 40px auto; text-align: center; }
</style>
