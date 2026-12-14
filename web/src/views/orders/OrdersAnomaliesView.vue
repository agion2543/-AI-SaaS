<template>
  <div class="finance-page">
    <PageHeader description="集中处理高风险与待核对订单：已付款待核对、支付失败、待接单、退款售后与待结算。处理建议仅作提示，退款与跟进仍走原有流程。">
      <template #actions>
        <el-button plain @click="goSubscriptionRevenue">订阅营收管理</el-button>
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="loadErrors.orders" :type="hasLoaded ? 'warning' : 'error'" :closable="false" show-icon :title="hasLoaded ? '异常订单刷新失败，以下为上次成功加载的数据' : '异常订单加载失败'" :description="`${loadErrors.orders}。未取得真实接口数据，不以 0 或“暂无异常订单”代替。`">
      <template #default><el-button size="small" plain :loading="loading" @click="load">重试</el-button></template>
    </el-alert>
    <el-skeleton v-if="loading && !hasLoaded" :rows="6" animated class="page-skeleton" />
    <template v-else-if="hasLoaded">
    <section class="summary-strip" aria-label="异常订单汇总">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">全部异常</div>
        <strong class="summary-strip__value">{{ allExceptionOrders.length }}</strong>
        <p class="summary-strip__hint">按风险优先展示。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">高风险</div>
        <strong class="summary-strip__value">{{ exceptionSummary.high }}</strong>
        <p class="summary-strip__hint">优先核对处理。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">需处理</div>
        <strong class="summary-strip__value">{{ exceptionSummary.action }}</strong>
        <p class="summary-strip__hint">跟进或售后核查。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">观察</div>
        <strong class="summary-strip__value">{{ exceptionSummary.watch }}</strong>
        <p class="summary-strip__hint">待支付或待结算。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">当前筛选</div>
        <strong class="summary-strip__value">{{ exceptionOrders.length }}</strong>
        <p class="summary-strip__hint">当前列表订单数。</p>
      </div>
    </section>

    <section class="chip-strip">
      <button
        v-for="item in exceptionQuickFilters"
        :key="item.value || 'all'"
        type="button"
        :class="{ active: filters.exception === item.value }"
        @click="filters.exception = item.value"
      >
        <span>{{ item.label }}</span>
        <strong>{{ item.count }}</strong>
        <small>{{ item.hint }}</small>
      </button>
    </section>

    <el-collapse v-model="filtersOpen" class="filter-collapse">
      <el-collapse-item name="filters">
        <template #title>
          <span class="filter-collapse-title">筛选条件<small>按时间、关键词、订单类型和状态查看平台订单财务。</small></span>
        </template>
      <div class="filter-bar">
        <el-date-picker
          v-model="filters.dateRange"
          type="daterange"
          unlink-panels
          range-separator="至"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          value-format="YYYY-MM-DD"
        />
        <el-input v-model="filters.keyword" clearable placeholder="搜索订单号、商家、手机号" />
        <el-select v-model="filters.orderType" clearable placeholder="全部类型">
          <el-option label="商家订阅" value="merchant_subscription" />
          <el-option label="扫码点单" value="store_order" />
          <el-option label="用户会员" value="user_membership" />
        </el-select>
        <el-select v-model="filters.status" clearable placeholder="全部状态">
          <el-option label="待支付" value="pending" />
          <el-option label="已支付" value="paid" />
          <el-option label="待接单" value="received" />
          <el-option label="已接单" value="accepted" />
          <el-option label="已完成" value="completed" />
          <el-option label="已关闭" value="closed" />
          <el-option label="支付失败" value="failed" />
        </el-select>
        <el-select v-model="filters.exception" clearable placeholder="异常类型">
          <el-option label="订阅待确认" value="subscription_pending" />
          <el-option label="支付异常" value="payment" />
          <el-option label="待接单" value="received" />
          <el-option label="退款售后" value="refund" />
          <el-option label="待结算" value="settlement" />
          <el-option label="迟到付款待核对" value="payment_review" />
          <el-option label="关闭订单" value="closed" />
        </el-select>
        <el-button @click="resetFilters">重置</el-button>
      </div>
      </el-collapse-item>
    </el-collapse>

    <DataPanel title="异常订单" description="按风险优先展示；筛选条件与订单财务页共用同一份订单数据。">
      <div class="table-scroll">
      <el-table :data="exceptionOrders" empty-text="暂无异常订单">
                  <el-table-column label="风险" width="120">
                    <template #default="{ row }">
                      <el-tag :type="exceptionLevel(row).type">{{ exceptionLevel(row).label }}</el-tag>
                    </template>
                  </el-table-column>
                  <el-table-column prop="order_no" label="订单号" min-width="190" />
                  <el-table-column label="商家 / 门店" min-width="190">
                    <template #default="{ row }">{{ row.merchant?.name || '-' }} / {{ row.store?.name || '-' }}</template>
                  </el-table-column>
                  <el-table-column label="订单类型" width="120">
                    <template #default="{ row }">{{ orderTypeLabel(row.order_type) }}</template>
                  </el-table-column>
                  <el-table-column label="异常原因" min-width="220">
                    <template #default="{ row }">
                      <div class="exception-tags">
                        <el-tag v-for="tag in exceptionTags(row)" :key="tag" size="small" :type="tagType(tag)">{{ tag }}</el-tag>
                      </div>
                    </template>
                  </el-table-column>
                  <el-table-column label="金额" width="120">
                    <template #default="{ row }">{{ formatMoney(row.total_amount ?? row.amount ?? 0) }}</template>
                  </el-table-column>
                  <el-table-column label="状态" width="110">
                    <template #default="{ row }">
                      <el-tag :type="statusType(row.status)">{{ statusLabel(row.status) }}</el-tag>
                    </template>
                  </el-table-column>
                  <el-table-column label="支付方式" width="130">
                    <template #default="{ row }">{{ paymentChannelLabel(row.payment_channel) }}</template>
                  </el-table-column>
                  <el-table-column label="退款状态" width="120">
                    <template #default="{ row }">
                      <el-tag :type="refundType(row.refund_status)">{{ refundLabel(row.refund_status) }}</el-tag>
                    </template>
                  </el-table-column>
                  <el-table-column label="处理建议" min-width="240">
                    <template #default="{ row }">{{ exceptionAdvice(row) }}</template>
                  </el-table-column>
                  <el-table-column label="创建时间" min-width="170">
                    <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
                  </el-table-column>
                  <el-table-column label="操作" width="170" fixed="right">
                    <template #default="{ row }">
                      <div class="table-actions">
                        <el-button size="small" type="primary" plain :disabled="!merchantID(row)" @click="createExceptionFollowUp(row)">跟进</el-button>
                        <el-button size="small" :disabled="!canRefund(row)" @click="openRefund(row)">退款</el-button>
                      </div>
                    </template>
                  </el-table-column>
                </el-table>
      </div>
    </DataPanel>
    </template>

    <el-dialog v-model="refundDialogVisible" title="订单售后退款" width="min(520px,calc(100vw-32px))">
      <el-alert
        class="refund-alert"
        type="warning"
        show-icon
        :closable="false"
        title="系统会先预占可退金额，再调用支付宝退款；若渠道结果不确定，额度将继续预占，请先核对渠道，不要重复发起。"
      />
      <el-form label-width="100px">
        <el-form-item label="订单号">
          <el-input :model-value="refundOrder?.order_no || '-'" disabled />
        </el-form-item>
        <el-form-item label="可退金额">
          <el-input :model-value="formatMoney(refundableAmount)" disabled />
        </el-form-item>
        <el-form-item label="退款方式">
          <el-radio-group v-model="refundForm.full">
            <el-radio-button :label="true">全额退款</el-radio-button>
            <el-radio-button :label="false">自定义金额</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="!refundForm.full" label="退款金额">
          <el-input-number v-model="refundForm.amount_yuan" :min="0.01" :max="refundableAmount / 100" :precision="2" />
        </el-form-item>
        <el-form-item label="退款原因">
          <el-input v-model="refundForm.reason" type="textarea" :rows="3" maxlength="120" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="refundDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="refundSaving" @click="submitRefund">确认退款</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useOrders } from './useOrders.js'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'

const {
  loading, hasLoaded, loadErrors, refundDialogVisible, refundSaving, refundOrder, refundableAmount,
  refundForm, filters, allExceptionOrders, exceptionOrders, exceptionQuickFilters, load,
  resetFilters, exceptionLevel, exceptionTags, tagType, exceptionAdvice,
  merchantID, createExceptionFollowUp, canRefund, openRefund, submitRefund,
  goSubscriptionRevenue, formatMoney, formatTime, orderTypeLabel, statusLabel,
  statusType, paymentChannelLabel, refundLabel, refundType
} = useOrders()

// 汇总带仅聚合既有异常分级结果，不改变异常判定与处理逻辑。
const exceptionSummary = computed(() => ({
  high: allExceptionOrders.value.filter((row) => exceptionLevel(row).label === '高风险').length,
  action: allExceptionOrders.value.filter((row) => exceptionLevel(row).label === '需处理').length,
  watch: allExceptionOrders.value.filter((row) => exceptionLevel(row).label === '观察').length
}))

// 筛选栏默认展开，可折叠（共用 .filter-collapse）。
const filtersOpen = ref(['filters'])

onMounted(() => {
  load()
})
</script>

<style scoped src="./orders.css"></style>
