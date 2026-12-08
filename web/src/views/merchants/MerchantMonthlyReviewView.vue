<template>
  <div class="ops-report">
    <PageHeader title="月度复盘" description="本店自有数据月报：结论、趋势、日历与动作。估算单独标注。">
      <template #actions>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <template v-if="data">
      <section class="ops-hero">
        <div><div class="ops-hero__eyebrow">Monthly Review · {{ data.month }}</div><h2>{{ data.conclusion }}</h2><p>健康分只与本店历史对比 · {{ data.source }}</p></div>
        <div class="ops-hero__rail">
          <div class="ops-hero__stat"><span>健康分</span><strong>{{ data.health_score }}</strong><small>{{ data.health_label }}</small></div>
          <div class="ops-hero__stat"><span>可回收（估算）</span><strong>{{ formatCents(data.recoverable_estimated_cents) }}</strong></div>
        </div>
      </section>
      <section class="ops-cards">
        <article class="ops-card"><span>到店流水</span><strong>{{ formatCents(data.trade_cents) }}</strong><small v-if="data.trade_change_percent != null">环比 {{ data.trade_change_percent.toFixed(1) }}%</small><small v-else>暂无可比上月</small></article>
        <article class="ops-card"><span>订单</span><strong>{{ data.order_count }} 单</strong><small>客单 {{ formatCents(data.avg_order_cents) }}</small></article>
        <article class="ops-card"><span>新顾客</span><strong>{{ data.new_customers }} 人</strong><small>累计顾客 {{ data.customers }} 人</small></article>
        <article class="ops-card"><span>沉睡顾客</span><strong>{{ data.dormant_customers }} 人</strong><small>进行中活动 {{ data.active_promotions }} 个</small></article>
      </section>
      <div class="ops-grid2">
        <section class="ops-section">
          <div class="ops-section__head"><h3>近 6 个月走势</h3><small>营业额 / 单量 / 客单价</small></div>
          <OpsTrendChart :labels="data.trend.map(p => p.month.slice(2))" :series="trendSeries" />
        </section>
        <section class="ops-section">
          <div class="ops-section__head"><h3>优先动作</h3><small>P0 先做</small></div>
          <div v-for="a in data.actions" :key="a.title" class="ops-action"><el-tag size="small" :type="a.priority === 'P0' ? 'danger' : 'warning'">{{ a.priority }}</el-tag><div><strong>{{ a.title }}</strong><p>{{ a.action }}（{{ a.evidence }}）</p></div></div>
          <p v-if="!data.actions?.length" class="ops-note">暂无优先动作，保持当前节奏。</p>
          <p class="ops-note">{{ data.recoverable_note }}</p>
        </section>
      </div>
      <div class="ops-grid2">
        <section class="ops-section">
          <div class="ops-section__head"><h3>本月日历</h3><small>颜色深浅=当天流水</small></div>
          <OpsCalendarHeat :daily="data.daily || []" :format="formatCents" />
          <p class="ops-note">{{ data.detail_note }}</p>
        </section>
        <section class="ops-section">
          <div class="ops-section__head"><h3>时段与菜品</h3><small>系统记录</small></div>
          <div class="ops-list">
            <div v-for="s in data.time_slots" :key="s.label" class="ops-list__row"><span>{{ s.label }}</span><span>{{ formatCents(s.trade_cents) }} <small>{{ s.order_count }} 单</small></span></div>
          </div>
          <h4>热销菜品</h4>
          <div class="ops-list">
            <div v-for="p in data.top_products" :key="p.name" class="ops-list__row"><span>{{ p.name }}</span><span>{{ p.quantity }} 份 <small>{{ formatCents(p.amount_cents) }}</small></span></div>
            <p v-if="!data.top_products?.length" class="ops-note">本月暂无菜品销量记录。</p>
          </div>
          <template v-if="data.slow_products?.length">
            <h4>本月零销量（在售）</h4>
            <p class="ops-note">{{ data.slow_products.map(p => p.name).join('、') }}</p>
          </template>
        </section>
      </div>
      <section class="ops-section">
        <div class="ops-section__head"><h3>活动与流水匹配</h3><small>按订单归因 · 团购为手工录入</small></div>
        <div class="ops-list">
          <div v-for="m in data.promotion_matches" :key="m.title" class="ops-list__row">
            <span>{{ m.title }} <small>{{ m.valid_from || '长期' }} ~ {{ m.valid_to || '长期' }} · {{ m.status }}</small></span>
            <span>{{ m.order_count }} 单 · {{ formatCents(m.trade_cents) }} <small>优惠 {{ formatCents(m.discount_cents) }}</small></span>
          </div>
          <p v-if="!data.promotion_matches?.length" class="ops-note">本月无活动记录。</p>
        </div>
      </section>
    </template>
    <el-empty v-else-if="!loading" description="月度复盘暂未加载" />
  </div>
</template>
<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import OpsTrendChart from '../../components/design/OpsTrendChart.vue'
import OpsCalendarHeat from '../../components/design/OpsCalendarHeat.vue'
import { fetchOpsMonthlyReview } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const loading = ref(false); const data = ref(null); const month = ref('')
const trendSeries = computed(() => [
  { name: '营业额', color: '#2563eb', values: (data.value?.trend || []).map(p => p.trade_cents), format: formatCents },
  { name: '单量', color: '#f97316', values: (data.value?.trend || []).map(p => p.order_count), format: v => `${v} 单` },
  { name: '客单价', color: '#06b6d4', values: (data.value?.trend || []).map(p => p.avg_order_cents), format: formatCents }
])
const load = async () => { loading.value = true; try { const res = await fetchOpsMonthlyReview(month.value ? { month: month.value } : {}); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '月度复盘加载失败') } finally { loading.value = false } }
onMounted(load)
</script>
<style scoped>h4 { margin: 16px 0 4px; font-size: 14px; }</style>
