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
    <section v-if="entries.length || couponOffer" class="hub" aria-label="门店入口">
      <div v-if="entries.length" class="entry-grid">
        <button v-for="entry in entries" :key="entry.key" class="entry-card" @click="openEntry(entry)">
          <strong>{{ entryLabel(entry.key) }}</strong>
          <span>{{ entryHint(entry) }}</span>
        </button>
      </div>
      <div v-if="wechatQr" class="wechat-qr">
        <img :src="wechatQr" alt="门店微信二维码" />
        <p class="hint">长按识别二维码添加门店微信。</p>
      </div>
      <p v-if="wifiText" class="wifi-text" role="status">{{ wifiText }}</p>
      <div v-if="couponOffer" class="coupon-card">
        <strong>{{ couponOffer.title || '门店优惠券' }} · ¥{{ formatPrice(couponOffer.amount) }}</strong>
        <span>{{ couponOffer.threshold ? '满 ¥' + formatPrice(couponOffer.threshold) + ' 可用 · ' : '无门槛 · ' }}{{ couponOffer.valid_days }} 天内有效</span>
        <template v-if="!claimedCoupon">
          <div class="coupon-row">
            <input v-model.trim="claimPhone" type="tel" inputmode="numeric" maxlength="11" placeholder="手机号领券" aria-label="手机号领券" />
            <button class="primary" :disabled="claiming" @click="claimCoupon">{{ claiming ? '领取中…' : '领取' }}</button>
          </div>
          <p class="hint">到店福利，与分享体验无关，不领取也可以正常分享。</p>
        </template>
        <template v-else>
          <p class="coupon-no">券码 {{ claimedCoupon.coupon_no }}</p>
          <p class="hint">{{ alreadyClaimed ? '你已领取过这张券。' : '领取成功。' }}使用商擎点单时可用手机号查券抵扣；到店也可出示券码，由商家手动核对确认。</p>
        </template>
        <p v-if="claimMessage" role="status" class="copy-message">{{ claimMessage }}</p>
      </div>
    </section>
    <section v-if="storeId" class="feedback-card" aria-label="私下反馈">
      <button class="feedback-entry" @click="feedbackOpen = !feedbackOpen">
        <strong>有意见先跟店里说</strong><span>{{ feedbackOpen ? '收起' : '直接反馈给门店 ›' }}</span>
      </button>
      <template v-if="feedbackOpen">
        <p class="hint">这里是与门店沟通的渠道，你的反馈只发给门店处理；是否在平台评价由你自行决定。</p>
        <div class="chips">
          <button v-for="cat in feedbackCategories" :key="cat.key" :class="{ selected: feedbackCategory === cat.key }" :aria-pressed="feedbackCategory === cat.key" @click="feedbackCategory = cat.key">{{ cat.label }}</button>
        </div>
        <textarea v-model="feedbackContent" maxlength="1000" placeholder="说说哪里不满意，或希望门店改进什么" aria-label="反馈内容"></textarea>
        <input v-model.trim="feedbackPhone" type="tel" inputmode="numeric" maxlength="11" placeholder="手机号（选填，方便门店联系你）" aria-label="反馈手机号选填" />
        <button class="primary" :disabled="feedbackSending || feedbackDone" @click="submitFeedback">{{ feedbackDone ? '已提交，门店会查看处理' : feedbackSending ? '提交中…' : '提交给门店' }}</button>
        <p v-if="feedbackMessage" role="status" class="copy-message" :class="{ ok: feedbackDone }">{{ feedbackMessage }}</p>
      </template>
    </section>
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
        <span v-for="(label, index) in steps" :key="label" :class="{ current: step === index, passed: step > index }"><i>{{ step > index ? '✓' : index + 1 }}</i>{{ label }}</span>
      </div>
      <div v-if="step === 0" class="content">
        <h3>选择本次体验的菜品</h3>
        <p v-if="source === 'self_selected'" class="hint">菜品由你自行选择，未关联订单。</p>
        <SqState v-if="!items.length" type="empty" text="暂无可选菜品，门店还没有上架可分享的菜品，请联系门店或稍后再来。" />
        <template v-else>
          <div v-for="group in groupedItems" :key="group.category" class="group">
            <h4 v-if="groupedItems.length > 1">{{ group.category }}</h4>
            <div v-for="entry in group.entries" :key="entry.index" class="dish" :class="{ picked: quantityOf(entry.index) > 0 }">
              <img :src="entry.item.image_url || DEFAULT_PRODUCT_IMAGE" :alt="entry.item.name" loading="lazy" @error="onImageError" />
              <div class="dish-meta">
                <span class="dish-name">{{ entry.item.name }}</span>
                <span v-if="priceOf(entry.item) !== null" class="dish-price">¥{{ formatPrice(priceOf(entry.item)) }}</span>
              </div>
              <SqStepper v-if="source === 'self_selected'" :model-value="quantityOf(entry.index)" :max="99" @change="changeQuantity(entry.index, $event)" />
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
          <button v-for="feeling in feelings" :key="feeling" :class="{ selected: selectedFeelings.includes(feeling) }" :aria-pressed="selectedFeelings.includes(feeling)" @click="toggleFeeling(feeling)">{{ selectedFeelings.includes(feeling) ? '✓ ' : '' }}{{ feeling }}</button>
        </div>
        <textarea v-model="ownWords" maxlength="500" placeholder="补充你的真实感受（选填）" aria-label="补充真实感受"></textarea>
        <button class="primary" :disabled="!selectedFeelings.length && !ownWords.trim()" @click="makeDraft">整理可编辑草稿</button>
      </div>
      <div v-else class="content">
        <h3>核对并编辑草稿</h3>
        <textarea ref="draftTextarea" v-model="draft" maxlength="1000" aria-label="体验分享草稿"></textarea>
        <p class="draft-count">{{ draft.length }}/1000</p>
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
import SqStepper from '@/components/mobile/SqStepper.vue'
import SqState from '@/components/mobile/SqState.vue'
import { claimExperienceCoupon, submitExperienceFeedback } from '@/api/modules'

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
  storeId: { type: [Number, String], default: 0 },
  entries: { type: Array, default: () => [] },
  couponOffer: { type: Object, default: null },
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
const entryLabels = { group_buy: '团购入口', wechat: '加微信', member: '会员入口', wifi: '门店 WiFi', order: '去点单' }
const entryHints = { group_buy: '查看门店团购', wechat: '添加门店微信', member: '会员权益与活动', wifi: '查看 WiFi 信息', order: '打开点单入口' }
const wechatQr = ref('')
const wifiText = ref('')
function entryLabel(key) { return entryLabels[key] || '门店入口' }
function entryHint(entry) { return entry.key === 'wifi' && entry.text ? '点击查看' : (entryHints[entry.key] || '') }
function openEntry(entry) {
  emit('event', { type: 'entry_clicked', platformKey: entry.key })
  if (entry.key === 'wifi') { wifiText.value = entry.text || ''; return }
  if (entry.key === 'wechat' && entry.image_url && !entry.url) { wechatQr.value = wechatQr.value ? '' : entry.image_url; return }
  if (entry.url) window.open(entry.url, '_blank', 'noopener,noreferrer')
}
const claimPhone = ref('')
const claiming = ref(false)
const claimedCoupon = ref(null)
const alreadyClaimed = ref(false)
const claimMessage = ref('')
async function claimCoupon() {
  if (claiming.value) return
  if (!/^1[3-9][0-9]{9}$/.test(claimPhone.value)) { claimMessage.value = '手机号需要是 11 位数字。'; return }
  claiming.value = true; claimMessage.value = ''
  try {
    const res = await claimExperienceCoupon(props.storeId, claimPhone.value)
    claimedCoupon.value = res?.data?.coupon || null
    alreadyClaimed.value = Boolean(res?.data?.already_claimed)
    if (!claimedCoupon.value) claimMessage.value = '领券失败，请稍后重试。'
  } catch { claimMessage.value = '领券失败，请检查手机号后重试。' } finally { claiming.value = false }
}
const feedbackCategories = [
  { key: 'taste', label: '口味' }, { key: 'service', label: '服务' }, { key: 'hygiene', label: '卫生' },
  { key: 'wait', label: '等待时间' }, { key: 'price', label: '价格' }, { key: 'other', label: '其他' },
]
const feedbackOpen = ref(false)
const feedbackCategory = ref('other')
const feedbackContent = ref('')
const feedbackPhone = ref('')
const feedbackSending = ref(false)
const feedbackDone = ref(false)
const feedbackMessage = ref('')
async function submitFeedback() {
  if (feedbackSending.value || feedbackDone.value) return
  if (!feedbackContent.value.trim()) { feedbackMessage.value = '请填写反馈内容。'; return }
  if (feedbackPhone.value && !/^1[3-9][0-9]{9}$/.test(feedbackPhone.value)) { feedbackMessage.value = '手机号需要是 11 位数字，或留空。'; return }
  feedbackSending.value = true; feedbackMessage.value = ''
  const source = props.source === 'self_selected' ? 'table' : props.source === 'shangqing' ? 'order' : props.source
  try {
    await submitExperienceFeedback(props.storeId, { category: feedbackCategory.value, content: feedbackContent.value.trim(), phone: feedbackPhone.value, source })
    feedbackDone.value = true
    feedbackMessage.value = '已提交给门店，感谢你直接告诉我们。'
  } catch { feedbackMessage.value = '提交失败，请稍后重试。' } finally { feedbackSending.value = false }
}
function finish() {
  finished.value = true
  emit('event', { type: 'flow_finished' })
}
</script>

