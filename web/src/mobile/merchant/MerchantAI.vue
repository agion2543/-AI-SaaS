<template>
  <div class="merchant-ai">
    <SqTopBar title="营销工具" />
    <AiFirstNotice />
    <div class="entry-actions">
      <van-button type="primary" @click="router.push('/m/merchant/ai/chat')">问AI经营助手</van-button>
      <van-button @click="router.push('/m/merchant/tasks')">任务中心</van-button>
    </div>
    <DiagnosisDisclaimer class="disclaimer-spacing" />
    <section class="intro campaign">
      <div class="campaign-head"><strong>活动方案</strong><small>方法模板，非真实商家案例</small></div>
      <div class="playbooks" aria-label="运营打法">
        <button v-for="item in playbooks" :key="item.key" type="button" :class="{ active: selectedPlaybook === item.key }" @click="selectedPlaybook = item.key">{{ item.title }}</button>
      </div>
      <van-button type="primary" block :disabled="aiBusy" :loading="campaignLoading" @click="generateCampaign">生成活动方案</van-button>
      <article v-if="campaignPlan" class="plan">
        <header><strong>{{ campaignPlan.selected_playbook.title }}</strong><small v-if="campaignSourceLabel">{{ campaignSourceLabel }}<span v-if="campaignAsOfLabel"> · {{ campaignAsOfLabel }}</span></small></header>
        <p class="audience">{{ campaignPlanAudience(campaignPlan) }}</p>
        <div class="offer">满{{ formatCents(campaignPlan.coupon_suggestion.threshold_cents) }}减{{ formatCents(campaignPlan.coupon_suggestion.discount_cents) }}<small>{{ campaignPlan.coupon_suggestion.valid_days }}天有效 · 商家确认</small></div>
        <ol class="steps"><li v-for="(step, index) in campaignPlanSteps(campaignPlan)" :key="step"><span>{{ index + 1 }}</span>{{ step }}</li></ol>
        <div class="metrics"><div v-for="item in campaignPlanMetrics(campaignPlan)" :key="item.label"><strong>{{ item.value }}</strong><small>{{ item.label }}</small></div></div>
        <div class="poster"><small>海报文案</small><strong>{{ campaignPlan.poster_copy.headline }}</strong><span>{{ campaignPlan.poster_copy.subheadline }}</span><van-button size="small" type="primary" plain @click="copyPoster">复制海报文案</van-button></div>
        <div class="actions">
          <van-button type="primary" @click="router.push('/m/merchant/coupons')">查看优惠券</van-button>
          <van-button @click="copyPoster">复制文案</van-button>
        </div>
        <details class="detail">
          <summary>详细说明</summary>
          <p>{{ campaignPlan.goal }}。{{ campaignPlan.mechanic }}。</p>
          <p>{{ campaignPlan.explanation.text }}</p>
          <label v-for="step in campaignPlan.checklist" :key="step" class="check"><input type="checkbox" />{{ step }}</label>
          <small>复盘看：{{ campaignPlan.review_metrics.join('、') }}。{{ campaignPlan.note }}</small>
        </details>
      </article>
    </section>
    <div class="intro">
      <strong>异常分析与建议复盘</strong>
      <p>数字来自系统记录，异常判定为规则统计。系统不会自动改价、发消息或生成评价。</p>
      <div class="actions">
        <van-button size="small" @click="load(false)">刷新异常</van-button>
        <van-button size="small" type="primary" :disabled="aiBusy" :loading="explaining" @click="load(true)">生成解释</van-button>
      </div>
    </div>
    <van-loading v-if="loading" type="spinner" class="loading">加载中…</van-loading>
    <van-empty v-else-if="!review" description="异常分析暂未加载">
      <van-button type="primary" size="small" @click="load(false)">重新加载</van-button>
    </van-empty>
    <template v-else>
      <article v-for="item in review.anomalies" :key="item.key" class="card">
        <header>
          <strong>{{ item.title }}</strong>
          <van-tag :type="severityTag(item.severity)">{{ item.severity_name }}</van-tag>
        </header>
        <p>{{ item.evidence }}</p>
        <small>可能原因（规则推断，需核对）：{{ item.possible_causes.join('；') }}</small>
        <p><strong>下一步：</strong>{{ item.next_action }}</p>
        <small>{{ item.source }} · {{ item.analysis_source }}</small>
      </article>
      <article class="card explanation">
        <header>
          <strong>异常解释</strong>
          <small v-if="explanationSourceLabel">{{ explanationSourceLabel }}<span v-if="reviewAsOfLabel"> · {{ reviewAsOfLabel }}</span></small>
        </header>
        <p>{{ review.explanation.text }}</p>
      </article>
      <div class="section-title">建议执行后效果复盘</div>
      <van-empty v-if="!review.suggestion_reviews?.length" description="暂无已执行建议" />
      <article v-for="row in review.suggestion_reviews" :key="row.id" class="card">
        <header><strong>{{ row.title }}</strong><van-tag type="primary">{{ row.verdict_name }}</van-tag></header>
        <small>
          执行前7天 {{ row.before_order_count }} 单 / 净额 {{ formatCents(row.before_net_amount_cents) }}；
          执行后{{ row.observation_days }}天 {{ row.after_order_count }} 单 / 净额 {{ formatCents(row.after_net_amount_cents) }}
          （{{ row.metrics_source }} · {{ row.analysis_source }}，只能说明同期变化）
        </small>
        <small v-if="row.effect_note">商家备注（{{ row.effect_note_source }}）：{{ row.effect_note }}</small>
      </article>
      <p class="note">{{ review.note }}</p>
    </template>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import SqTopBar from '@/components/mobile/SqTopBar.vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { fetchOpsAnomalyReview, generateOpsCampaignPlan } from '@/api/modules'
