<template>
  <main class="counter-page">
    <header class="counter-head">
      <button type="button" class="back" @click="router.back()">‹ 返回</button>
      <h1>代客点单</h1>
      <p>顾客不扫码时，由门店代为下单并记录销售</p>
    </header>

    <div v-if="loading" class="state">正在读取门店与菜品…</div>
    <div v-else-if="loadError" class="state error" role="alert">
      <span>{{ loadError }}</span><button type="button" @click="load">重试</button>
    </div>

    <template v-else-if="!createdOrder">
      <section class="card">
        <h2>门店与桌台</h2>
        <label v-if="stores.length > 1" class="field">
          <span>门店</span>
          <select v-model="storeId" @change="loadOptions">
            <option v-for="s in stores" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
        </label>
        <div class="chips" role="group" aria-label="桌台">
          <button type="button" :class="{ active: tableNo === 0 }" @click="tableNo = 0">外带</button>
          <button v-for="t in tables" :key="t.table_no" type="button" :class="{ active: tableNo === t.table_no }" @click="tableNo = t.table_no">{{ t.label }}</button>
        </div>
        <p v-if="!tables.length" class="note">尚未配置桌台，可先按外带下单。</p>
      </section>

      <section class="card">
        <h2>选择菜品</h2>
        <p v-if="!products.length" class="note">门店暂无上架菜品。</p>
        <div v-for="group in grouped" :key="group.category" class="group">
          <h3>{{ group.category }}</h3>
          <div v-for="p in group.items" :key="p.id" class="product">
            <img v-if="p.image_url" :src="p.image_url" alt="" />
            <div v-else class="thumb" aria-hidden="true">🍽</div>
            <div class="product-info">
              <strong>{{ p.name }}</strong>
              <span>{{ formatCents(p.price) }}</span>
            </div>
            <div class="stepper">
              <button type="button" aria-label="减少" :disabled="!qty(p.id)" @click="changeQty(p.id, -1)">−</button>
              <span>{{ qty(p.id) }}</span>
              <button type="button" aria-label="增加" @click="changeQty(p.id, 1)">＋</button>
            </div>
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
  for (const p of products.value) {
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
.counter-page { padding: 12px 12px 96px; background: #f5f7fa; min-height: calc(100vh - 50px); box-sizing: border-box; }
.counter-head h1 { margin: 4px 0; font-size: 22px; color: #12315e; }
.counter-head p { margin: 0 0 12px; color: #64748b; font-size: 13px; }
.back { border: 0; background: none; color: #2563eb; font-size: 15px; padding: 4px 0; }
.card { background: #fff; border-radius: 16px; padding: 16px; margin-bottom: 12px; box-shadow: 0 1px 4px rgba(15, 40, 80, .06); }
.card h2 { margin: 0 0 12px; font-size: 17px; color: #12315e; }
.card h3 { margin: 14px 0 8px; font-size: 14px; color: #475569; }
.field { display: flex; align-items: center; gap: 10px; margin-bottom: 12px; }
.field select { flex: 1; height: 40px; border: 1px solid #dbe3ef; border-radius: 10px; padding: 0 10px; }
.chips { display: flex; flex-wrap: wrap; gap: 8px; }
.chips button { min-height: 40px; padding: 0 16px; border-radius: 999px; border: 1px solid #dbe3ef; background: #fff; color: #334155; }
.chips button.active { background: #2563eb; border-color: #2563eb; color: #fff; }
.note { color: #64748b; font-size: 13px; }
.product { display: flex; align-items: center; gap: 12px; padding: 10px 0; border-top: 1px solid #eef2f7; }
.product img, .thumb { width: 52px; height: 52px; border-radius: 12px; object-fit: cover; background: #eef2f7; display: grid; place-items: center; font-size: 24px; }
.product-info { flex: 1; display: grid; gap: 2px; }
.product-info span { color: #d97706; font-weight: 600; }
.stepper { display: flex; align-items: center; gap: 10px; }
.stepper button { width: 36px; height: 36px; border-radius: 50%; border: 1px solid #cbd5e1; background: #fff; font-size: 18px; }
.stepper button:disabled { opacity: .35; }
.bar { position: fixed; left: 12px; right: 12px; bottom: 64px; display: flex; align-items: center; justify-content: space-between; background: #12315e; color: #fff; border-radius: 16px; padding: 12px 16px; }
.bar small { display: block; opacity: .8; }
.bar strong { font-size: 20px; }
.bar button, .primary { border: 0; border-radius: 12px; background: #2563eb; color: #fff; min-height: 44px; padding: 0 20px; font-size: 15px; }
.bar button:disabled { opacity: .45; }
.pay-card { text-align: center; }
.amount { font-size: 34px; font-weight: 700; color: #12315e; margin: 8px 0; }
.qr-slot img { width: 220px; height: 220px; object-fit: contain; }
.primary { width: 100%; margin-top: 12px; }
.ghost { width: 100%; margin-top: 10px; min-height: 44px; border-radius: 12px; border: 1px solid #dbe3ef; background: #fff; }
.done { color: #15803d; font-weight: 600; }
.state { padding: 16px; color: #475569; }
.state.error { color: #b91c1c; }
.state button { margin-left: 10px; }
</style>
