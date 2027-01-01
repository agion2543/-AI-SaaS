<template>
  <main class="counter-page">
    <SqTopBar title="代客点单" />
    <p class="page-note">顾客不扫码时，由门店代为下单并记录销售</p>

    <div v-if="loading" class="state">正在读取门店与菜品…</div>
    <div v-else-if="loadError" class="state error" role="alert">
      <span>{{ loadError }}</span><button type="button" @click="load">重试</button>
    </div>

    <template v-else-if="!createdOrder">
      <section class="card">
        <h2>门店与桌台</h2>
        <SqStorePicker class="counter-store-picker" :stores="stores" :model-value="storeId" @change="onStorePick" />
        <div class="chips" role="group" aria-label="桌台">
          <button type="button" :class="{ active: tableNo === 0 }" @click="tableNo = 0">外带</button>
          <button v-for="t in tables" :key="t.table_no" type="button" :class="{ active: tableNo === t.table_no }" @click="tableNo = t.table_no">{{ t.label }}</button>
        </div>
        <p v-if="!tables.length" class="note">尚未配置桌台，可先按外带下单。</p>
      </section>

      <section class="card">
        <h2>选择菜品</h2>
        <van-search
          v-if="products.length"
          v-model="keyword"
          class="counter-search"
          shape="round"
          placeholder="搜索菜名或分类"
          aria-label="搜索菜品"
          @clear="keyword = ''"
        />
        <p v-if="!products.length" class="note">门店暂无上架菜品。</p>
        <div v-else-if="!grouped.length" class="note search-empty">
          <span>没有找到“{{ keyword.trim() }}”相关菜品</span>
          <button type="button" @click="keyword = ''">清除搜索</button>
        </div>
        <div v-for="group in grouped" :key="group.category" class="group">
          <h3>{{ group.category }}</h3>
          <div v-for="p in group.items" :key="p.id" class="product">
            <img v-if="p.image_url" :src="p.image_url" alt="" />
            <div v-else class="thumb" aria-hidden="true">🍽</div>
            <div class="product-info">
              <strong>{{ p.name }}</strong>
              <span>{{ formatCents(p.price) }}</span>
            </div>
            <SqStepper :model-value="qty(p.id)" @change="changeQty(p.id, $event)" />
          </div>
        </div>
      </section>

      <footer class="bar">
        <div><small>已选 {{ totalQty }} 件 · 系统记录金额</small><strong>{{ formatCents(totalCents) }}</strong></div>
        <button type="button" :disabled="!totalQty || submitting" @click="submit">{{ submitting ? '生成中…' : '生成订单' }}</button>
      </footer>
      <p v-if="submitError" class="state error" role="alert">{{ submitError }}</p>
    </template>

    <section v-else class="card pay-card">
      <h2>请顾客扫码付款</h2>
      <p class="note">{{ createdOrder.table_label || '外带' }} · 订单 {{ createdOrder.order_no }}</p>
      <p class="amount">{{ formatCents(createdOrder.total_amount) }}</p>
      <!-- 收款码展示位：当前静态商家收款码，后期动态收款码在此渲染 -->
      <div class="qr-slot">
        <img v-if="qrCode" :src="qrCode" alt="商家收款码" />
        <p v-else class="note">未配置收款码，请联系老板在收款配置中添加。</p>
      </div>
      <p v-if="paymentConfig.account_name" class="note">收款方：{{ paymentConfig.account_name }}{{ paymentConfig.account_type === 'personal' ? '（个人收款码）' : '' }}</p>
      <p class="note">顾客付款后请核对到账，再确认收款；系统记录不代表渠道已到账。</p>
      <p v-if="confirmError" class="state error" role="alert">{{ confirmError }}</p>
      <button v-if="!done" type="button" class="primary" :disabled="confirming" @click="confirmAndComplete">
        {{ confirming ? '处理中…' : '已核对到账，确认收款并完成' }}
      </button>
      <template v-else>
        <p class="done">✓ 已确认收款，订单完成</p>
        <button type="button" class="primary" @click="reset">再来一单</button>
        <button type="button" class="ghost" @click="router.push('/m/merchant/orders')">查看订单</button>
      </template>
    </section>
  </main>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import SqStepper from '@/components/mobile/SqStepper.vue'
import SqTopBar from '@/components/mobile/SqTopBar.vue'
import SqStorePicker from '@/components/mobile/SqStorePicker.vue'
import { filterCounterProducts } from '@/utils/counterOrderSearch'
import { useRouter } from 'vue-router'
import {
  acceptMerchantOrder, completeMerchantOrder, confirmMerchantOrderPayment,
  createMerchantCounterOrder, fetchCounterOrderOptions, fetchMerchantStores
} from '@/api/modules'
import { formatCents } from '@/utils/productPricing'

