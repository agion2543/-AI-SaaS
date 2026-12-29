<template>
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
</template>

<script setup>
import { computed, reactive, ref, onMounted } from 'vue'
import { showFailToast, showSuccessToast, showToast } from 'vant'
import {
  fetchMerchantPaymentConfig,
  saveMerchantPaymentConfig,
  uploadMerchantPaymentQRCode
} from '@/api/modules'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantMobileActionVisibility, merchantMobileRole } from '@/utils/merchantStaff'
import { paymentConfigStatus } from '@/utils/growthHook'
import {
  createConfigLoadGuard,
  createQrUploadGuard,
  parsePaymentConfigResponse
} from '@/utils/merchantConfigLoadGuard'

// Merchant payment-QR configuration, shared by quick onboarding (first
// setup) and the standalone payment-config page (daily use). Config may
// only be edited/saved after a successful read; a failed read means
// unknown, never "not configured".
const emit = defineEmits(['saved'])
const canWrite = computed(() => merchantMobileActionVisibility(merchantMobileRole(window.localStorage), mobileSubscriptionState.value).canWrite)
const paymentForm = reactive({
  channel: 'alipay', mode: 'direct', account_type: '', account_name: '', account_no: '',
  alipay_qr_code: '', wechat_qr_code: '', app_id: '', contact_phone: '', remark: ''
})
const paymentConfig = ref({})
const paymentState = computed(() => paymentConfigStatus(paymentConfig.value))
const pendingQr = reactive({ alipay: null, wechat: null })
const uploadGuard = reactive(createQrUploadGuard())
const savingPayment = ref(false)
const paymentGuard = reactive(createConfigLoadGuard())
const paymentEditable = computed(() => canWrite.value && paymentGuard.canSave() && !savingPayment.value)
const paymentStaleNote = computed(() => (paymentGuard.lastLoadedAt
  ? `页面保留的是 ${paymentGuard.lastLoadedAt.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })} 成功读取的数据，可能不是最新；重试成功后以服务器数据为准。`
  : ''))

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
    emit('saved')
  } catch (err) {
    showFailToast(err.response?.data?.message || '收款信息提交失败')
  } finally {
    savingPayment.value = false
  }
}

onMounted(loadPaymentConfig)
</script>

<style scoped>
.config-card { display: grid; gap: 10px; padding: 14px; border-radius: 12px; background: #fff; scroll-margin-top: 56px; }
.config-card h2 { margin: 0; font-size: 17px; }
.config-card p { margin: 0; color: #646566; font-size: 13px; line-height: 1.6; }
.retry-link { border: 0; background: transparent; color: #2563eb; font: inherit; }
.upload-row { display: flex; align-items: center; gap: 10px; padding: 0 16px; color: #646566; font-size: 12px; }
.readonly-note { color: #8a5b13 !important; }
.config-loading { color: #646566; font-size: 13px; }
.payment-state{display:flex;gap:8px;align-items:flex-start;margin:10px 0;padding:10px 12px;border-radius:10px;background:#f1f5f9;color:#334155}.payment-state strong{white-space:nowrap}
</style>
