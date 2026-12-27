<template>
  <van-dialog
    :show="show"
    title="未核实到账，退回核对"
    show-cancel-button
    confirm-button-text="确认退回核对"
    cancel-button-text="返回"
    :before-close="beforeClose"
    @update:show="$emit('update:show', $event)"
  >
    <div class="reject-mark-body">
      <p class="reject-mark-note">
        退回核对不是退款：系统不会退钱，也不会改变已记录的支付事实。订单将回到等待付款状态，顾客会看到原因并可重新核对、重新付款。请先在自己的收款账户核实确实未到账（或金额/账户不对）再操作。
      </p>
      <van-radio-group v-model="reasonCode" class="reject-mark-reasons">
        <van-radio v-for="item in PAYMENT_MARK_REJECT_REASONS" :key="item.code" :name="item.code">
          {{ item.label }}
        </van-radio>
      </van-radio-group>
      <van-field
        v-model="reasonNote"
        type="textarea"
        rows="2"
        maxlength="120"
        show-word-limit
        placeholder="补充说明（可选，顾客可见）"
      />
    </div>
  </van-dialog>
</template>

<script setup>
import { ref, watch } from 'vue'
import { showFailToast, showSuccessToast, showToast } from 'vant'
import { rejectMerchantOrderPaymentMark } from '@/api/modules'
import { PAYMENT_MARK_REJECT_REASONS } from '@/utils/merchantConfirmPayment'

const props = defineProps({
  show: { type: Boolean, default: false },
  orderId: { type: [Number, String], default: null }
})
const emit = defineEmits(['update:show', 'done'])

const reasonCode = ref('')
const reasonNote = ref('')
const submitting = ref(false)

watch(() => props.show, (visible) => {
  if (visible) {
    reasonCode.value = ''
    reasonNote.value = ''
  }
})

async function beforeClose(action) {
  if (action !== 'confirm') return !submitting.value
  if (!reasonCode.value) {
    showToast('请选择退回原因')
    return false
  }
  if (submitting.value) return false
  submitting.value = true
  try {
    await rejectMerchantOrderPaymentMark(props.orderId, {
      reason_code: reasonCode.value,
      reason_note: reasonNote.value.trim()
    })
    showSuccessToast('已退回核对，等待顾客重新确认付款')
    emit('done')
    return true
  } catch (error) {
    showFailToast(error.response?.data?.message || '退回核对失败，请刷新后重试')
    return false
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.reject-mark-body { padding: 12px 16px 4px; }
.reject-mark-note { margin: 0 0 12px; color: #92400e; font-size: 13px; line-height: 1.6; }
.reject-mark-reasons { display: grid; gap: 10px; margin-bottom: 12px; }
</style>
