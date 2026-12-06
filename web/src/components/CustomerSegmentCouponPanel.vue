<template>
  <section class="segment-panel">
    <header>
      <div>
        <span class="eyebrow">定向券闭环</span>
        <h3>按顾客分层发券</h3>
        <p>先生成草稿，确认后才发券；不自动发消息，手机号仅脱敏抽样。</p>
      </div>
      <button type="button" class="ghost" :disabled="loading" @click="loadOverview">刷新</button>
    </header>

    <p v-if="error" class="error">{{ error }}</p>
    <div v-else-if="overview" class="segment-grid">
      <article v-for="segment in overview.segments" :key="segment.key" class="segment-card">
        <div class="segment-head">
          <strong>{{ segment.name }}</strong>
          <span>{{ segment.count }} 人</span>
        </div>
        <small>{{ segment.definition }}</small>
        <small v-if="segment.sample_phones?.length">{{ segment.sample_phones.join('、') }}</small>
        <button
          type="button"
          :disabled="draftLoading === segment.key || segment.count === 0"
          @click="makeDraft(segment.key)"
        >
          {{ segment.count === 0 ? '暂无顾客' : '生成草稿' }}
        </button>
      </article>
    </div>
    <p v-else class="muted">正在读取分层人数…</p>

    <article v-if="draft" class="draft-card">
      <span class="eyebrow">结论卡</span>
      <h4>{{ draft.conclusion }}</h4>
      <div class="offer">
        {{ draft.title }} · 满{{ money(draft.threshold_cents) }}减{{ money(draft.discount_cents) }}
        <small>{{ draft.valid_days }}天有效 · {{ draft.recipient_count }}人</small>
      </div>
      <ol>
        <li v-for="action in draft.actions" :key="action">{{ action }}</li>
      </ol>
      <p class="note">{{ draft.note }} 数据口径：{{ draft.source }}。</p>
      <div class="actions">
        <button type="button" class="ghost" @click="draft = null">取消</button>
        <button type="button" class="primary" :disabled="!canConfirm || confirming" @click="confirmDraft">
          {{ confirming ? '发券中…' : '确认发券' }}
        </button>
      </div>
    </article>

    <p v-if="result" class="success">
      {{ result.already_issued ? '该草稿已发过券，未重复发放。' : `已发券 ${result.issued_count} 张。` }}
      {{ result.note }}
    </p>

    <div v-if="overview?.batches?.length" class="batches">
      <h4>最近批次复盘 <small>系统记录</small></h4>
      <article v-for="batch in overview.batches" :key="batch.batch_key" class="batch-card">
        <div>
          <strong>{{ batch.segment_name }} · {{ batch.title }}</strong>
          <small>{{ formatDate(batch.created_at) }} · 满{{ money(batch.threshold_cents) }}减{{ money(batch.coupon_amount_cents) }}</small>
        </div>
        <span>{{ reviewText(batch) }}</span>
        <small>未用 {{ batch.unused_count }} · 过期 {{ batch.expired_count }} · 作废 {{ batch.voided_count }} · 优惠 {{ money(batch.discount_cents) }}</small>
      </article>
    </div>
    <p v-if="overview" class="note">{{ overview.note }}</p>
  </section>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import {
  confirmCustomerSegmentCoupon,
  createCustomerSegmentCouponDraft,
  fetchCustomerSegmentCouponOverview
} from '../api/modules'
import {
  segmentCouponCanConfirm,
  segmentCouponDraftPayload,
  segmentCouponMoney,
  segmentCouponReviewText
} from '../utils/customerSegmentCoupon'

const overview = ref(null)
const draft = ref(null)
const result = ref(null)
const error = ref('')
const loading = ref(false)
const draftLoading = ref('')
const confirming = ref(false)
const canConfirm = computed(() => segmentCouponCanConfirm(draft.value))
const money = segmentCouponMoney
const reviewText = segmentCouponReviewText
const formatDate = (value) => (value ? new Date(value).toLocaleDateString('zh-CN') : '-')
const messageOf = (err, fallback) => err?.response?.data?.message || fallback

const loadOverview = async () => {
  loading.value = true
  error.value = ''
  try {
    const res = await fetchCustomerSegmentCouponOverview()
    overview.value = res.data || null
  } catch (err) {
    error.value = messageOf(err, '分层定向券暂不可用')
  } finally {
    loading.value = false
  }
}

const makeDraft = async (segment) => {
  draftLoading.value = segment
  error.value = ''
  result.value = null
  try {
    const res = await createCustomerSegmentCouponDraft({ segment })
    draft.value = res.data || null
  } catch (err) {
    error.value = messageOf(err, '生成草稿失败')
  } finally {
    draftLoading.value = ''
  }
}

const confirmDraft = async () => {
  if (!canConfirm.value) return
  confirming.value = true
  error.value = ''
  try {
    const res = await confirmCustomerSegmentCoupon(segmentCouponDraftPayload(draft.value))
    result.value = res.data || null
    draft.value = null
    await loadOverview()
  } catch (err) {
    error.value = messageOf(err, '发券失败，请重试')
  } finally {
    confirming.value = false
  }
}

onMounted(loadOverview)
</script>

<style scoped>
.segment-panel {
  display: grid;
  gap: 14px;
  padding: 16px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #fff;
}
header, .segment-head, .actions {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}
h3, h4 { margin: 2px 0 6px; color: #0f172a; }
p { margin: 0; }
.eyebrow { color: #2563eb; font-size: 12px; font-weight: 700; letter-spacing: .08em; }
header p, .note, .muted, small { color: #64748b; font-size: 12px; line-height: 1.6; }
.segment-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 10px;
}
.segment-card, .draft-card, .batch-card {
  display: grid;
  gap: 8px;
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #f8fafc;
}
.segment-head span { color: #2563eb; font-weight: 800; }
button {
  min-height: 36px;
  padding: 0 14px;
  border: 1px solid #bfdbfe;
  border-radius: 10px;
  background: #eff6ff;
  color: #1d4ed8;
  font-weight: 700;
  cursor: pointer;
}
button:disabled { opacity: .45; cursor: not-allowed; }
button.ghost { background: #fff; color: #475569; border-color: #cbd5e1; }
button.primary { background: #2563eb; border-color: #2563eb; color: #fff; }
.draft-card { background: #eff6ff; border-color: #bfdbfe; }
.offer { font-size: 18px; font-weight: 800; color: #0f172a; }
.offer small { display: block; font-weight: 500; }
ol { margin: 0; padding-left: 20px; color: #334155; line-height: 1.7; font-size: 13px; }
.actions { justify-content: flex-end; }
.error { color: #dc2626; }
.success { padding: 10px 12px; border-radius: 10px; background: #ecfdf5; color: #047857; font-size: 13px; line-height: 1.6; }
.batches { display: grid; gap: 8px; }
.batch-card { background: #fff; }
.batch-card div { display: flex; justify-content: space-between; gap: 10px; flex-wrap: wrap; }
@media (max-width: 640px) {
  .segment-panel { margin: 12px; padding: 14px; }
  .segment-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
