<template>
  <main class="quick-onboarding-mobile">
    <van-nav-bar title="快速开通" left-arrow fixed placeholder @click-left="router.push('/m/merchant/mine')" />

    <section class="summary-card" :class="{ ready: view.readyToOpen }">
      <div>
        <span>必须项完成度</span>
        <strong>{{ view.requiredCompleted }}/{{ view.requiredTotal }}</strong>
        <p>{{ view.readyToOpen ? '必须项已齐全，可以开始扫码点单试点。' : '先补齐未完成的必须项，再让顾客扫码点单。' }}</p>
      </div>
      <van-circle v-model:current-rate="circleRate" :rate="view.requiredPercent" :speed="80" :text="`${view.requiredPercent}%`" size="76px" />
      <p class="summary-meta">全部清单 {{ view.completed }}/{{ view.total }} · 可选项 {{ view.optionalCompleted }}/{{ view.optionalTotal }}，不影响正常点单</p>
    </section>

    <van-notice-bar v-if="error" color="#b91c1c" background="#fef2f2" left-icon="warning-o">
      {{ error }} <button type="button" class="retry-link" @click="load">重试</button>
    </van-notice-bar>
    <van-notice-bar v-if="!canWrite" color="#8a5b13" background="#fff7e8" left-icon="info-o">
      订阅到期后可只读查看开通状态；修改门店、商品、桌台和收款配置需续费后恢复。
    </van-notice-bar>

    <section class="wizard-card" aria-label="入驻初始化向导">
      <div class="wizard-head">
        <div>
          <h2>入驻初始化向导</h2>
          <p>{{ wizard.currentStep ? `下一步：第 ${wizard.currentStep.step} 步 · ${wizard.currentStep.title}` : '四步已完成，可以开始扫码点单。' }}</p>
        </div>
        <van-button v-if="wizard.currentStep" size="small" type="primary" @click="openItem(wizard.currentStep)">{{ actionLabel(wizard.currentStep) }}</van-button>
      </div>
      <ol class="wizard-steps">
        <li v-for="step in wizard.steps" :key="step.key" :class="step.state">
          <span>{{ step.completed ? '✓' : step.step }}</span>
          <strong>{{ step.title }}</strong>
          <small>{{ step.status_text }}</small>
        </li>
      </ol>
    </section>

    <section class="checklist-section">
      <h2>必须完成</h2>
      <article v-for="item in view.requiredItems" :key="item.key" class="check-card" :class="{ done: item.completed }">
        <div class="check-head"><strong>{{ item.title }}</strong><van-tag :type="item.completed ? 'success' : 'warning'">{{ item.status_text }}</van-tag></div>
        <p>{{ item.reason }}</p>
        <van-button size="small" :type="item.completed ? 'default' : 'primary'" plain @click="openItem(item)">{{ actionLabel(item) }}</van-button>
      </article>
    </section>

    <section class="checklist-section">
      <h2>可选配置</h2>
      <article v-for="item in view.optionalItems" :key="item.key" class="check-card" :class="{ done: item.completed }">
        <div class="check-head"><strong>{{ item.title }}</strong><van-tag :type="item.completed ? 'success' : 'default'">{{ item.status_text }}</van-tag></div>
        <p>{{ item.reason }}</p>
        <van-switch
          v-if="item.key === 'order_alert_sound'"
          :model-value="soundEnabled"
          size="22"
          aria-label="快速开通订单提示音开关"
          @change="setSoundEnabled"
        />
        <van-button v-else size="small" plain @click="openItem(item)">{{ actionLabel(item) }}</van-button>
      </article>
    </section>

    <section id="tables" class="config-card">
      <h2>桌台与桌码</h2>
      <p>选择门店并设置桌数，保存后生成对应桌码；打印贴桌可在电脑端门店管理完成。</p>
      <van-field v-if="stores.length > 1" label="门店">
        <template #input>
          <select v-model.number="selectedStoreId" class="store-select" :disabled="savingTables" @change="loadTableConfig">
            <option v-for="store in stores" :key="store.id" :value="store.id">{{ store.name }}</option>
          </select>
        </template>
      </van-field>
      <van-notice-bar v-if="tableGuard.state === 'error'" color="#b91c1c" background="#fef2f2" left-icon="warning-o">
        桌台配置读取失败，当前桌数未知，已禁止保存，避免误改为 0 桌。{{ tableStaleNote }}<button type="button" class="retry-link" @click="loadTableConfig">重试</button>
      </van-notice-bar>
      <p v-else-if="tableGuard.state === 'loading' && selectedStoreId" class="config-loading">正在读取桌台配置…</p>
      <van-field v-model="tableCountText" type="digit" label="桌台数量" placeholder="例如：12" :disabled="!tableEditable" />
      <van-button v-if="canWrite" block type="primary" :loading="savingTables" :disabled="!tableEditable" @click="saveTables">保存并生成桌码</van-button>
      <p v-else class="readonly-note">当前为只读状态，不能修改桌台。</p>
    </section>

    <PaymentConfigPanel @saved="refreshSummary" />
  </main>
