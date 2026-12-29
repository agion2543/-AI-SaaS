<template>
  <section class="experience-share">
    <header>
      <small>消费体验分享 · 自愿参与</small>
      <h2>{{ storeName || '门店体验' }}</h2>
      <p>按真实感受整理文字，你可以随时退出，也可以只保留草稿。</p>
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
        <label v-for="(item, index) in items" :key="index" class="choice">
          <input v-model="selectedItems" type="checkbox" :value="index" />
          <span>{{ item.name }}<small v-if="item.quantity"> × {{ item.quantity }}</small></span>
        </label>
        <p v-if="!items.length" class="hint">暂无可选菜品，请联系门店。</p>
        <button class="primary" :disabled="!selectedItems.length" @click="step = 1">填写真实感受</button>
      </div>
      <div v-else-if="step === 1" class="content">
        <h3>你的感受怎么样？</h3>
        <p class="hint">可以选择不同感受，也可以自行填写。</p>
        <div class="chips">
          <button v-for="feeling in feelings" :key="feeling" :class="{ selected: selectedFeelings.includes(feeling) }" :aria-pressed="selectedFeelings.includes(feeling)" @click="toggleFeeling(feeling)">{{ feeling }}</button>
        </div>
        <textarea v-model="ownWords" maxlength="500" placeholder="补充你的真实感受（选填）" aria-label="补充真实感受"></textarea>
        <button class="primary" :disabled="!selectedFeelings.length && !ownWords.trim()" @click="makeDraft">整理可编辑草稿</button>
      </div>
      <div v-else class="content">
        <h3>核对并编辑草稿</h3>
        <textarea v-model="draft" maxlength="1000" aria-label="体验分享草稿"></textarea>
        <p class="hint">复制后可自行选择是否发布。平台入口仅用于打开对应页面。</p>
        <button class="primary" :disabled="!draft.trim()" @click="copyDraft">复制草稿</button>
        <p v-if="copyMessage" role="status" class="hint">{{ copyMessage }}</p>
        <div v-if="platforms.length" class="platforms">
          <button v-for="platform in platforms" :key="platform.key" :disabled="!draft.trim()" @click="openPlatform(platform)">{{ platform.label }} ›</button>
        </div>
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
import { ref } from 'vue'
import { makeExperienceDraft } from '@/utils/experienceDraft'
import { formatOrderMoney, formatOrderTime } from '@/utils/experienceOrderDisplay'

const props = defineProps({
  storeName: { type: String, default: '' },
  source: { type: String, default: 'self_selected' },
  items: { type: Array, default: () => [] },
  platforms: { type: Array, default: () => [] },
  orderDetails: { type: Object, default: null },
})
const emit = defineEmits(['event', 'open-platform', 'close'])
const steps = ['选择菜品', '记录感受', '整理草稿']
const feelings = ['口味满意', '口味一般', '口味偏淡', '出餐较快', '等待较久', '服务友好', '环境舒适']
const step = ref(0)
const selectedItems = ref(props.source === 'self_selected' ? [] : props.items.map((_, index) => index))
const selectedFeelings = ref([])
const ownWords = ref('')
const draft = ref('')
const copyMessage = ref('')
const finished = ref(false)
function toggleFeeling(feeling) {
  selectedFeelings.value = selectedFeelings.value.includes(feeling)
    ? selectedFeelings.value.filter(item => item !== feeling)
    : [...selectedFeelings.value, feeling]
}
function makeDraft() {
  draft.value = makeExperienceDraft(props.items.filter((_, index) => selectedItems.value.includes(index)), selectedFeelings.value, ownWords.value)
  step.value = 2
  emit('event', { type: 'draft_prepared' })
}
async function copyDraft() {
  try {
    await navigator.clipboard.writeText(draft.value.trim())
    copyMessage.value = '草稿已复制。'
  } catch {
    copyMessage.value = '无法自动复制，请选中草稿手动复制。'
  }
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
.experience-share{max-width:520px;margin:0 auto;padding:14px 14px calc(20px + env(safe-area-inset-bottom));color:#172b4d;background:#f4f7fc;min-height:100vh;box-sizing:border-box}
.order-summary{display:grid;gap:6px;margin-top:12px;padding:14px;border:1px solid #dce5f2;border-radius:14px;background:white;font-size:13px}
.order-summary p,.order-line{color:#526581}.order-line{display:flex;gap:8px;flex-wrap:wrap;justify-content:space-between;border-top:1px solid #eef2f7;padding-top:6px}
header{padding:18px;border-radius:18px;background:linear-gradient(135deg,#102b66,#2463d5);color:white}
header small{color:#c9ddff}h2,h3,p{margin:0}h2{margin:5px 0 8px;font-size:23px}header p,.hint{font-size:13px;line-height:1.6}
.progress{display:flex;gap:5px;margin:14px 0}.progress span{flex:1;text-align:center;padding:7px 2px;border-radius:10px;background:#e3e9f4;color:#526581;font-size:12px}.progress .current,.progress .passed{background:#dbeafe;color:#1d4ed8}
.content{display:grid;gap:12px;background:white;border:1px solid #dce5f2;border-radius:16px;padding:16px}.hint{color:#64748b}
.choice{display:flex;align-items:center;gap:10px;padding:10px;border:1px solid #e2e8f0;border-radius:10px}.choice small{color:#64748b}
.chips,.platforms,.footer{display:flex;gap:8px;flex-wrap:wrap}button{font:inherit;cursor:pointer;border:1px solid #cbdaf1;background:white;color:#2456a8;padding:9px 12px;border-radius:10px}button.selected{background:#dbeafe;border-color:#2563eb}.primary{background:#245ee5;border-color:#245ee5;color:white;font-weight:600}button:disabled{opacity:.5;cursor:default}
textarea{width:100%;box-sizing:border-box;min-height:100px;padding:10px;border:1px solid #cbd5e1;border-radius:10px;font:inherit;line-height:1.6;resize:vertical}.footer{justify-content:space-between;margin-top:12px}
</style>
