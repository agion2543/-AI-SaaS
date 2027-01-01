<template>
  <div class="merchant-coupons">
    <SqTopBar title="奖励券" />

    <van-notice-bar
      v-if="subscriptionState === 'expired'"
      color="#8a5b13"
      background="#fff7e8"
      left-icon="info-o"
    >
      订阅已到期，当前只读查看奖励券；手动核销与作废需续费后恢复。
    </van-notice-bar>

    <section class="stats-grid" aria-label="奖励券统计">
      <div v-for="item in statCards" :key="item.key" class="stat-card">
        <strong>{{ item.value }}</strong>
        <span>{{ item.label }}</span>
      </div>
    </section>

    <van-search
      v-if="!isStaff"
      v-model="phone"
      shape="round"
      inputmode="tel"
      maxlength="11"
      placeholder="输入顾客手机号查询奖励券"
      @search="reload"
      @clear="reload"
    />

    <SqFilterTabs class="coupon-tabs" label="奖励券状态筛选" :options="merchantCouponStatusTabs" :model-value="activeStatus" @change="onStatusChange" />

    <p class="list-meta">共 {{ total }} 张奖励券</p>

    <van-list
      v-model:loading="loading"
      v-model:error="loadError"
      :finished="finished"
      finished-text="没有更多了"
      error-text="加载失败，点击重试"
      @load="loadCoupons"
    >
      <div v-if="coupons.length === 0 && !loading && (finished || loadError)" class="empty-coupons">
        <van-empty :description="emptyDescription" />
      </div>

      <article v-for="coupon in coupons" :key="coupon.id" class="coupon-item">
        <div class="coupon-head">
          <div class="coupon-value">
            <span class="currency">¥</span>
            <span class="amount">{{ couponAmountYuan(coupon) }}</span>
            <span class="threshold">{{ thresholdText(coupon) }}</span>
          </div>
          <van-tag :type="merchantCouponStatusType(coupon.status)">
            {{ merchantCouponStatusLabel(coupon.status) }}
          </van-tag>
        </div>

        <h2 class="coupon-title">{{ coupon.title || '奖励券' }}</h2>
        <dl class="coupon-lines">
          <div><dt>归属手机号</dt><dd>{{ coupon.owner_phone || '-' }}</dd></div>
          <div><dt>券码</dt><dd>{{ coupon.coupon_no || '-' }}</dd></div>
          <div><dt>门店</dt><dd>{{ coupon.store?.name || '-' }}</dd></div>
          <div><dt>来源</dt><dd>{{ merchantCouponOwnerTypeLabel(coupon.owner_type) }}</dd></div>
          <div v-if="coupon.source_order?.order_no">
            <dt>来源订单</dt><dd>{{ coupon.source_order.order_no }}</dd>
          </div>
          <div><dt>有效期</dt><dd>{{ formatTime(coupon.valid_from) }} 至 {{ formatTime(coupon.valid_to) }}</dd></div>
          <div v-if="coupon.used_at"><dt>核销时间</dt><dd>{{ formatTime(coupon.used_at) }}</dd></div>
          <div v-if="coupon.remark"><dt>备注</dt><dd>{{ coupon.remark }}</dd></div>
        </dl>

        <div v-if="canActOnMerchantCoupon(coupon, actions.coupons.redeem || actions.coupons.voidCoupon)" class="coupon-actions">
          <van-button
            v-if="actions.coupons.redeem"
            size="small"
            type="success"
            :loading="actingId === coupon.id"
            :disabled="actingId !== null"
            @click="redeemCoupon(coupon)"
          >
            手动核销
          </van-button>
          <van-button
            v-if="actions.coupons.voidCoupon"
            size="small"
            plain
            type="danger"
            :loading="actingId === coupon.id"
            :disabled="actingId !== null"
            @click="voidCoupon(coupon)"
          >
            作废
          </van-button>
        </div>
        <p v-else-if="subscriptionState === 'expired' && coupon.status === 'unused'" class="readonly-note">
          只读查看，续费后可核销或作废
        </p>
      </article>
    </van-list>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showConfirmDialog, showFailToast, showSuccessToast, showToast } from 'vant'
