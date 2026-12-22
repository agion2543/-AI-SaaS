<template>
  <div class="customer-cart">
    <!-- 顶部导航 -->
    <van-nav-bar
      title="购物车"
      left-arrow
      fixed
      placeholder
      @click-left="router.back()"
    >
      <template #right>
        <van-button size="small" text="清空" type="danger" @click="clearCart">清空</van-button>
      </template>
    </van-nav-bar>

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-container">
      <van-loading type="spinner" size="40px">加载中...</van-loading>
    </div>

    <!-- 加载失败（与空购物车区分，可重试） -->
    <van-empty v-else-if="loadError" description="购物车加载失败" class="empty-cart">
      <van-button type="primary" size="small" @click="loadData">重试</van-button>
    </van-empty>

    <!-- 空购物车 -->
    <van-empty v-else-if="cartItems.length === 0" description="购物车是空的" class="empty-cart">
      <template #image>
        <van-icon name="shopping-cart-o" size="64" color="#c8c9cc" />
      </template>
      <van-button type="primary" size="small" @click="goShopping">去逛逛</van-button>
    </van-empty>

    <!-- 购物车列表 -->
    <template v-else>
      <div class="cart-summary"><strong>已选 {{ totalCount }} 件</strong><span>商品金额 ¥{{ formatPrice(originalPrice) }}</span></div>
      <van-card
        v-for="item in cartItems"
        :key="item.id"
        :price="formatPrice(getProductUnitPrice(item, item.count))"
        :title="item.name"
        :desc="productDescription(item)"
        :thumb="item.image_url || item.image || defaultProductImg"
        class="cart-item"
      >
        <template #num>
          <van-stepper
            v-model="item.count"
            class="compact-stepper"
            :min="getMinimumOrderQuantity(item)"
            button-size="44px"
            input-width="40px"
            @change="(val) => updateCount(item, val)"
          />
        </template>
        <template #footer>
          <div class="cart-item-foot">
            <span class="item-subtotal">小计 ¥{{ formatPrice(getProductUnitPrice(item, item.count) * item.count) }}</span>
            <button type="button" class="remove-item" aria-label="删除商品" title="删除" @click="removeItem(item)">删除</button>
          </div>
        </template>
      </van-card>

      <van-notice-bar v-if="hasMOQViolation" type="warning" :text="minimumOrderIssue" wrapable />

      <!-- 订单备注 -->
      <van-cell-group inset title="订单备注" class="remark-group">
        <van-field
          v-model="remark"
          placeholder="有什么特殊需求？如：少辣、不要葱等"
          maxlength="100"
          show-word-limit
        />
      </van-cell-group>
      <CustomerCouponPanel v-model:phone="customerPhone" v-model:selected-coupon="selectedCoupon" :store-id="storeId" :order-amount="originalPrice" />

      <!-- 价格明细 -->
      <van-cell-group inset title="价格明细" class="price-group">
        <van-cell title="商品金额">
          <span>¥{{ formatPrice(originalPrice) }}</span>
        </van-cell>
        <van-cell v-if="discountBreakdown.promotionDiscount > 0" :title="promotionDisplayName(discountBreakdown.promotion)" :label="promotionRuleText(discountBreakdown.promotion)">
          <span class="discount-price">-¥{{ formatPrice(discountBreakdown.promotionDiscount) }}</span>
        </van-cell>
        <van-cell v-else-if="discountBreakdown.nextPromotion" :title="promotionDisplayName(discountBreakdown.nextPromotion)" :label="`${promotionRuleText(discountBreakdown.nextPromotion)} · 还差 ¥${formatPrice(discountBreakdown.nextGap)}`"><span>未满足</span></van-cell>
        <van-cell v-if="discountBreakdown.couponDiscount > 0" title="优惠券" :label="selectedCoupon?.title || '本店优惠券'">
          <span class="discount-price">-¥{{ formatPrice(discountBreakdown.couponDiscount) }}</span>
        </van-cell>
        <van-cell title="实付金额">
          <span class="final-price">¥{{ formatPrice(finalPrice) }}</span>
        </van-cell>
      </van-cell-group>

      <!-- 底部结算栏 -->
      <van-submit-bar
        :price="finalPrice"
        label="合计"
        button-text="提交订单"
        :loading="submitting"
        :disabled="submitting || cartItems.length === 0 || hasMOQViolation"
        :tip="hasMOQViolation ? minimumOrderIssue : ''"
        @submit="submitOrder"
      />
    </template>

    <!-- 订单提交中 -->
    <van-overlay :show="submitting">
      <div class="submitting-overlay">
        <van-loading type="spinner" size="40px">正在提交订单...</van-loading>
      </div>
    </van-overlay>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast, showDialog } from 'vant'
