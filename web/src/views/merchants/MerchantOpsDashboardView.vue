<template>
<div class="ops-dashboard">
<PageHeader description="查原因的地方：时段、排行、证据分级和同环比都在这里，概览只看今天。">
<template #actions>
<el-button type="primary" @click="refreshDashboard">刷新</el-button>
</template>
</PageHeader>

<DiagnosisDisclaimer />

<section v-if="healthCheck.items.length || healthPartialError" class="health-check" aria-labelledby="health-check-title">
<header>
<div><h2 id="health-check-title">本店体检 · Top3</h2><p>{{ healthCheck.conclusion }}</p></div>
<div class="health-tools"><el-tag type="info">只和本店历史对比</el-tag><el-button size="small" :loading="healthCheckLoading" @click="loadHealthCheck">刷新体检</el-button></div>
</header>
<el-alert v-if="healthPartialError" type="warning" show-icon :closable="false" title="部分体检数据未加载，结论只基于已加载部分，可点刷新体检重试。" />
<div v-if="healthCheckLoading && !healthCheck.items.length && healthCheck.state === 'unavailable'" class="skeleton-stack"><div class="motion-skeleton" style="height: 96px"></div></div>
<div v-else-if="healthCheck.items.length" class="health-grid">
<article v-for="(item, index) in healthCheck.items" :key="item.key" class="health-card">
<header><span class="health-rank">{{ index + 1 }}</span><strong>{{ item.title }}</strong><el-tag size="small" :type="opsAnomalySeverityType(item.severity)">{{ item.severityName }}</el-tag></header>
<p>{{ item.evidence }}</p>
<p class="health-action"><strong>动作：</strong>{{ item.action }}</p>
<footer><small>{{ item.scope }}</small><el-button text size="small" @click="openHealthDetail(item.tab)">看详情</el-button></footer>
</article>
</div>
<small class="health-scope">{{ healthCheck.scopeNote }}</small>
</section>

<div class="store-filter">
<span>门店</span>
<el-select v-model="selectedStoreId" clearable placeholder="全部门店" style="width: 200px" @change="onStoreChange">
<el-option v-for="st in stores" :key="st.id" :label="st.name" :value="st.id" />
</el-select>
<small>总览、日报、同环比、商品、月度复盘共用此筛选，后端校验门店归属。</small>
</div>
<el-tabs v-model="activeTab" class="page-card tabs" @tab-change="loadActiveTab">
<el-tab-pane label="顾客经营闭环" name="customer-loop">
<div v-if="customerLoopLoading" class="skeleton-stack"><div class="motion-skeleton" style="height: 120px"></div></div>
<div v-else-if="customerLoop" class="customer-loop">
<p class="hint">{{ customerLoop.note }}</p>
<div class="loop-grid">
<article><span>1 顾客分层</span><strong>{{ customerLoop.segments.total }} 人</strong><small>新客 {{ customerLoop.segments.new }} · 常客 {{ customerLoop.segments.regular }}<br>轻度 {{ customerLoop.segments.light }} · 中度 {{ customerLoop.segments.medium }} · 深度 {{ customerLoop.segments.deep }}</small></article>
<article><span>2 唤醒确认</span><strong>{{ customerLoop.wake.confirmed }} 次确认</strong><small>已自行联系 {{ customerLoop.wake.executed }} · 待确认 {{ customerLoop.wake.pending }} · 本轮忽略 {{ customerLoop.wake.ignored }}<br>系统不自动发送消息</small></article>
<article><span>3 优惠券效果</span><strong>{{ opsCouponRedemptionText(customerLoop.coupons) }}</strong><small>发放 {{ customerLoop.coupons.issued }} · 已用 {{ customerLoop.coupons.used }} · 未用 {{ customerLoop.coupons.unused }}<br>优惠 {{ formatCents(customerLoop.coupons.discount_amount_cents) }} · 用券订单 {{ formatCents(customerLoop.coupons.used_order_amount_cents) }}</small></article>
<article><span>4 活动目标与实际</span><strong>{{ customerLoop.campaign.latest_postmortem ? `${customerLoop.campaign.latest_postmortem.actual_orders} 单 / ${formatCents(customerLoop.campaign.latest_postmortem.actual_amount_cents)}` : '暂无复盘' }}</strong><small v-if="customerLoop.campaign.latest_target">目标 {{ customerLoop.campaign.latest_target.target_orders }} 单 / {{ formatCents(customerLoop.campaign.latest_target.target_amount_cents) }} / 新客 {{ customerLoop.campaign.latest_target.target_new_customers }} 人</small><small v-else>尚未设置活动目标</small></article>
<article><span>5 建议执行结果</span><strong>{{ customerLoop.suggestions.executed }} 条已完成</strong><small>待处理 {{ customerLoop.suggestions.pending }} · 已采纳 {{ customerLoop.suggestions.adopted }} · 已拒绝 {{ customerLoop.suggestions.ignored }}</small></article>
</div>
<section class="loop-records"><h3>最近唤醒记录</h3><p v-if="!customerLoop.wake.records?.length" class="empty-note">暂无记录，可到“沉睡顾客”页确认模板草稿。</p><div v-for="row in customerLoop.wake.records" :key="row.id" class="loop-record"><strong>{{ row.title }}</strong><el-tag size="small">{{ opsWakeStatusLabel(row.status) }}</el-tag><small>{{ formatLocalDateTime(row.updated_at) }}<span v-if="row.effect_note"> · {{ row.effect_note }}</span></small></div></section>
<section class="loop-records"><h3>最近建议结果</h3><p v-if="!customerLoop.suggestions.results?.length" class="empty-note">暂无已执行建议。</p><div v-for="row in customerLoop.suggestions.results" :key="row.id" class="loop-record"><strong>{{ row.title }}</strong><small>{{ opsSourceLabel(row.source) }}<span v-if="row.effect_note"> · {{ row.effect_note }}</span></small></div></section>
</div>
<div v-else class="empty-state"><strong>顾客经营闭环暂未加载</strong><el-button type="primary" @click="loadCustomerLoop">重新加载</el-button></div>
</el-tab-pane>
<el-tab-pane label="每日总结" name="daily">
<section class="unified" aria-label="经营总览统一口径">
<header>
<div><h2>经营分析</h2><p>{{ analytics ? `${analytics.start_date} 至 ${analytics.end_date} · 系统记录，交易按确认收款时间、退款按退款记录时间` : '统一指标口径：L1=L2+L0（渠道验证未接入），R1=R1-M+R1-U' }}</p></div>
<div class="unified-tools">
<el-radio-group v-model="analyticsPeriod" size="small" @change="loadAnalytics">
<el-radio-button value="today">今日</el-radio-button>
<el-radio-button value="week">本周</el-radio-button>
<el-radio-button value="month">本月</el-radio-button>
<el-radio-button value="custom">自定义</el-radio-button>
</el-radio-group>
<el-date-picker v-if="analyticsPeriod === 'custom'" v-model="analyticsRange" type="daterange" value-format="YYYY-MM-DD" start-placeholder="开始" end-placeholder="结束" style="width: 240px" @change="loadAnalytics" />
</div>
</header>
<div v-if="analyticsLoading" class="skeleton-stack"><div class="motion-skeleton" style="height: 96px"></div></div>
<template v-else-if="analytics">
<div class="unified-grid">
<article><span>系统确认交易金额 L1</span><strong>{{ formatCents(analytics.trade_cents) }}</strong><small>商家确认 L2 {{ formatCents(analytics.merchant_confirmed_cents) }} · 来源未核实 L0 {{ formatCents(analytics.unverified_cents) }} · 渠道验证 L3 未接入</small></article>
<article><span>有效订单 / 客单价</span><strong>{{ analytics.order_count }} 单</strong><small>客单价 {{ analytics.order_count ? formatCents(analytics.avg_order_cents) : '暂无（无有效订单）' }} · 新顾客 {{ analytics.new_customers }} 人</small></article>
<article><span>系统记录退款 R1</span><strong>{{ formatCents(analytics.refund_cents) }}</strong><small>{{ analytics.refund_count }} 笔 · 商家登记 {{ formatCents(analytics.manual_refund_cents) }} · 来源未核实 {{ formatCents(analytics.unverified_refund_cents) }} · 渠道确认未接入</small></article>
<article><span>系统记录净额</span><strong>{{ formatCents(analytics.net_cents) }}</strong><small>L1−R1，不截断；非完整经营净收入、非计税凭证</small></article>
</div>
<p v-if="!analytics.order_count && !analytics.refund_count" class="empty-note">所选周期暂无有效交易与退款记录，数据不足，不以 0 推断经营情况。</p>
<div class="unified-cols">
<div>
<h3>每日明细（点日期看当日总结）</h3>
<div v-for="d in analytics.daily" :key="d.date" class="unified-day" @click="openAnalyticsDay(d.date)">
<span>{{ d.date }}</span>
<i :style="{ width: analyticsDayWidth(d) + '%' }"></i>
<strong>{{ formatCents(d.trade_cents) }}</strong>
<small>{{ d.order_count }} 单 · 退款 {{ formatCents(d.refund_cents) }} · 净额 {{ formatCents(d.net_cents) }}</small>
</div>
</div>
<div>
<h3>商品排行（同周期同门店）</h3>
<div v-for="pr in analytics.products" :key="pr.name" class="unified-product">
<span>{{ pr.name }}</span><strong>{{ formatCents(pr.amount_cents) }}</strong><small>{{ pr.quantity }} 份 · {{ pr.order_count }} 单</small>
</div>
<p v-if="!analytics.products?.length" class="empty-note">所选周期暂无商品销售明细。</p>
</div>
</div>
</template>
<div v-else class="empty-state"><strong>经营分析暂未加载</strong><el-button type="primary" @click="loadAnalytics">重新加载</el-button></div>
</section>
<div class="tab-tools">
<el-date-picker v-model="dailyDate" type="date" value-format="YYYY-MM-DD" placeholder="选择日期" @change="loadDaily" />
<el-button @click="loadDaily">查询</el-button>
</div>
<div v-if="dailyLoading" class="daily-skeleton">
<div class="motion-skeleton" style="min-height: 232px"></div>
<div class="skeleton-stack">
<div class="motion-skeleton" style="min-height: 48px"></div>
<div class="motion-skeleton" style="min-height: 48px"></div>
<div class="motion-skeleton" style="min-height: 48px"></div>
<div class="motion-skeleton" style="min-height: 48px"></div>
</div>
</div>
<div v-else-if="daily" class="daily-body">
<section class="daily-hero">
<div class="daily-chart">
<header>
<h2>当日渠道交易金额</h2>
<small>按渠道汇总，来源：系统记录</small>
</header>
<div v-if="daily.by_channel?.length" class="chart-bars">
<div v-for="row in daily.by_channel" :key="row.channel_name" class="chart-row">
<span class="chart-label">{{ row.channel_name }}</span>
<div class="chart-track"><i :style="{ width: channelBarWidth(row) + '%' }"></i></div>
<strong class="chart-value">{{ formatCents(row.amount_cents) }}</strong>
<small>{{ row.order_count }} 单</small>
</div>
</div>
<p v-else class="empty-note">当日暂无渠道交易记录。</p>
</div>
</section>
<section class="period-compare" aria-labelledby="period-compare-title">
<header>
<div><h2 id="period-compare-title">经营同环比</h2><p>{{ periodComparisons?.note || '与上一等长周期对比，上一周期为0时不计算涨跌百分比。' }}</p></div>
<el-button size="small" :loading="periodLoading" @click="loadPeriodComparisons">重试</el-button>
</header>
<el-alert v-if="periodError" type="warning" show-icon :closable="false" :title="periodError" />
<div v-if="periodComparisons?.periods?.length" class="period-grid">
<article v-for="period in periodComparisons.periods" :key="period.key" class="period-card">
<header><strong>{{ period.label }}</strong><small>{{ period.current_start_date }} 至 {{ period.current_end_date }}<br>对比 {{ period.previous_start_date }} 至 {{ period.previous_end_date }}</small></header>
<dl>
<div><dt>系统确认交易金额</dt><small :class="opsPeriodComparisonTone(period.trade_amount_cents)">{{ opsPeriodComparisonText(period.trade_amount_cents) }}</small></div>
<div><dt>系统记录净额</dt><small :class="opsPeriodComparisonTone(period.net_amount_cents)">{{ opsPeriodComparisonText(period.net_amount_cents) }}</small></div>
<div><dt>订单</dt><small :class="opsPeriodComparisonTone(period.order_count)">{{ opsPeriodComparisonText(period.order_count) }}</small></div>
<div><dt>新顾客</dt><small :class="opsPeriodComparisonTone(period.new_customers)">{{ opsPeriodComparisonText(period.new_customers) }}</small></div>
<div><dt>退款</dt><small :class="opsPeriodComparisonTone(period.refund_amount_cents, { lowerIsBetter: true })">{{ opsPeriodComparisonText(period.refund_amount_cents) }}</small></div>
</dl>
</article>
</div>
<p v-else-if="!periodLoading" class="empty-note">同环比数据暂未加载，可点击重试。</p>
</section>
<div v-if="daily.manual_redemption_count || daily.manual_redemption_amount_cents" class="manual-block">
<strong>抖音团购手工核销</strong>
<span>核销 {{ daily.manual_redemption_count }} 笔 / {{ formatCents(daily.manual_redemption_amount_cents) }}</span>
<small>来源：{{ daily.manual_redemption_source }}（来客核销后人工登记）</small>
<p>{{ daily.douyin_note }}</p>
</div>
</div>
<div v-else class="empty-state">
<strong>当日总结暂无数据</strong>
<p>所选日期可能还没有有效交易，或数据尚未生成。</p>
<el-button type="primary" @click="loadDaily">重新加载</el-button>
</div>
</el-tab-pane>

