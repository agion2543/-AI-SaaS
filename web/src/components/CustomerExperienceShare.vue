<template>
  <section class="experience-share" :style="{ '--brand': brand }">
    <header class="welcome">
      <img v-if="logoUrl && !logoFailed" class="store-logo" :src="logoUrl" :alt="storeName || '门店 Logo'" @error="logoFailed = true" />
      <div v-else class="store-mark" aria-hidden="true">{{ storeInitial }}</div>
      <div class="store-meta">
        <small>消费体验分享 · 自愿参与</small>
        <h2>{{ storeName || '门店体验' }}</h2>
        <p v-if="storeAddress || businessHours" class="store-sub">
          <span v-if="businessHours">{{ businessHours }}</span>
          <span v-if="storeAddress">{{ storeAddress }}</span>
        </p>
        <p v-if="intro" class="welcome-note">{{ intro }}</p>
        <p class="welcome-note">按真实感受整理文字即可。</p>
        <a v-if="orderEntryUrl" class="order-entry" :href="orderEntryUrl" target="_blank" rel="noopener noreferrer">去点单 ›</a>
      </div>
    </header>
    <section v-if="source !== 'self_selected' && orderDetails" class="order-summary">
      <strong>本次订单</strong>
      <p v-if="orderDetails.orderedAt">下单时间 · {{ formatOrderTime(orderDetails.orderedAt) }}</p>
      <p v-if="Number.isSafeInteger(orderDetails.totalCents)">订单金额 · {{ formatOrderMoney(orderDetails.totalCents) }}</p>
      <div v-for="(item, index) in items" :key="index" class="order-line">
        <span>{{ item.name }} × {{ item.quantity }}</span>
        <span v-if="Number.isSafeInteger(item.unitPriceCents)">单价 {{ formatOrderMoney(item.unitPriceCents) }}</span>
        <span v-if="Number.isSafeInteger(item.amountCents)">{{ formatOrderMoney(item.amountCents) }}</span>
      </div>
    </section>
    <template v-if="!finished">
      <div class="progress" aria-label="分享步骤">
        <span v-for="(label, index) in steps" :key="label" :class="{ current: step === index, passed: step > index }">{{ index + 1 }}. {{ label }}</span>
      </div>
      <div v-if="step === 0" class="content">
        <h3>选择本次体验的菜品</h3>
        <p v-if="source === 'self_selected'" class="hint">菜品由你自行选择，未关联订单。</p>
        <div v-if="!items.length" class="empty" role="status">
          <strong>暂无可选菜品</strong>
          <p>门店还没有上架可分享的菜品，请联系门店或稍后再来。</p>
        </div>
        <template v-else>
          <div v-for="group in groupedItems" :key="group.category" class="group">
            <h4 v-if="groupedItems.length > 1">{{ group.category }}</h4>
            <div v-for="entry in group.entries" :key="entry.index" class="dish" :class="{ picked: quantityOf(entry.index) > 0 }">
              <img :src="entry.item.image_url || DEFAULT_PRODUCT_IMAGE" :alt="entry.item.name" loading="lazy" @error="onImageError" />
              <div class="dish-meta">
                <span class="dish-name">{{ entry.item.name }}</span>
                <span v-if="priceOf(entry.item) !== null" class="dish-price">¥{{ formatPrice(priceOf(entry.item)) }}</span>
              </div>
              <div v-if="source === 'self_selected'" class="stepper">
                <button type="button" :disabled="quantityOf(entry.index) === 0" :aria-label="`减少${entry.item.name}`" @click="changeQuantity(entry.index, -1)">−</button>
                <span aria-live="polite">{{ quantityOf(entry.index) }}</span>
                <button type="button" :aria-label="`增加${entry.item.name}`" @click="changeQuantity(entry.index, 1)">+</button>
              </div>
              <label v-else class="pick">
                <input v-model="selectedItems" type="checkbox" :value="entry.index" />
                <span v-if="entry.item.quantity">× {{ entry.item.quantity }}</span>
              </label>
            </div>
          </div>
          <p v-if="selectedCount" class="summary">
            已选 {{ selectedCount }} 份<template v-if="selectedTotalCents !== null"> · 合计 ¥{{ formatPrice(selectedTotalCents) }}</template>
          </p>
        </template>
        <button class="primary" :disabled="!selectedCount" @click="step = 1">填写真实感受</button>
      </div>
      <div v-else-if="step === 1" class="content">
        <h3>你的感受怎么样？</h3>
        <p class="hint">可以选择不同感受，也可以自行填写。中性或不满意的感受同样可以如实记录。</p>
        <div class="chips">
          <button v-for="feeling in feelings" :key="feeling" :class="{ selected: selectedFeelings.includes(feeling) }" :aria-pressed="selectedFeelings.includes(feeling)" @click="toggleFeeling(feeling)">{{ feeling }}</button>
        </div>
        <textarea v-model="ownWords" maxlength="500" placeholder="补充你的真实感受（选填）" aria-label="补充真实感受"></textarea>
        <button class="primary" :disabled="!selectedFeelings.length && !ownWords.trim()" @click="makeDraft">整理可编辑草稿</button>
      </div>
      <div v-else class="content">
        <h3>核对并编辑草稿</h3>
        <textarea ref="draftTextarea" v-model="draft" maxlength="1000" aria-label="体验分享草稿"></textarea>
        <p class="hint">发布时可以配上照片，效果更真实。</p>
        <button class="primary" :disabled="!draft.trim()" @click="copyDraft">复制草稿</button>
        <p v-if="copyMessage" role="status" class="copy-message" :class="{ ok: copyOk }">{{ copyMessage }}</p>
        <div v-if="platforms.length" class="platforms">
          <span class="platforms-label">前往平台</span>
          <button v-for="platform in platforms" :key="platform.key" :disabled="!draft.trim()" @click="openPlatform(platform)">{{ platform.label }} ›</button>
        </div>
        <p v-else class="hint">门店暂未配置分享平台入口，可复制草稿后发布。</p>
        <button class="primary" @click="finish">完成</button>
      </div>
      <div class="footer">
        <button v-if="step > 0" @click="step--">上一步</button>
        <button @click="finish">暂不分享</button>
      </div>
    </template>
    <div v-else class="content" role="status">
      <h3>体验分享已结束</h3>
      <p class="hint">你可以返回门店页面。</p>
      <button class="primary" @click="$emit('close')">返回</button>
    </div>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { makeExperienceDraft } from '@/utils/experienceDraft'
