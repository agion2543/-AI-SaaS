<template>
  <div ref="pageRoot" class="customer-order-confirm">
    <!-- 顶部导航 -->
    <van-nav-bar
      title="确认订单"
      left-arrow
      fixed
      placeholder
      @click-left="router.back()"
    />

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-container">
      <van-loading type="spinner" size="40px">加载中...</van-loading>
    </div>

    <van-empty v-else-if="loadError" description="订单信息加载失败" class="confirm-empty">
      <van-button type="primary" size="small" @click="loadData">重试</van-button>
    </van-empty>

    <van-empty v-else-if="cartItems.length === 0" description="购物车是空的" class="confirm-empty">
      <van-button type="primary" size="small" plain @click="router.back()">返回点单</van-button>
    </van-empty>

    <template v-else>
      <van-notice-bar v-if="isTableMode" :type="tableLocked ? 'warning' : 'primary'" :scrollable="false">
        {{ tableLabel || `${tableNo}号桌` }} · {{ tableLocked ? '该桌已有订单待处理，不能重复提交' : tableAddDishes ? '继续加菜 · 本次会生成新的加菜订单' : '共享购物车结算' }}
      </van-notice-bar>
      <van-notice-bar v-if="activeMaintenancePlan" type="warning" :text="maintenanceBlockText(activeMaintenancePlan)" wrapable />
      <!-- 商品列表（门店与件数并入标题行，减少一屏占用） -->
      <van-cell-group inset class="confirm-group">
        <template #title><span class="confirm-group-title">{{ storeInfo.name || '门店' }} · {{ totalCount }} 件</span></template>
        <van-cell
          v-for="item in cartItems"
          :key="item.id"
          :title="item.name"
          :label="orderItemLabel(item)"
          class="confirm-item"
        >
          <template #value>
            <div class="confirm-item-side">
              <span class="item-price">¥{{ formatPrice(getProductUnitPrice(item, item.count) * item.count) }}</span>
              <van-stepper
                :model-value="item.count"
                class="confirm-stepper"
                button-size="44px"
                input-width="36px"
                :min="0"
                :disabled="submitting || (isTableMode && tableLocked) || !!activeMaintenancePlan"
                :aria-label="`调整${item.name}数量`"
                @change="(val) => updateItemCount(item, val)"
              />
            </div>
          </template>
        </van-cell>
      </van-cell-group>
      <van-notice-bar v-if="hasMOQViolation" type="warning" :text="minimumOrderIssue" wrapable />

      <!-- 订单备注 -->
      <van-cell-group inset class="confirm-group remark-group">
        <van-field
          v-model="remark"
          label="备注"
          placeholder="选填，如：少辣、不要葱"
          maxlength="100"
          show-word-limit
          @focus="scrollFieldIntoView"
        />
      </van-cell-group>
      <!-- 优惠券为次要项：默认折叠，标题行直接显示已选抵扣；展开后查券逻辑不变 -->
      <van-collapse v-model="couponExpanded" :lazy-render="false" class="coupon-collapse">
        <van-collapse-item name="coupon">
          <template #title><span class="coupon-collapse-title">优惠券<em>选填</em></span></template>
          <template #value><span v-if="discountBreakdown.couponDiscount > 0" class="discount-price">已抵扣 -¥{{ formatPrice(discountBreakdown.couponDiscount) }}</span><span v-else>查券抵扣</span></template>
          <CustomerCouponPanel v-model:phone="customerPhone" v-model:selected-coupon="selectedCoupon" :store-id="storeId" :order-amount="originalPrice" />
        </van-collapse-item>
      </van-collapse>

      <!-- 价格明细 -->
      <van-cell-group inset title="费用明细" class="confirm-group">
        <van-cell title="商品总价">
          <span>¥{{ formatPrice(originalPrice) }}</span>
        </van-cell>
        <van-cell v-if="discountBreakdown.promotionDiscount > 0" :title="promotionDisplayName(discountBreakdown.promotion)" :label="promotionRuleText(discountBreakdown.promotion)">
          <span class="discount-price">-¥{{ formatPrice(discountBreakdown.promotionDiscount) }}</span>
        </van-cell>
        <van-cell v-else-if="discountBreakdown.nextPromotion" :title="promotionDisplayName(discountBreakdown.nextPromotion)" :label="`${promotionRuleText(discountBreakdown.nextPromotion)} · 还差 ¥${formatPrice(discountBreakdown.nextGap)}`"><span>未满足</span></van-cell>
        <van-cell v-if="discountBreakdown.couponDiscount > 0" title="优惠券" :label="selectedCoupon?.title || '本店优惠券'">
          <span class="discount-price">-¥{{ formatPrice(discountBreakdown.couponDiscount) }}</span>
        </van-cell>
        <van-cell title="订单金额">
          <span class="final-price">¥{{ formatPrice(finalPrice) }}</span>
        </van-cell>
      </van-cell-group>

      <p class="payment-boundary-note">提交订单不等于付款，本页不扣款；是否预付及付款方式以门店说明为准。</p>

      <van-notice-bar v-if="isSyntheticPreview" class="dev-notice" left-icon="info-o" :scrollable="false">
        合成演示数据 · 非真实交易
      </van-notice-bar>

      <van-notice-bar v-if="isDevMockPaymentEnabled" class="dev-notice" left-icon="info-o" :scrollable="false">
        开发标记 · 不模拟付款/不标记已付款
      </van-notice-bar>

      <!-- 底部提交栏 -->
      <van-submit-bar
        :price="finalPrice"
        label="订单金额"
        :button-text="tableAddDishes ? '提交加菜订单' : '提交订单'"
        :loading="submitting"
        :disabled="submitting || hasMOQViolation || (isTableMode && tableLocked) || !!activeMaintenancePlan"
        @submit="submitOrder"
      />
    </template>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast } from 'vant'