<el-tab-pane label="月度复盘" name="monthly" lazy>
<MerchantMonthlyReviewView embedded :store-id="selectedStoreId || 0" />
</el-tab-pane>

<el-tab-pane label="活动复盘" name="postmortem">
<div v-if="postmortemLoading" class="skeleton-stack">
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
</div>
<div v-else>
<div v-if="!postmortems.length" class="empty-state">
<strong>暂无复盘</strong>
<p>先给活动设目标，活动结束后来这里生成复盘。</p>
<el-button type="primary" @click="loadPostmortems">重新加载</el-button>
</div>
<article v-for="(row, index) in postmortems" :key="row.id" class="postmortem motion-stagger-item" :style="{ '--stagger-delay': Math.min(index, 4) * 50 + 'ms' }">
<header>
<strong>{{ row.campaign_type === 'promotion' ? '优惠活动' : '分享裂变' }}（编号 {{ row.campaign_id }}）</strong>
<span>{{ formatLocalDate(row.period_start) }} ~ {{ formatLocalDate(row.period_end) }}</span>
<el-tag :type="opsDeviationType(row.actual_amount_cents, row.target_amount_cents)">{{ opsDeviationText(row.actual_amount_cents, row.target_amount_cents) }}</el-tag>
</header>
<div class="compare">
<span>目标：{{ row.target_orders }} 单 / {{ formatCents(row.target_amount_cents) }}</span>
<span>实际：{{ row.actual_orders }} 单 / {{ formatCents(row.actual_amount_cents) }} / 新客 {{ row.actual_new_customers }} 人</span>
</div>
<p v-if="row.conclusion">{{ row.conclusion }}</p>
<small>实际值只统计可归因到该活动的已支付订单（优惠活动按订单活动标记，分享裂变按分享码或所用奖励券归属），无归因标记的订单不计入；生成后不再重算。</small>
</article>
</div>

