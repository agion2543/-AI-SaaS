<template>
  <div class="customer-store">
    <!-- 顶部导航 -->
    <van-nav-bar
      title="点单"
      left-arrow
      fixed
      placeholder
      @click-left="onBack"
    >
      <template #right>
        <van-icon name="search" size="20" @click="showSearch = true" />
      </template>
    </van-nav-bar>

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-container">
      <van-loading type="spinner" size="40px">加载中...</van-loading>
    </div>

    <!-- 错误状态 -->
    <div v-else-if="error" class="error-container">
      <van-empty description="门店加载失败" />
      <van-button type="primary" size="small" @click="loadStoreData">重试</van-button>
    </div>

    <!-- 门店内容 -->
    <template v-else>
      <van-notice-bar v-if="isTableMode" :type="tableSessionState.locked ? 'warning' : 'primary'" :scrollable="false">
        {{ `桌号：${tableSession?.table_label || `${tableNo}号桌`}` }} · {{ tableSessionStatusText }}
      </van-notice-bar>
      <!-- 门店公告 -->
      <van-notice-bar
        v-if="storeInfo.notice"
        :text="storeInfo.notice"
        left-icon="volume-o"
        scrollable
      />

      <!-- 门店门面：店名 + 真实信息（地址/营业时间有才显示）+ 商品数 -->
      <header class="store-hero">
        <div class="store-hero-avatar" aria-hidden="true">
          <img v-if="storeInfo.logo_url" :src="storeInfo.logo_url" alt="" />
          <span v-else>{{ (storeInfo.name || '店').slice(0, 1) }}</span>
        </div>
        <div class="store-hero-main">
          <h1 class="store-hero-name">{{ storeInfo.name || '门店' }}</h1>
          <p v-if="storeInfo.intro" class="store-hero-intro">{{ storeInfo.intro }}</p>
          <p class="store-hero-meta">
            <span v-if="storeInfo.address">{{ storeInfo.address }}</span>
            <span v-if="storeInfo.business_hours">{{ storeInfo.business_hours }}</span>
            <span>共 {{ products.length }} 件商品</span>
          </p>
        </div>
        <SqStatusPill tone="success">点单中</SqStatusPill>
      </header>
      <section v-if="promotions.length" class="promotion-banner">
        <strong>{{ promotionDisplayName(promotionState.promotion || promotionState.nextPromotion || promotions[0]) }}</strong>
        <span>{{ promotionRuleText(promotionState.promotion || promotionState.nextPromotion || promotions[0]) }}<template v-if="promotionState.promotionDiscount > 0"> · 已减 ¥{{ formatPrice(promotionState.promotionDiscount) }}</template><template v-else-if="promotionState.nextGap > 0"> · 还差 ¥{{ formatPrice(promotionState.nextGap) }}</template></span>
      </section>
      <button v-if="storeInfo.coupon_enabled !== false" type="button" class="coupon-entry" @click="showCouponPanel = true">
        <span><strong>本店优惠券</strong><small>用领取手机号查券，结算时抵扣</small></span>
        <span>查券 ›</span>
      </button>

      <!-- 分类 + 商品列表 -->
      <div class="store-content">
        <!-- 左侧分类 -->
        <van-sidebar v-model="activeCategory" class="category-sidebar">
          <van-sidebar-item
            v-for="cat in categories"
            :key="cat.id"
            :title="cat.name"
            :badge="positiveBadgeValue(getCategoryCount(cat.id))"
          />
        </van-sidebar>

        <!-- 右侧商品 -->
        <div class="product-list">
          <div class="product-list-head"><strong>{{ currentCategoryName }}</strong><span>{{ filteredProducts.length }} 件</span></div>
          <div
            v-for="product in filteredProducts"
            :key="product.id"
            class="product-item"
          >
              <van-card
                :price="formatPrice(getProductUnitPrice(product, cart[product.id] || getMinimumOrderQuantity(product)))"
                :title="product.name"
                :desc="productDescription(product)"
                :thumb="product.image_url || product.image || defaultProductImg"
                @click="showProductDetail(product)"
              >
                <template #tags>
                  <van-tag v-if="getProductMinimum(product) > 1" type="warning" plain>{{ getProductMinimum(product) }} 起订</van-tag>
                  <van-tag v-if="getProductPriceTiers(product).length" type="primary" plain>阶梯价</van-tag>
                </template>
                <template #num>
                  <van-stepper
                    v-model="cart[product.id]"
                    class="qty-stepper"
                    button-size="44px"
                    input-width="36px"
                    :min="0"
                    :default-value="0"
                    @change="(val) => updateCart(product, val)"
                    @click.stop
                  />
                </template>
              </van-card>
            </div>

          <van-empty
            v-if="filteredProducts.length === 0"
            :description="searchKeyword ? '未找到商品' : '暂无商品'"
          />
        </div>
      </div>

      <footer class="customer-footer">
        <p class="customer-legal-line">商品、价格与售后由门店负责，平台仅提供点餐工具。</p>
        <nav class="customer-footer-links">
          <router-link to="/m/legal/privacy">隐私政策</router-link>
          <router-link to="/m/legal/customer-notice">顾客服务告知</router-link>
        </nav>
        <CustomerPrivacyPanel :store-id="storeId" />
        <InfringementComplaintPanel :store-id="storeId" />
      </footer>

      <!-- 底部购物车栏 -->
      <van-submit-bar
        v-if="totalCount > 0"
        :price="totalPrice"
        label="合计"
        button-text="去结算"
        :disabled="tableSessionState.locked"
        suffix-label=""
        @submit="goToCart"
      >
        <van-badge
          :content="totalCount"
          :max="99"
          class="cart-badge"
        >
          <van-icon name="shopping-cart-o" size="24" @click="showCartPopup = true" />
        </van-badge>
      </van-submit-bar>

      <!-- Empty cart: plain div, NOT van-submit-bar (it renders an empty red button without button-text) -->
      <div v-else class="empty-cart-bar">
        <van-icon name="shopping-cart-o" size="20" class="empty-cart-icon" />
        <span class="empty-cart-text">购物车是空的</span>
      </div>
    </template>

    <van-popup v-model:show="showCouponPanel" position="bottom" round>
      <div class="coupon-popup">
        <div class="coupon-popup-head"><strong>本店优惠券</strong><van-icon name="cross" @click="showCouponPanel = false" /></div>
        <CustomerCouponPanel v-model:phone="couponPhone" v-model:selected-coupon="couponSelection" :store-id="storeId" :order-amount="totalPrice" />
        <p class="coupon-popup-tip">查到可用券后，结算页会自动带入手机号并优先选用可用券；不填手机号也能直接下单。</p>
      </div>
    </van-popup>

    <!-- 搜索弹窗 -->
    <van-popup v-model:show="showSearch" position="top" style="height: 100%; padding-top: 48px; background: var(--sq-page-bg);">
      <div class="search-container">
        <div class="search-header">
          <span>搜索商品</span>
          <van-icon name="cross" size="20" @click="showSearch = false" />
        </div>
        <van-search
          v-model="searchKeyword"
          placeholder="搜索商品名称"
          show-action
          autofocus
          @search="onSearch"
        >
          <template #action>
            <div @click="onSearch">搜索</div>
          </template>
        </van-search>

        <div v-if="searchResults.length > 0" class="search-results">
          <van-cell
            v-for="p in searchResults"
            :key="p.id"
            :title="p.name"
            :label="`${formatPrice(getProductUnitPrice(p, getMinimumOrderQuantity(p)))}${describeProductPricing(p) ? ` · ${describeProductPricing(p)}` : ''}`"
            :thumb="p.image_url || p.image || defaultProductImg"
            is-link
            @click="showProductDetail(p)"
          />
        </div>
        <van-empty v-else-if="searchKeyword && searched" description="未找到相关商品">
          <van-button size="small" type="primary" plain @click="clearSearch">清除搜索</van-button>
        </van-empty>
      </div>
    </van-popup>

    <!-- 商品详情弹窗 -->
    <van-popup v-model:show="showProductPopup" position="bottom" round style="max-height: 70%;">
      <div v-if="currentProduct" class="product-detail">
        <van-image
          :src="currentProduct.image_url || currentProduct.image || defaultProductImg"
          width="100%"
          height="200"
          fit="cover"
        />
        <div class="product-info">
          <h3>{{ currentProduct.name }}</h3>
          <p class="product-desc">{{ currentProduct.description || '暂无描述' }}</p>
          <div class="product-meta">
            <span class="product-price">¥{{ formatPrice(getProductUnitPrice(currentProduct, addCount)) }}</span>
          </div>
          <p v-if="describeProductPricing(currentProduct)" class="product-pricing">{{ describeProductPricing(currentProduct) }}</p>
        </div>
        <div class="product-actions">
          <van-stepper v-model="addCount" :min="getMinimumOrderQuantity(currentProduct)" />
          <van-button
            type="primary"
            size="small"
            @click="addToCartFromDetail"
          >
            加入购物车
          </van-button>
        </div>
      </div>
    </van-popup>

    <!-- 购物车详情弹窗 -->
    <van-popup v-model:show="showCartPopup" position="bottom" round style="max-height: 60%;">
      <div class="cart-popup">
        <div class="cart-header">
          <span>购物车</span>
          <van-button size="small" text="清空" type="danger" @click="clearCart">清空</van-button>
        </div>
        <van-card
          v-for="item in cartItems"
          :key="item.id"
          :price="formatPrice(getProductUnitPrice(item, item.count))"
          :title="item.name"
          :desc="productDescription(item)"
          :thumb="item.image_url || item.image || defaultProductImg"
          :num="cart[item.id]"
        >
          <template #footer>
            <div class="cart-popup-foot">
              <van-stepper :model-value="cart[item.id]" button-size="44px" input-width="36px" :min="0" @change="(val) => updateCart(item, val)" />
              <van-button size="mini" @click="removeFromCart(item)">删除</van-button>
            </div>
          </template>
        </van-card>
        <van-empty v-if="cartItems.length === 0" description="购物车是空的" />
      </div>
    </van-popup>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast, showSuccessToast } from 'vant'
