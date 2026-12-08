<template>
  <section class="coupon-panel">
    <div class="coupon-head">
      <div>
        <strong>本店优惠券</strong>
        <span>分享领券或商家发放的券，会绑定领取手机号</span>
      </div>
      <van-tag v-if="selectedCoupon" type="success" plain>已选 -¥{{ money(selectedCoupon.value) }}</van-tag>
    </div>

    <van-field
      :model-value="phone"
      type="tel"
      maxlength="11"
      clearable
      label="手机号"
      placeholder="选填，填满11位自动查券"
      @update:model-value="updatePhone"
    >
      <template #button>
        <van-button size="small" type="primary" plain :loading="loading" @click="queryCoupons(true)">查券</van-button>
      </template>
    </van-field>
    <p class="coupon-note">
      手机号选填，不填也能下单；填写后用于查券和订单联系。下单后会随订单保存，商家确认付款后才沉淀为顾客记录；仅查券不会新建顾客档案。
    </p>

    <p v-if="loading" class="coupon-state">正在查询优惠券…</p>
    <p v-else-if="queried && coupons.length === 0" class="coupon-state">
      这个手机号在本店暂无优惠券。好友分享领券或商家发券后，再用领取手机号查询。
    </p>
    <div v-else-if="coupons.length" class="coupon-list">
      <button
        v-for="coupon in decoratedCoupons"
        :key="coupon.coupon_no"
        type="button"
        class="coupon-item"
        :class="{ selected: selectedCoupon?.coupon_no === coupon.coupon_no, disabled: !coupon.usable }"
        :disabled="!coupon.usable"
        @click="selectCoupon(coupon)"
      >
        <span class="coupon-value">¥{{ money(coupon.value) }}</span>
        <span class="coupon-copy">
          <strong>{{ coupon.title || '本店优惠券' }}</strong>
          <small>{{ coupon.reason }}<template v-if="coupon.valid_to"> · 至 {{ formatDate(coupon.valid_to) }}</template></small>
        </span>
        <span class="coupon-action">{{ selectedCoupon?.coupon_no === coupon.coupon_no ? '已选用' : coupon.usable ? '选用' : '不可用' }}</span>
      </button>
      <button v-if="selectedCoupon" type="button" class="clear-coupon" @click="selectCoupon(null)">不使用优惠券</button>
    </div>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { showFailToast } from 'vant'
import { fetchCustomerStoreCoupons } from '@/api/modules'
import { fetchCustomerCouponsForPhone, isValidCustomerPhone } from '@/utils/mobileCustomerOrder'
import { bestUsableCoupon, decorateCoupons, saveCustomerPhone } from '@/utils/customerCoupons'

const props = defineProps({
  storeId: { type: [String, Number], required: true },
  phone: { type: String, default: '' },
  selectedCoupon: { type: Object, default: null },
  orderAmount: { type: Number, default: 0 }
})
const emit = defineEmits(['update:phone', 'update:selectedCoupon'])
const coupons = ref([])
const loading = ref(false)
const queried = ref(false)
let timer = null
let querySeq = 0

const decoratedCoupons = computed(() => decorateCoupons(coupons.value, props.orderAmount))
const money = (value) => (Number(value || 0) / 100).toFixed(2)
const formatDate = (value) => new Date(value).toLocaleDateString('zh-CN')

function updatePhone(value) {
  const phone = String(value || '').replace(/\D/g, '').slice(0, 11)
  emit('update:phone', phone)
  if (phone !== props.phone) {
    coupons.value = []
    queried.value = false
    emit('update:selectedCoupon', null)
  }
}

function selectCoupon(coupon) {
  emit('update:selectedCoupon', coupon?.usable ? coupon : null)
}

async function queryCoupons(manual = false) {
  if (!isValidCustomerPhone(props.phone)) {
    if (manual) showFailToast('请输入11位手机号后查券')
    return
  }
  const seq = ++querySeq
  loading.value = true
  try {
    const list = await fetchCustomerCouponsForPhone(fetchCustomerStoreCoupons, props.storeId, props.phone)
    if (seq !== querySeq) return
    coupons.value = list || []
    queried.value = true
    saveCustomerPhone(window.sessionStorage, props.storeId, props.phone)
    const decorated = decorateCoupons(coupons.value, props.orderAmount)
    const current = decorated.find((coupon) => coupon.coupon_no === props.selectedCoupon?.coupon_no && coupon.usable)
    emit('update:selectedCoupon', current || bestUsableCoupon(decorated))
  } catch (error) {
    if (seq !== querySeq) return
    coupons.value = []
    queried.value = true
    emit('update:selectedCoupon', null)
    if (manual) showFailToast(error.response?.data?.message || '查询优惠券失败')
  } finally {
    if (seq === querySeq) loading.value = false
  }
}

watch(() => props.phone, (phone) => {
  window.clearTimeout(timer)
  if (isValidCustomerPhone(phone)) timer = window.setTimeout(() => queryCoupons(false), 350)
}, { immediate: true })

watch(() => props.orderAmount, () => {
  if (!coupons.value.length) return
  const decorated = decoratedCoupons.value
  const current = decorated.find((coupon) => coupon.coupon_no === props.selectedCoupon?.coupon_no && coupon.usable)
  if (!current && props.selectedCoupon) emit('update:selectedCoupon', bestUsableCoupon(decorated))
})

onBeforeUnmount(() => window.clearTimeout(timer))
</script>

<style scoped>
.coupon-panel { margin: 12px; padding: 12px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; box-sizing: border-box; }
.coupon-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; margin-bottom: 8px; }
.coupon-head strong { display: block; font-size: 15px; color: #172033; }
.coupon-head span { display: block; margin-top: 3px; font-size: 12px; line-height: 1.45; color: #7a8494; }
.coupon-panel :deep(.van-cell) { padding: 8px 0; }
.coupon-note { margin: 4px 0 0; font-size: 12px; line-height: 1.55; color: #7a8494; }
.coupon-state { margin: 10px 0 0; padding: 10px; border-radius: 10px; background: #f6f8fb; font-size: 13px; line-height: 1.5; color: #5b6472; }
.coupon-list { display: grid; gap: 8px; margin-top: 10px; }
.coupon-item { display: grid; grid-template-columns: 72px minmax(0, 1fr) auto; align-items: center; gap: 10px; width: 100%; padding: 10px; border: 1px solid #dbeafe; border-radius: 12px; background: #f8fbff; text-align: left; box-sizing: border-box; }
.coupon-item.selected { border-color: #2563eb; background: #eff6ff; }
.coupon-item.disabled { opacity: .58; background: #f7f8fa; border-color: #e5e7eb; }
.coupon-value { font-size: 20px; font-weight: 700; color: #dc2626; font-variant-numeric: tabular-nums; }
.coupon-copy { min-width: 0; }
.coupon-copy strong { display:block; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.coupon-copy small { display:block; line-height:1.45; }
.coupon-copy strong { font-size: 14px; color: #172033; }
.coupon-copy small { margin-top: 3px; font-size: 12px; color: #7a8494; }
.coupon-action { font-size: 12px; font-weight: 600; color: #2563eb; }
.coupon-item.disabled .coupon-action { color: #9aa3af; }
.clear-coupon { justify-self: end; border: 0; background: transparent; color: #7a8494; font-size: 12px; }
</style>