const router = useRouter()
const loading = ref(true)
const loadError = ref('')
const stores = ref([])
const storeId = ref(0)
const products = ref([])
const tables = ref([])
const paymentConfig = ref({})
const tableNo = ref(0)
const keyword = ref('')
const quantities = reactive({})
const submitting = ref(false)
const submitError = ref('')
const createdOrder = ref(null)
const confirming = ref(false)
const confirmError = ref('')
const done = ref(false)
let paymentConfirmed = false

const grouped = computed(() => {
  const map = new Map()
  for (const p of filterCounterProducts(products.value, keyword.value)) {
    const category = p.category || '默认分类'
    if (!map.has(category)) map.set(category, [])
    map.get(category).push(p)
  }
  return [...map.entries()].map(([category, items]) => ({ category, items }))
})
const qty = (id) => quantities[id] || 0
const totalQty = computed(() => Object.values(quantities).reduce((a, b) => a + b, 0))
const totalCents = computed(() => products.value.reduce((sum, p) => sum + Number(p.price || 0) * qty(p.id), 0))
const qrCode = computed(() => paymentConfig.value.wechat_qr_code || paymentConfig.value.alipay_qr_code || '')

function changeQty(id, delta) {
  quantities[id] = Math.max(0, qty(id) + delta)
}

function onStorePick(id) {
  if (id === storeId.value) return
  storeId.value = id
  keyword.value = ''
  loadOptions()
}

async function loadOptions() {
  const res = await fetchCounterOrderOptions(storeId.value)
  products.value = res.data?.products || []
  tables.value = res.data?.tables || []
  paymentConfig.value = res.data?.payment_config || {}
  tableNo.value = 0
  for (const key of Object.keys(quantities)) delete quantities[key]
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const res = await fetchMerchantStores({ page: 1, page_size: 100 })
    stores.value = (res.data?.list || []).filter(s => s.status !== 'disabled')
    if (!stores.value.length) throw new Error('暂无可用门店')
    storeId.value = stores.value[0].id
    await loadOptions()
  } catch (e) {
    loadError.value = e?.response?.data?.message || e?.message || '加载失败，请重试'
  } finally {
    loading.value = false
  }
}

async function submit() {
  submitting.value = true
  submitError.value = ''
  try {
    const items = Object.entries(quantities)
      .filter(([, q]) => q > 0)
      .map(([product_id, quantity]) => ({ product_id: Number(product_id), quantity }))
    const res = await createMerchantCounterOrder({ store_id: storeId.value, table_no: tableNo.value, items })
    createdOrder.value = res.data?.order
    paymentConfig.value = res.data?.payment_config || paymentConfig.value
    paymentConfirmed = false
    done.value = false
  } catch (e) {
    submitError.value = e?.response?.data?.message || '生成订单失败，请重试'
  } finally {
    submitting.value = false
  }
}

async function confirmAndComplete() {
  confirming.value = true
  confirmError.value = ''
  try {
    if (!paymentConfirmed) {
      await confirmMerchantOrderPayment(createdOrder.value.id)
      paymentConfirmed = true
    }
    await acceptMerchantOrder(createdOrder.value.id)
    await completeMerchantOrder(createdOrder.value.id)
    done.value = true
  } catch (e) {
    confirmError.value = paymentConfirmed
      ? '已确认收款，订单尚未完成，请到订单页继续处理。'
      : (e?.response?.data?.message || '确认收款失败，请核对后重试')
  } finally {
    confirming.value = false
  }
}

function reset() {
  createdOrder.value = null
  confirmError.value = ''
  loadOptions()
}

onMounted(load)
</script>