import { fetchCustomerStore, fetchCustomerStoreProducts, joinCustomerTableSession, fetchCustomerTableSession, updateCustomerTableCartItem, clearCustomerTableCart } from '@/api/modules'
import { customerProductCategories, customerProductCategoryName, customerResponseList, customerSelectedCategoryCount } from '@/utils/mobileCustomerOrder'
import { describeProductPricing, getMinimumOrderQuantity, getProductPriceTiers, getProductUnitPrice } from '@/utils/productPricing'
import { loadCustomerCart, saveCustomerCart } from '@/utils/customerCart'
import { DEFAULT_PRODUCT_IMAGE } from '@/utils/defaultProductImage'
import { rememberTableAccess, tableSessionCustomerState } from '@/utils/tableCustomer'
import { positiveBadgeValue } from '@/utils/visibleDisplay'
import CustomerCouponPanel from './CustomerCouponPanel.vue'
import SqStatusPill from '@/components/mobile/SqStatusPill.vue'
import CustomerPrivacyPanel from '@/components/CustomerPrivacyPanel.vue'
import InfringementComplaintPanel from '@/components/InfringementComplaintPanel.vue'
import { readSavedCustomerPhone } from '@/utils/customerCoupons'
import { promotionBreakdown, promotionDisplayName, promotionRuleText } from '@/utils/promotionDiscount'