import { formatOrderMoney, formatOrderTime } from '@/utils/experienceOrderDisplay'
import { DEFAULT_PRODUCT_IMAGE } from '@/utils/defaultProductImage'
import { safeBrandColor } from '@/utils/experienceBrand'

const props = defineProps({
  storeName: { type: String, default: '' },
  storeAddress: { type: String, default: '' },
  businessHours: { type: String, default: '' },
  source: { type: String, default: 'self_selected' },
  items: { type: Array, default: () => [] },
  platforms: { type: Array, default: () => [] },
  orderDetails: { type: Object, default: null },
  logoUrl: { type: String, default: '' },
  intro: { type: String, default: '' },
  brandColor: { type: String, default: '' },
  orderEntryUrl: { type: String, default: '' },
})
const emit = defineEmits(['event', 'open-platform', 'close'])
const steps = ['选择菜品', '记录感受', '整理草稿']
const feelings = ['口味满意', '口味一般', '口味偏淡', '出餐较快', '等待较久', '服务友好', '环境舒适']
const step = ref(0)
const selectedItems = ref(props.source === 'self_selected' ? [] : props.items.map((_, index) => index))
const quantities = ref({})
const selectedFeelings = ref([])
const ownWords = ref('')
const draft = ref('')
const copyMessage = ref('')
const copyOk = ref(false)
const finished = ref(false)
const draftTextarea = ref(null)
const logoFailed = ref(false)
const brand = computed(() => safeBrandColor(props.brandColor))

const storeInitial = computed(() => (props.storeName || '店').trim().slice(0, 1) || '店')
const groupedItems = computed(() => {
  const groups = new Map()
  props.items.forEach((item, index) => {
    const category = String(item?.category || '').trim() || '全部菜品'
    if (!groups.has(category)) groups.set(category, [])
    groups.get(category).push({ item, index })
  })
  return [...groups.entries()].map(([category, entries]) => ({ category, entries }))
})
function quantityOf(index) {
  if (props.source !== 'self_selected') return selectedItems.value.includes(index) ? 1 : 0
  return quantities.value[index] || 0
}
function changeQuantity(index, delta) {
  const next = Math.max(0, Math.min(99, (quantities.value[index] || 0) + delta))
  quantities.value = { ...quantities.value, [index]: next }
}
function priceOf(item) {
  const price = Number(item?.price)
  return Number.isSafeInteger(price) && price > 0 ? price : null
}
function formatPrice(cents) { return (cents / 100).toFixed(2) }
const chosenItems = computed(() => props.items
  .map((item, index) => ({ item, quantity: props.source === 'self_selected' ? quantityOf(index) : (selectedItems.value.includes(index) ? (item.quantity || 1) : 0) }))
  .filter(entry => entry.quantity > 0))