import { fetchMerchantCoupons, redeemMerchantCoupon, voidMerchantCoupon } from '@/api/modules'
import { couponAmountYuan, couponThresholdYuan } from '@/utils/merchantCouponMoney'
import {
  buildMerchantCouponParams,
  canActOnMerchantCoupon,
  emptyMerchantCouponStats,
  merchantCouponOwnerTypeLabel,
  merchantCouponStatusLabel,
  merchantCouponStatusTabs,
  merchantCouponStatusType,
  normalizeMerchantCouponPage
} from '@/utils/mobileMerchantCoupons'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { isMerchantStaffByToken, merchantMobileActionVisibility, merchantMobileRole } from '@/utils/merchantStaff'
import SqTopBar from '@/components/mobile/SqTopBar.vue'
import SqFilterTabs from '@/components/mobile/SqFilterTabs.vue'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const subscriptionState = mobileSubscriptionState
// Reward coupons are a growth feature: only an active subscription can
// redeem/void; staff may redeem but never void (backend whitelist).
const actions = computed(() => merchantMobileActionVisibility(merchantMobileRole(window.localStorage), subscriptionState.value))
const canWrite = computed(() => actions.value.coupons.redeem)

const coupons = ref([])
const stats = ref(emptyMerchantCouponStats())
const total = ref(0)
const phone = ref('')
const activeStatus = ref('')
const page = ref(1)
const pageSize = 20
const loading = ref(false)
const loadError = ref(false)
const finished = ref(false)
const actingId = ref(null)
let requestSequence = 0

const statCards = computed(() => [
  { key: 'total', label: '全部', value: stats.value.total },
  { key: 'unused', label: '未使用', value: stats.value.unused },
  { key: 'used', label: '已核销', value: stats.value.used },
  { key: 'expired', label: '已过期', value: stats.value.expired },
  { key: 'voided', label: '已作废', value: stats.value.voided }
])

const emptyDescription = computed(() => {
  if (loadError.value) return '奖励券加载失败'
  if (!isStaff && phone.value.trim()) return '该手机号暂无符合条件的奖励券'
  const tab = merchantCouponStatusTabs.find((item) => item.value === activeStatus.value)
  return tab?.value ? `暂无${tab.label}奖励券` : '暂无奖励券'
})

function thresholdText(coupon) {
  return Number(coupon?.threshold || 0) > 0
    ? `满 ¥${couponThresholdYuan(coupon)} 可用`
    : '无使用门槛'
}

function formatTime(time) {
  if (!time) return '-'
  const date = new Date(time)
  if (Number.isNaN(date.getTime())) return '-'
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false
  })
}

async function loadCoupons() {
  const sequence = ++requestSequence
  loading.value = true
  loadError.value = false
  try {
    const res = await fetchMerchantCoupons(buildMerchantCouponParams({
      phone: isStaff ? '' : phone.value,
      status: activeStatus.value,
      page: page.value,
      pageSize
    }))
    if (sequence !== requestSequence) return
    const data = normalizeMerchantCouponPage(res.data)
    stats.value = data.stats
    total.value = data.total
    coupons.value = page.value === 1 ? data.list : [...coupons.value, ...data.list]
    if (data.list.length < pageSize || coupons.value.length >= total.value) {
      finished.value = true
    } else {
      page.value += 1
    }
  } catch (e) {
    if (sequence !== requestSequence) return
    console.error('加载奖励券失败:', e)
    loadError.value = true
    showToast(e?.response?.data?.message || '加载失败')
  } finally {
    if (sequence === requestSequence) loading.value = false
  }
}

function onStatusChange(value) {
  activeStatus.value = value
  reload()
}

function reload() {
  page.value = 1
  finished.value = false
  coupons.value = []
  loadCoupons()
}