<style scoped>
.counter-page { padding: 0 0 112px; background: var(--sq-page-bg); min-height: calc(100vh - 50px); box-sizing: border-box; font-family: var(--sq-font-family); color: var(--sq-text); }
.page-note { margin: var(--sq-space-3) var(--sq-page-padding) var(--sq-space-3); color: var(--sq-text-secondary); font-size: var(--sq-font-secondary); line-height: var(--sq-leading-secondary); }
.card { background: var(--sq-card-bg); border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); padding: var(--sq-card-padding); margin: 0 var(--sq-page-padding) var(--sq-card-gap); box-shadow: var(--sq-shadow-card); }
.card h2 { margin: 0 0 var(--sq-space-3); font-size: var(--sq-font-section); line-height: var(--sq-leading-section); font-weight: var(--sq-weight-medium); color: var(--sq-navy); }
.card h3 { margin: var(--sq-space-4) 0 var(--sq-space-2); font-size: var(--sq-font-secondary); line-height: var(--sq-leading-secondary); font-weight: var(--sq-weight-medium); color: var(--sq-text-secondary); }
.counter-store-picker { padding-left: 0; padding-right: 0; margin-bottom: var(--sq-space-2); }
.chips { display: flex; flex-wrap: wrap; gap: var(--sq-element-gap); }
.chips button { min-height: var(--sq-touch-min); padding: 0 var(--sq-space-4); border-radius: var(--sq-radius-pill); border: 1px solid var(--sq-border); background: var(--sq-card-bg); color: var(--sq-text); font-size: var(--sq-font-secondary); }
.chips button.active { background: var(--sq-navy); border-color: var(--sq-navy); color: #fff; font-weight: var(--sq-weight-medium); }
.counter-search { margin: 0 calc(-1 * var(--sq-space-3)) var(--sq-space-2); padding: 0; background: transparent; }
.note { color: var(--sq-text-secondary); font-size: var(--sq-font-secondary); line-height: var(--sq-leading-secondary); }
.search-empty { display: flex; align-items: center; justify-content: space-between; gap: var(--sq-space-3); padding: var(--sq-space-3) 0; }
.search-empty button { flex: none; min-height: var(--sq-touch-min); padding: 0 var(--sq-space-3); border: 0; background: none; color: var(--sq-primary-dark); font-size: var(--sq-font-secondary); font-weight: var(--sq-weight-medium); }
.product { display: flex; align-items: center; gap: var(--sq-space-3); min-height: var(--sq-row-min-height); padding: var(--sq-space-2) 0; border-top: 1px solid var(--sq-border-soft); }
.product img, .thumb { width: 52px; height: 52px; border-radius: var(--sq-radius-control); object-fit: cover; background: var(--sq-page-bg); display: grid; place-items: center; font-size: 24px; }
.product-info { flex: 1; min-width: 0; display: grid; gap: 4px; }
.product-info strong { font-size: var(--sq-font-body); line-height: var(--sq-leading-body); font-weight: var(--sq-weight-medium); }
.product-info span { color: var(--sq-price); font-size: var(--sq-font-secondary); font-weight: var(--sq-weight-medium); font-variant-numeric: tabular-nums; }
.bar { position: fixed; left: var(--sq-page-padding); right: var(--sq-page-padding); bottom: calc(64px + env(safe-area-inset-bottom, 0px)); z-index: 20; display: flex; align-items: center; justify-content: space-between; gap: var(--sq-space-3); background: var(--sq-navy); color: #fff; border-radius: var(--sq-radius-card); padding: var(--sq-space-3) var(--sq-card-padding); box-shadow: var(--sq-shadow-raised); }
.bar small { display: block; opacity: .85; font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); }
.bar strong { font-size: var(--sq-font-title); line-height: var(--sq-leading-title); font-weight: var(--sq-weight-medium); font-variant-numeric: tabular-nums; }
.bar button, .primary { border: 0; border-radius: var(--sq-radius-control); background: var(--sq-primary); color: #fff; min-height: var(--sq-button-height); padding: 0 var(--sq-space-5); font-size: var(--sq-font-body); font-weight: var(--sq-weight-medium); }
.bar button:disabled { opacity: .45; }
.pay-card { text-align: center; margin-top: var(--sq-space-3); }
.amount { font-size: 24px; line-height: 40px; font-weight: var(--sq-weight-medium); color: var(--sq-navy); margin: var(--sq-space-2) 0; font-variant-numeric: tabular-nums; }
.qr-slot img { width: 220px; height: 220px; object-fit: contain; }
.primary { width: 100%; margin-top: var(--sq-space-3); }
.ghost { width: 100%; margin-top: var(--sq-space-2); min-height: var(--sq-button-height); border-radius: var(--sq-radius-control); border: 1px solid var(--sq-border); background: var(--sq-card-bg); color: var(--sq-text); font-size: var(--sq-font-body); }
.done { color: var(--sq-success); font-weight: var(--sq-weight-medium); }
.state { padding: var(--sq-space-4); margin: 0 var(--sq-page-padding); color: var(--sq-text-secondary); font-size: var(--sq-font-secondary); }
.state.error { color: var(--sq-danger-strong); }
.state button { min-height: var(--sq-touch-min); margin-left: var(--sq-space-2); padding: 0 var(--sq-space-3); border: 0; background: none; color: var(--sq-primary-dark); font-weight: var(--sq-weight-medium); }
</style>