const selectedCount = computed(() => chosenItems.value.reduce((sum, entry) => sum + entry.quantity, 0))
const selectedTotalCents = computed(() => {
  if (!chosenItems.value.length) return null
  let total = 0
  for (const entry of chosenItems.value) {
    const price = priceOf(entry.item)
    if (price === null) return null
    total += price * entry.quantity
  }
  return total
})
function onImageError(event) { event.target.src = DEFAULT_PRODUCT_IMAGE }
function toggleFeeling(feeling) {
  selectedFeelings.value = selectedFeelings.value.includes(feeling)
    ? selectedFeelings.value.filter(item => item !== feeling)
    : [...selectedFeelings.value, feeling]
}
function makeDraft() {
  draft.value = makeExperienceDraft(
    chosenItems.value.map(entry => ({ ...entry.item, quantity: entry.quantity })),
    selectedFeelings.value,
    ownWords.value,
  )
  step.value = 2
  emit('event', { type: 'draft_prepared' })
}
async function copyDraft() {
  const text = draft.value.trim()
  try {
    if (window.isSecureContext && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else if (!legacyCopy(text)) {
      throw new Error('copy unavailable')
    }
    copyOk.value = true
    copyMessage.value = '草稿已复制，可以粘贴到你选择的地方。'
  } catch {
    const el = draftTextarea.value
    if (el) { el.focus(); el.select() }
    copyOk.value = false
    copyMessage.value = '已选中全文，请点系统菜单里的「复制」。'
  }
}
function legacyCopy(text) {
  const el = draftTextarea.value
  if (!el || typeof document.execCommand !== 'function') return false
  const original = el.value
  el.value = text
  el.focus()
  el.select()
  let ok = false
  try { ok = document.execCommand('copy') } catch { ok = false }
  el.value = original
  return ok
}
function openPlatform(platform) {
  emit('event', { type: 'platform_clicked', platformKey: platform.key })
  emit('open-platform', platform)
}
function finish() {
  finished.value = true
  emit('event', { type: 'flow_finished' })
}
</script>

<style scoped>
.experience-share{max-width:520px;margin:0 auto;padding:14px 14px calc(20px + env(safe-area-inset-bottom));color:var(--sq-text);background:var(--sq-page-bg);min-height:100dvh;box-sizing:border-box}
.welcome{display:flex;gap:14px;align-items:flex-start;padding:20px 18px;border-radius:var(--sq-radius-card-lg);background:var(--brand,var(--sq-navy));color:white}
.store-logo{flex:0 0 auto;width:52px;height:52px;border-radius:var(--sq-radius-card);object-fit:cover;background:var(--sq-card-bg)}
.order-entry{display:inline-flex;align-items:center;min-height:44px;margin-top:10px;padding:8px 16px;border:1px solid rgba(255,255,255,.75);border-radius:999px;color:white;text-decoration:none;font-size:14px;font-weight:600}
.store-mark{flex:0 0 auto;width:52px;height:52px;border-radius:var(--sq-radius-card);background:var(--sq-card-bg);color:var(--brand,var(--sq-navy));display:flex;align-items:center;justify-content:center;font-size:24px;font-weight:700}
.store-meta{min-width:0}.welcome small{color:var(--sq-text-on-hero)}h2,h3,h4,p{margin:0}h2{margin:4px 0 6px;font-size:23px;line-height:1.25;word-break:break-word}
.store-sub{display:flex;flex-wrap:wrap;gap:4px 12px;font-size:12px;color:var(--sq-text-on-hero);margin-bottom:6px}
.welcome-note{font-size:13px;line-height:1.6;color:var(--sq-text-on-hero)}
.order-summary{display:grid;gap:6px;margin-top:12px;padding:14px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);background:var(--sq-card-bg);font-size:13px}
.order-summary p,.order-line{color:var(--sq-text-secondary)}.order-line{display:flex;gap:8px;flex-wrap:wrap;justify-content:space-between;border-top:1px solid var(--sq-border-soft);padding-top:6px}
.progress{display:flex;gap:5px;margin:14px 0}.progress span{flex:1;text-align:center;padding:8px 2px;border-radius:var(--sq-radius-control);background:var(--sq-soft-blue-bg);color:var(--sq-text-secondary);font-size:12px}.progress .current,.progress .passed{background:var(--sq-soft-blue-border);color:var(--sq-primary-dark)}
.content{display:grid;gap:12px;background:var(--sq-card-bg);border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);padding:16px}.hint{color:var(--sq-text-secondary);font-size:13px;line-height:1.6}
.empty{display:grid;gap:6px;padding:22px 14px;text-align:center;border:1px dashed var(--sq-input-border);border-radius:var(--sq-radius-control);color:var(--sq-text-secondary)}.empty p{font-size:13px;line-height:1.6}
.group{display:grid;gap:10px}.group h4{font-size:14px;color:var(--sq-text);margin-top:4px}
.dish{display:flex;align-items:center;gap:12px;padding:10px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);background:var(--sq-card-bg)}
.dish.picked{border-color:var(--sq-primary);background:var(--sq-soft-blue-bg)}
.dish img{flex:0 0 auto;width:56px;height:56px;border-radius:var(--sq-radius-control);object-fit:cover;background:var(--sq-page-bg)}
.dish-meta{flex:1;min-width:0;display:grid;gap:3px}.dish-name{font-size:15px;font-weight:600;word-break:break-word}
.dish-price{color:var(--sq-price);font-size:14px;font-weight:600;font-variant-numeric:tabular-nums}
.stepper{display:flex;align-items:center;gap:2px;flex:0 0 auto}
.stepper button{width:44px;height:44px;padding:0;border-radius:50%;font-size:20px;line-height:1;display:flex;align-items:center;justify-content:center;-webkit-tap-highlight-color:transparent;touch-action:manipulation}
.stepper span{min-width:26px;text-align:center;font-weight:600;font-variant-numeric:tabular-nums}
.pick{display:flex;align-items:center;gap:6px;color:var(--sq-text-secondary);min-height:44px;padding:0 4px}.pick input{width:22px;height:22px}
.summary{font-size:13px;color:var(--sq-text);background:var(--sq-page-bg);border-radius:var(--sq-radius-control);padding:9px 12px}
.chips,.platforms,.footer{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.platforms-label{flex:1 1 100%;font-size:13px;color:var(--sq-text-secondary)}
.platforms button{min-height:44px;padding:10px 16px;font-weight:600}
button{font:inherit;cursor:pointer;border:1px solid var(--sq-soft-blue-border);background:var(--sq-card-bg);color:var(--sq-primary-dark);padding:10px 14px;border-radius:var(--sq-radius-control);min-height:44px;-webkit-tap-highlight-color:transparent;touch-action:manipulation}
.chips button{min-height:44px;padding:10px 16px;border-radius:999px}
button.selected{background:var(--sq-soft-blue-border);border-color:var(--sq-primary)}.primary{background:var(--brand,var(--sq-primary));border-color:var(--brand,var(--sq-primary));color:white;font-weight:600;min-height:48px;font-size:15px}
button:disabled{opacity:.45;cursor:default}
.copy-message{font-size:13px;color:var(--sq-warning)}.copy-message.ok{color:var(--sq-success)}
textarea{width:100%;box-sizing:border-box;min-height:104px;padding:12px;border:1px solid var(--sq-input-border);border-radius:var(--sq-radius-control);font:inherit;font-size:16px;line-height:1.6;resize:vertical}
.footer{justify-content:space-between;margin-top:12px}
@media (max-width:420px){
  .experience-share{padding:10px 10px calc(16px + env(safe-area-inset-bottom))}
  .welcome{padding:16px 14px;gap:12px}
  .store-mark{width:46px;height:46px;font-size:21px}.store-logo{width:46px;height:46px}
  h2{font-size:20px}
  .content{padding:14px 12px}
  .dish{gap:10px;padding:10px 8px}
  .dish img{width:50px;height:50px}
  .progress span{font-size:11px;padding:8px 0}
}
</style>