</template>

<script setup>
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showFailToast, showSuccessToast, showToast } from 'vant'
import {
  configureMerchantStoreTables,
  fetchMerchantQuickOnboarding,
  fetchMerchantStores,
  fetchMerchantStoreTables
} from '@/api/modules'
import PaymentConfigPanel from '@/components/PaymentConfigPanel.vue'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantMobileActionVisibility, merchantMobileRole } from '@/utils/merchantStaff'
import {
  MERCHANT_ORDER_ALERT_SOUND_EVENT,
  readMerchantOrderAlertSoundPreference,
  writeMerchantOrderAlertSoundPreference
} from '@/utils/merchantOrderAlerts'
import {
  createConfigLoadGuard,
  parseTableCountInput,
  parseTableCountResponse
} from '@/utils/merchantConfigLoadGuard'
import {
  buildMerchantOnboardingWizard,
  buildMerchantQuickOnboardingView,
  merchantQuickOnboardingActionLabel,
  merchantQuickOnboardingActionPath
} from '@/utils/merchantQuickOnboarding'

const router = useRouter()
const route = useRoute()
const canWrite = computed(() => merchantMobileActionVisibility(merchantMobileRole(window.localStorage), mobileSubscriptionState.value).canWrite)
const loading = ref(false)
const error = ref('')
const payload = ref(null)
const circleRate = ref(0)
const soundEnabled = ref(readMerchantOrderAlertSoundPreference(window.localStorage))
const view = computed(() => buildMerchantQuickOnboardingView(payload.value, { soundEnabled: soundEnabled.value }))
const wizard = computed(() => buildMerchantOnboardingWizard(view.value))

const stores = ref([])
const selectedStoreId = ref(null)
const tableCountText = ref('')
const savingTables = ref(false)
// Config sections may only be edited/saved after a successful read; a
// failed read means unknown, never "not configured" or a real zero.
const tableGuard = reactive(createConfigLoadGuard())
const tableEditable = computed(() => canWrite.value && Boolean(selectedStoreId.value) && tableGuard.canSave(selectedStoreId.value) && !savingTables.value)
const staleNote = (guard) => (guard.lastLoadedAt
  ? `页面保留的是 ${guard.lastLoadedAt.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })} 成功读取的数据，可能不是最新；重试成功后以服务器数据为准。`
  : '')
const tableStaleNote = computed(() => (tableGuard.loadedKey === selectedStoreId.value ? staleNote(tableGuard) : ''))

const actionLabel = (item) => merchantQuickOnboardingActionLabel(item, { canWrite: canWrite.value })
const openItem = (item) => {
  const path = merchantQuickOnboardingActionPath(item, 'mobile')
  if (!path) return
  if (path.startsWith('/m/merchant/quick-onboarding#')) {
    document.querySelector(path.slice(path.indexOf('#')))?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    return
  }
  router.push(path)
}
const setSoundEnabled = (enabled) => {
  soundEnabled.value = Boolean(enabled)
  writeMerchantOrderAlertSoundPreference(window.localStorage, soundEnabled.value)
  window.dispatchEvent(new CustomEvent(MERCHANT_ORDER_ALERT_SOUND_EVENT, { detail: { enabled: soundEnabled.value } }))
}

const loadTableConfig = async () => {
  const storeId = selectedStoreId.value
  if (!storeId) return
  if (tableGuard.loadedKey !== storeId) tableCountText.value = ''
  const token = tableGuard.begin()
  try {
    const response = await fetchMerchantStoreTables(storeId)
    const count = parseTableCountResponse(response.data)
    if (count === null) throw new Error('table config malformed')
    if (!tableGuard.succeed(token, storeId)) return
    tableCountText.value = String(count)
  } catch {
    tableGuard.fail(token)
  }
}