import { fetchCustomerStore, fetchCustomerStoreProducts, createCustomerStoreOrder, recoverCustomerStoreOrder } from '@/api/modules'
import CustomerCouponPanel from './CustomerCouponPanel.vue'
import { mobileCustomerOrderAccessPath, saveCustomerOrderAccessToken } from '@/utils/customerOrderAccess'
import { clearCustomerOrderAttempt, getOrCreateCustomerOrderAttempt, readCustomerOrderAttempt } from '@/utils/customerOrderAttempt'
import { buildCustomerOrderPayload, customerResponseList, isValidCustomerPhone } from '@/utils/mobileCustomerOrder'
import { describeProductPricing, getMinimumOrderQuantity, getProductUnitPrice } from '@/utils/productPricing'
import { loadCustomerCart, saveCustomerCart } from '@/utils/customerCart'
import { readSavedCustomerPhone } from '@/utils/customerCoupons'
import { DEFAULT_PRODUCT_IMAGE } from '@/utils/defaultProductImage'
import { promotionBreakdown, promotionDisplayName, promotionRuleText } from '@/utils/promotionDiscount'

const route = useRoute()
const router = useRouter()
const storeId = route.params.storeId
const pendingCheckoutAttempt = ref(null)

// 状态
const loading = ref(true)
const loadError = ref(false)
const submitting = ref(false)
const products = ref([])
const cart = ref({})
const remark = ref('')
const customerPhone = ref(readSavedCustomerPhone(window.sessionStorage, storeId))
const selectedCoupon = ref(null)
const promotions = ref([])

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

const totalCount = computed(() => cartItems.value.reduce((sum, item) => sum + item.count, 0))
const originalPrice = computed(() => {
  return cartItems.value.reduce((sum, item) => sum + getProductUnitPrice(item, item.count) * item.count, 0)
})