import { fetchCustomerStore, fetchCustomerStoreProducts, createCustomerStoreOrder, recoverCustomerStoreOrder, fetchCustomerTableSession, checkoutCustomerTableSession, updateCustomerTableCartItem, fetchPublicMaintenanceStatus } from '@/api/modules'
import CustomerCouponPanel from './CustomerCouponPanel.vue'
import { mobileCustomerOrderAccessPath, saveCustomerOrderAccessToken } from '@/utils/customerOrderAccess'
import { clearCustomerOrderAttempt, getOrCreateCustomerOrderAttempt, readCustomerOrderAttempt } from '@/utils/customerOrderAttempt'
import { buildCustomerOrderPayload, customerResponseList, isDevMockPaymentFlagEnabled, isValidCustomerPhone } from '@/utils/mobileCustomerOrder'
import { describeProductPricing, getMinimumOrderQuantity, getProductUnitPrice } from '@/utils/productPricing'
import { loadCustomerCart, saveCustomerCart } from '@/utils/customerCart'
import { readSavedCustomerPhone } from '@/utils/customerCoupons'
import { DEFAULT_PRODUCT_IMAGE } from '@/utils/defaultProductImage'
import { maintenanceBlockText } from '@/utils/maintenance'
import { rememberTableAccess, tableSessionCustomerState } from '@/utils/tableCustomer'
import { promotionBreakdown, promotionDisplayName, promotionRuleText } from '@/utils/promotionDiscount'

const route = useRoute()
const router = useRouter()
const storeId = route.query.storeId
const tableSessionId = Number(route.query.session_id || 0)
const tableNo = Number(route.query.table_no || 0)
const tableCode = String(route.query.table_code || '')
const isTableMode = Number.isInteger(tableSessionId) && tableSessionId > 0 && Number.isInteger(tableNo) && tableNo > 0 && /^[a-zA-Z0-9_-]{32,64}$/.test(tableCode)
const tableLocked = ref(false)
const tableAddDishes = ref(false)
const activeMaintenancePlan = ref(null)
const tableLabel = ref("")
const pendingCheckoutAttempt = ref(null)

// 状态
const loading = ref(true)
const loadError = ref(false)
const couponExpanded = ref([])
const pageRoot = ref(null)
const submitting = ref(false)
const storeInfo = ref({})
const products = ref([])
const cart = ref({})
const remark = ref('')
const customerPhone = ref(readSavedCustomerPhone(window.sessionStorage, storeId))
const selectedCoupon = ref(null)
const promotions = ref([])
const isDevMockPaymentEnabled = isDevMockPaymentFlagEnabled(import.meta.env)
const isSyntheticPreview = import.meta.env.DEV && route.query.synthetic === '1'

const defaultProductImg = DEFAULT_PRODUCT_IMAGE

// 计算属性
const cartItems = computed(() => {
  return Object.entries(cart.value)
    .filter(([_, count]) => count > 0)
    .map(([id, count]) => {
      const product = products.value.find(p => p.id.toString() === id)
      if (product) {
        return { ...product, count }
      }
      return null
    })
    .filter(Boolean)
})

const totalCount = computed(() => {
  return Object.values(cart.value).reduce((sum, count) => sum + (count || 0), 0)
})

