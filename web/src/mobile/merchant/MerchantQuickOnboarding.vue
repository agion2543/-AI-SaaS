<template>
  <main class="quick-onboarding-mobile">
    <van-nav-bar title="快速开通" left-arrow fixed placeholder @click-left="router.back()" />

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

    <section id="payment" class="config-card">
      <h2>商家收款码</h2>
      <p>顾客扫商家自己的收款码，平台不代收。提交后需平台审核启用；顾客标记付款后，商家仍须核对实际到账。</p>
      <van-notice-bar v-if="paymentGuard.state === 'error'" color="#b91c1c" background="#fef2f2" left-icon="warning-o">
        收款配置无法读取，当前状态未知，已禁止编辑和保存，避免覆盖原配置。{{ paymentStaleNote }}<button type="button" class="retry-link" @click="loadPaymentConfig">重试</button>
      </van-notice-bar>
      <p v-else-if="paymentGuard.state === 'loading'" class="config-loading">正在读取收款配置…</p>
      <div v-else class="payment-state" data-testid="payment-config-state"><strong>{{ paymentState.label }}</strong><span>{{ paymentState.next }}</span></div>
      <van-field label="收款渠道">
        <template #input>
          <van-radio-group v-model="paymentForm.channel" direction="horizontal" :disabled="!paymentEditable">
            <van-radio name="alipay">支付宝</van-radio>
            <van-radio name="wechat">微信</van-radio>
            <van-radio name="bank">银行卡</van-radio>
          </van-radio-group>
        </template>
      </van-field>
      <van-field label="收款码类型">
        <template #input>
          <van-radio-group v-model="paymentForm.account_type" direction="horizontal" :disabled="!paymentEditable">
            <van-radio name="merchant">商户收款码</van-radio>
            <van-radio name="personal">个人收款码</van-radio>
          </van-radio-group>
        </template>
      </van-field>
      <van-notice-bar v-if="paymentForm.account_type === 'personal'" color="#92400e" background="#fff7e8" left-icon="warning-o" :scrollable="false" wrapable>
        个人静态收款码用于远程、非面对面经营收款存在被支付机构限制或冻结的风险，也可能不符合其使用规则；建议办理商户收款码（经营码）后使用。继续使用个人码的风险由商家自行承担，平台审核不代表对该收款方式合规性的确认。
      </van-notice-bar>
      <van-field v-model="paymentForm.account_name" label="收款人姓名" placeholder="与收款码一致的收款人/主体名称" :disabled="!paymentEditable" />
      <van-field v-model="paymentForm.account_no" label="收款账号" placeholder="支付宝账号、微信号或银行卡号" :disabled="!paymentEditable" />
      <van-field v-model="paymentForm.alipay_qr_code" label="支付宝收款码" placeholder="上传图片或填写链接" :disabled="!paymentEditable" />
      <div v-if="canWrite" class="upload-row">
        <van-uploader :after-read="(file) => uploadQr(file, 'alipay')" accept="image/*" :max-count="1" :disabled="!paymentEditable || uploadGuard.busy">
          <van-button size="small" plain :loading="uploadGuard.activeKey === 'alipay'" :disabled="uploadGuard.busy">上传支付宝收款码</van-button>
        </van-uploader>
        <span v-if="pendingQr.alipay">已暂存，保存后生效</span>
      </div>
      <van-field v-model="paymentForm.wechat_qr_code" label="微信收款码" placeholder="上传图片或填写链接" :disabled="!paymentEditable" />
      <div v-if="canWrite" class="upload-row">
        <van-uploader :after-read="(file) => uploadQr(file, 'wechat')" accept="image/*" :max-count="1" :disabled="!paymentEditable || uploadGuard.busy">
          <van-button size="small" plain :loading="uploadGuard.activeKey === 'wechat'" :disabled="uploadGuard.busy">上传微信收款码</van-button>
        </van-uploader>
        <span v-if="pendingQr.wechat">已暂存，保存后生效</span>
      </div>
      <van-field v-model="paymentForm.contact_phone" type="tel" maxlength="11" label="联系电话" placeholder="用于平台审核联系" :disabled="!paymentEditable" />
      <van-button v-if="canWrite" block type="primary" :loading="savingPayment" :disabled="!paymentEditable || uploadGuard.busy" @click="savePayment">保存并提交审核</van-button>
      <p v-else class="readonly-note">当前为只读状态，不能修改收款配置。</p>
    </section>
  </main>
