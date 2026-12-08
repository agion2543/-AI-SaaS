<template>
  <section class="customer-privacy-panel">
    <button type="button" class="customer-privacy-panel__toggle" @click="open = !open">个人信息权利申请</button>
    <div v-if="open" class="customer-privacy-panel__body">
      <p>提交后由门店与平台客服人工处理，不是自助删除：提交不会自动删除或修改数据。客服会先核验身份（手机号须与订单记录一致），再处理并回复结果；依法须保留的交易记录会隔离保存并说明。</p>
      <label>申请类型
        <select v-model="form.request_type">
          <option value="query">查询个人信息</option>
          <option value="correction">更正个人信息</option>
          <option value="deletion">删除个人信息</option>
          <option value="withdraw_consent">撤回同意</option>
        </select>
      </label>
      <label>手机号（用于身份核验）
        <input v-model="form.phone" type="tel" maxlength="11" inputmode="numeric" placeholder="请输入下单手机号" />
      </label>
      <label>说明（可选）
        <textarea v-model="form.description" rows="2" maxlength="500" placeholder="可填写具体诉求"></textarea>
      </label>
      <button type="button" :disabled="submitting || form.phone.length !== 11" @click="submit">{{ submitting ? '提交中…' : '提交客服处理' }}</button>
      <p v-if="message" class="customer-privacy-panel__msg">{{ message }}</p>
    </div>
  </section>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { createCustomerPrivacyRequest } from '../api/modules'

const props = defineProps({ storeId: { type: [Number, String], required: true } })
const open = ref(false)
const form = reactive({ request_type: 'query', phone: '', description: '' })
const submitting = ref(false)
const message = ref('')
const submit = async () => {
  submitting.value = true
  message.value = ''
  try {
    const res = await createCustomerPrivacyRequest({
      store_id: Number(props.storeId),
      request_type: form.request_type,
      phone: form.phone.trim(),
      description: form.description.trim()
    })
    message.value = res.data?.request?.note || '申请已提交客服处理。'
    form.description = ''
  } catch (err) {
    message.value = err?.response?.data?.message || '提交失败，请重试'
  } finally { submitting.value = false }
}
</script>

<style scoped>
.customer-privacy-panel{color:#94a3b8;font-size:11px;text-align:center}
.customer-privacy-panel__toggle{background:none;border:0;color:#94a3b8;font-size:11px;padding:2px 0;cursor:pointer}
.customer-privacy-panel__body{text-align:left;margin-top:8px;background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:14px;display:grid;gap:10px;box-sizing:border-box}
.customer-privacy-panel__body p{margin:0;color:#5b6b82;line-height:1.6}
.customer-privacy-panel__body label{display:grid;gap:6px}
.customer-privacy-panel__body select,.customer-privacy-panel__body input,.customer-privacy-panel__body textarea{border:1px solid #cbd5e1;border-radius:8px;padding:9px 10px;font-size:14px;box-sizing:border-box;width:100%}
.customer-privacy-panel__body button{justify-self:start;background:#2563eb;color:#fff;border:0;border-radius:8px;padding:9px 16px;font-size:14px;cursor:pointer}
.customer-privacy-panel__body button:disabled{opacity:.5;cursor:not-allowed}
</style>