<el-divider>生成复盘</el-divider>
<el-form :model="postmortemForm" label-width="90px" class="inline-form">
<el-form-item label="活动类型">
<el-select v-model="postmortemForm.campaign_type">
<el-option label="优惠活动" value="promotion" />
<el-option label="分享裂变" value="share_campaign" />
</el-select>
</el-form-item>
<el-form-item label="活动编号"><el-input-number v-model="postmortemForm.campaign_id" :min="1" /></el-form-item>
<el-form-item label="开始日期"><el-date-picker v-model="postmortemForm.period_start" type="date" value-format="YYYY-MM-DD" /></el-form-item>
<el-form-item label="结束日期"><el-date-picker v-model="postmortemForm.period_end" type="date" value-format="YYYY-MM-DD" /></el-form-item>
<el-form-item label="复盘结论"><el-input v-model="postmortemForm.conclusion" type="textarea" :rows="2" placeholder="写一句结论，例如：权益力度不够，下轮换成第二件半价再试。" /></el-form-item>
<el-button type="primary" :loading="generatingPostmortem" @click="generatePostmortem">生成活动复盘</el-button>
</el-form>

<el-divider>活动目标</el-divider>
<div v-if="!targets.length" class="empty-state">
<strong>暂无目标</strong>
<p>先在下方填一个活动目标，复盘时按目标对比实际。</p>
</div>
<el-table v-else :data="targets" style="width: 100%">
<el-table-column label="活动" width="140">
<template #default="{ row }">{{ row.campaign_type === 'promotion' ? '优惠活动' : '分享裂变' }}（编号 {{ row.campaign_id }}）</template>
</el-table-column>
<el-table-column label="周期" width="210">
<template #default="{ row }">{{ formatLocalDate(row.period_start) }} ~ {{ formatLocalDate(row.period_end) }}</template>
</el-table-column>
<el-table-column prop="target_orders" label="目标单数" width="90" />
<el-table-column label="目标交易额" width="130">
<template #default="{ row }">{{ formatCents(row.target_amount_cents) }}</template>
</el-table-column>
<el-table-column prop="target_new_customers" label="目标新客" width="90" />
</el-table>
<el-form :model="targetForm" label-width="90px" class="inline-form target-form">
<el-form-item label="活动类型">
<el-select v-model="targetForm.campaign_type">
<el-option label="优惠活动" value="promotion" />
<el-option label="分享裂变" value="share_campaign" />
</el-select>
</el-form-item>
<el-form-item label="活动编号"><el-input-number v-model="targetForm.campaign_id" :min="1" /></el-form-item>
<el-form-item label="开始日期"><el-date-picker v-model="targetForm.period_start" type="date" value-format="YYYY-MM-DD" /></el-form-item>
<el-form-item label="结束日期"><el-date-picker v-model="targetForm.period_end" type="date" value-format="YYYY-MM-DD" /></el-form-item>
<el-form-item label="目标单数"><el-input-number v-model="targetForm.target_orders" :min="0" /></el-form-item>
<el-form-item label="目标交易额（元）"><el-input-number v-model="targetForm.target_amount_yuan" :min="0" :precision="2" /></el-form-item>
<el-form-item label="目标新客"><el-input-number v-model="targetForm.target_new_customers" :min="0" /></el-form-item>
<el-button type="primary" :loading="savingTarget" @click="saveTarget">保存目标</el-button>
</el-form>
</el-tab-pane>

<el-tab-pane label="商品体检" name="product">
<div class="tab-tools">
<el-select v-model="healthDays" @change="loadProductHealth">
<el-option :value="7" label="近 7 天" />
<el-option :value="30" label="近 30 天" />
<el-option :value="90" label="近 90 天" />
</el-select>
<el-button @click="loadProductHealth">刷新</el-button>
<small class="hint">按订单商品明细汇总，来源：{{ health?.source || '系统记录' }}</small>
</div>
<div v-if="healthLoading" class="skeleton-stack">
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
</div>
<div v-else-if="!health?.rows?.length" class="empty-state">
<strong>窗口期内暂无商品销售数据</strong>
<p>换一个更长的时间窗口，或等有订单后再查看。</p>
<el-button type="primary" @click="loadProductHealth">重新加载</el-button>
</div>
<el-table v-else :data="health.rows" style="width: 100%">
<el-table-column prop="product_name" label="商品" />
<el-table-column prop="quantity" label="销量" width="80" />
<el-table-column label="交易金额" width="130">
<template #default="{ row }">{{ formatCents(row.amount_cents) }}</template>
</el-table-column>
<el-table-column label="最后售出" width="120"><template #default="{ row }">{{ formatLocalDate(row.last_sold_at, '暂无销售') }}</template></el-table-column>
<el-table-column label="体检" width="100">
<template #default="{ row }"><el-tag :type="opsProductStatusType(row.status)">{{ row.status_name }}</el-tag></template>
</el-table-column>
<el-table-column prop="suggestion" label="建议" min-width="260" />
</el-table>
</el-tab-pane>

<el-tab-pane label="沉睡顾客" name="dormant">
<div v-if="dormantLoading" class="skeleton-stack">
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
</div>
<div v-else-if="dormant" class="dormant-body">
<p class="hint">按最后一次有效交易的距今天数分层；手机号仅展示打码抽样。唤醒草稿是模板文案，供商家自己发给顾客，内权益由商家填写。</p>
<div v-for="(tier, index) in dormant.tiers" :key="tier.tier" class="tier-card motion-stagger-item" :style="{ '--stagger-delay': Math.min(index, 4) * 50 + 'ms' }">
<header>
<strong>{{ tier.tier_name }}</strong>
<span>{{ tier.count }} 人</span>
</header>
<small v-if="tier.sample_phones?.length">抽样：{{ tier.sample_phones.join('、') }}</small>
<small v-else>本层暂无顾客。</small>
<p>{{ tier.draft }}</p>
<div class="tier-actions">
<el-tag type="info">{{ tier.draft_source }}</el-tag>
<el-button size="small" @click="copyText(tier.draft)">复制草稿</el-button>
<el-button v-if="tier.count" size="small" :loading="wakeRecording === tier.tier" @click="recordWake(tier, 'confirmed')">记录已确认</el-button>
<el-button v-if="tier.count" size="small" type="primary" :loading="wakeRecording === tier.tier" @click="recordWake(tier, 'executed')">记录已自行联系</el-button>
<el-button v-if="tier.count" size="small" :loading="wakeRecording === tier.tier" @click="recordWake(tier, 'ignored')">本轮忽略</el-button>
</div>
</div>
</div>
<div v-else class="empty-state">
<strong>沉睡顾客数据暂未加载</strong>
<p>可能是接口暂时不可用，重新加载一次试试。</p>
<el-button type="primary" @click="loadDormant">重新加载</el-button>
</div>
</el-tab-pane>

<el-tab-pane label="内容脚本" name="content">
<div class="tab-tools">
<el-select v-model="scriptScenario">
<el-option label="新品上市" value="new_dish" />
<el-option label="促销活动" value="promotion" />
<el-option label="门店故事" value="store_story" />
<el-option label="节日问候" value="festival" />
</el-select>
<el-button type="primary" :disabled="aiBusy" :loading="scriptLoading" @click="loadContentScript">生成脚本</el-button>
<small class="hint">只写商家自己账号的宣传脚本，不写顾客评价、不编销量价格。</small>
</div>
<div v-if="!script" class="empty-state">
<strong>还没有生成脚本</strong>
<p>选一个场景，点“生成脚本”，生成一份可直接用的脚本。</p>
<el-button type="primary" :disabled="aiBusy" :loading="scriptLoading" @click="loadContentScript">生成脚本</el-button>
</div>
<div v-else class="script-body">
<header>
<strong>{{ script.title }}</strong>
<small v-if="scriptSourceLabel">{{ scriptSourceLabel }}</small>
</header>
<p class="hook">{{ script.hook }}</p>
<ol>
<li v-for="(line, i) in script.lines" :key="i">{{ line }}</li>
</ol>
<p class="caption">发布文案：{{ script.caption }}</p>
<el-button size="small" @click="copyText(script.lines.join('\n') + '\n' + script.caption)">复制脚本</el-button>
</div>
</el-tab-pane>