const originalPrice = computed(() => {
  return cartItems.value.reduce((sum, item) => sum + getProductUnitPrice(item, item.count) * item.count, 0)
})
const isMOQInvalid = (item) => item.count < getMinimumOrderQuantity(item)
const hasMOQViolation = computed(() => cartItems.value.some(isMOQInvalid))
const minimumOrderIssue = computed(() => {
  const invalid = cartItems.value.find(isMOQInvalid)
  if (!invalid) return ''
  const minimum = getMinimumOrderQuantity(invalid)
  return `${invalid.name} 最低起订量为 ${minimum}${invalid.sales_unit || '件'}，请在本页调整数量`
})

const discountBreakdown = computed(() => promotionBreakdown(promotions.value, originalPrice.value, selectedCoupon.value?.value || 0))
const discountAmount = computed(() => discountBreakdown.value.totalDiscount)

const finalPrice = computed(() => {
  return Math.max(0, originalPrice.value - discountAmount.value)
})


// 方法
function formatPrice(price) {
  return (Number(price || 0) / 100).toFixed(2)
}

function orderItemLabel(item) {
  const unit = item.sales_unit ? `/${item.sales_unit}` : ''
  const quantityUnit = item.sales_unit ? ` ${item.sales_unit}` : ''
  const details = [describeProductPricing(item)]
  details.push(`¥${formatPrice(getProductUnitPrice(item, item.count))}${unit} × ${item.count}${quantityUnit}`)
  return details.filter(Boolean).join(' · ')
}

function scrollFieldIntoView(event) {
  // 键盘弹起后把备注框滚到可见区；底部栏由 visualViewport 偏移抬到键盘上方。
  window.setTimeout(() => event?.target?.scrollIntoView({ block: 'center', behavior: 'smooth' }), 300)
}
function syncKeyboardOffset() {
  const vv = window.visualViewport
  if (!vv || !pageRoot.value) return
  const offset = Math.max(0, window.innerHeight - vv.height - vv.offsetTop)
  pageRoot.value.style.setProperty('--kb-offset', `${offset}px`)
}
function loadCart() {
  if (isTableMode) return
  cart.value = loadCustomerCart(storeId)
}

let cartWriteChain = Promise.resolve()
function updateItemCount(item, value) {
  // 批3：确认页直接改量（原孤儿购物车页能力并入）。金额/优惠仍由既有 computed 重算，
  // 提交 payload 不变；桌台共享购物车走既有 session 接口串行同步，失败回拉快照。
  const minimum = getMinimumOrderQuantity(item)
  let quantity = Number(value) || 0
  if (quantity > 0 && quantity < minimum) {
    quantity = minimum
    showToast(`最低起订量为 ${minimum}${item.sales_unit || '件'}`)
  }
  if (quantity > 0) cart.value[item.id] = quantity
  else delete cart.value[item.id]
  if (!isTableMode) { saveCustomerCart(storeId, cart.value); return }
  cartWriteChain = cartWriteChain.then(async () => {
    const res = await updateCustomerTableCartItem(tableSessionId, tableCode, { product_id: item.id, action: 'set', quantity })
    const snapshot = res.data?.session
    if (snapshot) cart.value = Object.fromEntries((snapshot.items || []).map(i => [String(i.product_id), Number(i.quantity)]))
  }).catch(async (e) => {
    showToast(e.response?.data?.message || '共享购物车更新失败')
    try {
      const res = await fetchCustomerTableSession(tableSessionId, tableCode)
      const snapshot = res.data?.session
      if (snapshot) cart.value = Object.fromEntries((snapshot.items || []).map(i => [String(i.product_id), Number(i.quantity)]))
    } catch {}
  })
}


async function recoverPendingOrder(strict = false) {
  const attempt = readCustomerOrderAttempt(storeId)
  if (!attempt) return false
  try {
    const res = await recoverCustomerStoreOrder({ request_key: attempt.request_key, access_token: attempt.access_token })
    const orderNo = res.data.order?.order_no
    const accessToken = res.data.access_token || attempt.access_token
    if (!orderNo) throw new Error('订单恢复响应缺少订单号')
    saveCustomerOrderAccessToken(orderNo, accessToken)
    clearCustomerOrderAttempt(attempt)
    pendingCheckoutAttempt.value = null
    cart.value = {}
    if (!isTableMode) localStorage.setItem(`cart_${storeId}`, JSON.stringify({}))
    showSuccessToast('已找回刚才提交的订单')
    router.replace({
      path: `/m/order/${encodeURIComponent(orderNo)}`,
      query: { access_token: accessToken, ...(isSyntheticPreview ? { synthetic: '1' } : {}) }
    })
    return true
  } catch (e) {
    if (e.response?.status === 404) return false
    if (strict) throw new Error('订单结果暂未确认，请检查网络后重试；为避免重复下单，系统暂不发送新订单')
    showFailToast('订单结果暂未确认，请检查网络后再试；系统暂不发送新订单以避免重复')
    return false
  }
}