const refreshSummary = async () => {
  const [summaryResult, storesResult] = await Promise.allSettled([
    fetchMerchantQuickOnboarding(),
    fetchMerchantStores({ page: 1, page_size: 100 })
  ])
  if (summaryResult.status === 'fulfilled') payload.value = summaryResult.value.data
  if (storesResult.status === 'fulfilled') {
    stores.value = (storesResult.value.data?.list || []).filter((store) => store.status === 'active')
    if (!stores.value.some((store) => store.id === selectedStoreId.value)) {
      selectedStoreId.value = stores.value[0]?.id || null
    }
  }
  return summaryResult.status === 'fulfilled' && storesResult.status === 'fulfilled'
}

const load = async () => {
  loading.value = true
  error.value = ''
  try {
    const summaryOk = await refreshSummary()
    if (!summaryOk) error.value = '开通清单加载失败，暂时无法确认配置状态。'
    await loadTableConfig()
  } finally {
    loading.value = false
  }
}

const saveTables = async () => {
  if (savingTables.value) return
  const storeId = selectedStoreId.value
  if (!storeId || !tableGuard.canSave(storeId)) {
    showToast('桌台配置尚未成功读取，不能保存')
    return
  }
  const count = parseTableCountInput(tableCountText.value)
  if (count === null) {
    showToast('桌数需为 0 到 300 的整数')
    return
  }
  savingTables.value = true
  try {
    await configureMerchantStoreTables(storeId, { table_count: count, tables: [] })
    showSuccessToast('桌台已保存，桌码已生成')
    if (selectedStoreId.value === storeId) await loadTableConfig()
    await refreshSummary()
  } catch (err) {
    showFailToast(err.response?.data?.message || '保存桌台失败')
  } finally {
    savingTables.value = false
  }
}

onMounted(async () => {
  await load()
  if (route.hash) {
    await nextTick()
    document.querySelector(route.hash)?.scrollIntoView({ block: 'start' })
  }
})
</script>

<style scoped>
.quick-onboarding-mobile { min-height: 100vh; padding: 0 12px 88px; background: #f7f8fa; }
.summary-card { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 16px; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; }
.summary-card.ready { background: #f0fdf4; }
.summary-card span { color: #646566; font-size: 14px; }
.summary-card strong { display: block; margin: 8px 0; font-size: 24px; line-height: 1; }
.summary-card p { margin: 0; color: #646566; font-size: 14px; line-height: 1.6; }
.summary-meta { grid-column: 1 / -1; }
.retry-link { border: 0; background: transparent; color: #2563eb; font: inherit; }
.wizard-card { display: grid; gap: 16px; margin-top: 16px; padding: 16px; border-radius: 12px; background: #fff; }
.wizard-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.wizard-head h2 { margin: 0 0 4px; font-size: 17px; }
.wizard-head p { margin: 0; color: #646566; font-size: 14px; line-height: 1.5; }
.wizard-steps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; margin: 0; padding: 0; list-style: none; }
.wizard-steps li { display: grid; justify-items: center; gap: 4px; text-align: center; color: #969799; }
.wizard-steps li span { display: grid; place-items: center; width: 26px; height: 26px; border-radius: 50%; background: #eef2f7; font-size: 14px; }
.wizard-steps li.done { color: #16a34a; }
.wizard-steps li.done span { background: #dcfce7; }
.wizard-steps li.current { color: #2563eb; }
.wizard-steps li.current span { background: #2563eb; color: #fff; }
.wizard-steps strong { font-size: 12px; }
.wizard-steps small { font-size: 12px; }
.checklist-section { display: grid; gap: 12px; margin-top: 20px; }
.checklist-section h2, .config-card h2 { margin: 0; font-size: 17px; }
.check-card, .config-card { display: grid; gap: 12px; padding: 16px; border-radius: 12px; background: #fff; }
.check-card.done { outline: 1px solid #bbf7d0; }
.check-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.check-card p, .config-card p { margin: 0; color: #646566; font-size: 14px; line-height: 1.6; }
.check-card :deep(.van-button) { justify-self: start; }
.config-card { margin-top: 20px; scroll-margin-top: 56px; }
.store-select { width: 100%; border: 0; background: transparent; font: inherit; }
.upload-row { display: flex; align-items: center; gap: 12px; padding: 0 16px; color: #646566; font-size: 12px; }
.readonly-note { color: #8a5b13 !important; }
.config-loading { color: #646566; font-size: 14px; }
.payment-state{display:flex;gap: 8px;align-items:flex-start;margin: 12px 0;padding: 12px 12px;border-radius: 12px;background:#f1f5f9;color:#334155}.payment-state strong{white-space:nowrap}
</style>