const route = useRoute()
const router = useRouter()
const storeId = computed(() => route.params.storeId)
const tableNo = computed(() => Number(route.query.table_no || 0))
const tableCode = computed(() => String(route.query.table_code || ''))
const isTableMode = computed(() => Number.isInteger(tableNo.value) && tableNo.value > 0 && /^[a-zA-Z0-9_-]{32,64}$/.test(tableCode.value))
const tableSession = ref(null)
const tableSessionState = computed(() => tableSessionCustomerState(tableSession.value))
const tableSessionStatusText = computed(() => tableSessionState.value.statusText)
let tablePollTimer = null
let cartWriteChain = Promise.resolve()
let storeRequestSeq = 0

// 状态
const loading = ref(true)
const error = ref(false)
const storeInfo = ref({})
const products = ref([])
const categories = ref([])
const activeCategory = ref(0)
const cart = ref({})
const showSearch = ref(false)
const searchKeyword = ref('')
const searchResults = ref([])
const searched = ref(false)
const showProductPopup = ref(false)
const currentProduct = ref(null)
const addCount = ref(1)
const showCartPopup = ref(false)
const showCouponPanel = ref(false)
const couponPhone = ref(readSavedCustomerPhone(window.sessionStorage, storeId.value))
const couponSelection = ref(null)
const promotions = ref([])