async function submitOrder() {
  if (submitting.value) return
  submitting.value = true
  try {
    if (!isTableMode && await recoverPendingOrder(true)) return
    if (hasMOQViolation.value) {
      showToast(minimumOrderIssue.value)
      return
    }
    if (cartItems.value.length === 0) {
      showToast('购物车是空的')
      return
    }
    if (customerPhone.value.trim() && !isValidCustomerPhone(customerPhone.value)) {
      showToast('手机号需要是 11 位数字')
      return
    }

    const payload = buildCustomerOrderPayload({
      storeId,
      customerPhone: customerPhone.value,
      customerNote: remark.value,
      couponNo: selectedCoupon.value?.coupon_no,
      items: cartItems.value.map(item => ({ id: item.id, count: item.count, price: getProductUnitPrice(item, item.count) }))
    })
    const attempt = await getOrCreateCustomerOrderAttempt(payload, pendingCheckoutAttempt.value)
    pendingCheckoutAttempt.value = attempt
    const res = isTableMode
      ? await checkoutCustomerTableSession(tableSessionId, tableCode, { request_key: attempt.request_key, access_token: attempt.access_token, customer_phone: customerPhone.value.trim(), customer_note: remark.value, coupon_no: selectedCoupon.value?.coupon_no || '' })
      : await createCustomerStoreOrder({ ...payload, request_key: attempt.request_key, access_token: attempt.access_token })
    const order = res.data.order || res.data
    const orderNo = order.order_no
    const accessToken = res.data.access_token
    if (!orderNo || !accessToken) throw new Error('订单安全凭证未返回，请勿使用订单号单独查询')
    saveCustomerOrderAccessToken(orderNo, accessToken)
    clearCustomerOrderAttempt(attempt)
    pendingCheckoutAttempt.value = null

    // 清除购物车
    cart.value = {}
    if (!isTableMode) localStorage.setItem(`cart_${storeId}`, JSON.stringify({}))

    if (res.data.payment_error) {
      showFailToast('订单已创建，但付款入口暂不可用；订单仍未确认收款')
      router.replace({
        path: `/m/order/${encodeURIComponent(orderNo)}`,
        query: {
          access_token: accessToken,
          payment_setup_unavailable: '1',
          ...(isSyntheticPreview ? { synthetic: '1' } : {})
        }
      })
      return
    }

    if (res.data.payment_config_error) {
      showFailToast(res.data.payment_config_error)
      router.replace(mobileCustomerOrderAccessPath(orderNo, accessToken))
      return
    }

    const payment = res.data.payment || {}
    const paymentUrl = payment.payment_url || payment.payment_form
    if (payment.mode === 'page' && paymentUrl) {
      if (paymentUrl.trim().startsWith('<form')) {
        document.open()
        document.write(paymentUrl)
        document.close()
        document.querySelector('form')?.submit()
      } else {
        window.location.href = paymentUrl
      }
      return
    }

    if (res.data.payment_method === 'merchant_qr' && res.data.payment_required) {
      showToast('订单已创建，请在状态页扫描商家收款码；付款后还需门店人工核对到账')
    } else if (res.data.payment_required === false || ['submitted', 'preparing'].includes(order.status)) {
      showSuccessToast('订单已提交；如需预付请按状态页提示完成付款')
    } else {
      showToast('订单已创建，尚未确认收款；可在状态页继续付款')
    }
    router.replace(mobileCustomerOrderAccessPath(orderNo, accessToken))
  } catch (e) {
    console.error('创建订单失败:', e)
    showFailToast(e.response?.data?.message || e.message || '创建订单失败')
  } finally {
    submitting.value = false
  }
}

async function loadData() {
  loading.value = true
  loadError.value = false
  try {
    const requests = [fetchCustomerStore(storeId), fetchCustomerStoreProducts(storeId)]
    if (isTableMode) requests.push(fetchCustomerTableSession(tableSessionId, tableCode))
    const [storeRes, productsRes, sessionRes] = await Promise.all(requests)

    storeInfo.value = storeRes.data?.store || storeRes.data || {}
    promotions.value = storeRes.data?.promotions || []
    products.value = customerResponseList(productsRes)
    if (isTableMode) {
      const snapshot = sessionRes?.data?.session
      const tableState = tableSessionCustomerState(snapshot)
      tableLocked.value = tableState.locked
      tableAddDishes.value = tableState.addDishes
      rememberTableAccess(window.sessionStorage, { storeId, tableNo, tableCode })
      tableLabel.value = String(snapshot?.table_label || "")
      cart.value = Object.fromEntries((snapshot?.items || []).map(item => [String(item.product_id), Number(item.quantity)]))
    } else loadCart()
  } catch (e) {
    console.error('加载数据失败:', e)
    loadError.value = true
    showToast('加载失败，请重试')
  } finally {
    loading.value = false
  }
}