import { formatCents } from '@/utils/aiCostControl'
import { campaignPlanAudience, campaignPlanMetrics, campaignPlanSteps } from '@/utils/campaignPlanPresentation'
import DiagnosisDisclaimer from '@/components/design/DiagnosisDisclaimer.vue'
import AiFirstNotice from '@/components/AiFirstNotice.vue'
import { aiAsOfLabel, aiSourceLabel, createAIInFlightGuard, describeAIError } from '@/utils/aiContract'

const router = useRouter()
const review = ref(null)
const loading = ref(false)
const explaining = ref(false)
const campaignLoading = ref(false)
const campaignPlan = ref(null)
const selectedPlaybook = ref('')
const aiGuard = createAIInFlightGuard()
const aiBusy = ref(false)
let aiRequestSeq = 0
const campaignSourceLabel = computed(() => aiSourceLabel(campaignPlan.value?.explanation))
const campaignAsOfLabel = computed(() => aiAsOfLabel(campaignPlan.value))
const explanationSourceLabel = computed(() => aiSourceLabel(review.value?.explanation))
const reviewAsOfLabel = computed(() => aiAsOfLabel(review.value))
const playbooks = [
  { key: 'opening', title: '开业/上新尝鲜', suitable: '新店、新品先试一次' },
  { key: 'off_peak', title: '淡时引流', suitable: '订单较少的时段' },
  { key: 'dormant_wake', title: '沉睡顾客唤醒', suitable: '老顾客31天未到店' },
  { key: 'add_on_combo', title: '加菜组合', suitable: '滞销商品可选加菜' },
]
async function generateCampaign() {
  if (!aiGuard.tryAcquire('campaign')) return
  aiBusy.value = true
  const seq = ++aiRequestSeq
  campaignLoading.value = true
  try {
    const res = await generateOpsCampaignPlan({ playbook_key: selectedPlaybook.value })
    if (seq !== aiRequestSeq) return
    campaignPlan.value = res?.data || null
    if (campaignPlan.value) selectedPlaybook.value = campaignPlan.value.selected_playbook.key
  } catch (err) {
    if (seq === aiRequestSeq) showToast(describeAIError(err, '生成活动方案失败').message)
  } finally {
    campaignLoading.value = false
    aiGuard.release('campaign')
    aiBusy.value = aiGuard.isBusy()
  }
}
async function copyPoster() {
  const copy = campaignPlan.value?.poster_copy
  if (!copy) return
  try { await navigator.clipboard.writeText(`${copy.headline}
${copy.subheadline}
${copy.cta}`); showToast('海报文案已复制') } catch { showToast('复制失败，请长按选择') }
}

function severityTag(severity) {
  if (severity === 'high') return 'danger'
  if (severity === 'medium') return 'warning'
  if (severity === 'none') return 'success'
  return 'primary'
}