const defaultProductImg = DEFAULT_PRODUCT_IMAGE

// 计算属性
const filteredProducts = computed(() => {
  if (searchKeyword.value) {
    return products.value
  }
  const catId = categories.value[activeCategory.value]?.id
  if (!catId || catId === 'all') return products.value
  return products.value.filter(p => customerProductCategoryName(p) === catId)
})

const totalCount = computed(() => {
  return Object.entries(cart.value)
    .reduce((sum, [_, count]) => sum + (count || 0), 0)
})

const totalPrice = computed(() => {
  return products.value.reduce((sum, p) => {
    const count = cart.value[p.id] || 0
    return sum + count * getProductUnitPrice(p, count || getMinimumOrderQuantity(p))
  }, 0)
})

const currentCategoryName = computed(() => categories.value[activeCategory.value]?.name || '全部商品')
const promotionState = computed(() => promotionBreakdown(promotions.value, totalPrice.value, couponSelection.value?.value || 0))
const cartItems = computed(() => {
  return products.value
    .filter(p => cart.value[p.id] > 0)
    .map(p => ({ ...p, count: cart.value[p.id] }))
})

// 方法
function formatPrice(price) {
  return (Number(price || 0) / 100).toFixed(2)
}


function getProductMinimum(product) {
  return getMinimumOrderQuantity(product)
}

function productDescription(product) {
  return [product?.description, describeProductPricing(product)].filter(Boolean).join(' · ')
}

function getCategoryCount(catId) {
  return customerSelectedCategoryCount(products.value, cart.value, catId)
}

function onBack() {
  if (window.history.length > 1) {
    router.back()
  } else {
    router.push('/')
  }
}

function showProductDetail(product) {
  currentProduct.value = product
  addCount.value = getMinimumOrderQuantity(product)
  showProductPopup.value = true
}

function addToCartFromDetail() {
  const product = currentProduct.value
  const newCount = (cart.value[product.id] || 0) + addCount.value
  showProductPopup.value = false
  updateCart(product, newCount)
}

function applyTableSnapshot(snapshot) {
  if (!snapshot) return
  tableSession.value = snapshot
  const next = {}
  for (const item of snapshot.items || []) next[item.product_id] = item.quantity
  cart.value = next
}
async function syncTableSession() {
  if (!isTableMode.value || !tableSession.value?.id) return
  try {
    const res = await fetchCustomerTableSession(tableSession.value.id, tableCode.value)
    applyTableSnapshot(res.data?.session)
  } catch (e) { if (e.response?.status === 409) tableSession.value = { ...tableSession.value, locked: true } }
}
function updateCart(product, value) {
  if (value > 0) {
    const minimum = getMinimumOrderQuantity(product)
    if (value < minimum) {
      cart.value[product.id] = minimum
      showToast(`最低起订量为 ${minimum}${product.sales_unit || '件'}`)
    } else cart.value[product.id] = value
  } else delete cart.value[product.id]
  if (isTableMode.value && tableSession.value) {
    if (tableSessionState.value.locked) { showToast(tableSessionStatusText.value); syncTableSession(); return }
    const quantity = cart.value[product.id] || 0
    cartWriteChain = cartWriteChain.then(async () => {
      const res = await updateCustomerTableCartItem(tableSession.value.id, tableCode.value, { product_id: product.id, action: 'set', quantity })
      applyTableSnapshot(res.data?.session)
    }).catch((e) => { showToast(e.response?.data?.message || '共享购物车更新失败'); syncTableSession() })
  } else saveCart()
}
function removeFromCart(product) {
  if (isTableMode.value) { updateCart(product, 0); return }
  delete cart.value[product.id]
  saveCart()
}
async function clearCart() {
  if (isTableMode.value && tableSession.value) {
    if (tableSessionState.value.locked) { showToast(tableSessionStatusText.value); return }
    try { const res = await clearCustomerTableCart(tableSession.value.id, tableCode.value); applyTableSnapshot(res.data?.session) }
    catch (e) { showToast(e.response?.data?.message || '清空共享购物车失败') }
  } else { cart.value = {}; saveCart() }
  showCartPopup.value = false
}

