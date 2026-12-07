<template>
  <section class="contract-invoice-panel">
    <h3>合同、发票与退款记录</h3>
    <p>对已确认付款的订阅订单确认合同并留存记录；发票申请先登记、由平台客服人工处理。开票与合同主体信息待营业执照落地后填写，现阶段不生成正式签章合同或电子发票。</p>
    <label>订阅订单号
      <input v-model="form.order_no" type="text" placeholder="请输入已付款的订阅订单号" />
    </label>
    <label class="contract-invoice-panel__check">
      <input v-model="form.agreed" type="checkbox" />
      <span>我已阅读并确认《商家服务协议》与《订阅服务规则》（{{ version }}）</span>
    </label>
    <button type="button" :disabled="submitting || !form.order_no || !form.agreed" @click="confirmContract">确认订阅合同</button>
    <label>发票抬头
      <input v-model="form.invoice_title" type="text" maxlength="120" placeholder="请输入发票抬头" />
    </label>
    <label>税号（可选）
      <input v-model="form.tax_no" type="text" maxlength="40" placeholder="请输入税号" />
    </label>
    <label>接收邮箱（可选）
      <input v-model="form.email" type="text" maxlength="120" placeholder="请输入接收邮箱" />
    </label>
    <button type="button" :disabled="submitting || !form.order_no || !form.invoice_title" @click="submitInvoice">提交发票申请</button>
    <p>订阅退款申请：使用上方同一订阅订单号提交。提交不自动退款；平台审核后通过原支付路径或双方确认的方式退还，并告知处理结果。商家主动停用的已消耗服务周期费用一般不予退款，未消耗部分可申请协商处理；因系统持续故障导致约定服务长时间不可用的，按故障影响范围与持续时间补偿服务期或退还对应费用；违规被终止服务的剩余费用按协议约定与过错程度处理；法律另有规定的从其规定。</p>
    <label>退款场景
      <select v-model="form.refund_scenario">
        <option value="voluntary_stop">主动停用</option>
        <option value="system_failure">系统故障</option>
        <option value="violation_termination_dispute">违规终止争议</option>
        <option value="other">其他</option>
      </select>
    </label>
    <label>退款原因
      <textarea v-model="form.refund_reason" maxlength="500" rows="3" placeholder="请填写退款原因（500 字以内）"></textarea>
    </label>
    <button type="button" :disabled="submitting || !form.order_no || !form.refund_reason.trim()" @click="submitRefund">提交退款申请</button>
    <p v-if="message" class="contract-invoice-panel__msg">{{ message }}</p>
    <ul v-if="records.length" class="contract-invoice-panel__list">
      <li v-for="item in records" :key="`contract-${item.order_id}`">合同确认 · {{ item.order_no || item.order_id }} · ¥{{ (item.amount_cents / 100).toFixed(2) }} · {{ item.agreement_version }}</li>
    </ul>
    <ul v-if="invoices.length" class="contract-invoice-panel__list">
      <li v-for="item in invoices" :key="`invoice-${item.id}`">{{ item.title }} · {{ statusLabel(item.status) }}<span v-if="item.reply"> · {{ item.reply }}</span></li>
    </ul>
    <ul v-if="refunds.length" class="contract-invoice-panel__list">
      <li v-for="item in refunds" :key="`refund-${item.id}`">{{ item.title }} · {{ statusLabel(item.status) }}<span v-if="item.reply"> · {{ item.reply }}</span></li>
    </ul>
  </section>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import {
  confirmSubscriptionContract,
  createMerchantInvoiceRequest,
  createMerchantSubscriptionRefundRequest,
  fetchMerchantInvoiceRequests,
  fetchMerchantSubscriptionRefundRequests,
  fetchSubscriptionContractRecords
} from '../api/modules'
import { LEGAL_DOCS_VERSION } from '../utils/legalDocs'

const version = LEGAL_DOCS_VERSION
const form = reactive({ order_no: '', agreed: false, invoice_title: '', tax_no: '', email: '', refund_scenario: 'voluntary_stop', refund_reason: '' })
const submitting = ref(false)
const message = ref('')
const records = ref([])
const invoices = ref([])
const refunds = ref([])
const statusLabel = (s) => ({ open: '待处理', in_progress: '处理中', resolved: '已处理', closed: '已关闭' }[s] || '其他状态')
const load = async () => {
  try {
    const [contractRes, invoiceRes, refundRes] = await Promise.all([fetchSubscriptionContractRecords(), fetchMerchantInvoiceRequests(), fetchMerchantSubscriptionRefundRequests()])
    records.value = contractRes.data?.list || []
    invoices.value = invoiceRes.data?.list || []
    refunds.value = refundRes.data?.list || []
  } catch { records.value = []; invoices.value = []; refunds.value = [] }
}
const confirmContract = async () => {
  submitting.value = true
  message.value = ''
  try {
    const res = await confirmSubscriptionContract({ order_no: form.order_no.trim(), agreed_terms: form.agreed, agreement_version: version })
    message.value = res.data?.record?.already_confirmed ? '该订单合同已确认，记录已留存。' : '订阅合同已确认并留存记录。'
    await load()
  } catch (err) {
    message.value = err?.response?.data?.message || '确认失败，请重试'
  } finally { submitting.value = false }
}
const submitInvoice = async () => {
  submitting.value = true
  message.value = ''
  try {
    await createMerchantInvoiceRequest({
      order_no: form.order_no.trim(),
      invoice_title: form.invoice_title.trim(),
      tax_no: form.tax_no.trim(),
      email: form.email.trim()
    })
    message.value = '发票申请已登记，平台客服处理结果将在此处回复。'
    await load()
  } catch (err) {
    message.value = err?.response?.data?.message || '提交失败，请重试'
  } finally { submitting.value = false }
}
const submitRefund = async () => {
  submitting.value = true
  message.value = ''
  try {
    await createMerchantSubscriptionRefundRequest({
      order_no: form.order_no.trim(),
      scenario: form.refund_scenario,
      reason: form.refund_reason.trim()
    })
    message.value = '退款申请已提交，提交不自动退款；平台审核结果将在此处回复。'
    form.refund_reason = ''
    await load()
  } catch (err) {
    message.value = err?.response?.data?.message || '提交失败，请重试'
  } finally { submitting.value = false }
}
onMounted(load)
</script>

<style scoped>
.contract-invoice-panel{background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:18px;color:#172b4d;box-sizing:border-box;display:grid;gap:10px}
.contract-invoice-panel h3{margin:0;font-size:16px}
.contract-invoice-panel p{margin:0;color:#5b6b82;font-size:13px;line-height:1.6}
.contract-invoice-panel label{display:grid;gap:6px;font-size:13px}
.contract-invoice-panel select,.contract-invoice-panel textarea{border:1px solid #cbd5e1;border-radius:8px;padding:9px 10px;font-size:14px;box-sizing:border-box;width:100%;font-family:inherit}
.contract-invoice-panel input[type="text"]{border:1px solid #cbd5e1;border-radius:8px;padding:9px 10px;font-size:14px;box-sizing:border-box;width:100%}
.contract-invoice-panel__check{display:flex!important;align-items:flex-start;gap:8px}
.contract-invoice-panel button{justify-self:start;background:#2563eb;color:#fff;border:0;border-radius:8px;padding:9px 16px;font-size:14px;cursor:pointer}
.contract-invoice-panel button:disabled{opacity:.5;cursor:not-allowed}
.contract-invoice-panel__list{margin:0;padding-left:18px;color:#5b6b82;font-size:13px;line-height:1.7}
</style>