async function load(explain) {
  if (explain && !aiGuard.tryAcquire('anomaly-explain')) return
  if (explain) { aiBusy.value = true; explaining.value = true }
  else loading.value = true
  const seq = explain ? ++aiRequestSeq : aiRequestSeq
  try {
    const res = await fetchOpsAnomalyReview(explain ? { explain: 1 } : {})
    if (explain && seq !== aiRequestSeq) return
    review.value = res?.data || null
  } catch (err) {
    showToast(describeAIError(err, '加载异常分析失败').message)
  } finally {
    loading.value = false
    explaining.value = false
    if (explain) {
      aiGuard.release('anomaly-explain')
      aiBusy.value = aiGuard.isBusy()
    }
  }
}

onMounted(() => load(false))
onBeforeUnmount(() => { aiRequestSeq += 1; aiGuard.release(); aiBusy.value = false })
</script>

<style scoped>
.merchant-ai { min-height: 100vh; background: #f7f8fa; padding: 0 0 24px; box-sizing: border-box; }
.merchant-ai > :not(.sq-topbar):not(.ai-first-notice) { margin-left: 12px; margin-right: 12px; }
.merchant-ai > .entry-actions { margin-top: 12px; }
.disclaimer-spacing { margin-bottom: 12px; }
.entry-actions { display: flex; gap: 12px; margin-bottom: 12px; }
.entry-actions .van-button { flex: 1; }
.intro, .card { background: #fff; border-radius: 12px; padding: 16px; margin-bottom: 12px; display: grid; gap: 8px; }
.intro p, .card p { margin: 0; color: #334155; font-size: 14px; line-height: 1.7; }
.card header { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.card small, .note { color: #64748b; font-size: 12px; line-height: 1.6; }
.actions { display: flex; gap: 12px; }
.loading { text-align: center; padding: 40px; }
.section-title { font-size: 15px; font-weight: 600; margin: 4px 4px 12px; }
.note { margin: 0 4px; }
.campaign-head { display: flex; justify-content: space-between; gap: 12px; align-items: baseline; }
.campaign-head small { color: #94a3b8; font-size: 12px; white-space: nowrap; }
.playbooks { display: flex; gap: 8px; overflow-x: auto; padding-bottom: 4px; scrollbar-width: none; }
.playbooks::-webkit-scrollbar { display: none; }
.playbooks button { flex: 0 0 auto; border: 1px solid #e2e8f0; background: #f8fafc; border-radius: 999px; padding: 8px 12px; color: #334155; font-size: 14px; }
.playbooks button.active { border-color: #2563eb; background: #2563eb; color: #fff; }
.plan { display: grid; gap: 12px; border-top: 1px solid #e2e8f0; padding-top: 12px; }
.plan header { display: flex; gap: 8px; align-items: center; }
.plan header strong { font-size: 17px; }
.audience { color: #64748b !important; font-size: 14px; }
.offer { display: grid; gap: 4px; background: #eff6ff; color: #1d4ed8; border-radius: 12px; padding: 12px; font-size: 20px; font-weight: 700; }
.offer small { color: #64748b; font-size: 12px; font-weight: 400; }
.steps { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin: 0; padding: 0; list-style: none; }
.steps li { display: grid; gap: 8px; justify-items: center; text-align: center; color: #334155; font-size: 12px; line-height: 1.4; }
.steps span { width: 22px; height: 22px; border-radius: 50%; background: #2563eb; color: #fff; display: grid; place-items: center; font-size: 12px; }
.metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.metrics div { display: grid; gap: 4px; text-align: center; background: #f8fafc; border-radius: 12px; padding: 8px 4px; }
.metrics strong { font-size: 15px; }
.metrics small { color: #94a3b8; font-size: 12px; }
.poster { display: grid; gap: 4px; border: 1px dashed #cbd5e1; border-radius: 12px; padding: 12px; }
.poster small { color: #94a3b8; }
.poster span { color: #64748b; font-size: 14px; }
.poster .van-button { justify-self: start; margin-top: 4px; }
.plan .actions .van-button { flex: 1; }
.detail { border-top: 1px solid #f1f5f9; padding-top: 8px; color: #475569; font-size: 14px; line-height: 1.6; }
.detail summary { color: #2563eb; cursor: pointer; }
.check { display: flex; gap: 8px; align-items: flex-start; padding: 4px 0; }
</style>
