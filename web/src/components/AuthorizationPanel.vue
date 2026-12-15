<template>
  <section class="auth-panel">
    <h3>第三方与营销授权</h3>
    <p>抖音、美团目前仅商家自填链接跳转，订单数据未接入、无数据同步；营销消息未开通。撤销后停用对应团购链接并留存撤销记录。</p>
    <p v-if="state.loading && !state.loaded" class="auth-panel__state" aria-live="polite">正在加载授权列表…</p>
    <div v-else-if="state.loadError" class="auth-panel__error" role="alert">
      <span>{{ state.stale ? '列表刷新失败，以下为上次成功加载的数据，可能不是最新状态。' : state.loadError }}</span>
      <button type="button" :disabled="state.loading" @click="controller.load()">{{ state.loading ? '重试中…' : '重试' }}</button>
    </div>
    <p v-else-if="state.loaded && !state.rows.length" class="auth-panel__state">暂无授权记录。</p>
    <ul v-if="state.rows.length" class="auth-panel__list">
      <li v-for="item in state.rows" :key="item.channel">
        <div>
          <strong>{{ item.label }}</strong>
          <span>{{ authorizationSyncLabel(item) }}</span>
          <small>{{ item.note }}</small>
        </div>
        <button
          type="button"
          :disabled="state.acting || state.loading || state.stale || item.sync_status === 'stopped'"
          @click="controller.revokeItem(item)"
        >
          {{ item.sync_status === 'stopped' ? '已撤销' : '撤销授权' }}
        </button>
      </li>
    </ul>
    <p v-if="state.message" class="auth-panel__msg" aria-live="polite">{{ state.message }}</p>
  </section>
</template>

<script setup>
import { onMounted, reactive } from 'vue'
import { fetchMerchantAuthorizations, revokeMerchantAuthorization } from '../api/modules'
import {
  authorizationSyncLabel,
  createAuthorizationPanelController,
  createAuthorizationPanelState
} from '../utils/authorizationPanel'

const state = reactive(createAuthorizationPanelState())
const controller = createAuthorizationPanelController(state, {
  fetchList: fetchMerchantAuthorizations,
  revoke: revokeMerchantAuthorization,
  confirmText: (item) => window.prompt(`撤销${item.label}授权：请输入“撤销授权”确认`)
})
onMounted(controller.load)
</script>

<style scoped>
.auth-panel{background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:18px;color:#172b4d;box-sizing:border-box;margin-top:16px}
.auth-panel h3{margin:0 0 8px;font-size:16px}
.auth-panel p{color:#475569;line-height:1.7;font-size:13px}
.auth-panel__state{margin:12px 0 0}
.auth-panel__error{display:flex;justify-content:space-between;gap:12px;align-items:center;margin-top:12px;padding:12px;border:1px solid #fecaca;border-radius:12px;background:#fef2f2;color:#991b1b;font-size:13px;line-height:1.6}
.auth-panel__list{list-style:none;margin:12px 0 0;padding:0;display:grid;gap:10px}
.auth-panel__list li{display:flex;justify-content:space-between;gap:12px;align-items:flex-start;border:1px solid #e2e8f0;border-radius:12px;padding:12px}
.auth-panel__list strong{display:block;font-size:14px}
.auth-panel__list span{display:block;color:#2563eb;font-size:13px;margin:2px 0}
.auth-panel__list small{display:block;color:#64748b;line-height:1.6}
.auth-panel button{border:1px solid #cbd5e1;border-radius:8px;background:#fff;color:#b91c1c;padding:8px 14px;cursor:pointer;white-space:nowrap}
.auth-panel button:disabled{color:#94a3b8;cursor:not-allowed}
</style>