</template>

<script setup>
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showFailToast, showSuccessToast, showToast } from 'vant'
import {
  configureMerchantStoreTables,
  fetchMerchantPaymentConfig,
  fetchMerchantQuickOnboarding,
  fetchMerchantStores,
  fetchMerchantStoreTables,
  saveMerchantPaymentConfig,
  uploadMerchantPaymentQRCode
} from '@/api/modules'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantMobileActionVisibility, merchantMobileRole } from '@/utils/merchantStaff'
import {
  MERCHANT_ORDER_ALERT_SOUND_EVENT,
  readMerchantOrderAlertSoundPreference,
  writeMerchantOrderAlertSoundPreference
} from '@/utils/merchantOrderAlerts'
import { paymentConfigStatus } from '@/utils/growthHook'
import {
  createConfigLoadGuard,
  createQrUploadGuard,
  parsePaymentConfigResponse,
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
const paymentForm = reactive({
  channel: 'alipay', mode: 'direct', account_type: '', account_name: '', account_no: '',
  alipay_qr_code: '', wechat_qr_code: '', app_id: '', contact_phone: '', remark: ''
})
const paymentConfig = ref({})
const paymentState = computed(() => paymentConfigStatus(paymentConfig.value))
const pendingQr = reactive({ alipay: null, wechat: null })
// At most one QR upload at a time across both channels.
const uploadGuard = reactive(createQrUploadGuard())
const savingPayment = ref(false)
// Config sections may only be edited/saved after a successful read; a
// failed read means unknown, never "not configured" or a real zero.
const paymentGuard = reactive(createConfigLoadGuard())
const tableGuard = reactive(createConfigLoadGuard())
const paymentEditable = computed(() => canWrite.value && paymentGuard.canSave() && !savingPayment.value)
const tableEditable = computed(() => canWrite.value && Boolean(selectedStoreId.value) && tableGuard.canSave(selectedStoreId.value) && !savingTables.value)
const staleNote = (guard) => (guard.lastLoadedAt
  ? `页面保留的是 ${guard.lastLoadedAt.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })} 成功读取的数据，可能不是最新；重试成功后以服务器数据为准。`
  : '')
const paymentStaleNote = computed(() => staleNote(paymentGuard))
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

const loadPaymentConfig = async () => {
  const token = paymentGuard.begin()
  try {
    const response = await fetchMerchantPaymentConfig()
    const config = parsePaymentConfigResponse(response.data)
    if (!config) throw new Error('payment config malformed')
    if (!paymentGuard.isCurrent(token)) return
    paymentConfig.value = config
    Object.assign(paymentForm, {
      channel: config.channel || 'alipay', mode: 'direct',
      account_type: config.account_type || '', account_name: config.account_name || '', account_no: config.account_no || '',
      alipay_qr_code: config.alipay_qr_code || '', wechat_qr_code: config.wechat_qr_code || '',
      app_id: config.app_id || '', contact_phone: config.contact_phone || '', remark: config.remark || ''
    })
    pendingQr.alipay = null
    pendingQr.wechat = null
    paymentGuard.succeed(token)
  } catch {
    paymentGuard.fail(token)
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
  // Payment config loads independently: an unrelated failure must not
  // discard or invalidate a successfully read payment config, and vice versa.
  const paymentPromise = loadPaymentConfig()
  try {
    const summaryOk = await refreshSummary()
    if (!summaryOk) error.value = '开通清单加载失败，暂时无法确认配置状态。'
    await loadTableConfig()
  } finally {
    loading.value = false
    await paymentPromise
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

const uploadQr = async (fileItem, key) => {
  if (!paymentGuard.canSave()) {
    showToast('收款配置尚未成功读取，不能上传收款码')
    return
  }
  if (!uploadGuard.begin(key)) {
    showToast('收款码上传中，请稍候')
    return
  }
  try {
    const file = fileItem?.file || fileItem
    if (!file?.type?.startsWith('image/')) {
      showToast('请上传图片格式的收款码')
      return
    }
    if (file.size > 3 * 1024 * 1024) {
      showToast('收款码图片不能超过 3MB')
      return
    }
    const formData = new FormData()
    formData.append('file', file)
    formData.append('channel', key)
    const response = await uploadMerchantPaymentQRCode(formData)
    pendingQr[key] = { uploadId: response.data.upload_id }
    showSuccessToast('收款码已暂存，保存后生效')
  } catch (err) {
    showFailToast(err.response?.data?.message || '收款码上传失败')
  } finally {
    uploadGuard.end(key)
  }
}

const savePayment = async () => {
  if (savingPayment.value) return
  if (!paymentGuard.canSave()) {
    showToast('收款配置尚未成功读取，不能保存')
    return
  }
  if (uploadGuard.busy) {
    showToast('收款码上传中，请稍候再保存')
    return
  }
  if (!paymentForm.account_type) {
    showToast('请选择收款码类型：商户收款码或个人收款码')
    return
  }
  if (!paymentForm.account_name.trim() || !paymentForm.account_no.trim()) {
    showToast('请填写收款人姓名和收款账号')
    return
  }
  if (!paymentForm.alipay_qr_code.trim() && !paymentForm.wechat_qr_code.trim() && !pendingQr.alipay && !pendingQr.wechat) {
    showToast('请至少上传或填写一个收款码')
    return
  }
  savingPayment.value = true
  try {
    await saveMerchantPaymentConfig({
      ...paymentForm,
      alipay_qr_upload_id: pendingQr.alipay?.uploadId || '',
      wechat_qr_upload_id: pendingQr.wechat?.uploadId || ''
    })
    showSuccessToast('收款信息已提交，等待平台审核')
    await loadPaymentConfig()
    await refreshSummary()
  } catch (err) {
    showFailToast(err.response?.data?.message || '收款信息提交失败')
  } finally {
    savingPayment.value = false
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
.quick-onboarding-mobile { min-height: 100vh; padding: 12px 12px 88px; background: #f7f8fa; }
.summary-card { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 14px; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; }
.summary-card.ready { background: #f0fdf4; }
.summary-card span { color: #646566; font-size: 13px; }
.summary-card strong { display: block; margin: 6px 0; font-size: 30px; line-height: 1; }
.summary-card p { margin: 0; color: #646566; font-size: 13px; line-height: 1.6; }
.summary-meta { grid-column: 1 / -1; }
.retry-link { border: 0; background: transparent; color: #2563eb; font: inherit; }
.wizard-card { display: grid; gap: 14px; margin-top: 14px; padding: 14px; border-radius: 12px; background: #fff; }
.wizard-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; }
.wizard-head h2 { margin: 0 0 4px; font-size: 17px; }
.wizard-head p { margin: 0; color: #646566; font-size: 13px; line-height: 1.5; }
.wizard-steps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 6px; margin: 0; padding: 0; list-style: none; }
.wizard-steps li { display: grid; justify-items: center; gap: 3px; text-align: center; color: #969799; }
.wizard-steps li span { display: grid; place-items: center; width: 26px; height: 26px; border-radius: 50%; background: #eef2f7; font-size: 13px; }
.wizard-steps li.done { color: #16a34a; }
.wizard-steps li.done span { background: #dcfce7; }
.wizard-steps li.current { color: #2563eb; }
.wizard-steps li.current span { background: #2563eb; color: #fff; }
.wizard-steps strong { font-size: 12px; }
.wizard-steps small { font-size: 11px; }
.checklist-section { display: grid; gap: 10px; margin-top: 18px; }
.checklist-section h2, .config-card h2 { margin: 0; font-size: 17px; }
.check-card, .config-card { display: grid; gap: 10px; padding: 14px; border-radius: 12px; background: #fff; }
.check-card.done { outline: 1px solid #bbf7d0; }
.check-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.check-card p, .config-card p { margin: 0; color: #646566; font-size: 13px; line-height: 1.6; }
.check-card :deep(.van-button) { justify-self: start; }
.config-card { margin-top: 18px; scroll-margin-top: 56px; }
.store-select { width: 100%; border: 0; background: transparent; font: inherit; }
.upload-row { display: flex; align-items: center; gap: 10px; padding: 0 16px; color: #646566; font-size: 12px; }
.readonly-note { color: #8a5b13 !important; }
.config-loading { color: #646566; font-size: 13px; }
.payment-state{display:flex;gap:8px;align-items:flex-start;margin:10px 0;padding:10px 12px;border-radius:10px;background:#f1f5f9;color:#334155}.payment-state strong{white-space:nowrap}
</style>