<style scoped>
.experience-share{max-width:520px;margin:0 auto;padding:14px 14px calc(20px + env(safe-area-inset-bottom));color:var(--sq-text);background:var(--sq-page-bg);min-height:100dvh;box-sizing:border-box}
.welcome{display:flex;gap:14px;align-items:flex-start;padding:20px 18px;border-radius:var(--sq-radius-card-lg);background:linear-gradient(135deg,var(--brand,var(--sq-navy)),var(--sq-navy));color:white;box-shadow:var(--sq-shadow-card)}
.store-logo{flex:0 0 auto;width:52px;height:52px;border-radius:var(--sq-radius-card);object-fit:cover;background:var(--sq-card-bg)}
.order-entry{display:inline-flex;align-items:center;min-height:44px;margin-top:10px;padding:8px 16px;border:1px solid rgba(255,255,255,.75);border-radius:999px;color:white;text-decoration:none;font-size:14px;font-weight:600}
.store-mark{flex:0 0 auto;width:52px;height:52px;border-radius:var(--sq-radius-card);background:var(--sq-card-bg);color:var(--brand,var(--sq-navy));display:flex;align-items:center;justify-content:center;font-size:24px;font-weight:700}
.store-meta{min-width:0}.welcome small{color:var(--sq-text-on-hero)}h2,h3,h4,p{margin:0}h2{margin:4px 0 6px;font-size:23px;line-height:1.25;word-break:break-word}
.store-sub{display:flex;flex-wrap:wrap;gap:4px 12px;font-size:12px;color:var(--sq-text-on-hero);margin-bottom:6px}
.welcome-note{font-size:13px;line-height:1.6;color:var(--sq-text-on-hero)}
.hub{display:grid;gap:12px;margin-top:12px}
.entry-grid{display:grid;grid-template-columns:1fr 1fr;gap:10px}
.entry-card{display:grid;gap:3px;text-align:left;padding:14px;border-radius:var(--sq-radius-card);background:var(--sq-card-bg);box-shadow:var(--sq-shadow-card)}
.entry-card strong{font-size:15px;color:var(--sq-text)}
.entry-card span{font-size:12px;color:var(--sq-text-secondary)}
.wechat-qr{display:grid;justify-items:center;gap:8px;padding:14px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);background:var(--sq-card-bg)}
.wechat-qr img{width:180px;height:180px;object-fit:contain}
.wifi-text{padding:12px 14px;border-radius:var(--sq-radius-card);background:var(--sq-soft-blue-bg);color:var(--sq-text);font-size:14px}
.coupon-card{display:grid;gap:8px;padding:16px;border:1px solid var(--sq-soft-blue-border);border-radius:var(--sq-radius-card);background:var(--sq-soft-blue-bg)}
.coupon-card strong{font-size:16px;color:var(--sq-primary-dark)}
.coupon-card>span{font-size:13px;color:var(--sq-text-secondary)}
.coupon-row{display:flex;gap:8px}
.coupon-row input{flex:1;min-width:0;min-height:48px;padding:10px 12px;border:1px solid var(--sq-input-border);border-radius:var(--sq-radius-control);font:inherit;font-size:16px;box-sizing:border-box}
.coupon-no{font-size:17px;font-weight:700;letter-spacing:1px;color:var(--sq-text)}
.feedback-card{display:grid;gap:10px;margin-top:12px;padding:14px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);background:var(--sq-card-bg)}
.feedback-entry{display:flex;justify-content:space-between;align-items:center;gap:10px;text-align:left;border:0;padding:4px 0;min-height:44px}
.feedback-entry strong{font-size:15px;color:var(--sq-text)}
.feedback-entry span{font-size:13px;color:var(--sq-primary-dark)}
.feedback-card input[type=tel]{min-height:48px;padding:10px 12px;border:1px solid var(--sq-input-border);border-radius:var(--sq-radius-control);font:inherit;font-size:16px;box-sizing:border-box}
.order-summary{display:grid;gap:6px;margin-top:12px;padding:14px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);background:var(--sq-card-bg);font-size:13px}
.order-summary p,.order-line{color:var(--sq-text-secondary)}.order-line{display:flex;gap:8px;flex-wrap:wrap;justify-content:space-between;border-top:1px solid var(--sq-border-soft);padding-top:6px}
.progress{display:flex;gap:5px;margin:14px 0}.progress span{flex:1;display:flex;align-items:center;justify-content:center;gap:6px;text-align:center;padding:8px 2px;border-radius:var(--sq-radius-pill);background:var(--sq-soft-blue-bg);color:var(--sq-text-secondary);font-size:12px}.progress i{display:inline-flex;align-items:center;justify-content:center;width:18px;height:18px;border-radius:50%;background:var(--sq-card-bg);color:var(--sq-text-secondary);font-style:normal;font-size:11px;font-weight:700}.progress .current{background:var(--sq-primary);color:white;font-weight:600}.progress .current i{background:white;color:var(--sq-primary)}.progress .passed{background:var(--sq-soft-blue-border);color:var(--sq-primary-dark)}.progress .passed i{background:var(--sq-primary);color:white}
.content{display:grid;gap:12px;background:var(--sq-card-bg);border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);padding:16px;box-shadow:var(--sq-shadow-card)}.hint{color:var(--sq-text-secondary);font-size:13px;line-height:1.6}
.group{display:grid;gap:10px}.group h4{font-size:14px;color:var(--sq-text);margin-top:4px}
.dish{display:flex;align-items:center;gap:12px;padding:10px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);background:var(--sq-card-bg)}
.dish.picked{border-color:var(--sq-primary);background:var(--sq-soft-blue-bg)}
.dish img{flex:0 0 auto;width:56px;height:56px;border-radius:var(--sq-radius-control);object-fit:cover;background:var(--sq-page-bg)}
.dish-meta{flex:1;min-width:0;display:grid;gap:3px}.dish-name{font-size:15px;font-weight:600;word-break:break-word}
.dish-price{color:var(--sq-price);font-size:14px;font-weight:600;font-variant-numeric:tabular-nums}
.pick{display:flex;align-items:center;gap:6px;color:var(--sq-text-secondary);min-height:44px;padding:0 4px}.pick input{width:22px;height:22px}
.summary{font-size:13px;color:var(--sq-text);background:var(--sq-page-bg);border-radius:var(--sq-radius-control);padding:9px 12px}
.chips,.platforms,.footer{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.platforms-label{flex:1 1 100%;font-size:13px;color:var(--sq-text-secondary)}
.platforms button{min-height:44px;padding:10px 16px;font-weight:600}
button{font:inherit;cursor:pointer;border:1px solid var(--sq-soft-blue-border);background:var(--sq-card-bg);color:var(--sq-primary-dark);padding:10px 14px;border-radius:var(--sq-radius-control);min-height:44px;-webkit-tap-highlight-color:transparent;touch-action:manipulation}
.chips button{min-height:44px;padding:10px 16px;border-radius:999px}
button.selected{background:var(--sq-primary);border-color:var(--sq-primary);color:white;font-weight:600}.primary{background:var(--brand,var(--sq-primary));border-color:var(--brand,var(--sq-primary));color:white;font-weight:600;min-height:48px;font-size:15px}
button:disabled{opacity:.45;cursor:default}
.draft-count{margin-top:-6px;text-align:right;font-size:11px;color:var(--sq-text-weak);font-variant-numeric:tabular-nums}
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
