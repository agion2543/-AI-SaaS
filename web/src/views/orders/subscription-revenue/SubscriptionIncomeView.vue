<template>
  <div class="subscription-revenue-page">
    <PageHeader description="已确认的平台 SaaS 订阅收入与当前筛选范围内的全部订阅订单明细。顾客扫码交易流水不在这里处理。">
      <template #actions>
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-skeleton v-if="loading && !paidOrders.length && !filteredSubscriptionOrders.length" :rows="5" animated class="page-skeleton" />
    <template v-else>
    <section class="summary-strip">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">已确认订阅收入</div>
        <strong class="summary-strip__value">{{ formatMoney(confirmedIncome) }}</strong>
        <p class="summary-strip__hint">按既有 paid 订单口径；人工核验另列、不计入此数。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">订阅中商家</div>
        <strong class="summary-strip__value">{{ activeMerchantCount }}</strong>
        <p class="summary-strip__hint">当前仍在有效期内的商家。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">订阅订单</div>
        <strong class="summary-strip__value">{{ filteredSubscriptionOrders.length }}</strong>
        <p class="summary-strip__hint">当前筛选范围内的订阅订单数。</p>
      </div>
    </section>

    <el-collapse v-model="filtersOpen" class="filter-collapse">
      <el-collapse-item name="filters">
        <template #title>
          <span class="filter-collapse-title">筛选条件<small>只筛选商家订阅订单，用于平台营收核对和续费跟进。</small></span>
        </template>
      <div class="filter-bar">
        <el-date-picker
          v-model="dateRange"
          type="daterange"
          unlink-panels
          range-separator="至"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          value-format="YYYY-MM-DD"
        />
        <el-input v-model="keyword" clearable placeholder="搜索订单号 / 商家 / 套餐" />
        <el-select v-model="statusFilter" clearable placeholder="订阅订单状态">
          <el-option label="全部" value="" />
          <el-option label="待确认收款" value="pending" />
          <el-option label="已过期未付款（平台静态码）" value="expired_unpaid" />
          <el-option label="已确认收入" value="paid" />
          <el-option label="人工核验（外部凭证）" value="manually_verified" />
          <el-option label="支付失败" value="failed" />
        </el-select>
        <el-button @click="resetFilters">重置</el-button>
      </div>
      </el-collapse-item>
    </el-collapse>

<DataPanel title="已确认订阅收入" description="用于核对平台 SaaS 订阅营收。">
        <div class="table-scroll">
        <el-table :data="paidOrders" empty-text="暂无已确认订阅收入">
          <el-table-column prop="order_no" label="订单号" min-width="180" />
          <el-table-column label="商家" min-width="150">
            <template #default="{ row }">{{ row.merchant?.name || '-' }}</template>
          </el-table-column>
          <el-table-column label="套餐" width="120">
            <template #default="{ row }">{{ planName(row) }}</template>
          </el-table-column>
          <el-table-column label="金额" width="110">
            <template #default="{ row }">{{ formatMoney(orderAmount(row)) }}</template>
          </el-table-column>
          <el-table-column label="确认时间" min-width="160">
            <template #default="{ row }">{{ formatTime(row.paid_at || row.updated_at) }}</template>
          </el-table-column>
          <el-table-column label="开通到期" min-width="160">
            <template #default="{ row }">{{ formatTime(row.subscription_end_at) }}</template>
          </el-table-column>
          <el-table-column label="服务状态" width="120">
            <template #default="{ row }">
              <el-tag :type="merchantSubscriptionType(row)">{{ merchantSubscriptionLabel(row) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="入账口径" min-width="150">
            <template #default>平台 SaaS 订阅收入</template>
          </el-table-column>
        </el-table>
      </div>
      </DataPanel>

<DataPanel title="订阅订单明细" description="当前筛选范围内的所有商家订阅订单。">
      <div class="table-scroll">
      <el-table :data="filteredSubscriptionOrders" empty-text="暂无订阅订单">
        <el-table-column prop="order_no" label="订单号" min-width="190" />
        <el-table-column label="商家" min-width="160">
          <template #default="{ row }">{{ row.merchant?.name || row.merchant_id || '-' }}</template>
        </el-table-column>
        <el-table-column label="套餐" width="140">
          <template #default="{ row }">{{ planName(row) }}</template>
        </el-table-column>
        <el-table-column label="金额" width="120">
          <template #default="{ row }">
            <span v-if="hasValidSubscriptionSnapshot(row) || row.manual_review">{{ formatMoney(orderAmount(row)) }}</span>
            <el-tag v-else type="warning">需人工复核</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="支付方式" width="130">
          <template #default="{ row }">{{ paymentChannelLabel(row.payment_channel) }}</template>
        </el-table-column>
        <el-table-column label="开通到期" min-width="160">
          <template #default="{ row }">{{ formatTime(row.subscription_end_at) }}</template>
        </el-table-column>
        <el-table-column label="商家服务" width="120">
          <template #default="{ row }">
            <el-tag :type="merchantSubscriptionType(row)">{{ merchantSubscriptionLabel(row) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="创建时间" min-width="170">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
      </el-table>
      </div>
    </DataPanel>
    </template>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useSubscriptionRevenue } from './useSubscriptionRevenue.js'
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHeader from '../../../components/design/PageHeader.vue'

// 筛选栏默认展开，可折叠（共用 .filter-collapse）。
const filtersOpen = ref(['filters'])

const {
  loading, activeMerchantCount, dateRange, keyword, statusFilter,
  confirmedIncome, paidOrders, filteredSubscriptionOrders, load, resetFilters,
  orderAmount, hasValidSubscriptionSnapshot, planName, merchantSubscriptionLabel,
  merchantSubscriptionType, formatMoney, formatTime, statusLabel, statusType,
  paymentChannelLabel
} = useSubscriptionRevenue()

onMounted(() => {
  load()
})
</script>

<style scoped src="./subscription-revenue.css"></style>