<el-tab-pane label="AI运营方案" name="campaign">
<div class="campaign-tools">
<div class="playbook-chips" aria-label="运营打法">
<button v-for="item in campaignPlaybookOptions" :key="item.key" type="button" :class="{ active: campaignPlaybook === item.key }" @click="campaignPlaybook = item.key">{{ item.title }}</button>
</div>
<el-button type="primary" :disabled="aiBusy" :loading="campaignLoading" @click="generateCampaignPlan">生成活动方案</el-button>
<small class="hint">方法模板，非真实商家案例 · 商家确认后创建</small>
</div>
<div v-if="campaignPlan" class="campaign-plan">
<article class="campaign-card">
<header><strong>{{ campaignPlan.selected_playbook.title }}</strong><small v-if="campaignSourceLabel">{{ campaignSourceLabel }}<span v-if="campaignAsOfLabel"> · {{ campaignAsOfLabel }}</span></small></header>
<p class="campaign-audience">{{ campaignPlanAudience(campaignPlan) }}</p>
<div class="campaign-offer">满{{ formatCents(campaignPlan.coupon_suggestion.threshold_cents) }}减{{ formatCents(campaignPlan.coupon_suggestion.discount_cents) }}<small>{{ campaignPlan.coupon_suggestion.valid_days }}天有效 · 商家确认</small></div>
<ol class="campaign-steps"><li v-for="(step, index) in campaignPlanSteps(campaignPlan)" :key="step"><span>{{ index + 1 }}</span>{{ step }}</li></ol>
<div class="campaign-metrics"><div v-for="item in campaignPlanMetrics(campaignPlan)" :key="item.label"><strong>{{ item.value }}</strong><small>{{ item.label }}</small></div></div>
<div class="campaign-actions"><el-button type="primary" @click="prefillCampaignPromotion">填入活动表单</el-button><el-button @click="copyText(campaignPlan.poster_copy.headline + '\n' + campaignPlan.poster_copy.subheadline + '\n' + campaignPlan.poster_copy.cta)">复制海报文案</el-button><el-button text @click="router.push('/merchant/coupons')">查看优惠券</el-button></div>
</article>
<article class="campaign-poster"><small>海报文案</small><strong>{{ campaignPlan.poster_copy.headline }}</strong><span>{{ campaignPlan.poster_copy.subheadline }}</span><el-button size="small" type="primary" plain @click="copyText(campaignPlan.poster_copy.headline + '\n' + campaignPlan.poster_copy.subheadline + '\n' + campaignPlan.poster_copy.cta)">一键复制</el-button></article>
<details class="campaign-detail">
<summary>详细说明与复盘指标</summary>
<p>{{ campaignPlan.goal }}。{{ campaignPlan.mechanic }}。</p>
<p>{{ campaignPlan.explanation.text }}</p>
<label v-for="step in campaignPlan.checklist" :key="step" class="campaign-check"><input type="checkbox" />{{ step }}</label>
<small>复盘看：{{ campaignPlan.review_metrics.join('、') }}。{{ campaignPlan.note }}</small>
<div class="playbook-methods"><article v-for="item in campaignPlan.playbooks" :key="item.key"><strong>{{ item.title }}</strong><small>{{ item.source }}</small><span>{{ item.method.join('；') }}</span></article></div>
</details>
</div>
<div v-else class="empty-state"><strong>还没有生成活动方案</strong><p>选一个打法，点“生成活动方案”。</p></div>
</el-tab-pane>

<el-tab-pane label="异常与复盘" name="anomaly">
<div class="tab-tools">
<el-button @click="loadAnomalyReview(false)">刷新异常</el-button>
<el-button type="primary" :disabled="aiBusy" :loading="anomalyExplaining" @click="loadAnomalyReview(true)">生成解释</el-button>
<small class="hint">数字来自系统记录，异常判定为规则统计。系统不会自动改价、发消息或生成评价。</small>
</div>
<div v-if="anomalyLoading" class="skeleton-stack"><div class="motion-skeleton" style="height: 72px"></div><div class="motion-skeleton" style="height: 72px"></div></div>
<div v-else-if="anomalyReview" class="anomaly-body">
<p class="hint">{{ anomalyReview.note }}</p>
<article v-for="item in anomalyReview.anomalies" :key="item.key" class="anomaly-card">
<header><strong>{{ item.title }}</strong><el-tag :type="opsAnomalySeverityType(item.severity)">{{ item.severity_name }}</el-tag><small>{{ item.source }} · {{ item.analysis_source }}</small></header>
<p>{{ item.evidence }}</p>
<small>可能原因（规则推断，需核对）：{{ item.possible_causes.join('；') }}</small>
<p><strong>下一步：</strong>{{ item.next_action }}</p>
</article>
<section class="anomaly-explanation">
<header><strong>异常解释</strong><small v-if="explanationSourceLabel">{{ explanationSourceLabel }}<span v-if="anomalyAsOfLabel"> · {{ anomalyAsOfLabel }}</span></small></header>
<p>{{ anomalyReview.explanation.text }}</p>
</section>
<section class="loop-records"><h3>建议执行后效果复盘</h3>
<p v-if="!anomalyReview.suggestion_reviews?.length" class="empty-note">暂无已执行建议。先到“建议执行”页采纳并执行一条建议，满7天后这里对比执行前后数字。</p>
<article v-for="row in anomalyReview.suggestion_reviews" :key="row.id" class="anomaly-card">
<header><strong>{{ row.title }}</strong><el-tag type="info">{{ row.verdict_name }}</el-tag></header>
<small>执行前7天 {{ row.before_order_count }} 单 / 净额 {{ formatCents(row.before_net_amount_cents) }}；执行后{{ row.observation_days }}天 {{ row.after_order_count }} 单 / 净额 {{ formatCents(row.after_net_amount_cents) }}（{{ row.metrics_source }} · {{ row.analysis_source }}，只能说明同期变化，不能认定为建议造成的因果结果）</small>
<small v-if="row.effect_note">商家备注（{{ row.effect_note_source }}）：{{ row.effect_note }}</small>
</article></section>
</div>
<div v-else class="empty-state"><strong>异常分析暂未加载</strong><el-button type="primary" @click="loadAnomalyReview(false)">重新加载</el-button></div>
</el-tab-pane>

<el-tab-pane label="建议执行" name="suggestions">
<div class="tab-tools">
<el-button type="primary" :loading="generatingSuggestions" @click="generateSuggestions">从数据生成建议</el-button>
<small class="hint">按商品体检、沉睡分层与复盘偏差生成待办；重复点击不会重复生成。</small>
</div>
<div v-if="suggestionsLoading" class="skeleton-stack">
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
<div class="motion-skeleton" style="height: 56px"></div>
</div>
<div v-else-if="!suggestions.length" class="empty-state">
<strong>暂无建议</strong>
<p>点“从数据生成建议”，按商品体检、沉睡分层与复盘偏差生成待办。</p>
<el-button type="primary" :loading="generatingSuggestions" @click="generateSuggestions">从数据生成建议</el-button>
</div>
<article v-for="(row, index) in suggestions" :key="row.id" class="suggestion motion-stagger-item" :style="{ '--stagger-delay': Math.min(index, 4) * 50 + 'ms' }">
<header>
<strong>{{ row.title }}</strong>
<el-tag :type="['executed','completed'].includes(row.status) ? 'success' : ['ignored','rejected'].includes(row.status) ? 'info' : ['adopted','in_progress'].includes(row.status) ? '' : 'warning'">{{ opsSuggestionStatusLabel(row.status) }}</el-tag>
</header>
<p>{{ opsVisibleText(row.content_snapshot) }}</p>
<small v-if="row.evidence_snapshot">证据：{{ row.evidence_snapshot }}<span v-if="row.evidence_period"> · 时间范围 {{ row.evidence_period }}</span></small>
<small v-else>证据：数据不足或历史建议未保存证据快照，请结合本店数据核对。</small>
<small>来源：{{ opsSourceLabel(row.source) }} · 生成时间 {{ formatLocalDateTime(row.created_at) }}</small>
<div v-if="['adopted','in_progress'].includes(row.status)" class="effect-row">
<el-input v-model="effectNotes[row.id]" placeholder="执行记录/反馈：例如已上架第二件半价（由商家填写，不代表因果效果）" />
</div>
<small v-if="row.merchant_feedback">商家反馈：{{ row.merchant_feedback }}</small>
<div class="suggestion-actions">
<el-button
v-for="action in opsNextSuggestionActions(row.status)"
:key="action.status"
size="small"
:type="action.status === 'adopted' ? 'primary' : ''"
@click="updateSuggestion(row, action.status)"
>{{ action.label }}</el-button>
<small v-if="row.effect_note">效果：{{ row.effect_note }}</small>
</div>
</article>
</el-tab-pane>
</el-tabs>
</div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
fetchOpsDailySummary,
fetchOpsAnalytics,
fetchMerchantStores,
fetchOpsPeriodComparisons,
fetchOpsProductHealth,
fetchOpsDormantCustomers,
fetchCustomerOpsLoop,
recordCustomerWakeConfirmation,
fetchOpsContentScript,
generateOpsSuggestions,
fetchOpsAnomalyReview,
generateOpsCampaignPlan,
fetchMerchantCampaignPostmortems,
fetchMerchantCampaignTargets,
createMerchantCampaignTarget,
createMerchantCampaignPostmortem,
fetchMerchantSuggestionExecutions,
updateMerchantSuggestionExecution,
} from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
import { formatLocalDate, formatLocalDateTime } from '../../utils/visibleDisplay'
import { animateCountUp } from '../../utils/countUp'
import PageHeader from '../../components/design/PageHeader.vue'
import DiagnosisDisclaimer from '../../components/design/DiagnosisDisclaimer.vue'
import MerchantMonthlyReviewView from './MerchantMonthlyReviewView.vue'
import { campaignPlanAudience, campaignPlanMetrics, campaignPlanSteps } from '../../utils/campaignPlanPresentation'
import { aiAsOfLabel, aiSourceLabel, createAIInFlightGuard, describeAIError } from '../../utils/aiContract'
import { runAIRequest } from '../../utils/aiRequestKey'
import {
opsDeviationText,
opsDeviationType,
opsProductStatusType,
opsSuggestionStatusLabel,
opsNextSuggestionActions,
opsSourceLabel,
opsVisibleText,
opsTodayDate,
opsPeriodComparisonText,
opsPeriodComparisonTone,
opsCouponRedemptionText,
opsWakeStatusLabel,
opsAnomalySeverityType,
opsHealthTop3,
} from '../../utils/opsDashboard'