function saveCart() {
  saveCustomerCart(storeId.value, cart.value)
}

function loadCart() {
  cart.value = loadCustomerCart(storeId.value)
}

function goToCart() {
  // 保存购物车到本地
  if (tableSessionState.value.locked) { showToast(tableSessionStatusText.value); return }
  if (!isTableMode.value) saveCart()
  router.push({ path: '/m/order/confirm', query: { storeId: storeId.value, ...(isTableMode.value ? { table_no: tableNo.value, table_code: tableCode.value, session_id: tableSession.value?.id } : {}) } })
}

function onSearch() {
  if (!searchKeyword.value.trim()) {
    searchResults.value = []
    return
  }
  searchResults.value = products.value.filter(p =>
    p.name.includes(searchKeyword.value)
  )
  searched.value = true
}

function clearSearch() {
  searchKeyword.value = ''
  searchResults.value = []
  searched.value = false
}

// 加载数据
async function loadStoreData() {
  const requestSeq = ++storeRequestSeq
  const requestedStoreId = storeId.value
  if (tablePollTimer) { window.clearInterval(tablePollTimer); tablePollTimer = null }
  loading.value = true
  error.value = false
  storeInfo.value = {}
  products.value = []
  categories.value = []
  activeCategory.value = 0
  cart.value = {}
  tableSession.value = null
  currentProduct.value = null
  showProductPopup.value = false
  showCartPopup.value = false
  clearSearch()
  try {
    const [storeRes, productsRes] = await Promise.all([
      fetchCustomerStore(requestedStoreId),
      fetchCustomerStoreProducts(requestedStoreId)
    ])
    if (requestSeq !== storeRequestSeq || requestedStoreId !== storeId.value) return

    storeInfo.value = storeRes.data?.store || storeRes.data || {}
    promotions.value = storeRes.data?.promotions || []

    // 处理商品数据，添加分类信息
    const prods = customerResponseList(productsRes)
    products.value = prods.map(p => ({ ...p, count: 0 }))

    categories.value = customerProductCategories(prods)

    if (isTableMode.value) {
      rememberTableAccess(window.sessionStorage, { storeId: storeId.value, tableNo: tableNo.value, tableCode: tableCode.value })
      const joined = await joinCustomerTableSession({ store_id: Number(storeId.value), table_no: tableNo.value, table_code: tableCode.value })
      applyTableSnapshot(joined.data?.session)
      tablePollTimer = window.setInterval(syncTableSession, 3000)
    } else loadCart()
  } catch (e) {
    if (requestSeq !== storeRequestSeq) return
    console.error('加载门店数据失败:', e)
    error.value = true
    showToast('加载失败，请重试')
  } finally {
    if (requestSeq === storeRequestSeq) loading.value = false
  }
}

watch([storeId, tableNo, tableCode], (next, prev) => {
  if (JSON.stringify(next) === JSON.stringify(prev)) return
  loadStoreData()
})

onMounted(() => { loadStoreData() })
onUnmounted(() => { if (tablePollTimer) window.clearInterval(tablePollTimer) })
</script>

<style scoped>
.customer-store {
  min-height: 100dvh;
  background: var(--sq-page-bg);
  padding-bottom: calc(64px + env(safe-area-inset-bottom));
}

.loading-container,
.error-container {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 50vh;
  gap: 16px;
}

