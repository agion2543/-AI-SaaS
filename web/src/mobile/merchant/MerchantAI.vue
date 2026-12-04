<template>
  <div class="merchant-ai">
    <van-nav-bar title="AI运营助手" left-arrow fixed placeholder @click-left="router.back()" />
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
import { fetchOpsAnomalyReview } from '@/api/modules'
import { formatCents } from '@/utils/aiCostControl'
import { opsExplanationLabel } from '@/utils/opsDashboard'

const router = useRouter()
const review = ref(null)
const loading = ref(false)
const explaining = ref(false)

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
</style>
