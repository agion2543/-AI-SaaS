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
        <button v-for="entry in entries" :key="entry.key" class="entry-card" :data-entry="entry.key" @click="openEntry(entry)">
          <i aria-hidden="true">{{ entryMark(entry.key) }}</i>
          <span class="entry-copy"><strong>{{ entryLabel(entry.key) }}</strong><small>{{ entryHint(entry) }}</small></span>
          <b aria-hidden="true">›</b>
        </button>
      </div>
      <div v-if="wechatQr" class="wechat-qr">
        <img :src="wechatQr" alt="门店微信二维码" />
        <p class="hint">长按识别二维码添加门店微信。</p>
      </div>
      <p v-if="wifiText" class="wifi-text" role="status">{{ wifiText }}</p>
      <p v-if="entryMessage" role="status" class="copy-message ok">{{ entryMessage }}</p>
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
        <span class="feedback-copy"><i aria-hidden="true">话</i><strong>有意见先跟店里说</strong></span><span>{{ feedbackOpen ? '收起' : '直接反馈给门店 ›' }}</span>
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
        <span v-for="(label, index) in steps" :key="label" :class="{ current: step === index, passed: step > index }" :aria-current="step === index ? 'step' : undefined"><i>{{ step > index ? '✓' : index + 1 }}</i><em>{{ label }}</em></span>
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
        <button class="primary" :disabled="!selectedCount" @click="step = 1">记录体验</button>
      </div>
      <div v-else-if="step === 1 || step === 2" class="content">
        <p class="question-no">第 {{ step }} 问 · {{ step === 1 ? '体验一' : '体验二' }}</p>
        <h3>{{ step === 1 ? '这次体验怎么样？' : '再补充一个真实感受' }}</h3>
        <p class="hint">选一个方面，按真实感受选关键词。中性或不满意的感受同样可以如实记录。{{ step === 2 ? '选与上一问不同的方面，记录更完整。' : '' }}</p>
        <div class="dim-head">
          <span>选择体验方面</span>
          <button class="mini-link" @click="rotateDimensions(step)">换一组分类</button>
        </div>
        <div class="dim-tabs">
          <button v-for="dim in visibleDimensions(step)" :key="dim.key" :class="{ selected: questionDim(step) === dim.key }" :aria-pressed="questionDim(step) === dim.key" @click="setQuestionDim(step, dim.key)">{{ dim.label }}</button>
        </div>
        <div class="dim-body">
          <div class="dim-title">
            <strong>{{ currentDimension(step).label }}</strong>
            <span>{{ currentDimension(step).max === 1 ? '仅选 1 项' : '最多选 ' + currentDimension(step).max + ' 项' }}</span>
          </div>
          <p class="hint">{{ currentDimension(step).hint }}。</p>
          <div class="keyword-grid">
            <button v-for="keyword in currentDimension(step).keywords" :key="keyword" :class="{ selected: questionSelected(step).includes(keyword) }" :aria-pressed="questionSelected(step).includes(keyword)" @click="toggleKeyword(step, keyword)">{{ questionSelected(step).includes(keyword) ? '✓ ' : '' }}{{ keyword }}</button>
          </div>
          <p v-if="limitMessage" role="status" class="copy-message">{{ limitMessage }}</p>
        </div>
        <p class="summary">当前分类：{{ currentDimension(step).label }} · 已选 {{ questionSelected(step).length }}/{{ currentDimension(step).max }} 项<template v-if="questionSelected(step).length">（{{ questionSelected(step).join('、') }}）</template></p>
        <textarea v-if="step === 2" v-model="ownWords" maxlength="500" placeholder="补充你的真实感受（选填）" aria-label="补充真实感受"></textarea>
        <button v-if="step === 1" class="primary" :disabled="!questionSelected(1).length" @click="step = 2">下一步</button>
        <button v-else class="primary" :disabled="!questionSelected(2).length && !ownWords.trim()" @click="makeDraft">整理可编辑草稿</button>
      </div>
      <div v-else class="content">
        <h3>核对并编辑草稿</h3>
        <textarea ref="draftTextarea" v-model="draft" maxlength="1000" aria-label="体验分享草稿"></textarea>
        <p class="draft-count">{{ draft.length }}/1000</p>
        <div class="photo-guide">
          <strong>配图提示</strong>
          <p class="hint">发布时用你自己拍的照片配图更真实，照片不用上传到这里，直接在发布的应用里添加。</p>
          <div v-if="chosenImages.length" class="photo-row">
            <img v-for="(src, i) in chosenImages" :key="i" :src="src" alt="已选菜品图" loading="lazy" @error="onImageError" />
          </div>
          <p v-if="chosenImages.length" class="hint">上面是已选菜品的门店图，可作参考；优先用你实拍的照片。</p>
        </div>
        <button class="primary" :disabled="!draft.trim()" @click="copyDraft">复制草稿</button>
        <p v-if="copyMessage" role="status" class="copy-message" :class="{ ok: copyOk }">{{ copyMessage }}</p>
        <div v-if="platforms.length" class="platforms">
          <span class="platforms-label">选择平台（点击先复制草稿，再打开平台）</span>
          <div class="platform-grid">
            <button v-for="platform in platforms" :key="platform.key" class="platform-card" :data-platform="platform.key" :disabled="!draft.trim()" @click="openPlatform(platform)">
              <i aria-hidden="true">{{ platformMark(platform.key) }}</i><span>{{ platform.label }}</span>
            </button>
          </div>
          <p class="hint">是否发布、发布到哪里由你决定，这里只帮你整理和复制文字。</p>
        </div>
        <p v-else class="hint">门店暂未配置分享平台入口，可复制草稿后发布。</p>
        <button class="primary" @click="finish">完成</button>
      </div>
      <div class="footer">
        <button v-if="step > 0" @click="step--">上一步</button>
        <button @click="finish">暂不分享</button>
      </div>
    </template>
    <div v-else class="content finished-state" role="status">
      <span class="finished-mark" aria-hidden="true">✓</span>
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
import { EXPERIENCE_DIMENSIONS, dimensionByKey, toggleDimensionKeyword } from '@/utils/experienceDimensions'
import { platformMarks } from '@/utils/experienceShareClient'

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
const steps = ['吃了什么', '体验一', '体验二', '整理草稿']
const step = ref(0)
const selectedItems = ref(props.source === 'self_selected' ? [] : props.items.map((_, index) => index))
const quantities = ref({})
const questionDims = ref({ 1: 'taste', 2: 'environment' })
const questionSelections = ref({ 1: [], 2: [] })
const dimWindowStart = ref({ 1: 0, 2: 0 })
const limitMessage = ref('')
function questionDim(stepNo) { return questionDims.value[stepNo] }
function currentDimension(stepNo) { return dimensionByKey(questionDims.value[stepNo]) }
function questionSelected(stepNo) { return questionSelections.value[stepNo] }
function visibleDimensions(stepNo) {
  const other = questionDims.value[stepNo === 1 ? 2 : 1]
  const pool = EXPERIENCE_DIMENSIONS.filter(d => d.key !== other)
  const start = dimWindowStart.value[stepNo] % pool.length
  const rotated = [...pool.slice(start), ...pool.slice(0, start)]
  const visible = rotated.slice(0, 4)
  if (!visible.some(d => d.key === questionDims.value[stepNo])) visible[3] = dimensionByKey(questionDims.value[stepNo])
  return visible
}
function rotateDimensions(stepNo) { dimWindowStart.value = { ...dimWindowStart.value, [stepNo]: dimWindowStart.value[stepNo] + 4 } }
function setQuestionDim(stepNo, key) {
  if (questionDims.value[stepNo] === key) return
  questionDims.value = { ...questionDims.value, [stepNo]: key }
  questionSelections.value = { ...questionSelections.value, [stepNo]: [] }
  limitMessage.value = ''
}
function toggleKeyword(stepNo, keyword) {
  const next = toggleDimensionKeyword(currentDimension(stepNo), questionSelections.value[stepNo], keyword)
  if (next === null) { limitMessage.value = '这个分类最多选 ' + currentDimension(stepNo).max + ' 项，先取消一项再选。'; return }
  limitMessage.value = ''
  questionSelections.value = { ...questionSelections.value, [stepNo]: next }
}
const chosenImages = computed(() => chosenItems.value.map(entry => entry.item.image_url).filter(Boolean).slice(0, 4))
function platformMark(key) { return platformMarks[key] || '去' }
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
function makeDraft() {
  draft.value = makeExperienceDraft(
    chosenItems.value.map(entry => ({ ...entry.item, quantity: entry.quantity })),
    [...questionSelections.value[1], ...questionSelections.value[2]],
    ownWords.value,
  )
  step.value = 3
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
    return true
  } catch {
    const el = draftTextarea.value
    if (el) { el.focus(); el.select() }
    copyOk.value = false
    copyMessage.value = '已选中全文，请点系统菜单里的「复制」。'
    return false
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
async function openPlatform(platform) {
  const copied = await copyDraft()
  if (!copied) { copyMessage.value = '复制失败，先手动复制草稿再打开平台，避免进去粘贴为空。'; return }
  emit('event', { type: 'platform_clicked', platformKey: platform.key })
  emit('open-platform', platform)
}
const entryLabels = { group_buy: '团购入口', wechat: '加微信', member: '会员入口', wifi: '门店 WiFi', order: '去点单' }
const entryHints = { group_buy: '查看门店团购', wechat: '添加门店微信', member: '会员权益与活动', wifi: '查看 WiFi 信息', order: '打开点单入口' }
const wechatQr = ref('')
const wifiText = ref('')
const entryMessage = ref('')
async function copyText(text, okMessage) {
  try {
    if (window.isSecureContext && navigator.clipboard?.writeText) await navigator.clipboard.writeText(text)
    else {
      const el = document.createElement('textarea')
      el.value = text; document.body.appendChild(el); el.select()
      const ok = document.execCommand('copy'); el.remove()
      if (!ok) throw new Error('copy unavailable')
    }
    entryMessage.value = okMessage
  } catch { entryMessage.value = '复制失败，请长按号码手动复制：' + text }
}
const entryMarks = { group_buy: '团', wechat: '微', member: '员', wifi: 'Wi', order: '单' }
function entryMark(key) { return entryMarks[key] || '店' }
function entryLabel(key) { return entryLabels[key] || '门店入口' }
function entryHint(entry) { if (entry.key === 'wifi' && entry.text) return '点击查看'; if (entry.key === 'wechat' && entry.text) return '点击复制微信号'; return entryHints[entry.key] || '' }
function openEntry(entry) {
  emit('event', { type: 'entry_clicked', platformKey: entry.key })
  if (entry.key === 'wifi') { wifiText.value = entry.text || ''; return }
  if (entry.key === 'wechat' && entry.text && !entry.url && !entry.image_url) { void copyText(entry.text, '微信号已复制，去微信搜索添加即可。'); return }
  if (entry.key === 'wechat' && entry.image_url && !entry.url) { wechatQr.value = wechatQr.value ? '' : entry.image_url; if (entry.text) void copyText(entry.text, '微信号已复制，也可长按二维码识别。'); return }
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
.experience-share{max-width:520px;margin: 0 auto;padding: 16px 16px calc(20px + env(safe-area-inset-bottom));color:var(--sq-text);background:var(--sq-page-bg);min-height:100dvh;box-sizing:border-box}
.welcome{display:flex;gap: 16px;align-items:flex-start;padding: 20px 20px;border-radius: var(--sq-radius-card-lg);background:linear-gradient(135deg,var(--brand,var(--sq-navy)),var(--sq-navy));color:white;box-shadow:var(--sq-shadow-card)}
.store-logo{flex:0 0 auto;width:52px;height:52px;border-radius: var(--sq-radius-card);object-fit:cover;background:var(--sq-card-bg)}
.order-entry{display:inline-flex;align-items:center;min-height:44px;margin-top: 12px;padding: 8px 16px;border:1px solid rgba(255,255,255,.75);border-radius: 999px;color:white;text-decoration:none;font-size: 14px;font-weight:600}
.store-mark{flex:0 0 auto;width:52px;height:52px;border-radius: var(--sq-radius-card);background:var(--sq-card-bg);color:var(--brand,var(--sq-navy));display:flex;align-items:center;justify-content:center;font-size: 24px;font-weight:700}
.store-meta{min-width:0}.welcome small{color:var(--sq-text-on-hero)}h2,h3,h4,p{margin: 0}h2{margin: 4px 0 8px;font-size: 24px;line-height:1.25;word-break:break-word}
.store-sub{display:flex;flex-wrap:wrap;gap: 4px 12px;font-size: 12px;color:var(--sq-text-on-hero);margin-bottom: 6px}
.welcome-note{font-size: 14px;line-height:1.6;color:var(--sq-text-on-hero)}
.hub{display:grid;gap: 12px;margin-top: 12px}
.entry-grid{display:grid;grid-template-columns:1fr 1fr;gap: 10px}
.entry-card{display:grid;gap: 4px;text-align:left;padding: 16px;border-radius: var(--sq-radius-card);background:var(--sq-card-bg);box-shadow:var(--sq-shadow-card)}
.entry-card strong{font-size: 15px;color:var(--sq-text)}
.entry-card span{font-size: 12px;color:var(--sq-text-secondary)}
.wechat-qr{display:grid;justify-items:center;gap: 8px;padding: 16px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg)}
.wechat-qr img{width:180px;height:180px;object-fit:contain}
.wifi-text{padding: 12px 16px;border-radius: var(--sq-radius-card);background:var(--sq-soft-blue-bg);color:var(--sq-text);font-size: 14px}
.coupon-card{display:grid;gap: 8px;padding: 16px;border:1px solid var(--sq-soft-blue-border);border-radius: var(--sq-radius-card);background:var(--sq-soft-blue-bg)}
.coupon-card strong{font-size: 17px;color:var(--sq-primary-dark)}
.coupon-card>span{font-size: 14px;color:var(--sq-text-secondary)}
.coupon-row{display:flex;gap: 8px}
.coupon-row input{flex:1;min-width:0;min-height:48px;padding: 12px 12px;border:1px solid var(--sq-input-border);border-radius: var(--sq-radius-control);font:inherit;font-size: 17px;box-sizing:border-box}
.coupon-no{font-size: 17px;font-weight:700;letter-spacing:1px;color:var(--sq-text)}
.feedback-card{display:grid;gap: 12px;margin-top: 12px;padding: 16px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg)}
.feedback-entry{display:flex;justify-content:space-between;align-items:center;gap: 12px;text-align:left;border:0;padding: 4px 0;min-height:44px}
.feedback-entry strong{font-size: 15px;color:var(--sq-text)}
.feedback-entry span{font-size: 14px;color:var(--sq-primary-dark)}
.feedback-card input[type=tel]{min-height:48px;padding: 12px 12px;border:1px solid var(--sq-input-border);border-radius: var(--sq-radius-control);font:inherit;font-size: 17px;box-sizing:border-box}
.order-summary{display:grid;gap: 8px;margin-top: 12px;padding: 16px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg);font-size: 13px}
.order-summary p,.order-line{color:var(--sq-text-secondary)}.order-line{display:flex;gap: 8px;flex-wrap:wrap;justify-content:space-between;border-top:1px solid var(--sq-border-soft);padding-top: 6px}
.progress{display:flex;gap: 4px;margin: 14px 0}.progress span{flex:1;display:flex;align-items:center;justify-content:center;gap: 8px;text-align:center;padding: 8px 4px;border-radius: var(--sq-radius-pill);background:var(--sq-soft-blue-bg);color:var(--sq-text-secondary);font-size: 12px}.progress i{display:inline-flex;align-items:center;justify-content:center;width:18px;height:18px;border-radius: 50%;background:var(--sq-card-bg);color:var(--sq-text-secondary);font-style:normal;font-size: 12px;font-weight:700}.progress .current{background:var(--sq-primary);color:white;font-weight:600}.progress .current i{background:white;color:var(--sq-primary)}.progress .passed{background:var(--sq-soft-blue-border);color:var(--sq-primary-dark)}.progress .passed i{background:var(--sq-primary);color:white}
.content{display:grid;gap: 12px;background:var(--sq-card-bg);border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);padding: 16px;box-shadow:var(--sq-shadow-card)}.hint{color:var(--sq-text-secondary);font-size: 14px;line-height:1.6}
.group{display:grid;gap: 10px}.group h4{font-size: 14px;color:var(--sq-text);margin-top: 4px}
.dish{display:flex;align-items:center;gap: 12px;padding: 12px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg)}
.dish.picked{border-color:var(--sq-primary);background:var(--sq-soft-blue-bg)}
.dish img{flex:0 0 auto;width:56px;height:56px;border-radius: var(--sq-radius-control);object-fit:cover;background:var(--sq-page-bg)}
.dish-meta{flex:1;min-width:0;display:grid;gap: 3px}.dish-name{font-size: 15px;font-weight:600;word-break:break-word}
.dish-price{color:var(--sq-price);font-size: 14px;font-weight:600;font-variant-numeric:tabular-nums}
.pick{display:flex;align-items:center;gap: 8px;color:var(--sq-text-secondary);min-height:44px;padding: 0 4px}.pick input{width:22px;height:22px}
.summary{font-size: 14px;color:var(--sq-text);background:var(--sq-page-bg);border-radius: var(--sq-radius-control);padding: 9px 12px}
.chips,.platforms,.footer{display:flex;gap: 8px;flex-wrap:wrap;align-items:center}
.question-no{font-size: 12px;color:var(--sq-text-secondary)}
.dim-head{display:flex;justify-content:space-between;align-items:center;font-size: 14px;color:var(--sq-text-secondary)}
.mini-link{border:0;padding: 8px 4px;min-height:44px;color:var(--sq-primary-dark);font-weight:600}
.dim-tabs{display:flex;gap: 8px;overflow-x:auto;padding-bottom: 2px}
.dim-tabs button{flex:0 0 auto;border-radius: 999px;padding: 10px 16px}
.dim-body{display:grid;gap: 10px}
.dim-title{display:flex;justify-content:space-between;align-items:center;gap: 8px}
.dim-title span{font-size: 12px;color:var(--sq-primary-dark);background:var(--sq-soft-blue-bg);padding: 4px 12px;border-radius: 999px}
.keyword-grid{display:grid;grid-template-columns:1fr 1fr;gap: 10px}
.keyword-grid button{min-height:48px;border-radius: var(--sq-radius-control);font-weight:600}
.photo-guide{display:grid;gap: 8px;padding: 12px;border:1px dashed var(--sq-soft-blue-border);border-radius: var(--sq-radius-card)}
.photo-row{display:flex;gap: 8px}
.photo-row img{width:56px;height:56px;border-radius: var(--sq-radius-control);object-fit:cover}
.platform-grid{display:grid;grid-template-columns:repeat(3,1fr);gap: 12px;width:100%}
.platform-card{display:grid;justify-items:center;gap: 8px;padding: 16px 8px;border-radius: var(--sq-radius-card)}
.platform-card i{display:flex;align-items:center;justify-content:center;width:40px;height:40px;border-radius: 12px;background:var(--sq-navy);color:white;font-style:normal;font-weight:700}
.platform-card span{font-size: 14px;font-weight:600;color:var(--sq-text)}
.platforms-label{flex:1 1 100%;font-size: 14px;color:var(--sq-text-secondary)}
.platforms button{min-height:44px;padding: 12px 16px;font-weight:600}
button{font:inherit;cursor:pointer;border:1px solid var(--sq-soft-blue-border);background:var(--sq-card-bg);color:var(--sq-primary-dark);padding: 12px 16px;border-radius: var(--sq-radius-control);min-height:44px;-webkit-tap-highlight-color:transparent;touch-action:manipulation}
.chips button{min-height:44px;padding: 12px 16px;border-radius: 999px}
button.selected{background:var(--sq-primary);border-color:var(--sq-primary);color:white;font-weight:600}.primary{background:var(--brand,var(--sq-primary));border-color:var(--brand,var(--sq-primary));color:white;font-weight:600;min-height:48px;font-size: 15px}
button:disabled{opacity:.45;cursor:default}
.draft-count{margin-top: -8px;text-align:right;font-size: 12px;color:var(--sq-text-weak);font-variant-numeric:tabular-nums}
.copy-message{font-size: 14px;color:var(--sq-warning)}.copy-message.ok{color:var(--sq-success)}
textarea{width:100%;box-sizing:border-box;min-height:104px;padding: 12px;border:1px solid var(--sq-input-border);border-radius: var(--sq-radius-control);font:inherit;font-size: 17px;line-height:1.6;resize:vertical}
.footer{justify-content:space-between;margin-top: 12px}