const isMOQInvalid = (item) => item.count < getMinimumOrderQuantity(item)
const hasMOQViolation = computed(() => cartItems.value.some(isMOQInvalid))
const minimumOrderIssue = computed(() => {
  const invalid = cartItems.value.find(isMOQInvalid)
  if (!invalid) return ''
  const minimum = getMinimumOrderQuantity(invalid)
  return `${invalid.name} 最低起订量为 ${minimum}${invalid.sales_unit || '件'}`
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

function productDescription(product) {
  return [product?.description, describeProductPricing(product)].filter(Boolean).join(' · ')
}

function goShopping() {
  router.push(`/m/store/${storeId}`)
}

function loadCart() {
  cart.value = loadCustomerCart(storeId)
}

function updateCount(item, value) {
  if (value > 0) {
    const minimum = getMinimumOrderQuantity(item)
    if (value < minimum) {
      cart.value[item.id] = minimum
      showToast(`最低起订量为 ${minimum}${item.sales_unit || '件'}`)
    } else {
      cart.value[item.id] = value
    }
  } else {
    delete cart.value[item.id]
  }
  saveCart()
}

function removeItem(item) {
  showDialog({
    title: '确认删除',
    message: `确定要删除 ${item.name} 吗？`,
    showCancelButton: true,
  }).then(() => {
    delete cart.value[item.id]
    saveCart()
  }).catch(() => {})
}

function clearCart() {
  showDialog({
    title: '确认清空',
    message: '确定要清空购物车吗？',
    showCancelButton: true,
  }).then(() => {
    cart.value = {}
    saveCart()
  }).catch(() => {})
}

function saveCart() {
  saveCustomerCart(storeId, cart.value)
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
    localStorage.setItem(`cart_${storeId}`, JSON.stringify({}))
    showSuccessToast('已找回刚才提交的订单')
    router.replace(mobileCustomerOrderAccessPath(orderNo, accessToken))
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
    if (await recoverPendingOrder(true)) return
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
    const res = await createCustomerStoreOrder({
      ...payload,
      request_key: attempt.request_key,
      access_token: attempt.access_token
    })
    const order = res.data.order || res.data
    const orderNo = order.order_no
    const accessToken = res.data.access_token
    if (!orderNo || !accessToken) throw new Error('订单安全凭证未返回，请勿使用订单号单独查询')
    saveCustomerOrderAccessToken(orderNo, accessToken)
    clearCustomerOrderAttempt(attempt)
    pendingCheckoutAttempt.value = null

    // 清除购物车
    cart.value = {}
    saveCart()

    if (res.data.payment_error) {
      showFailToast('订单已创建，但付款入口暂不可用；订单仍未确认收款')
      router.replace({
        path: `/m/order/${encodeURIComponent(orderNo)}`,
        query: { access_token: accessToken, payment_setup_unavailable: '1' }
      })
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

    if (res.data.payment_required === false || ['submitted', 'preparing'].includes(order.status)) {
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
    const [storeRes, productsRes] = await Promise.all([fetchCustomerStore(storeId), fetchCustomerStoreProducts(storeId)])
    promotions.value = storeRes.data?.promotions || []
    products.value = customerResponseList(productsRes)
    loadCart()
  } catch (e) {
    console.error('加载数据失败:', e)
    loadError.value = true
    showToast('加载失败，请重试')
  } finally {
    loading.value = false
  }
}


onMounted(async () => {
  if (await recoverPendingOrder()) return
  loadData()
})
</script>

<style scoped>
.customer-cart {
  min-height: 100vh;
  background: #f6f8fb;
  padding-bottom: calc(84px + env(safe-area-inset-bottom));
}
.cart-summary { display: flex; justify-content: space-between; align-items: baseline; padding: 12px 16px 0; }
.cart-summary strong { font-size: 16px; color: #172033; }
.cart-summary span { font-size: 13px; color: #64748b; font-variant-numeric: tabular-nums; }
.customer-cart :deep(.van-submit-bar) { padding-bottom: env(safe-area-inset-bottom); }
.customer-cart :deep(.van-submit-bar__price) { color: #1d4ed8; font-weight: 700; }
.customer-cart :deep(.van-submit-bar__button) { height: 48px; background: #2563eb; border-color: #2563eb; }

.loading-container {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 50vh;
}

.empty-cart {
  margin-top: 100px;
}

.cart-item {
  margin: 10px 12px 0;
  padding: 10px;
  border: 1px solid #e5eaf2;
  border-radius: 12px;
  background: #fff;
}
.cart-item :deep(.van-card__thumb) { width: 72px; height: 72px; margin-right: 10px; border-radius: 12px; background: #eef2f7; overflow: hidden; }
.cart-item :deep(.van-card__thumb img) { width: 100%; height: 100%; object-fit: cover; border-radius: 12px; }
.cart-item :deep(.van-card__title) { font-size: 15px; font-weight: 600; color: #172033; }
.cart-item :deep(.van-card__desc) { margin-top: 3px; font-size: 12px; line-height: 1.45; color: #64748b; }
.cart-item :deep(.van-card__bottom) { display: flex; align-items: center; justify-content: space-between; margin-top: 6px; }
.cart-item :deep(.van-card__price) { color: #1d4ed8; font-size: 16px; font-weight: 700; font-variant-numeric: tabular-nums; }
.compact-stepper :deep(.van-stepper__minus), .compact-stepper :deep(.van-stepper__plus) { border-radius: 12px; background: #eff6ff; color: #2563eb; }
.compact-stepper :deep(.van-stepper__input) { background: transparent; font-weight: 600; }
.cart-item-foot { display: flex; align-items: center; justify-content: space-between; margin-top: 4px; }
.item-subtotal { font-size: 13px; font-weight: 600; color: #172033; font-variant-numeric: tabular-nums; }

.remark-group,
.coupon-group,
.price-group {
  margin-top: 10px;
  margin-bottom: 10px;
}
.customer-cart :deep(.van-cell-group--inset) { border-radius: 12px; }
.customer-cart :deep(.van-cell) { padding-top: 10px; padding-bottom: 10px; }

/* 右列全是金额与数量，等宽数字对齐。 */
.customer-cart :deep(.van-cell__value) {
  font-variant-numeric: tabular-nums;
}

.discount-price {
  color: #07c160;
}

.final-price {
  color: #1d4ed8;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  font-size: 16px;
}

.submitting-overlay {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  background: rgba(0, 0, 0, 0.5);
}

.remove-item { min-width: 44px; min-height: 44px; padding: 0 6px; border: 0; border-radius: 12px; background: transparent; color: #94a3b8; font-size: 13px; }
.coupon-picker {
  padding: 16px;
}

.coupon-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
  font-weight: 600;
  font-size: 16px;
}
</style>