const activeTab = ref('daily')
const dailyDate = ref(opsTodayDate())
const daily = ref(null)
const dailyLoading = ref(false)
const periodComparisons = ref(null)
const periodLoading = ref(false)
const periodError = ref('')
const postmortems = ref([])
const targets = ref([])
const postmortemLoading = ref(false)
const generatingPostmortem = ref(false)
const savingTarget = ref(false)
const health = ref(null)
const healthDays = ref(30)
const healthLoading = ref(false)
const dormant = ref(null)
const dormantLoading = ref(false)
const customerLoop = ref(null)
const customerLoopLoading = ref(false)
const wakeRecording = ref('')
const scriptScenario = ref('new_dish')
const script = ref(null)
const scriptLoading = ref(false)
const suggestions = ref([])
const suggestionsLoading = ref(false)
const generatingSuggestions = ref(false)
const effectNotes = reactive({})
const anomalyReview = ref(null)
const anomalyLoading = ref(false)
const anomalyExplaining = ref(false)
const anomalyError = ref('')
// 首屏体检的同环比单独按今天取，不随“每日总结”的日期选择变化；
// 异常复用 anomalyReview（本身即截至今天的近30天规则统计）。
const healthPeriodComparisons = ref(null)
const healthPeriodLoading = ref(false)
const healthPeriodError = ref('')
const campaignPlaybook = ref('')
const campaignPlan = ref(null)
const campaignLoading = ref(false)
const aiGuard = createAIInFlightGuard()
const aiBusy = ref(false)
let aiRequestSeq = 0
const scriptSourceLabel = computed(() => aiSourceLabel(script.value))
const campaignSourceLabel = computed(() => aiSourceLabel(campaignPlan.value?.explanation))
const campaignAsOfLabel = computed(() => aiAsOfLabel(campaignPlan.value))
const explanationSourceLabel = computed(() => aiSourceLabel(anomalyReview.value?.explanation))
const anomalyAsOfLabel = computed(() => aiAsOfLabel(anomalyReview.value))
const stores = ref([])
const selectedStoreId = ref(null)
const analytics = ref(null)
const analyticsLoading = ref(false)
const analyticsPeriod = ref('month')
const analyticsRange = ref([])
const storeParams = () => (selectedStoreId.value ? { store_id: selectedStoreId.value } : {})
const loadStores = async () => { try { const res = await fetchMerchantStores({ page: 1, page_size: 100 }); stores.value = res?.data?.list || [] } catch { stores.value = [] } }
const loadAnalytics = async () => {
analyticsLoading.value = true
try {
const params = { period: analyticsPeriod.value, ...storeParams() }
if (analyticsPeriod.value === 'custom') {
if (!analyticsRange.value?.length) { analyticsLoading.value = false; return }
params.start_date = analyticsRange.value[0]; params.end_date = analyticsRange.value[1]
}
const res = await fetchOpsAnalytics(params)
analytics.value = res?.data || null
} catch (err) { fail(err, '加载经营分析失败') } finally { analyticsLoading.value = false }
}
const analyticsDayWidth = (d) => { const max = Math.max(...(analytics.value?.daily || []).map((x) => x.trade_cents), 0); return max ? Math.round((d.trade_cents / max) * 100) : 0 }
const openAnalyticsDay = (date) => { dailyDate.value = date; loadDaily() }
const onStoreChange = () => { loadAnalytics(); loadActiveTab() }
const campaignPlaybookOptions = [
{ key: 'opening', title: '开业/上新' },
{ key: 'off_peak', title: '淡时引流' },
{ key: 'dormant_wake', title: '沉睡唤醒' },
{ key: 'add_on_combo', title: '加菜组合' },
]
const router = useRouter()

const healthCheck = computed(() => opsHealthTop3({
  anomalyReview: anomalyReview.value,
  periodComparisons: healthPeriodComparisons.value,
}))
const healthCheckLoading = computed(() => healthPeriodLoading.value || anomalyLoading.value)
const healthPartialError = computed(() => Boolean(healthPeriodError.value || anomalyError.value))

// 看板大数字的 Count Up 入场值（分/个，模板里再用 formatCents 统一成 ¥ 格式）。
const animated = reactive({ trade: 0, orders: 0, refund: 0, customers: 0 })
let countUpCancels = []
const animateDailyNumbers = () => {
  countUpCancels.forEach((cancel) => cancel())
  countUpCancels = []
  if (!daily.value) return
  const targets = [
    ['trade', Number(daily.value.trade_amount_cents || 0)],
    ['orders', Number(daily.value.order_count || 0)],
    ['refund', Number(daily.value.refund_amount_cents || 0)],
    ['customers', Number(daily.value.new_customers || 0)],
  ]
  targets.forEach(([key, to]) => {
    countUpCancels.push(animateCountUp({
      from: 0,
      to,
      onUpdate: (value) => { animated[key] = Math.round(value) },
    }))
  })
}
watch(daily, animateDailyNumbers)

// 主图表：渠道交易额横条，按当日最大渠道归一化；只用 by_channel 已有数据，不新增口径。
const channelBarWidth = (row) => {
  const rows = daily.value?.by_channel || []
  const max = Math.max(...rows.map((item) => Number(item.amount_cents || 0)), 0)
  if (!max) return 0
  return Math.round((Number(row.amount_cents || 0) / max) * 100)
}

const postmortemForm = reactive({
campaign_type: 'promotion',
campaign_id: null,
period_start: '',
period_end: '',
conclusion: '',
})
const targetForm = reactive({
campaign_type: 'promotion',
campaign_id: null,
period_start: '',
period_end: '',
target_orders: 0,
target_amount_yuan: 0,
target_new_customers: 0,
})

const fail = (err, fallback) => ElMessage.error(err?.response?.data?.message || fallback)

const loadPeriodComparisons = async () => {
periodLoading.value = true
try {
const res = await fetchOpsPeriodComparisons({ date: dailyDate.value, ...storeParams() })
periodComparisons.value = res?.data || null
periodError.value = ''
} catch (err) {
periodError.value = periodComparisons.value
? '同环比刷新失败，当前显示上一次成功读取的数据，请检查网络后重试。'
: '同环比加载失败，请检查网络后重试。'
} finally {
periodLoading.value = false
}
}