.promotion-banner{display:flex;justify-content:space-between;align-items:center;gap: 12px;margin: 8px 12px 0;padding: 8px 12px;border-radius: 12px;background:var(--sq-warning-bg);color:var(--sq-warning-strong);font-size: 13px}.promotion-banner span{text-align:right}
/* 大厂对照：浅底白卡门面，深蓝只做文字与主操作点缀 */
.store-hero {
  display: flex; align-items: flex-start; gap: 12px;
  margin: 12px 12px 0; padding: 16px;
  border-radius: var(--sq-radius-card-lg);
  background: var(--sq-card-bg); color: var(--sq-navy);
  border: 1px solid var(--sq-border-soft);
  box-shadow: var(--sq-shadow-card);
}
.store-hero-avatar { flex: none; width: 52px; height: 52px; border-radius: var(--sq-radius-card); overflow: hidden; display: flex; align-items: center; justify-content: center; background: var(--sq-soft-blue-bg); color: var(--sq-primary-dark); font-size: 24px; font-weight: var(--sq-weight-bold); }
.store-hero-avatar img { width: 100%; height: 100%; object-fit: cover; }
.store-hero-main { flex: 1; min-width: 0; }
.store-hero-name { margin: 0; font-size: var(--sq-text-page-title); font-weight: var(--sq-weight-bold); line-height: 1.25; overflow-wrap: anywhere; }
.store-hero-intro { margin: 4px 0 0; font-size: var(--sq-text-md); line-height: 1.5; color: var(--sq-text-secondary); }
.store-hero-meta { display: flex; flex-wrap: wrap; margin: 8px 0 0; color: var(--sq-text-weak); font-size: var(--sq-text-sm); line-height: 1.5; }
.store-hero-meta span + span::before { content: '·'; margin: 0 8px; opacity: .7; }
.store-hero .sq-pill { flex: none; margin-top: 4px; }
.cart-popup-foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; }

.store-content {
  display: flex;
  margin-top: 8px;
  align-items: flex-start;
}

.category-sidebar {
  width: 74px;
  background: transparent;
  flex-shrink: 0;
  position: sticky;
  top: 46px;
}
.category-sidebar :deep(.van-sidebar-item) { padding: 12px 12px; font-size: 14px; color: var(--sq-text-secondary); background: transparent; }
.category-sidebar :deep(.van-sidebar-item--select) { color: var(--sq-primary-dark); font-weight: 700; background: var(--sq-card-bg); border-radius: 0 var(--sq-radius-control) var(--sq-radius-control) 0; }
.category-sidebar :deep(.van-sidebar-item--select::before) { background: var(--sq-primary); }

.product-list {
  flex: 1;
  min-width: 0;
  padding: 0 12px 12px 4px;
}
.product-list-head { display: flex; align-items: baseline; gap: 8px; padding: 4px 4px 8px; }
.product-list-head strong { font-size: 15px; color: var(--sq-text); }
.product-list-head span { font-size: 12px; color: var(--sq-text-weak); }

.product-item {
  margin-bottom: 8px;
}

.van-card {
  border: 1px solid var(--sq-border-soft);
  border-radius: var(--sq-radius-card);
  box-shadow: var(--sq-shadow-card);
  background: var(--sq-card-bg);
  padding: 12px;
}
.product-list :deep(.van-card__header) { align-items: stretch; }
.product-list :deep(.van-card__thumb) { width: 84px; height: 84px; margin-right: 12px; border-radius: var(--sq-radius-control); background: var(--sq-border-soft); overflow: hidden; }
.product-list :deep(.van-card__thumb img) { width: 100%; height: 100%; object-fit: cover; border-radius: var(--sq-radius-control); }
.product-list :deep(.van-card__title) { font-size: 15px; font-weight: 600; line-height: 1.35; color: var(--sq-text); }
.product-list :deep(.van-card__desc) { margin-top: 4px; font-size: 12px; line-height: 1.45; color: var(--sq-text-secondary); }
.product-list :deep(.van-card__bottom) { display: flex; align-items: center; justify-content: space-between; margin-top: 8px; }
.product-list :deep(.van-card__price) { color: var(--sq-price); font-size: 17px; font-weight: 700; font-variant-numeric: tabular-nums; }
.qty-stepper { flex:none; white-space:nowrap; }
.qty-stepper :deep(.van-stepper__minus), .qty-stepper :deep(.van-stepper__plus) { width:44px; height:44px; }
.qty-stepper :deep(.van-stepper__input) { height:44px; }
@media (max-width: 400px) {
  .product-list :deep(.van-card__bottom) { flex-wrap:wrap; row-gap: 8px; }
  .product-list :deep(.van-card__price) { flex:1 1 100%; }
  .qty-stepper { margin-left: auto; }
  .product-list :deep(.van-card__thumb) { width:64px; height:64px; }
}
.qty-stepper :deep(.van-stepper__minus), .qty-stepper :deep(.van-stepper__plus) { border-radius: var(--sq-radius-control); background: var(--sq-soft-blue-bg); color: var(--sq-primary); }
.qty-stepper :deep(.van-stepper__input) { background: transparent; font-weight: 600; }
.customer-store :deep(.van-submit-bar) { padding-bottom: env(safe-area-inset-bottom); }
.customer-store :deep(.van-submit-bar__price) { color: var(--sq-price); font-weight: 700; }
.customer-store :deep(.van-submit-bar__button) { height: 48px; background: var(--sq-primary); border-color: var(--sq-primary); }