async function actOnCoupon(coupon, action) {
  const allowed = action === 'redeem' ? actions.value.coupons.redeem : actions.value.coupons.voidCoupon
  if (!canActOnMerchantCoupon(coupon, allowed) || actingId.value !== null) return
  const isRedeem = action === 'redeem'
  try {
    await showConfirmDialog({
      title: isRedeem ? '手动核销奖励券' : '作废奖励券',
      message: isRedeem
        ? `确认手动核销 ${coupon.owner_phone || ''} 的“${coupon.title || '奖励券'}”（¥${couponAmountYuan(coupon)}）吗？核销后顾客不能再用这张券抵扣。`
        : `确认作废 ${coupon.owner_phone || ''} 的“${coupon.title || '奖励券'}”（¥${couponAmountYuan(coupon)}）吗？作废后顾客不能继续抵扣。`,
      confirmButtonText: isRedeem ? '确认核销' : '确认作废'
    })
  } catch {
    return
  }

  actingId.value = coupon.id
  try {
    if (isRedeem) {
      await redeemMerchantCoupon(coupon.id, { remark: '商家手动核销' })
      showSuccessToast('奖励券已核销')
    } else {
      await voidMerchantCoupon(coupon.id, { remark: '商家手动作废' })
      showSuccessToast('奖励券已作废')
    }
    reload()
  } catch (e) {
    showFailToast(e?.response?.data?.message || '操作失败')
  } finally {
    actingId.value = null
  }
}

const redeemCoupon = (coupon) => actOnCoupon(coupon, 'redeem')
const voidCoupon = (coupon) => actOnCoupon(coupon, 'void')
</script>

<style scoped>
.merchant-coupons {
  min-height: 100vh;
  padding-bottom: 80px;
  background: var(--sq-page-bg);
  color: var(--sq-text);
  box-sizing: border-box;
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 8px;
  padding: var(--sq-space-3) var(--sq-page-padding) 0;
}

.stat-card {
  min-width: 0;
  padding: 12px 4px;
  border: 1px solid #e5eaf2;
  border-radius: 12px;
  background: #fff;
  text-align: center;
}

.stat-card strong,
.stat-card span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.stat-card strong {
  font-size: 20px;
  font-variant-numeric: tabular-nums;
}

.stat-card span {
  margin-top: 4px;
  color: #64748b;
  font-size: var(--sq-font-caption);
}

.coupon-tabs { position: sticky; top: var(--sq-topbar-height); z-index: 20; background: var(--sq-page-bg); }

.list-meta {
  margin: 12px 16px 0;
  color: #64748b;
  font-size: 12px;
}

.empty-coupons {
  padding: 40px 0;
}

.coupon-item {
  margin: 12px;
  padding: 16px;
  border: 1px solid #e5eaf2;
  border-radius: 12px;
  background: #fff;
}

.coupon-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.coupon-value {
  display: flex;
  align-items: baseline;
  gap: 4px;
  min-width: 0;
}

.currency,
.amount {
  color: #dc2626;
  font-weight: 700;
}

.amount {
  font-size: 24px;
  font-variant-numeric: tabular-nums;
}

.threshold {
  color: #64748b;
  font-size: 12px;
  white-space: nowrap;
}

.coupon-title {
  margin: 8px 0 0;
  font-size: 15px;
}

.coupon-lines {
  display: grid;
  gap: 8px;
  margin: 12px 0 0;
  font-size: 14px;
}

.coupon-lines div {
  display: flex;
  gap: 12px;
}

.coupon-lines dt {
  flex: 0 0 76px;
  color: #64748b;
}

.coupon-lines dd {
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
}

.coupon-actions {
  display: flex;
  gap: 8px;
  margin-top: 16px;
}

.coupon-actions .van-button {
  flex: 1;
}

.readonly-note {
  margin: 12px 0 0;
  color: #8a5b13;
  font-size: 12px;
}
</style>