const loadDaily = async () => {
dailyLoading.value = true
try {
const res = await fetchOpsDailySummary({ date: dailyDate.value, ...storeParams() })
daily.value = res?.data || null
} catch (err) {
fail(err, '加载每日总结失败')
} finally {
dailyLoading.value = false
}
loadPeriodComparisons()
}

const loadPostmortems = async () => {
postmortemLoading.value = true
try {
const [pmRes, targetRes] = await Promise.all([
fetchMerchantCampaignPostmortems({ page_size: 20 }),
fetchMerchantCampaignTargets({ page_size: 20 }),
])
postmortems.value = pmRes?.data?.rows || []
targets.value = targetRes?.data?.rows || []
} catch (err) {
fail(err, '加载活动复盘失败')
} finally {
postmortemLoading.value = false
}
}

const generatePostmortem = async () => {
if (!postmortemForm.campaign_id || !postmortemForm.period_start || !postmortemForm.period_end) {
ElMessage.warning('请先填活动编号与复盘周期')
return
}
generatingPostmortem.value = true
try {
await createMerchantCampaignPostmortem({ ...postmortemForm })
ElMessage.success('活动复盘已生成')
await loadPostmortems()
} catch (err) {
fail(err, '生成复盘失败')
} finally {
generatingPostmortem.value = false
}
}

const saveTarget = async () => {
if (!targetForm.campaign_id || !targetForm.period_start || !targetForm.period_end) {
ElMessage.warning('请先填活动编号与目标周期')
return
}
savingTarget.value = true
try {
await createMerchantCampaignTarget({
campaign_type: targetForm.campaign_type,
campaign_id: targetForm.campaign_id,
period_start: targetForm.period_start,
period_end: targetForm.period_end,
target_orders: targetForm.target_orders,
target_amount_cents: Math.round((Number(targetForm.target_amount_yuan) || 0) * 100),
target_new_customers: targetForm.target_new_customers,
})
ElMessage.success('目标已保存')
await loadPostmortems()
} catch (err) {
fail(err, '保存目标失败')
} finally {
savingTarget.value = false
}
}

const loadProductHealth = async () => {
healthLoading.value = true
try {
const res = await fetchOpsProductHealth({ days: healthDays.value, ...storeParams() })
health.value = res?.data || null
} catch (err) {
fail(err, '加载商品体检失败')
} finally {
healthLoading.value = false
}
}

const loadDormant = async () => {
dormantLoading.value = true
try {
const res = await fetchOpsDormantCustomers()
dormant.value = res?.data || null
} catch (err) {
fail(err, '加载沉睡顾客失败')
} finally {
dormantLoading.value = false
}
}

const loadCustomerLoop = async () => {
customerLoopLoading.value = true
try {
const res = await fetchCustomerOpsLoop()
customerLoop.value = res?.data || null
} catch (err) {
fail(err, '加载顾客经营闭环失败')
} finally {
customerLoopLoading.value = false
}
}

const recordWake = async (tier, action) => {
wakeRecording.value = tier.tier
try {
await recordCustomerWakeConfirmation({ tier: tier.tier, action })
ElMessage.success(action === 'executed' ? '已记录商家自行联系，系统未发送消息' : '唤醒处理已记录')
await loadCustomerLoop()
} catch (err) {
fail(err, '记录唤醒处理失败')
} finally {
wakeRecording.value = ''
}
}

const loadContentScript = async () => {
if (!aiGuard.tryAcquire('content-script')) return
aiBusy.value = true
const seq = ++aiRequestSeq
scriptLoading.value = true
try {
const payload = { scenario: scriptScenario.value }
const res = await runAIRequest('ops-content-script', payload, (key) => fetchOpsContentScript(payload, key), { retryIfUnknown: true, onUnknownConfirm: (m) => ElMessage.warning(m) })
if (seq !== aiRequestSeq) return
script.value = res?.data || null
} catch (err) {
if (seq === aiRequestSeq) ElMessage.error(describeAIError(err, '生成脚本失败').message)
} finally {
scriptLoading.value = false
aiGuard.release('content-script')
aiBusy.value = aiGuard.isBusy()
}
}

const loadAnomalyReview = async (explain, { silent = false } = {}) => {
if (explain && !aiGuard.tryAcquire('anomaly-explain')) return
if (explain) { aiBusy.value = true; anomalyExplaining.value = true }
else anomalyLoading.value = true
const seq = explain ? ++aiRequestSeq : aiRequestSeq
try {
const payload = explain ? { explain: 1 } : {}
const res = await runAIRequest(explain ? 'ops-anomaly-explain' : 'ops-anomaly-auto', payload, (key) => fetchOpsAnomalyReview(payload, key), { retryIfUnknown: true, onUnknownConfirm: (m) => ElMessage.warning(m) })
if (explain && seq !== aiRequestSeq) return
anomalyReview.value = res?.data || null
anomalyError.value = ''
} catch (err) {
anomalyError.value = '异常分析加载失败'
if (!silent) ElMessage.error(describeAIError(err, '加载异常分析失败').message)
} finally {
anomalyLoading.value = false
anomalyExplaining.value = false
if (explain) {
aiGuard.release('anomaly-explain')
aiBusy.value = aiGuard.isBusy()
}
}
}

const loadHealthPeriodComparisons = async () => {
healthPeriodLoading.value = true
try {
const res = await fetchOpsPeriodComparisons({ date: opsTodayDate() })
healthPeriodComparisons.value = res?.data || null
healthPeriodError.value = ''
} catch (err) {
healthPeriodError.value = '同环比加载失败'
} finally {
healthPeriodLoading.value = false
}
}

// 首屏体检只复用 anomaly-review / period-comparisons 两个既有接口，
// 任一失败只在卡内提示部分未加载，不弹错打断看板其他页签。
const loadHealthCheck = () => Promise.all([
loadHealthPeriodComparisons(),
loadAnomalyReview(false, { silent: true }),
])

const openHealthDetail = (tab) => {
activeTab.value = tab
loadActiveTab()
}

const generateCampaignPlan = async () => {
if (!aiGuard.tryAcquire('campaign-plan')) return
aiBusy.value = true
const seq = ++aiRequestSeq
campaignLoading.value = true
try {
const payload = { playbook_key: campaignPlaybook.value }
const res = await runAIRequest('ops-campaign-plan', payload, (key) => generateOpsCampaignPlan(payload, key), { retryIfUnknown: true, onUnknownConfirm: (m) => ElMessage.warning(m) })
if (seq !== aiRequestSeq) return
campaignPlan.value = res?.data || null
if (campaignPlan.value) campaignPlaybook.value = campaignPlan.value.selected_playbook.key
} catch (err) {
if (seq === aiRequestSeq) ElMessage.error(describeAIError(err, '生成活动方案失败').message)
} finally {
campaignLoading.value = false
aiGuard.release('campaign-plan')
aiBusy.value = aiGuard.isBusy()
}
}
const prefillCampaignPromotion = () => {
if (!campaignPlan.value) return
const plan = campaignPlan.value
const dateAfter = (days) => { const d = new Date(); d.setDate(d.getDate() + days); return d.toISOString().slice(0, 10) }
sessionStorage.setItem('merchant_ai_promotion_draft', JSON.stringify({
title: plan.coupon_suggestion.title,
description: `${plan.mechanic}。${plan.poster_copy.subheadline}，规则以门店公示为准。`,
type: 'amount', threshold_yuan: plan.coupon_suggestion.threshold_cents / 100,
discount_yuan: plan.coupon_suggestion.discount_cents / 100, discount_rate: 85,
valid_from: dateAfter(0), valid_to: dateAfter(plan.coupon_suggestion.valid_days),
ai_note: `${plan.note} ${plan.explanation.text}`,
}))
router.push('/merchant/promotions?ai_prefill=1')
}
const loadSuggestions = async () => {
suggestionsLoading.value = true
try {
const res = await fetchMerchantSuggestionExecutions({ page_size: 20 })
suggestions.value = res?.data?.rows || []
} catch (err) {
fail(err, '加载建议失败')
} finally {
suggestionsLoading.value = false
}
}