.cart-badge {
  margin-right: 12px;
}

.empty-cart-bar {
  position: fixed;
  bottom: 0;
  left: 0;
  right: 0;
  min-height: 52px;
  padding-bottom: env(safe-area-inset-bottom);
  background: var(--sq-card-bg);
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border-top: 1px solid var(--sq-border);
  z-index: 100;
}

.empty-cart-icon {
  color: var(--sq-text-weak);
}

.empty-cart-text {
  color: var(--sq-text-weak);
  font-size: 14px;
}

.search-container {
  padding: 16px;
}

.search-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 4px 12px;
  color: var(--sq-text);
  font-size: 17px;
  font-weight: 600;
}

.search-header :deep(.van-icon) {
  color: var(--sq-text-weak);
}

.search-results {
  margin-top: 16px;
}

.product-detail {
  padding-bottom: 16px;
}

.product-info {
  padding: 16px;
}

.product-info h3 {
  margin: 0 0 8px;
  font-size: 20px;
  font-weight: 600;
}

.product-desc {
  color: var(--sq-text-secondary);
  font-size: 14px;
  margin-bottom: 12px;
}

.product-meta {
  display: flex;
  align-items: center;
  gap: 12px;
}

.product-price {
  font-size: 20px;
  color: var(--sq-price);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}


.product-pricing {
  margin: 8px 0 0;
  color: var(--sq-warning-strong);
  font-size: 12px;
  line-height: 1.5;
}

.product-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px;
  border-top: 1px solid var(--sq-border);
}

.cart-popup {
  padding: 16px;
}

.cart-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
  font-weight: 600;
}
.coupon-entry { display:flex; align-items:center; justify-content:space-between; gap: 12px; width:calc(100% - 24px); min-height:44px; margin: 8px 12px 0; padding: 8px 12px; border:1px solid var(--sq-soft-blue-border); border-radius: 12px; background:var(--sq-soft-blue-bg); color:var(--sq-primary); text-align:left; box-sizing:border-box; }
.coupon-entry strong,.coupon-entry small { display:block; }
.coupon-entry strong { font-size: 14px; color:var(--sq-text); }
.coupon-entry small { margin-top: 4px; font-size: 12px; color:var(--sq-text-secondary); }
.coupon-popup { padding: 16px 0 20px; background:var(--sq-page-bg); }
.coupon-popup-head { display:flex; justify-content:space-between; padding: 0 16px; font-size: 17px; }
.coupon-popup-tip { margin: 0 16px; font-size: 12px; line-height:1.55; color:var(--sq-text-weak); }
.customer-footer{padding: 12px 16px 80px;text-align:center}
.customer-legal-line{margin: 0;color:var(--sq-text-weak);font-size: 12px;line-height:1.6}
.customer-footer-links{display:flex;justify-content:center;gap: 16px;margin: 4px 0 2px}
.customer-footer-links a{color:var(--sq-text-weak);font-size: 12px;text-decoration:none}
</style>
