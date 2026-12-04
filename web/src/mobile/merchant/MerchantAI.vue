<template>
  <div class="merchant-ai">
    <van-nav-bar title="AI运营助手" left-arrow fixed placeholder @click-left="router.back()" />
    <section class="intro campaign">
      <strong>AI运营活动方案</strong>
      <p>基于本店近30天真实聚合数据生成草稿。打法库为方法模板，非真实商家案例；不承诺流量或获客，商家确认后才创建活动。</p>
      <div class="playbooks">
        <button v-for="item in playbooks" :key="item.key" type="button" :class="{ active: selectedPlaybook === item.key }" @click="selectedPlaybook = item.key">
          <strong>{{ item.title }}</strong><small>{{ item.suitable }}</small>
        </button>
      </div>
      <small>方法模板，非真实商家案例</small>
      <van-button type="primary" block :loading="campaignLoading" @click="generateCampaign">生成活动方案</van-button>
      <article v-if="campaignPlan" class="plan">
        <header><strong>{{ campaignPlan.selected_playbook.title }}</strong><van-tag :type="campaignPlan.explanation.fallback ? 'warning' : 'success'">{{ campaignPlan.explanation.fallback ? '模板兜底' : '模型解释' }}</van-tag></header>
        <p><strong>下一步：</strong>确认优惠后去活动表单创建，系统不会自动发券或发消息。</p>
        <p>目标：{{ campaignPlan.goal }}</p>
        <p>玩法：{{ campaignPlan.mechanic }}</p>
        <p>优惠建议：满{{ formatCents(campaignPlan.coupon_suggestion.threshold_cents) }}减{{ formatCents(campaignPlan.coupon_suggestion.discount_cents) }}，{{ campaignPlan.coupon_suggestion.valid_days }}天内有效（商家确认）</p>
        <p>海报：{{ campaignPlan.poster_copy.headline }} · {{ campaignPlan.poster_copy.subheadline }}</p>
        <small>{{ campaignPlan.explanation.text }}</small>
        <ol><li v-for="step in campaignPlan.checklist" :key="step">{{ step }}</li></ol>
        <small>复盘看：{{ campaignPlan.review_metrics.join('、') }}</small>
        <div class="actions">
          <van-button size="small" type="primary" @click="router.push('/m/merchant/coupons')">查看优惠券</van-button>
          <van-button size="small" @click="copyPoster">复制海报文案</van-button>
        </div>
      </article>
    </section>
    <div class="intro">
      <strong>异常分析与建议复盘</strong>
      <p>数字来自系统记录，异常判定为规则统计；无模型时解释为模板兜底并明确标注。系统不会自动改价、发消息或生成评价。</p>
      <div class="actions">
        <van-button size="small" @click="load(false)">刷新异常</van-button>
        <van-button size="small" type="primary" :loading="explaining" @click="load(true)">生成解释</van-button>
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
          <van-tag :type="opsExplanationLabel(review.explanation) === '模型解释' ? 'success' : 'warning'">
            {{ opsExplanationLabel(review.explanation) }}
          </van-tag>
        </header>
        <p>{{ review.explanation.text }}</p>
        <small>来源：{{ review.explanation.source }}</small>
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
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { fetchOpsAnomalyReview, generateOpsCampaignPlan } from '@/api/modules'
import { formatCents } from '@/utils/aiCostControl'
import { opsExplanationLabel } from '@/utils/opsDashboard'

const router = useRouter()
const review = ref(null)
const loading = ref(false)
const explaining = ref(false)
const campaignLoading = ref(false)
const campaignPlan = ref(null)
const selectedPlaybook = ref('')
const playbooks = [
  { key: 'opening', title: '开业/上新尝鲜', suitable: '新店、新品先试一次' },
  { key: 'off_peak', title: '淡时引流', suitable: '订单较少的时段' },
  { key: 'dormant_wake', title: '沉睡顾客唤醒', suitable: '老顾客31天未到店' },
  { key: 'add_on_combo', title: '加菜组合', suitable: '滞销商品可选加菜' },
]
async function generateCampaign() {
  campaignLoading.value = true
  try {
    const res = await generateOpsCampaignPlan({ playbook_key: selectedPlaybook.value })
    campaignPlan.value = res?.data || null
    if (campaignPlan.value) selectedPlaybook.value = campaignPlan.value.selected_playbook.key
  } catch (err) {
    showToast(err?.response?.data?.message || '生成活动方案失败')
  } finally { campaignLoading.value = false }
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
  if (explain) explaining.value = true
  else loading.value = true
  try {
    const res = await fetchOpsAnomalyReview(explain ? { explain: 1 } : {})
    review.value = res?.data || null
  } catch (err) {
    showToast(err?.response?.data?.message || '加载异常分析失败')
  } finally {
    loading.value = false
    explaining.value = false
  }
}

onMounted(() => load(false))
</script>

<style scoped>
.merchant-ai { min-height: 100vh; background: #f7f8fa; padding: 12px 12px 24px; box-sizing: border-box; }
.intro, .card { background: #fff; border-radius: 12px; padding: 14px; margin-bottom: 12px; display: grid; gap: 8px; }
.intro p, .card p { margin: 0; color: #334155; font-size: 13px; line-height: 1.7; }
.card header { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.card small, .note { color: #64748b; font-size: 12px; line-height: 1.6; }
.actions { display: flex; gap: 10px; }
.loading { text-align: center; padding: 40px; }
.section-title { font-size: 15px; font-weight: 600; margin: 4px 2px 10px; }
.note { margin: 0 2px; }
.playbooks { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.playbooks button { text-align: left; border: 1px solid #e2e8f0; background: #f8fafc; border-radius: 10px; padding: 10px; display: grid; gap: 4px; color: #0f172a; }
.playbooks button.active { border-color: #2563eb; background: #eff6ff; }
.playbooks small { color: #64748b; line-height: 1.4; }
.plan { display: grid; gap: 8px; border-top: 1px solid #e2e8f0; padding-top: 10px; }
.plan header { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.plan ol { margin: 0; padding-left: 18px; color: #334155; font-size: 13px; line-height: 1.7; }
</style>