const generateSuggestions = async () => {
generatingSuggestions.value = true
try {
const res = await generateOpsSuggestions()
const created = res?.data?.created ?? 0
const skipped = res?.data?.skipped ?? 0
ElMessage.success(res?.data?.note || `已生成 ${created} 条建议，跳过 ${skipped} 条重复建议`)
await loadSuggestions()
} catch (err) {
fail(err, '生成建议失败')
} finally {
generatingSuggestions.value = false
}
}

const updateSuggestion = async (row, status) => {
try {
const payload = { status }
if (effectNotes[row.id]) {
payload.effect_note = effectNotes[row.id]
payload.merchant_feedback = effectNotes[row.id]
}
await updateMerchantSuggestionExecution(row.id, payload)
ElMessage.success('已更新')
await loadSuggestions()
} catch (err) {
fail(err, '更新建议失败')
}
}

const copyText = async (text) => {
try {
await navigator.clipboard.writeText(text)
ElMessage.success('已复制')
} catch (err) {
const area = document.createElement('textarea')
area.value = text
document.body.appendChild(area)
area.select()
document.execCommand('copy')
document.body.removeChild(area)
ElMessage.success('已复制')
}
}

const loadActiveTab = () => {
if (activeTab.value === 'customer-loop') loadCustomerLoop()
else if (activeTab.value === 'daily') { loadDaily(); loadAnalytics() }
else if (activeTab.value === 'postmortem') loadPostmortems()
else if (activeTab.value === 'product') loadProductHealth()
else if (activeTab.value === 'dormant') loadDormant()
else if (activeTab.value === 'anomaly') loadAnomalyReview(false)
else if (activeTab.value === 'suggestions') loadSuggestions()
}

// 顶部刷新同时刷首屏体检与当前页签；异常页签本身会刷 anomaly-review，
// 只补同环比，避免同一接口重复请求。
const refreshDashboard = () => {
if (activeTab.value === 'anomaly') {
loadAnomalyReview(false)
loadHealthPeriodComparisons()
} else {
loadHealthCheck()
loadActiveTab()
}
}

const route = useRoute()
const opsTabs = ['customer-loop', 'daily', 'monthly', 'postmortem', 'product', 'dormant', 'content', 'campaign', 'anomaly', 'suggestions']

onMounted(() => {
  loadStores()
  const tab = String(route.query.tab || '')
  if (opsTabs.includes(tab)) activeTab.value = tab
  refreshDashboard()
})
onBeforeUnmount(() => { aiRequestSeq += 1; aiGuard.release(); aiBusy.value = false })
</script>

