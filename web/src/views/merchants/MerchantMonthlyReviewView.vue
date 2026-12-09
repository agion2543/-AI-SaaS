<template>
  <div class="ops-report">
    <PageHeader v-if="!embedded" title="月度复盘" :description="data ? `${data.month} · 本店系统记录` : '本店系统记录'">
      <template #actions>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <div v-else class="monthly-toolbar">
      <span>{{ data ? `${data.month} · 本店系统记录` : '本店系统记录' }}</span>
      <div>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </div>
    </div>
    <template v-if="data">
      <section class="report-strip" aria-label="本月经营汇总">
        <div class="report-strip__main">
          <span>本月系统确认交易金额</span>
          <strong>{{ formatCents(data.trade_cents) }}</strong>
          <small v-if="data.trade_change_percent != null">环比上月 {{ data.trade_change_percent >= 0 ? '+' : '' }}{{ data.trade_change_percent.toFixed(1) }}%</small>
          <small v-else>暂无可比上月数据</small>
        </div>
        <div class="report-strip__metrics">
          <div><span>订单</span><strong>{{ data.order_count }} 单</strong><small>已确认收款订单</small></div>
          <div><span>客单价</span><strong>{{ formatCents(data.avg_order_cents) }}</strong><small>系统确认交易金额 ÷ 订单数</small></div>
          <div><span>新顾客</span><strong>{{ data.new_customers }} 人</strong><small>累计顾客 {{ data.customers }} 人</small></div>
          <div><span>沉睡顾客</span><strong>{{ data.dormant_customers }} 人</strong><small>进行中活动 {{ data.active_promotions }} 个</small></div>
        </div>
      </section>
      <div class="ops-grid2">
        <section class="ops-section">
          <div class="ops-section__head"><h3>近 6 个月走势</h3><small>交易金额 / 单量 / 客单价</small></div>
          <OpsTrendChart :labels="data.trend.map(p => p.month.slice(2))" :series="trendSeries" />
        </section>
        <section class="ops-section">
          <div class="ops-section__head"><h3>本月要处理的事</h3><small>按优先级</small></div>
          <div v-for="a in data.actions" :key="a.title" class="ops-action"><el-tag size="small" :type="a.priority === 'P0' ? 'danger' : 'warning'">{{ a.priority }}</el-tag><div><strong>{{ a.title }}</strong><p>{{ a.action }}（{{ a.evidence }}）</p></div></div>
          <p v-if="!data.actions?.length" class="ops-note">本月暂无需要优先处理的事，保持当前节奏。</p>
        </section>
      </div>
      <div class="ops-grid2">
        <section class="ops-section">
          <div class="ops-section__head"><h3>本月每天卖了多少</h3><small>颜色深浅 = 当天系统确认交易金额，点日期看明细</small></div>
          <OpsCalendarHeat :daily="data.daily || []" :format="formatCents" />
          <p class="ops-note">{{ data.detail_note }}</p>
        </section>
        <section class="ops-section">
          <div class="ops-section__head"><h3>时段与菜品</h3><small>系统记录</small></div>
          <div class="ops-list">
            <div v-for="s in data.time_slots" :key="s.label" class="ops-list__row"><span>{{ s.label }}</span><span>{{ formatCents(s.trade_cents) }} <small>{{ s.order_count }} 单</small></span></div>
          </div>
          <h4>卖得好的菜品</h4>
          <div class="ops-list">
            <div v-for="p in data.top_products" :key="p.name" class="ops-list__row"><span>{{ p.name }}</span><span>{{ p.quantity }} 份 <small>{{ formatCents(p.amount_cents) }}</small></span></div>
            <p v-if="!data.top_products?.length" class="ops-note">本月暂无菜品销量记录。</p>
          </div>
          <template v-if="data.slow_products?.length">
            <h4>本月没卖出的在售菜品</h4>
            <p class="ops-note">{{ data.slow_products.map(p => p.name).join('、') }}</p>
          </template>
        </section>
      </div>
      <section class="ops-section">
        <div class="ops-section__head"><h3>活动带来了多少订单</h3><small>按订单归因 · 团购为手工录入</small></div>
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
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import OpsTrendChart from '../../components/design/OpsTrendChart.vue'
import OpsCalendarHeat from '../../components/design/OpsCalendarHeat.vue'
import { fetchOpsMonthlyReview } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const props = defineProps({ embedded: { type: Boolean, default: false }, storeId: { type: Number, default: 0 } })
const loading = ref(false); const data = ref(null); const month = ref('')
const trendSeries = computed(() => [
  { name: '系统确认交易金额', color: '#2563eb', values: (data.value?.trend || []).map(p => p.trade_cents), format: formatCents },
  { name: '单量', color: '#f97316', values: (data.value?.trend || []).map(p => p.order_count), format: v => `${v} 单` },
  { name: '客单价', color: '#06b6d4', values: (data.value?.trend || []).map(p => p.avg_order_cents), format: formatCents }
])
const load = async () => { loading.value = true; try { const params = {}; if (month.value) params.month = month.value; if (props.storeId) params.store_id = props.storeId; const res = await fetchOpsMonthlyReview(params); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '月度复盘加载失败') } finally { loading.value = false } }
onMounted(load)
watch(() => props.storeId, load)
</script>
<style scoped>h4 { margin: 16px 0 4px; font-size: 14px; } .monthly-toolbar{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:16px;color:#64748b;font-size:13px}.monthly-toolbar>div{display:flex;gap:8px;flex-wrap:wrap}</style>