onMounted(async () => {
  window.visualViewport?.addEventListener('resize', syncKeyboardOffset)
  window.visualViewport?.addEventListener('scroll', syncKeyboardOffset)
  if (!storeId || (route.query.table_code && !isTableMode)) {
    showToast('参数错误')
    router.back()
    return
  }
  if (!isTableMode && await recoverPendingOrder()) return
  loadData()
  // 维护横幅：公开接口只读维护状态，失败时不挡下单（后端拦截仍是最终关口）。
  try {
    const status = await fetchPublicMaintenanceStatus()
    activeMaintenancePlan.value = status?.data?.maintenance ? status?.data?.plan : null
  } catch (err) {
    activeMaintenancePlan.value = null
  }
})
onUnmounted(() => {
  window.visualViewport?.removeEventListener('resize', syncKeyboardOffset)
  window.visualViewport?.removeEventListener('scroll', syncKeyboardOffset)
})
</script>

<style scoped>
.customer-order-confirm {
  min-height: 100dvh;
  background: var(--sq-page-bg);
  padding-bottom: calc(80px + env(safe-area-inset-bottom));
}
.confirm-empty { margin-top: 88px; }
.confirm-group { margin-top: 8px; }
.customer-order-confirm :deep(.van-cell-group--inset) { border: 1px solid var(--sq-border-soft); border-radius: var(--sq-radius-card); box-shadow: var(--sq-shadow-card); }
.customer-order-confirm :deep(.van-cell) { padding-top: 8px; padding-bottom: 8px; }
.confirm-item-side { display: flex; flex-direction: column; align-items: flex-end; gap: 4px; }
.confirm-stepper :deep(.van-stepper__minus), .confirm-stepper :deep(.van-stepper__plus) { border-radius: var(--sq-radius-control); background: var(--sq-soft-blue-bg); color: var(--sq-primary); }
.confirm-stepper :deep(.van-stepper__input) { background: transparent; font-weight: var(--sq-weight-medium); }
.confirm-group-title { font-size: 15px; font-weight: 600; color: var(--sq-text); }
.remark-group :deep(.van-field) { scroll-margin-bottom: 120px; }
.coupon-collapse { margin: 12px 12px 0; border: 1px solid var(--sq-border-soft); border-radius: var(--sq-radius-card); box-shadow: var(--sq-shadow-card); overflow: hidden; }
.coupon-collapse :deep(.van-collapse-item__content) { padding: 0; background: var(--sq-page-bg); }
.coupon-collapse :deep(.coupon-panel) { margin: 0; border: 0; border-radius: 0; }
.coupon-collapse-title { font-size: 15px; color: var(--sq-text); }
.coupon-collapse-title em { margin-left: 8px; font-style: normal; font-size: 12px; color: var(--sq-text-weak); }
.customer-order-confirm :deep(.van-submit-bar) { bottom: var(--kb-offset, 0px); padding-bottom: env(safe-area-inset-bottom); }
.customer-order-confirm :deep(.van-submit-bar__price) { color: var(--sq-price); font-weight: 700; }
.customer-order-confirm :deep(.van-submit-bar__button) { height: 48px; background: var(--sq-primary); border-color: var(--sq-primary); }

.loading-container {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 50vh;
}

.item-price {
  color: var(--sq-text);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

/* 右列全是金额与数量，等宽数字对齐。 */
.customer-order-confirm :deep(.van-cell__value) {
  font-variant-numeric: tabular-nums;
}

.discount-price {
  color: var(--sq-success);
}

.final-price {
  color: var(--sq-price);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  font-size: 20px;
}

.payment-boundary-note {
  margin: 12px 16px 0;
  padding: 8px 12px;
  border-radius: var(--sq-radius-control);
  background: var(--sq-warning-bg);
  color: var(--sq-warning-strong);
  font-size: 12px;
  line-height: 1.55;
}

.dev-notice {
  margin: 12px 16px;
}

.coupon-picker {
  padding: 16px;
}

.coupon-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
  font-weight: 600;
  font-size: 17px;
}
</style>