<style scoped>
.ops-dashboard {
  --motion-ease: cubic-bezier(0.22, 1, 0.36, 1);
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}
.ops-dashboard > * { min-width: 0; }
.ops-dashboard :deep(.el-button) { transition: transform 150ms var(--motion-ease); }
.ops-dashboard :deep(.el-button:active) { transform: scale(0.98); }
.ops-dashboard :deep(.el-table) { font-variant-numeric: tabular-nums; }
.page-card { padding: 18px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; box-shadow: none; }
.tabs { padding-top: 8px; }
.health-check { display: grid; gap: 12px; padding: 18px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; box-shadow: none; box-sizing: border-box; max-width: 100%; }
.health-check > header { display: flex; justify-content: space-between; gap: 16px; align-items: flex-start; flex-wrap: wrap; }
.health-check h2 { margin: 0 0 4px; font-size: 18px; font-weight: 600; }
.health-check > header p { margin: 0; color: #334155; font-size: 13px; }
.health-tools { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
.health-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.health-card { display: grid; gap: 8px; align-content: start; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #f8fafc; min-width: 0; }
.health-card header { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.health-card header strong { flex: 1; min-width: 0; font-weight: 600; }
.health-rank { width: 22px; height: 22px; border-radius: 50%; background: #2563eb; color: #fff; display: grid; place-items: center; font-size: 12px; flex: 0 0 auto; }
.health-card p { margin: 0; color: #334155; font-size: 13px; line-height: 1.6; overflow-wrap: break-word; }
.health-action { color: #1e293b; }
.health-card footer { display: flex; justify-content: space-between; gap: 8px; align-items: flex-start; }
.health-card footer small, .health-scope { color: #94a3b8; font-size: 12px; line-height: 1.6; overflow-wrap: break-word; }
@media (max-width: 900px) { .health-grid { grid-template-columns: 1fr; } }
.store-filter { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; padding: 12px 18px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; font-size: 13px; }
.store-filter small { color: #94a3b8; font-size: 12px; }
.unified { display: grid; gap: 12px; margin-bottom: 16px; padding: 20px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; }
.unified > header { display: flex; justify-content: space-between; gap: 16px; align-items: flex-start; flex-wrap: wrap; }
.unified h2 { margin: 0 0 4px; font-size: 18px; font-weight: 600; }
.unified header p { margin: 0; color: #64748b; font-size: 12px; }
.unified-tools { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; }
.unified-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
.unified-grid article { display: grid; gap: 4px; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #f8fafc; }
.unified-grid span { color: #64748b; font-size: 13px; }
.unified-grid strong { font-size: 24px; font-weight: 600; font-variant-numeric: tabular-nums; }
.unified-grid small { color: #94a3b8; font-size: 12px; line-height: 1.6; }
.unified-cols { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; }
.unified-cols h3 { margin: 0 0 8px; font-size: 14px; }
.unified-day { display: grid; grid-template-columns: 92px minmax(0, 1fr) auto; gap: 4px 10px; align-items: center; padding: 6px 0; border-top: 1px solid #eef2f7; cursor: pointer; font-size: 13px; }
.unified-day i { display: block; height: 8px; border-radius: 999px; background: #2563eb; min-width: 0; }
.unified-day small { grid-column: 1 / -1; color: #94a3b8; font-size: 12px; }
.unified-product { display: flex; gap: 10px; align-items: baseline; padding: 6px 0; border-top: 1px solid #eef2f7; font-size: 13px; }
.unified-product span { flex: 1; min-width: 0; }
.unified-product small { color: #94a3b8; font-size: 12px; }
@media (max-width: 900px) { .unified-grid, .unified-cols { grid-template-columns: 1fr; } }
.tab-tools { display: flex; gap: 12px; align-items: center; margin: 8px 0 16px; flex-wrap: wrap; }
.hint { color: #94a3b8; font-size: 12px; }
.empty-state { display: grid; gap: 8px; justify-items: center; padding: 32px 16px; text-align: center; }
.empty-state strong { font-size: 16px; font-weight: 600; }
.empty-state p { margin: 0; color: #64748b; font-size: 13px; }
.empty-note { margin: 0; color: #94a3b8; font-size: 13px; }
.daily-skeleton { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(280px, 1fr); gap: 16px; margin-bottom: 16px; }
/* 首屏仪表盘：主图表（渠道交易额）+ 大数字列。 */
.daily-hero { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(280px, 1fr); gap: 16px; margin-bottom: 16px; align-items: stretch; }
.daily-chart { padding: 20px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; }
.daily-chart header { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; margin-bottom: 16px; }
.daily-chart h2 { margin: 0; font-size: 18px; font-weight: 600; }
.daily-chart header small { color: #94a3b8; font-size: 12px; }
.chart-bars { display: grid; gap: 12px; }
.chart-row { display: grid; grid-template-columns: 96px minmax(0, 1fr) auto auto; gap: 12px; align-items: center; }
.chart-label { color: #334155; font-size: 13px; }
.chart-track { height: 8px; border-radius: 999px; background: #e8edf3; overflow: hidden; }
.chart-track i { display: block; height: 100%; border-radius: inherit; background: #2563eb; }
.chart-value { font-size: 14px; font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }
.chart-row small { color: #94a3b8; font-size: 12px; white-space: nowrap; }
.daily-numbers { display: grid; gap: 12px; }
.big-number { display: grid; gap: 4px; padding: 16px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; }
.big-number span { color: #64748b; font-size: 13px; }
.big-number strong { font-size: 32px; font-weight: 600; line-height: 1.1; font-variant-numeric: tabular-nums; }
.big-number small { color: #94a3b8; font-size: 12px; }
.period-compare { display: grid; gap: 12px; margin-bottom: 16px; padding: 20px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; }
.period-compare > header { display: flex; justify-content: space-between; gap: 16px; align-items: flex-start; }
.period-compare h2 { margin: 0 0 4px; font-size: 18px; font-weight: 600; }
.period-compare header p { margin: 0; color: #64748b; font-size: 12px; line-height: 1.6; }
.period-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.period-card { padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #f8fafc; }
.period-card header { display: flex; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.period-card header small { color: #94a3b8; font-size: 11px; line-height: 1.5; text-align: right; }
.period-card dl { display: grid; gap: 10px; margin: 0; }
.period-card dl div { display: grid; grid-template-columns: 1fr auto; gap: 2px 12px; align-items: baseline; }
.period-card dt { color: #64748b; font-size: 13px; }
.period-card dd { margin: 0; font-weight: 600; font-variant-numeric: tabular-nums; }
.period-card dl small { grid-column: 1 / -1; color: #94a3b8; font-size: 12px; }
.period-card .positive { color: #15803d; }
.period-card .negative { color: #dc2626; }
.period-card .muted { color: #94a3b8; }
.manual-block { display: grid; gap: 8px; margin-top: 16px; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; font-size: 13px; }
.manual-block p { margin: 0; color: #64748b; font-size: 12px; line-height: 1.6; }
.manual-block small { color: #94a3b8; font-size: 12px; }
.postmortem { padding: 16px 0; border-top: 1px solid #e2e8f0; }
.postmortem:first-child { border-top: 0; }
.postmortem header { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; }
.postmortem header strong { flex: 1; font-weight: 600; }
.postmortem .compare { display: flex; gap: 16px; flex-wrap: wrap; margin: 8px 0; color: #334155; font-size: 13px; }
.postmortem p { margin: 8px 0; color: #334155; font-size: 13px; line-height: 1.7; }
.postmortem small { color: #94a3b8; font-size: 12px; }
.inline-form { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 16px; margin-top: 8px; }
.target-form { margin-top: 16px; }
.tier-card { display: grid; gap: 8px; padding: 16px; margin-top: 12px; border: 1px solid #e2e8f0; border-radius: 12px; }
.tier-card header { display: flex; justify-content: space-between; align-items: center; }
.tier-card header strong { font-weight: 600; }
.tier-card p { margin: 0; color: #334155; font-size: 13px; line-height: 1.7; }
.tier-card small { color: #64748b; font-size: 12px; }
.tier-actions { display: flex; gap: 12px; align-items: center; }
.script-body { display: grid; gap: 12px; }
.script-body header { display: flex; gap: 12px; align-items: center; }
.script-body header strong { font-weight: 600; }
.script-body .hook { font-weight: 600; color: #1e293b; }
.script-body ol { margin: 0; padding-left: 20px; color: #334155; font-size: 13px; line-height: 1.9; }
.script-body .caption { color: #64748b; font-size: 13px; }
.suggestion { padding: 16px 0; border-top: 1px solid #e2e8f0; }
.suggestion:first-child { border-top: 0; }
.suggestion header { display: flex; gap: 12px; align-items: center; }
.suggestion header strong { flex: 1; font-weight: 600; }
.suggestion p { margin: 8px 0; color: #334155; font-size: 13px; line-height: 1.7; white-space: pre-wrap; }
.suggestion small { color: #94a3b8; font-size: 12px; }
.suggestion-actions { display: flex; gap: 12px; align-items: center; margin-top: 8px; }
.effect-row { margin-top: 8px; }
.dormant-body .hint { margin: 0 0 4px; }
.customer-loop { display: grid; gap: 16px; }
.anomaly-body { display: grid; gap: 12px; }
.anomaly-card { display: grid; gap: 6px; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; }
.anomaly-card header, .anomaly-explanation header { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
.anomaly-card p, .anomaly-explanation p { margin: 0; color: #334155; font-size: 13px; line-height: 1.7; }
.anomaly-card small, .anomaly-explanation small { color: #64748b; font-size: 12px; line-height: 1.6; }
.anomaly-explanation { display: grid; gap: 6px; padding: 16px; border: 1px solid #dce8f5; border-radius: 12px; background: #f8fafc; }
.loop-grid { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 12px; }
.loop-grid article { display: grid; gap: 8px; align-content: start; padding: 16px; border: 1px solid #dce8f5; border-radius: 12px; background: #f8fafc; }
.loop-grid span { color: #2563eb; font-size: 12px; font-weight: 600; }
.loop-grid strong { font-size: 20px; }
.loop-grid small, .loop-record small { color: #64748b; font-size: 12px; line-height: 1.6; }
.loop-records { display: grid; gap: 8px; }
.loop-records h3 { margin: 0; font-size: 15px; }
.loop-record { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; padding: 10px 0; border-top: 1px solid #e2e8f0; }
@media (max-width: 1100px) { .loop-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 900px) {
  .daily-hero, .daily-skeleton, .period-grid { grid-template-columns: 1fr; }
  .inline-form { grid-template-columns: 1fr; }
  .chart-row { grid-template-columns: 76px minmax(0, 1fr) auto; }
  .chart-row small { display: none; }
}
@media (prefers-reduced-motion: reduce) {
  .ops-dashboard :deep(.el-button) { transition: none; }
}

.campaign-tools { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; margin: 8px 0 16px; }
.playbook-chips { display: flex; gap: 8px; overflow-x: auto; scrollbar-width: none; }
.playbook-chips::-webkit-scrollbar { display: none; }
.playbook-chips button { flex: 0 0 auto; border: 1px solid #e2e8f0; background: #f8fafc; border-radius: 999px; padding: 7px 14px; color: #334155; cursor: pointer; }
.playbook-chips button.active { border-color: #2563eb; background: #2563eb; color: #fff; }
.campaign-plan { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(240px, 1fr); gap: 16px; align-items: start; }
.campaign-card, .campaign-poster { display: grid; gap: 12px; padding: 18px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; box-shadow: none; }
.campaign-card header { display: flex; gap: 10px; align-items: center; }
.campaign-card header strong { font-size: 19px; }
.campaign-audience { margin: 0; color: #64748b; font-size: 13px; }
.campaign-offer { display: grid; gap: 2px; background: #eff6ff; color: #1d4ed8; border-radius: 12px; padding: 14px; font-size: 24px; font-weight: 700; }
.campaign-offer small { color: #64748b; font-size: 12px; font-weight: 400; }
.campaign-steps { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; margin: 0; padding: 0; list-style: none; }
.campaign-steps li { display: grid; gap: 7px; justify-items: center; text-align: center; color: #334155; font-size: 13px; }
.campaign-steps span { width: 24px; height: 24px; border-radius: 50%; background: #2563eb; color: #fff; display: grid; place-items: center; font-size: 12px; }
.campaign-metrics { display: grid; grid-template-columns: repeat(4, 1fr); gap: 10px; }
.campaign-metrics div { display: grid; gap: 2px; text-align: center; background: #f8fafc; border-radius: 10px; padding: 10px 4px; }
.campaign-metrics small, .campaign-poster small { color: #94a3b8; font-size: 12px; }
.campaign-actions { display: flex; gap: 10px; flex-wrap: wrap; }
.campaign-poster { border-style: dashed; }
.campaign-poster strong { font-size: 18px; }
.campaign-poster span { color: #64748b; font-size: 13px; }
.campaign-poster .el-button { justify-self: start; }
.campaign-detail { grid-column: 1 / -1; border-top: 1px solid #f1f5f9; padding-top: 10px; color: #475569; font-size: 13px; line-height: 1.65; }
.campaign-detail summary { color: #2563eb; cursor: pointer; }
.campaign-check { display: flex; gap: 8px; align-items: flex-start; padding: 4px 0; }
.playbook-methods { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 10px; margin-top: 12px; }
.playbook-methods article { display: grid; gap: 4px; background: #f8fafc; border-radius: 10px; padding: 12px; }
.playbook-methods small { color: #94a3b8; }
@media (max-width: 760px) { .campaign-plan { grid-template-columns: 1fr; } .campaign-metrics { grid-template-columns: repeat(2, 1fr); } }
</style>