/* 种草卡 UI 打磨：层级、触控与选中态；品牌色仍只作用欢迎区和主按钮 */
.experience-share{font-family:var(--sq-font-family);letter-spacing:.01em}
.welcome{position:relative;overflow:hidden;border-radius: var(--sq-radius-card-lg);box-shadow:var(--sq-shadow-raised)}
.welcome::after{content:"";position:absolute;right:-52px;top:-64px;width:150px;height:150px;border:26px solid var(--sq-glass-on-hero);border-radius: 50%;pointer-events:none}
.store-logo,.store-mark{position:relative;z-index:1;border:2px solid var(--sq-glass-on-hero)}
.store-meta{position:relative;z-index:1}
.welcome small{font-size: var(--sq-text-sm);font-weight:var(--sq-weight-medium);letter-spacing:.08em}
h2{font-size: var(--sq-text-hero);letter-spacing:.01em}
.entry-card{grid-template-columns:40px minmax(0,1fr) 14px;align-items:center;min-height:68px;border:1px solid var(--sq-border);transition:border-color .18s ease,box-shadow .18s ease,transform .18s ease}
.entry-card:active{transform:scale(.985)}
.entry-card i{display:flex;align-items:center;justify-content:center;width:40px;height:40px;border-radius: 12px;background:var(--sq-navy);color:white;font-style:normal;font-size: 15px;font-weight:var(--sq-weight-bold)}
.entry-card[data-entry=wechat] i{background:var(--sq-success)}
.entry-card[data-entry=group_buy] i{background:var(--sq-tone-orange)}
.entry-card[data-entry=member] i{background:var(--sq-tone-purple)}
.entry-card[data-entry=wifi] i{background:var(--sq-tone-cyan);font-size: 13px}
.entry-copy{display:grid;gap: 4px;min-width:0}.entry-copy small{font-size: var(--sq-text-sm);color:var(--sq-text-secondary);line-height:1.35}
.entry-card b{color:var(--sq-text-weak);font-size: 20px;font-weight:400}
.coupon-card{position:relative;border-style:dashed;box-shadow:var(--sq-shadow-card)}
.coupon-card strong{font-size: var(--sq-text-emphasis)}
.feedback-card{box-shadow:var(--sq-shadow-card)}
.feedback-copy{display:flex;align-items:center;gap: 12px;min-width:0}
.feedback-copy i{display:flex;align-items:center;justify-content:center;flex:0 0 auto;width:36px;height:36px;border-radius: 12px;background:var(--sq-soft-blue-bg);color:var(--sq-primary-dark);font-style:normal;font-weight:var(--sq-weight-bold)}
.progress{position:relative;gap: 8px;padding: 8px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg);box-shadow:var(--sq-shadow-card)}
.progress span{min-height:44px;flex-direction:column;gap: 4px;padding: 8px 4px;border-radius: var(--sq-radius-control);background:transparent}
.progress em{font-style:normal;line-height:1.15}
.progress i{width:22px;height:22px;background:var(--sq-soft-blue-bg)}
.progress .current{background:var(--sq-navy);box-shadow:var(--sq-shadow-raised)}
.progress .current i{background:white;color:var(--sq-navy)}
.progress .passed{background:var(--sq-soft-blue-bg)}
.content{gap: 16px;border-radius: var(--sq-radius-card-lg);padding: 18px 16px}
.content h3{font-size: var(--sq-text-page-title);line-height:1.3;color:var(--sq-navy);letter-spacing:.01em}
.question-no{justify-self:start;padding: 4px 12px;border-radius: var(--sq-radius-pill);background:var(--sq-soft-blue-bg);color:var(--sq-primary-dark);font-weight:var(--sq-weight-medium)}
.dish{transition:border-color .18s ease,background .18s ease,box-shadow .18s ease}
.dish.picked{box-shadow:var(--sq-focus-ring)}
.dim-head{font-weight:var(--sq-weight-medium)}
.dim-tabs{scrollbar-width:none;padding: 4px;border-radius: var(--sq-radius-card);background:var(--sq-page-bg)}
.dim-tabs::-webkit-scrollbar{display:none}
.dim-tabs button{flex:1 1 0;min-width:0;padding: 12px 8px;white-space:nowrap;min-height:44px;border-color:transparent;background:transparent;color:var(--sq-text-secondary);font-weight:var(--sq-weight-medium)}
.dim-tabs button.selected{background:var(--sq-navy);border-color:var(--sq-navy);color:white;box-shadow:var(--sq-shadow-card)}
.dim-body{padding: 16px;border:1px solid var(--sq-border-soft);border-radius: var(--sq-radius-card);background:var(--sq-page-bg)}
.dim-title strong{font-size: var(--sq-text-card-title);color:var(--sq-navy)}
.keyword-grid button{min-height:52px;padding: 12px 8px;background:var(--sq-card-bg);color:var(--sq-text);line-height:1.35;transition:border-color .18s ease,background .18s ease,box-shadow .18s ease,transform .18s ease}
.keyword-grid button:active{transform:scale(.985)}
.keyword-grid button.selected{background:var(--sq-primary);border-color:var(--sq-primary);color:white;box-shadow:var(--sq-shadow-raised)}
.summary{border:1px solid var(--sq-border-soft);line-height:1.55}
.chips button{min-height:44px;background:var(--sq-page-bg);color:var(--sq-text-secondary)}
.chips button.selected{background:var(--sq-navy);border-color:var(--sq-navy);color:white}
textarea,input{outline:none}
textarea:focus,input:focus{border-color:var(--sq-primary);box-shadow:var(--sq-focus-ring)}
button:focus-visible,a:focus-visible{outline:none;box-shadow:var(--sq-focus-ring)}
.photo-guide{background:var(--sq-page-bg)}
.photo-row img{border:1px solid var(--sq-border)}
.platform-grid{gap: 10px}
.platform-card{min-height:96px;align-content:center;border:1px solid var(--sq-border);background:var(--sq-card-bg);box-shadow:var(--sq-shadow-card);transition:transform .18s ease,border-color .18s ease}
.platform-card:active{transform:scale(.97)}
/* 平台入口应用图标风：品牌色渐变 squircle + 汉字标记 + 高光圆点，自绘不复制官方素材 */
.platform-card i{position:relative;width:52px;height:52px;border-radius: 16px;font-size: 20px;box-shadow:var(--sq-shadow-raised),inset 0 1px 0 rgba(255,255,255,.35)}
.platform-card i::after{content:"";position:absolute;right:6px;bottom:6px;width:8px;height:8px;border-radius: 50%;background:rgba(255,255,255,.55)}
.platform-card[data-platform=dianping] i{background:linear-gradient(145deg,var(--sq-tone-orange),var(--sq-danger))}
.platform-card[data-platform=douyin] i{background:linear-gradient(145deg,var(--sq-text),var(--sq-navy));box-shadow:var(--sq-shadow-raised),inset 0 1px 0 rgba(255,255,255,.35),-3px 3px 0 var(--sq-tone-cyan),3px -3px 0 var(--sq-tone-pink)}
.platform-card[data-platform=red] i{background:linear-gradient(145deg,var(--sq-tone-pink),var(--sq-danger))}
.platform-card[data-platform=meituan] i{background:linear-gradient(145deg,var(--sq-tone-yellow-bg),var(--sq-tone-yellow));color:var(--sq-text)}
.platform-card[data-platform=kuaishou] i{background:linear-gradient(145deg,var(--sq-tone-yellow),var(--sq-tone-orange))}
.platform-card[data-platform=gaode] i{background:linear-gradient(145deg,var(--sq-tone-cyan),var(--sq-primary))}
.primary{border-radius: 16px;box-shadow:var(--sq-shadow-card)}
.primary:not(:disabled):active{transform:scale(.99)}
.footer button{min-height:44px;border-color:transparent;background:transparent;color:var(--sq-text-secondary)}
.finished-state{justify-items:center;text-align:center;padding: 28px 18px}
.finished-mark{display:flex;align-items:center;justify-content:center;width:52px;height:52px;border-radius: 50%;background:var(--sq-success-bg);color:var(--sq-success);font-size: 24px;font-weight:var(--sq-weight-bold)}
.finished-state .primary{width:100%}
@media (prefers-reduced-motion:reduce){.entry-card,.dish,.keyword-grid button,.platform-card{transition:none}}
@media (max-width:420px){
  .experience-share{padding: 10px 10px calc(16px + env(safe-area-inset-bottom))}
  .welcome{padding: 16px 16px;gap: 12px}
  .store-mark{width:46px;height:46px;font-size: 21px}.store-logo{width:46px;height:46px}
  h2{font-size: 20px}
  .content{padding: 14px 12px}
  .dish{gap: 12px;padding: 10px 8px}
  .dish img{width:50px;height:50px}
  .progress span{font-size: 12px;padding: 6px 0}.content{padding: 16px 12px}.entry-card{padding: 12px 12px;gap: 9px}
}
</style>
