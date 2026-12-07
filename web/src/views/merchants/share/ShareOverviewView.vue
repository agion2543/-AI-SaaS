<template>
  <div class="share-page">
    <PageHeader description="查看分享码请求、奖励券状态与系统记录的关联收款订单；以下计数口径与日期范围请以说明为准。">
      <template #actions>
        <el-date-picker
          v-model="dateRange"
          type="daterange"
          range-separator="至"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          value-format="YYYY-MM-DD"
          :clearable="false"
          @change="load"
        />
        <el-tag :type="config.enabled ? 'success' : 'info'" size="large">
          {{ config.enabled ? '活动已开启' : '活动未开启' }}
        </el-tag>
        <el-button @click="load">刷新数据</el-button>
      </template>
    </PageHeader>
    <ShareSubNav active="overview" />
    <el-skeleton :loading="firstLoading" animated>
    <section class="key-strip">
      <div class="key-featured">
        <span>关联付款金额</span>
        <strong>{{ yuan(animated.amount) }}</strong>
        <small>记录的付款时订单金额，尚未扣除后续退款</small>
      </div>
      <div class="key-rows">
        <div>
          <span>分享活动数</span>
          <strong>{{ animated.campaigns }}</strong>
          <small>筛选范围内创建的活动</small>
        </div>
        <div>
          <span>扫码请求</span>
          <strong>{{ animated.scans }}</strong>
          <small>有效分享码请求次数，不按顾客去重</small>
        </div>
        <div>
          <span>奖励券数量</span>
          <strong>{{ animated.coupons }}</strong>
          <small>筛选范围内创建的奖励券</small>
        </div>
        <div>
          <span>关联收款订单</span>
          <strong>{{ animated.conversions }}</strong>
          <small>已记录的分享码关联收款订单数，不等于新增顾客数</small>
        </div>
      </div>
    </section>
    </el-skeleton>
    <el-alert
      type="info"
      show-icon
      :closable="false"
      title="统计口径"
      description="日期范围按活动或奖励券创建时间筛选；活动计数是活动创建以来的累计值，扫码请求不去重。奖励券按创建日纳入，状态显示当前状态。关联付款金额按收款确认时的订单金额记录，不扣后续退款；关联记录写入失败时可能少计。以上数据不代表独立顾客、新客数、增量营收或利润，也不是财务结算报表。"
    />
    <section class="insight-grid">
      <el-card class="panel-card" shadow="never">
        <template #header>
          <div class="panel-title">
            <div>
              <h2>分享活动计数概览</h2>
            </div>
            <el-tag type="primary" effect="plain">所选创建日期的活动</el-tag>
          </div>
        </template>
        <div class="funnel">
          <div v-for="step in funnelSteps" :key="step.label" class="funnel-step">
            <div class="funnel-main">
              <span>{{ step.label }}</span>
              <strong>{{ step.value }}</strong>
            </div>
            <el-progress :percentage="step.percent" :stroke-width="12" :show-text="false" />
            <small>{{ step.tip }}</small>
          </div>
        </div>
      </el-card>

      <el-card class="panel-card" shadow="never">
        <template #header>
          <div>
            <h2>优惠券核销概览</h2>
          </div>
        </template>
        <div class="coupon-usage">
          <el-progress type="dashboard" :percentage="couponUsageRate" :width="154">
            <template #default="{ percentage }">
              <div class="usage-rate">{{ percentage }}%</div>
              <small>已核销</small>
            </template>
          </el-progress>
          <div class="usage-list">
            <div><span>未使用</span><strong>{{ stats.unused_coupon_count || 0 }}</strong></div>
            <div><span>已核销</span><strong>{{ stats.used_coupon_count || 0 }}</strong></div>
            <div><span>已过期</span><strong>{{ stats.expired_coupon_count || 0 }}</strong></div>
            <div><span>已作废</span><strong>{{ stats.voided_coupon_count || 0 }}</strong></div>
          </div>
        </div>
      </el-card>
    </section>
    <section class="table-grid">
      <el-card class="panel-card" shadow="never">
        <template #header>
          <div class="panel-title">
            <div>
              <h2>分享活动计数排行</h2>
            </div>
            <small>按已记录关联收款订单数、扫码请求数排序</small>
          </div>
        </template>
        <div class="table-scroll">
        <el-table v-loading="loading" :data="rankedCampaigns">
          <template #empty>
            <el-empty description="暂无分享活动，开启裂变活动并产生分享后自动统计">
              <el-button type="primary" @click="router.push('/merchant/share/settings')">去设置裂变活动</el-button>
            </el-empty>
          </template>
          <el-table-column label="排名" width="78">
            <template #default="{ $index }">#{{ $index + 1 }}</template>
          </el-table-column>
          <el-table-column prop="store.name" label="门店" min-width="140" />
          <el-table-column prop="poster_title" label="海报标题" min-width="180" show-overflow-tooltip />
          <el-table-column prop="customer_phone" label="分享人" min-width="130" />
          <el-table-column prop="scan_count" label="扫码请求" width="100" sortable />
          <el-table-column prop="lead_count" label="发券" width="90" sortable />
          <el-table-column prop="conversion_count" label="关联收款订单" width="130" sortable />
          <el-table-column label="关联付款金额" width="130" sortable>
            <template #default="{ row }">{{ yuan(row.conversion_amount || 0) }}</template>
          </el-table-column>
          <el-table-column prop="created_at" label="创建时间" min-width="160">
            <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
          </el-table-column>
        </el-table>
        </div>
      </el-card>

      <el-card class="panel-card" shadow="never">
        <template #header>
          <div>
            <h2>最近奖励券</h2>
          </div>
        </template>
        <div class="table-scroll">
        <el-table :data="coupons">
          <template #empty>
            <el-empty description="暂无奖励券，顾客通过分享领券后出现在这里">
              <el-button type="primary" plain @click="router.push('/merchant/coupons')">查看券包 / 核销</el-button>
            </el-empty>
          </template>
          <el-table-column prop="owner_phone" label="手机号" min-width="120" />
          <el-table-column prop="owner_type" label="类型" width="110">
            <template #default="{ row }">{{ ownerTypeText(row.owner_type) }}</template>
          </el-table-column>
          <el-table-column label="金额" width="100">
            <template #default="{ row }">{{ yuan(row.amount || 0) }}</template>
          </el-table-column>
          <el-table-column prop="status" label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="couponStatusType(row.status)" size="small">{{ couponStatusText(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="valid_to" label="有效期" min-width="150">
            <template #default="{ row }">{{ formatTime(row.valid_to) }}</template>
          </el-table-column>
        </el-table>
        </div>
      </el-card>
    </section>
  </div>
</template>

<script setup>
import { reactive, watch } from 'vue'
import { useMerchantShare } from './useMerchantShare.js'
import ShareSubNav from './ShareSubNav.vue'
import PageHeader from '../../../components/design/PageHeader.vue'
import { animateCountUp } from '../../../utils/countUp'

const {
  dateRange, config, load, stats, yuan, funnelSteps, couponUsageRate,
  rankedCampaigns, coupons, loading, firstLoading, formatTime, ownerTypeLabel,
  couponStatusType, couponStatusLabel, router
} = useMerchantShare()

// 原始码中文兜底：组合函数对未知类型/状态回传原码，展示层统一转中文。
const ownerTypeText = (value) => {
  const text = ownerTypeLabel(value)
  return /^[a-z][a-z0-9_]*$/i.test(text) ? '其他类型' : text
}
const couponStatusText = (value) => {
  const text = couponStatusLabel(value)
  return /^[a-z][a-z0-9_]*$/i.test(text) ? '其他状态' : text
}

// 关键数字 Count Up 入场（300ms，复用 utils/countUp.js）；金额仍用 yuan() 统一成 ¥ 格式。
const animated = reactive({ campaigns: 0, scans: 0, coupons: 0, conversions: 0, amount: 0 })
let countUpCancels = []
watch(stats, (next) => {
  countUpCancels.forEach((cancel) => cancel())
  countUpCancels = []
  const targets = [
    ['campaigns', Number(next?.total_campaigns || 0)],
    ['scans', Number(next?.scan_count || 0)],
    ['coupons', Number(next?.reward_coupon_count || 0)],
    ['conversions', Number(next?.conversion_count || 0)],
    ['amount', Number(next?.conversion_amount || 0)],
  ]
  targets.forEach(([key, to]) => {
    countUpCancels.push(animateCountUp({
      from: 0,
      to,
      onUpdate: (value) => { animated[key] = Math.round(value) },
    }))
  })
})
</script>

<style scoped src="./share.css"></style>
<style scoped>
/* UI V1 收尾覆盖：面板 12px 无阴影、宽表自身横向滚动（share.css 不在本批编辑范围） */
.share-page :deep(.panel-card),.share-page .key-strip{border-radius:12px;box-shadow:none}
.share-page .usage-list div{border-radius:12px}
.table-scroll{overflow-x:auto}
.share-page :deep(.el-date-editor){max-width:100%}
@media(max-width:720px){.share-page :deep(.el-date-editor){width:100%}}
</style>
