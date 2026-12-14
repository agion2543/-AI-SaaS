<template>
  <div class="dashboard-page">
    <PageHeader description="默认展示今日数据，可切换任意时间段，统一查看平台订阅收入、顾客交易流水、退款、商家排行、结算与审计。">
      <template #actions>
        <el-date-picker
          v-model="dateRange"
          type="daterange"
          unlink-panels
          range-separator="至"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          value-format="YYYY-MM-DD"
        />
        <el-button type="primary" :loading="loading" @click="load">查看</el-button>
        <el-button plain @click="useToday">今日</el-button>
      </template>
    </PageHeader>

    <el-skeleton v-if="loading && !Object.keys(dashboard).length" :rows="6" animated class="page-skeleton" />
    <el-alert v-else-if="loadError && !Object.keys(dashboard).length" type="error" :closable="false" show-icon title="运营总览加载失败" description="未取得真实接口数据，因此不展示估算数字。">
      <template #default><el-button size="small" plain @click="load">重试</el-button></template>
    </el-alert>
    <template v-else>
    <el-alert v-if="loadError" type="warning" :closable="false" show-icon :title="`运营总览刷新失败，以下为上次成功加载的数据（${rangeText} 区间）`" description="未取得本次真实接口数据，旧数据不冒充本次结果。">
      <template #default><el-button size="small" plain :loading="loading" @click="load">重试</el-button></template>
    </el-alert>
    <section class="summary-strip admin-summary-strip" aria-label="平台运营汇总">
      <article v-for="item in cards" :key="item.label" class="summary-strip__item">
        <div class="summary-strip__label">{{ item.label }}</div>
        <strong class="summary-strip__value">{{ item.value }}</strong>
        <p class="summary-strip__hint">{{ item.hint }}</p>
      </article>
    </section>


    <section v-if="hasActionItems" class="action-tiers" aria-label="平台行动排序">
      <div v-for="tier in actionTiers" :key="tier.key" v-show="tier.items.length" class="action-tier">
        <h3 class="action-tier__title" :class="`action-tier__title--${tier.key}`">{{ tier.label }}</h3>
        <div class="action-tier__items">
          <article v-for="item in tier.items" :key="item.key" class="action-item">
            <div class="action-item__main">
              <strong>{{ item.title }}</strong>
              <span>{{ item.value }}</span>
              <small>{{ item.note }}</small>
              <div v-if="item.merchants?.length" class="action-item__merchants">
                <el-button
                  v-for="m in item.merchants"
                  :key="m.merchant_id"
                  size="small"
                  plain
                  :disabled="!canMerchantDetail"
                  @click="router.push(`/admin/merchants/${m.merchant_id}`)"
                >{{ m.merchant_name }} · 商家详情</el-button>
              </div>
            </div>
            <el-button v-if="item.buttonText" size="small" :type="item.buttonType" plain @click="item.action">{{ item.buttonText }}</el-button>
          </article>
        </div>
      </div>
    </section>

    <DataPanel v-if="isSuperAdmin" title="平台销售（SaaS 自身）" description="只统计平台订阅销售，与全平台商家系统确认交易严格分开；订阅付费含人工确认，不等于渠道验收到账。">
      <template #actions>
        <el-radio-group v-model="salesPeriod" size="small" @change="loadPlatformSales">
          <el-radio-button value="day">今日</el-radio-button>
          <el-radio-button value="month">本月</el-radio-button>
        </el-radio-group>
      </template>
      <el-alert v-if="salesError" :type="platformSales ? 'warning' : 'error'" :closable="false" show-icon :title="platformSales ? `平台销售刷新失败，以下为上次成功加载的${salesLoadedPeriod === 'day' ? '今日' : '本月'}数据` : '平台销售加载失败'" description="未取得真实接口数据，不以 0 或暂无数据代替；总览其他区块不受影响。">
        <template #default><el-button size="small" plain :loading="salesLoading" @click="loadPlatformSales">重试平台销售</el-button></template>
      </el-alert>
      <template v-if="platformSales">
        <section class="summary-strip" aria-label="平台销售汇总">
          <article class="summary-strip__item summary-strip__item--hero">
            <div class="summary-strip__label">{{ salesLoadedPeriod === 'day' ? '今日' : '本月' }}订阅付费额</div>
            <strong class="summary-strip__value">{{ formatMoney(platformSales.subscription_paid_cents) }}</strong>
            <p class="summary-strip__hint">{{ platformSales.subscription_paid_count }} 单付费 · 含人工确认，非渠道到账</p>
          </article>
          <article class="summary-strip__item"><div class="summary-strip__label">{{ salesLoadedPeriod === 'day' ? '今日' : '本月' }}新增商家</div><strong class="summary-strip__value">{{ platformSales.new_merchants }} 家</strong><p class="summary-strip__hint">{{ salesLoadedPeriod === 'day' ? '今日' : '本月' }}新注册商家（与总览区间无关）</p></article>
          <article class="summary-strip__item"><div class="summary-strip__label">订阅中商家</div><strong class="summary-strip__value">{{ platformSales.active_subscriptions }} 家</strong><p class="summary-strip__hint">免费版 {{ platformSales.free_merchants }} 家</p></article>
          <article class="summary-strip__item"><div class="summary-strip__label">新增订阅单</div><strong class="summary-strip__value">{{ platformSales.subscription_orders_created }} 单</strong><p class="summary-strip__hint">含未付费订单</p></article>
        </section>
        <section class="chart-grid">
          <div>
            <h4 class="sales-subtitle">套餐档位销售占比（{{ salesLoadedPeriod === 'day' ? '今日' : '本月' }}付费额）</h4>
            <div class="donut-wrap">
              <div class="donut" :style="{ background: planDonutGradient }">
                <div class="donut-hole"><strong>{{ formatMoney(platformSales.subscription_paid_cents) }}</strong><span>{{ salesLoadedPeriod === 'day' ? '今日' : '本月' }}订阅付费额</span></div>
              </div>
              <div class="legend-list">
                <p v-if="!planSalesRows.length" class="empty-note">本期暂无订阅付费</p>
                <div v-for="item in planSalesRows" :key="item.plan_name + item.price_cents" class="legend-item">
                  <i :style="{ background: item.color }"></i>
                  <span>{{ item.plan_name }}<template v-if="item.price_cents">（{{ formatMoney(item.price_cents) }}）</template></span>
                  <strong>{{ item.paid_count }} 单 · {{ formatMoney(item.paid_cents) }}</strong>
                </div>
              </div>
            </div>
          </div>
          <div>
            <h4 class="sales-subtitle">{{ salesLoadedPeriod === 'day' ? '近 14 天' : '近 6 个月' }}订阅付费与新增商家</h4>
            <OpsTrendChart :labels="(platformSales.trend || []).map(p => p.label)" :series="salesTrendSeries" />
            <div class="sales-bars" aria-label="订阅付费额柱状图">
              <div v-for="point in platformSales.trend || []" :key="point.label" class="sales-bar" :title="`${point.label} 订阅付费 ${formatMoney(point.subscription_paid_cents)}（${point.subscription_paid_count || 0} 单）· 新增商家 ${point.new_merchants} 家`">
                <div class="sales-bar__fill" :style="{ height: `${salesBarHeight(point)}%` }"></div>
                <small>{{ point.label }}</small>
              </div>
            </div>
          </div>
        </section>
      </template>
      <el-skeleton v-else-if="salesLoading" :rows="3" animated />
      <el-empty v-else-if="!salesError" description="暂无平台销售数据" />
    </DataPanel>

    <DataPanel title="商家转化漏斗" description="各阶段为系统记录商家数，非同批商家严格漏斗，转化率为阶段间比值；无数据时显示 0，不估算。">
      <el-alert v-if="funnelError" :type="funnelLoaded ? 'warning' : 'error'" :closable="false" show-icon :title="funnelLoaded ? '转化漏斗刷新失败，以下为上次成功加载的数据' : '转化漏斗加载失败'" description="未取得真实接口数据，不以 0 或暂无数据代替；总览其他区块不受影响。">
        <template #default><el-button size="small" plain :loading="funnelLoading" @click="loadFunnel">重试转化漏斗</el-button></template>
      </el-alert>
      <el-skeleton v-if="funnelLoading && !funnelLoaded" :rows="3" animated />
      <template v-if="funnelLoaded">
      <div v-if="funnelStages.length" class="funnel-grid">
        <article v-for="stage in funnelStages" :key="stage.key"><span>{{ stage.label }}</span><strong>{{ stage.merchants }}</strong><small>转化率 {{ Number(stage.conversion_rate || 0).toFixed(1) }}%</small></article>
      </div>
      <el-empty v-else description="暂无转化漏斗数据" />
      <el-table v-if="hookSources.length" :data="hookSources" size="small" style="margin-top:12px">
        <el-table-column prop="label" label="钩子来源" min-width="110" />
        <el-table-column prop="impressions" label="曝光" width="80" />
        <el-table-column prop="clicks" label="点击" width="80" />
        <el-table-column prop="dismissals" label="关闭" width="80" />
        <el-table-column prop="subscription_views" label="订阅页" width="90" />
        <el-table-column prop="subscription_orders" label="订阅单" width="90" />
        <el-table-column label="点击率" width="90"><template #default="{ row }">{{ Number(row.click_rate || 0).toFixed(1) }}%</template></el-table-column>
        <el-table-column label="看页→下单" width="110"><template #default="{ row }">{{ Number(row.view_to_order_rate || 0).toFixed(1) }}%</template></el-table-column>
      </el-table>
      <p v-if="hookSources.length" class="funnel-note">曝光与订阅页按商家/来源/日去重；无数据来源显示 0，不估算。</p>
      <p v-else-if="funnelStages.length" class="funnel-note">暂无钩子来源数据，不估算曝光或转化。</p>
      </template>
    </DataPanel>

    <section class="chart-grid">
      <DataPanel title="流水结构（商家交易与平台订阅分开列示）" :description="`当前统计周期：${rangeText}`">
        <p class="funnel-note">区间流水参考（支付记录口径）：{{ formatMoney(rangeNetRevenue) }}，为订阅、交易与会员支付记录混合流水减区间成功退款，与环图分段不同源、非累计系统记录交易净额、非渠道到账。</p>
        <div class="donut-wrap">
          <div class="donut" :style="{ background: revenueDonutGradient }">
            <div class="donut-hole">
              <strong>{{ formatMoney(rangeRevenue) }}</strong>
              <span>区间流水</span>
            </div>
          </div>
          <div class="legend-list">
            <p v-if="!revenueMixRows.length" class="empty-note">暂无收入结构数据</p>
            <div v-for="item in revenueMixRows" :key="item.type" class="legend-item">
              <i :style="{ background: item.color }"></i>
              <span>{{ item.label }}</span>
              <strong>{{ formatMoney(item.amount) }}</strong>
            </div>
          </div>
        </div>
      </DataPanel>

      <DataPanel title="流水趋势" description="按日分开堆叠平台订阅付费与全平台商家系统确认交易，两者不是同一笔钱。">
        <div class="bar-chart">
          <div v-for="item in trendBars" :key="item.date" class="bar-item">
            <div class="bar-value">{{ formatCompactMoney(item.total) }}</div>
            <div class="stack-track">
              <div class="stack-fill merchant-fill" :style="{ height: `${item.merchantPercent}%` }"></div>
              <div class="stack-fill trade-fill" :style="{ height: `${item.tradePercent}%` }"></div>
            </div>
            <div class="bar-label">{{ shortDate(item.date) }}</div>
          </div>
          <el-empty v-if="!trendBars.length" description="暂无趋势数据">
            <el-button type="primary" @click="useToday">查看今日</el-button>
          </el-empty>
        </div>
      </DataPanel>
    </section>

    <DataPanel
      title="商家经营排行"
      description="交易额前 20 商家样本、所选区间口径，按交易额和订单数排序；样本外商家不在此列。"
     
    >
      <el-table :data="merchantOpsRows" empty-text="暂无商家经营数据">
        <el-table-column label="排名" width="80">
          <template #default="{ $index }">#{{ $index + 1 }}</template>
        </el-table-column>
        <el-table-column prop="merchant_name" label="商家" min-width="160" />
        <el-table-column prop="order_count" label="订单数" width="100" />
        <el-table-column label="系统记录交易额（区间）" width="170">
          <template #default="{ row }">{{ formatMoney(row.trade_amount) }}</template>
        </el-table-column>
        <el-table-column label="系统记录退款（区间）" width="160">
          <template #default="{ row }">{{ formatMoney(row.refund_amount) }}</template>
        </el-table-column>
        <el-table-column label="系统记录净额（区间）" width="170">
          <template #default="{ row }"><strong>{{ formatMoney(row.net_amount) }}</strong></template>
        </el-table-column>
        <el-table-column label="客单价" width="130">
          <template #default="{ row }">{{ formatMoney(row.avg_order_amount) }}</template>
        </el-table-column>
        <el-table-column label="接单率" width="120">
          <template #default="{ row }">{{ percent(row.accept_rate) }}</template>
        </el-table-column>
        <el-table-column label="取消率" width="120">
          <template #default="{ row }">
            <el-tag :type="row.cancel_rate > 0.3 ? 'danger' : 'info'">{{ percent(row.cancel_rate) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="风险" width="120">
          <template #default="{ row }">
            <el-tag :type="riskLevel(row).type">{{ riskLevel(row).label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'danger'">{{ merchantStatus(row.status) }}</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </DataPanel>

    <DataPanel title="商家风险预警" description="仅交易额前 20 商家样本、所选区间口径，按退款率、取消率、接单率、净额和冻结状态判断，非全平台风险总数。">
        <el-table :data="riskRows" empty-text="暂无异常商家">
          <el-table-column prop="merchant_name" label="商家" min-width="150" />
          <el-table-column label="等级" width="90">
            <template #default="{ row }">
              <el-tag :type="riskLevel(row).type">{{ riskLevel(row).label }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="order_count" label="订单" width="80" />
          <el-table-column label="退款率" width="100">
            <template #default="{ row }">
              <el-tag :type="row.refund_rate > 0.2 ? 'danger' : 'warning'">{{ percent(row.refund_rate) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="取消率" width="100">
            <template #default="{ row }">
              <el-tag :type="row.cancel_rate > 0.3 ? 'danger' : 'warning'">{{ percent(row.cancel_rate) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="原因" min-width="180">
            <template #default="{ row }">
              <div class="risk-tags">
                <el-tag v-for="tag in riskTags(row)" :key="tag" size="small" type="warning">{{ tag }}</el-tag>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="处理建议" min-width="200">
            <template #default="{ row }">{{ riskAdvice(row) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="160" fixed="right">
            <template #default="{ row }">
              <el-button v-if="canMerchantDetail" size="small" text type="primary" @click="router.push(`/admin/merchants/${row.merchant_id}`)">跟进</el-button>
            </template>
          </el-table-column>
        </el-table>
      </DataPanel>

    <el-collapse v-model="moreMetricsOpen" class="more-metrics">
      <el-collapse-item name="more">
        <template #title>
          <span class="more-metrics-title">更多指标<small>结算与退款巡检 · 商品与订单巡检 · 最近操作审计</small></span>
        </template>
        <div class="more-metrics-body">
          <DataPanel title="结算与退款巡检" description="把人工结算和退款记录放在首页，方便每天核对资金与售后状态。">
            <el-tabs>
              <el-tab-pane label="最近结算">
                <el-table :data="dashboard.settlement_patrol || []" empty-text="暂无结算记录">
                  <el-table-column prop="merchant_name" label="商家" min-width="130" />
                  <el-table-column prop="order_count" label="订单数" width="90" />
                  <el-table-column label="系统记录结算净额" width="150">
                    <template #default="{ row }">{{ formatMoney(row.net_amount_cents) }}</template>
                  </el-table-column>
                  <el-table-column label="状态" width="100">
                    <template #default="{ row }">
                      <el-tag :type="row.status === 'paid' ? 'success' : 'warning'">
                        {{ row.status === 'paid' ? '已付款' : '待付款' }}
                      </el-tag>
                    </template>
                  </el-table-column>
                </el-table>
              </el-tab-pane>
              <el-tab-pane label="最近退款（最近 8 条 · 不限区间）">
                <el-table :data="dashboard.refund_patrol || []" empty-text="暂无退款记录">
                  <el-table-column prop="refund_no" label="退款号" min-width="160" />
                  <el-table-column prop="merchant_name" label="商家" min-width="120" />
                  <el-table-column label="金额" width="110">
                    <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
                  </el-table-column>
                  <el-table-column label="状态" width="110">
                    <template #default="{ row }">{{ refundStatusLabel(row.status) }}</template>
                  </el-table-column>
                  <el-table-column prop="reason" label="原因" min-width="160" show-overflow-tooltip />
                </el-table>
              </el-tab-pane>
            </el-tabs>
          </DataPanel>
          <DataPanel title="平台商品 / 订单巡检" description="快速查看最近商品与订单，后续可接入投诉、异常支付和敏感词巡检。">
            <el-tabs>
              <el-tab-pane label="最近商品">
                <el-table :data="dashboard.product_patrol || []" empty-text="暂无商品">
                  <el-table-column prop="merchant_name" label="商家" min-width="120" />
                  <el-table-column prop="store_name" label="门店" min-width="120" />
                  <el-table-column prop="product_name" label="商品" min-width="140" />
                  <el-table-column label="价格" width="100">
                    <template #default="{ row }">{{ formatMoney(row.price) }}</template>
                  </el-table-column>
                  <el-table-column prop="status" label="状态" width="90" />
                </el-table>
              </el-tab-pane>
              <el-tab-pane label="最近订单">
                <el-table :data="dashboard.order_patrol || []" empty-text="暂无订单">
                  <el-table-column prop="order_no" label="订单号" min-width="180" />
                  <el-table-column prop="merchant_name" label="商家" min-width="120" />
                  <el-table-column prop="store_name" label="门店" min-width="120" />
                  <el-table-column label="金额" width="100">
                    <template #default="{ row }">{{ formatMoney(row.total_amount) }}</template>
                  </el-table-column>
                  <el-table-column prop="status" label="状态" width="100" />
                </el-table>
              </el-tab-pane>
            </el-tabs>
          </DataPanel>
          <DataPanel v-if="canAudit" title="最近操作审计" description="关键动作留痕，包括审核收款、开通订阅、冻结商家、退款售后等。">
            <template #actions>
              <el-button size="small" plain @click="router.push('/admin/audit-logs')">查看全部</el-button>
            </template>
            <el-table :data="dashboard.recent_audit_logs || []" empty-text="暂无审计记录">
              <el-table-column prop="actor_name" label="操作人" width="120" />
              <el-table-column prop="action" label="动作" min-width="150" />
              <el-table-column prop="target_name" label="对象" min-width="150" show-overflow-tooltip />
              <el-table-column label="时间" width="160">
                <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
              </el-table-column>
            </el-table>
          </DataPanel>
        </div>
      </el-collapse-item>
    </el-collapse>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchAdminConversionFunnel, fetchAdminPlatformReport, fetchDashboard } from '../../api/modules'
import OpsTrendChart from '../../components/design/OpsTrendChart.vue'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { useAuthStore } from '../../stores/auth'
import { adminPathAllowed } from '../../utils/adminNavigation.js'
import { createLatestRequestGuard } from '../../utils/latestRequest.js'

const router = useRouter()
const authStore = useAuthStore()
const isSuperAdmin = computed(() => authStore.isSuperAdmin)
const navContext = computed(() => ({ isSuperAdmin: authStore.isSuperAdmin, permissions: authStore.permissions }))
const canOrders = computed(() => adminPathAllowed('/admin/orders', navContext.value))
const canAudit = computed(() => adminPathAllowed('/admin/audit-logs', navContext.value))
const canMerchantDetail = computed(() => adminPathAllowed('/admin/merchants/1', navContext.value))
const now = new Date()
const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
const loading = ref(false)
const loadError = ref(false)
const moreMetricsOpen = ref([])
const dateRange = ref([today, today])
const dashboard = ref({})
const funnelStages = ref([])
const hookSources = ref([])
const salesPeriod = ref('day')
const platformSales = ref(null)
const funnelLoading = ref(false)
const funnelError = ref(false)
const funnelLoaded = ref(false)
const salesLoading = ref(false)
const salesError = ref(false)
const salesLoadedPeriod = ref('day')
let funnelSeq = 0
let salesSeq = 0
// P1-1: main request race guard + loaded-range binding. Only the latest
// request may apply; displayed data always carries its own query range.
const dashboardGuard = createLatestRequestGuard()
const loadedRange = ref(null)
const colors = ['#2563eb', '#16a34a', '#f97316', '#9333ea']
const load = async () => {
  const [start, end] = dateRange.value?.length === 2 ? dateRange.value : [today, today]
  const requestedRange = [start, end]
  loading.value = true
  // Keep the stale-data warning during retry; only a latest-request
  // success clears it. Old data keeps its own loadedRange label.
  await dashboardGuard.run(
    () => fetchDashboard({ start_date: start, end_date: end }),
    {
      onSuccess: (res) => {
        dashboard.value = res.data || {}
        loadedRange.value = requestedRange
        loadError.value = false
        // 子块独立成败：漏斗/平台销售失败不清空总览与彼此已成功取得的数据。
        void loadFunnel()
        void loadPlatformSales()
      },
      onError: () => { loadError.value = true },
      onSettled: () => { loading.value = false }
    }
  )
}

const loadFunnel = async () => {
  const seq = ++funnelSeq
  funnelLoading.value = true
  try {
    const funnel = (await fetchAdminConversionFunnel()).data || {}
    if (seq !== funnelSeq) return
    funnelStages.value = funnel.stages || []
    hookSources.value = funnel.hook_sources || []
    funnelLoaded.value = true
    funnelError.value = false
  } catch {
    if (seq === funnelSeq) funnelError.value = true
  } finally {
    if (seq === funnelSeq) funnelLoading.value = false
  }
}
const loadPlatformSales = async () => {
  if (!isSuperAdmin.value) { platformSales.value = null; return }
  const seq = ++salesSeq
  const requestedPeriod = salesPeriod.value
  salesLoading.value = true
  try {
    const data = (await fetchAdminPlatformReport({ period: requestedPeriod })).data || null
    if (seq !== salesSeq) return
    platformSales.value = data
    salesLoadedPeriod.value = requestedPeriod
    salesError.value = false
  } catch {
    if (seq === salesSeq) salesError.value = true
  } finally {
    if (seq === salesSeq) salesLoading.value = false
  }
}
const planSalesRows = computed(() => (platformSales.value?.plan_sales || []).map((item, index) => ({ ...item, color: colors[index % colors.length] })))
const planDonutGradient = computed(() => {
  const total = planSalesRows.value.reduce((sum, item) => sum + Number(item.paid_cents || 0), 0)
  if (!total) return 'conic-gradient(#e2e8f0 0 100%)'
  let cursor = 0
  return `conic-gradient(${planSalesRows.value.map((item) => { const start = cursor; const size = (Number(item.paid_cents || 0) / total) * 100; cursor += size; return `${item.color} ${start}% ${cursor}%` }).join(', ')})`
})
const salesTrendSeries = computed(() => [
  { name: '平台订阅付费额（含人工确认）', color: '#22c55e', values: (platformSales.value?.trend || []).map(p => p.subscription_paid_cents), format: formatMoney },
  { name: '新增商家', color: '#f97316', values: (platformSales.value?.trend || []).map(p => p.new_merchants), format: v => `${v} 家` }
])
const salesBarHeight = (point) => {
  const max = Math.max(...(platformSales.value?.trend || []).map(p => Number(p.subscription_paid_cents || 0)), 1)
  const v = Number(point.subscription_paid_cents || 0)
  return v > 0 ? Math.max(6, Math.round(v / max * 100)) : 2
}
const useToday = () => {
  dateRange.value = [today, today]
  load()
}

const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const formatCompactMoney = (value) => {
  const yuan = Number(value || 0) / 100
  return yuan >= 10000 ? `¥${(yuan / 10000).toFixed(1)}万` : `¥${yuan.toFixed(0)}`
}
const percent = (value) => `${Math.round(Number(value || 0) * 100)}%`
const shortDate = (date) => String(date || '').slice(5)
const refundStatusLabel = (status) => ({ success: '退款成功', processing: '处理中', pending_review: '待复核', unknown: '状态待确认', failed: '退款失败', rejected: '已驳回' }[status] || `未知状态（${status || '空'}）`)
const formatDate = (date) => date ? String(date).replace('T', ' ').slice(0, 19) : '-'

// Range label binds to the range the displayed data was actually loaded
// for, never to the (possibly changed) picker selection.
const rangeText = computed(() => {
  const range = loadedRange.value?.length === 2 ? loadedRange.value : (dateRange.value?.length === 2 ? dateRange.value : [today, today])
  return `${range[0]} 至 ${range[1]}`
})
const rangeRevenue = computed(() => Number(dashboard.value.range_revenue || 0))
// 区间流水参考 = 区间支付记录流水 − 区间成功退款（混合口径），与累计系统记录交易净额不是同一口径。
const rangeNetRevenue = computed(() => Number(dashboard.value.range_revenue || 0) - Number(dashboard.value.range_refund_amount || 0))

const cards = computed(() => [
  { label: '商家总数', value: dashboard.value.merchant_count || 0, hint: '平台入驻商家规模（主定义）' },
  { label: '累计订阅付费（含人工确认）', value: formatMoney(dashboard.value.platform_subscription_revenue), hint: '累计口径，含人工确认，非渠道到账' },
  { label: '累计商家系统确认交易', value: formatMoney(dashboard.value.customer_trade_revenue), hint: '累计口径，商家自身交易，非平台收入' },
  { label: '累计系统记录退款', value: formatMoney(dashboard.value.total_refund_amount), hint: '累计成功退款金额' },
  { label: '累计系统记录交易净额', value: formatMoney(dashboard.value.customer_trade_net), hint: '累计交易 − 累计系统记录退款' }
])


const revenueMixRows = computed(() => {
  const labelMap = {
    merchant_subscription: '平台订阅付费（区间，含人工确认）',
    store_order: '商家系统确认交易（区间，非平台收入）',
    user_membership: '用户会员充值'
  }
  return (dashboard.value.revenue_mix || []).map((item, index) => ({
    type: item.order_type || 'unknown',
    label: labelMap[item.order_type] || item.order_type || '其他收入',
    amount: Number(item.amount || 0),
    count: Number(item.count || 0),
    color: colors[index % colors.length]
  }))
})

const revenueDonutGradient = computed(() => {
  const total = revenueMixRows.value.reduce((sum, item) => sum + item.amount, 0)
  if (!total) return 'conic-gradient(#e2e8f0 0 100%)'
  let cursor = 0
  return `conic-gradient(${revenueMixRows.value.map((item) => {
    const start = cursor
    const size = (item.amount / total) * 100
    cursor += size
    return `${item.color} ${start}% ${cursor}%`
  }).join(', ')})`
})

const trendBars = computed(() => {
  const map = new Map()
  ;(dashboard.value.merchant_revenue_trend || []).forEach((item) => {
    map.set(item.date, { date: item.date, merchant: Number(item.amount || 0), trade: 0 })
  })
  ;(dashboard.value.store_order_trend || []).forEach((item) => {
    const row = map.get(item.date) || { date: item.date, merchant: 0, trade: 0 }
    row.trade = Number(item.amount || 0)
    map.set(item.date, row)
  })
  const list = Array.from(map.values()).sort((a, b) => String(a.date).localeCompare(String(b.date)))
  const max = Math.max(...list.map((item) => item.merchant + item.trade), 1)
  return list.map((item) => {
    const total = item.merchant + item.trade
    return {
      ...item,
      total,
      merchantPercent: Math.max(0, Math.round((item.merchant / max) * 100)),
      tradePercent: Math.max(total > 0 ? 6 : 0, Math.round((item.trade / max) * 100))
    }
  })
})

const merchantOpsRows = computed(() => (dashboard.value.merchant_ops || []).map((row) => {
  const orderCount = Number(row.order_count || 0)
  const acceptedCount = Number(row.accepted_count || 0)
  const closedCount = Number(row.closed_count || 0)
  const tradeAmount = Number(row.trade_amount || 0)
  const refundAmount = Number(row.refund_amount || 0)
  const netAmount = tradeAmount - refundAmount
  return {
    ...row,
    trade_amount: tradeAmount,
    refund_amount: refundAmount,
    net_amount: netAmount,
    avg_order_amount: Number(row.avg_order_amount || 0),
    accept_rate: orderCount ? acceptedCount / orderCount : 0,
    cancel_rate: orderCount ? closedCount / orderCount : 0,
    refund_rate: tradeAmount ? refundAmount / tradeAmount : 0,
    net_negative: netAmount < 0
  }
}).slice(0, 20))

const riskTags = (row) => {
  const tags = []
  const orderCount = Number(row.order_count || 0)
  if (row.status === 'suspended') tags.push('商家冻结')
  if (row.refund_rate > 0.2) tags.push('退款偏高')
  if (row.cancel_rate > 0.3) tags.push('取消偏高')
  if (orderCount >= 3 && row.accept_rate < 0.5) tags.push('接单偏低')
  if (row.net_negative || (Number(row.trade_amount || 0) > 0 && Number(row.net_amount || 0) <= 0)) tags.push('净额异常')
  if (!orderCount && row.status !== 'active') tags.push('状态待处理')
  return tags
}

const riskLevel = (row) => {
  const tags = riskTags(row)
  if (row.status === 'suspended' || row.refund_rate > 0.35 || row.cancel_rate > 0.5 || row.net_negative) {
    return { label: '高风险', type: 'danger', score: 3 }
  }
  if (tags.length >= 2 || row.refund_rate > 0.2 || row.cancel_rate > 0.3) {
    return { label: '中风险', type: 'warning', score: 2 }
  }
  if (tags.length) return { label: '观察', type: 'info', score: 1 }
  return { label: '正常', type: 'success', score: 0 }
}

const riskRows = computed(() => merchantOpsRows.value
  .filter((row) => riskLevel(row).score > 0)
  .sort((a, b) => riskLevel(b).score - riskLevel(a).score || Number(b.trade_amount || 0) - Number(a.trade_amount || 0)))

const actionTiers = computed(() => {
  const pendingCount = Number(dashboard.value.pending_settlement_count || 0)
  const highRisk = merchantOpsRows.value.filter((row) => riskLevel(row).score >= 3)
  const refundHigh = merchantOpsRows.value.filter((row) => row.refund_rate > 0.2)
  const immediate = []
  if (pendingCount > 0) {
    immediate.push({
      key: 'pending-settlements',
      title: '待付款结算单',
      value: `${pendingCount} 张 / ${formatMoney(dashboard.value.pending_settlement_amount)}`,
      note: isSuperAdmin.value
        ? '已生成的 status=pending 结算单累计存量（非未入结算订单）；入口为宽口径商家列表，进详情后处理'
        : '已生成的 status=pending 结算单累计存量（非未入结算订单）；当前账号无处理权限',
      buttonText: isSuperAdmin.value ? '去商家列表处理' : '',
      buttonType: 'primary',
      action: () => router.push('/admin/merchants?risk=settlement')
    })
  }
  if (highRisk.length) {
    immediate.push({
      key: 'high-risk',
      title: '高风险商家',
      value: `样本内 ${highRisk.length} 家`,
      note: `交易额前 20 商家样本、${rangeText.value} 区间口径，非全平台风险总数`,
      merchants: highRisk
    })
  }
  const watch = []
  if (refundHigh.length) {
    watch.push({
      key: 'refund-rate-high',
      title: '退款率偏高商家（>20%）',
      value: `样本内 ${refundHigh.length} 家`,
      note: `交易额前 20 商家样本、${rangeText.value} 区间口径；小额商家退款率易波动`,
      merchants: refundHigh
    })
  }
  const info = []
  if (isSuperAdmin.value && platformSales.value) {
    const periodLabel = salesLoadedPeriod.value === 'day' ? '今日' : '本月'
    if (Number(platformSales.value.new_merchants || 0) > 0) {
      info.push({ key: 'merchant-growth', title: '商家增长', value: `${periodLabel}新增 ${platformSales.value.new_merchants} 家`, note: `${periodLabel}新注册商家，与总览区间无关` })
    }
    if (Number(platformSales.value.subscription_paid_count || 0) > 0) {
      info.push({ key: 'subscription-paid', title: '订阅付费摘要', value: `${periodLabel} ${formatMoney(platformSales.value.subscription_paid_cents)} / ${platformSales.value.subscription_paid_count} 单`, note: `${periodLabel}口径，含人工确认，非渠道到账` })
    }
  }
  if (Number(dashboard.value.range_refund_count || 0) > 0) {
    info.push({
      key: 'range-refunds',
      title: '区间退款',
      value: `成功退款 ${formatMoney(dashboard.value.range_refund_amount)} · 全状态退款记录 ${dashboard.value.range_refund_count} 笔`,
      note: `${rangeText.value} 区间口径；金额为成功退款、数量为全状态记录，不代表异常`,
      buttonText: canOrders.value ? '去订单财务' : '',
      buttonType: 'warning',
      action: () => router.push('/admin/orders')
    })
  }
  if (canAudit.value && (dashboard.value.recent_audit_logs || []).length) {
    info.push({
      key: 'audit',
      title: '最近关键操作留痕',
      value: `${dashboard.value.recent_audit_logs.length} 条`,
      note: '关键动作审计记录',
      buttonText: '查看审计',
      buttonType: 'info',
      action: () => router.push('/admin/audit-logs')
    })
  }
  return [
    { key: 'immediate', label: '立即处理', items: immediate },
    { key: 'watch', label: '需关注', items: watch },
    { key: 'info', label: '普通信息', items: info }
  ]
})
const hasActionItems = computed(() => actionTiers.value.some((tier) => tier.items.length))

const merchantStatus = (status) => ({ pending: '待审核', active: '正常', suspended: '已冻结' }[status] || status || '-')
const riskAdvice = (row) => {
  if (row.status === 'suspended') return '先复核冻结原因，确认是否恢复营业或下线商家'
  if (row.refund_rate > 0.35 || row.net_negative) return '优先核对退款记录、顾客投诉和结算金额'
  if (row.cancel_rate > 0.5) return '联系商家确认商品上下架状态、营业时间和接单流程'
  if (row.refund_rate > 0.2) return '查看退款原因，必要时暂停活动投放'
  if (row.cancel_rate > 0.3) return '巡检订单取消原因，优化商品可售状态'
  if (Number(row.order_count || 0) >= 3 && row.accept_rate < 0.5) return '提醒商家及时接单，检查通知和人员排班'
  if (Number(row.order_count || 0) === 0) return '暂无订单，观察推广'
  return '正常观察'
}

onMounted(load)
</script>

<style scoped>
.dashboard-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  min-width: 0;
}

.more-metrics {
  border: 1px solid #dce8f5;
  border-radius: 12px;
  background: #fff;
  overflow: hidden;
}

.more-metrics :deep(.el-collapse-item__header) {
  padding: 0 20px;
  font-size: 16px;
  font-weight: 600;
  color: #0f172a;
}

.more-metrics :deep(.el-collapse-item__content) {
  padding: 0 20px 20px;
}

.more-metrics-body {
  display: grid;
  gap: 14px;
}

.more-metrics-title {
  display: flex;
  gap: 10px;
  align-items: baseline;
}

.more-metrics-title small {
  color: #64748b;
  font-size: 13px;
  font-weight: 400;
}

.chart-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}

.action-tiers{display:grid;gap:12px}
.action-tier{display:grid;gap:8px}
.action-tier__title{margin:0;font-size:15px}
.action-tier__title--immediate{color:#b91c1c}
.action-tier__title--watch{color:#b45309}
.action-tier__title--info{color:#475569}
.action-tier__items{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:12px}
.action-item{display:flex;justify-content:space-between;gap:12px;align-items:flex-start;padding:16px;border:1px solid #e2e8f0;border-radius:12px;background:#fff;box-shadow:none}
.action-item__main{display:grid;gap:4px}
.action-item__main span{font-size:20px;font-weight:700;color:#0f172a}
.action-item__main small{color:#64748b;line-height:1.55}
.action-item__merchants{display:flex;flex-wrap:wrap;gap:6px;margin-top:6px}
.risk-overview {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.risk-summary-card {
  display: grid;
  gap: 6px;
  min-height: 132px;
  padding: 18px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #fff;
  box-shadow: none;
}

.risk-summary-card span {
  color: #64748b;
  font-size: 12px;
  font-weight: 600;
}

.risk-summary-card strong {
  color: #0f172a;
  font-size: 28px;
  line-height: 1;
}

.risk-summary-card p {
  margin: 0;
  color: #1e293b;
  font-size: 14px;
  font-weight: 600;
}

.risk-summary-card small {
  color: #64748b;
  line-height: 1.55;
}

.risk-summary-card--danger {
  border-color: #fecaca;
  background: #fff;
}

.risk-summary-card--warning {
  border-color: #fed7aa;
  background: #fff;
}

.risk-summary-card--primary {
  border-color: #bfdbfe;
  background: #fff;
}

.risk-summary-card--safe {
  border-color: #bbf7d0;
  background: #fff;
}

.risk-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.chart-grid {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.donut-wrap {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: 24px;
  align-items: center;
}

.donut {
  width: 220px;
  height: 220px;
  display: grid;
  place-items: center;
  border-radius: 50%;
}

.donut-hole {
  width: 132px;
  height: 132px;
  display: grid;
  place-items: center;
  align-content: center;
  border-radius: 50%;
  background: #fff;
  border: 1px solid #e2e8f0;
}

.donut-hole strong {
  font-size: 22px;
}

.donut-hole span {
  color: #64748b;
  font-size: 13px;
}

.legend-list {
  display: grid;
  gap: 12px;
}

.legend-item {
  display: grid;
  grid-template-columns: auto 1fr auto;
  gap: 10px;
  align-items: center;
}

.legend-item i {
  width: 10px;
  height: 10px;
  border-radius: 50%;
}

.refund-line,
.net-line {
  padding-top: 8px;
  border-top: 1px solid #e2e8f0;
}

.bar-chart {
  display: flex;
  align-items: end;
  gap: 14px;
  min-height: 260px;
  overflow-x: auto;
}

.bar-item {
  min-width: 58px;
  display: grid;
  justify-items: center;
  gap: 8px;
}

.stack-track {
  width: 36px;
  height: 180px;
  display: flex;
  flex-direction: column-reverse;
  align-items: stretch;
  overflow: hidden;
  border-radius: 999px;
  background: #e2e8f0;
}

.stack-fill {
  width: 100%;
}

.merchant-fill {
  background: #2563eb;
}

.trade-fill {
  background: #22c55e;
}

.bar-value,
.bar-label {
  color: #475569;
  font-size: 12px;
  font-weight: 600;
}

@media (max-width: 860px) {
  .chart-grid {
    grid-template-columns: 1fr;
  }

  .donut-wrap {
    grid-template-columns: 1fr;
    justify-items: center;
  }
}

@media (min-width: 861px) and (max-width: 1380px) {
  .risk-overview {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
.funnel-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(130px,1fr));gap:12px}.funnel-grid article{padding:14px;border:1px solid #e5e7eb;border-radius:12px;display:grid;gap:4px}.funnel-grid strong{font-size:24px}.funnel-grid span,.funnel-grid small{color:#64748b}.funnel-note{margin:8px 0 0;color:#64748b;font-size:12px}
</style>

<style scoped>
.admin-summary-strip{border-radius:12px;box-shadow:none}
.admin-summary-strip .summary-strip__item{flex-basis:150px;padding:16px}
.admin-summary-strip .summary-strip__value{font-size:24px;overflow-wrap:anywhere}
.admin-summary-strip .summary-strip__item--hero .summary-strip__value{font-size:30px;color:#2563eb}
.dashboard-page :deep(.el-date-editor){max-width:min(340px,100%)}
.dashboard-page :deep(.el-table){width:100%}
.empty-note{margin:0;color:#64748b;font-size:13px}
@media(max-width:860px){.admin-summary-strip .summary-strip__item{flex-basis:42%}.admin-summary-strip .summary-strip__item--hero{flex-basis:100%}}

.sales-subtitle { margin: 4px 0 10px; font-size: 14px; }
.sales-bars { display: flex; align-items: flex-end; gap: 4px; height: 92px; margin-top: 12px; }
.sales-bar { flex: 1; min-width: 0; height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 4px; }
.sales-bar__fill { width: min(22px, 100%); border-radius: 5px 5px 2px 2px; background: #22c55e; }
.sales-bar small { color: #94a3b8; font-size: 10px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 100%; }
</style>
