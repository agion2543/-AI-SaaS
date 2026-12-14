<template>
  <div class="finance-page">
    <PageHeader description="统一审查平台订阅收入、顾客扫码交易流水、支付记录和退款售后记录。订阅确认到账统一进入订阅营收管理处理，避免和顾客订单混在一起。">
      <template #actions>
        <el-button plain @click="goSubscriptionRevenue">订阅营收管理</el-button>
        <el-button v-if="auth.hasPermission('customer_contact_view')" plain :loading="loading" @click="toggleCustomerContact">{{ includeContact ? '隐藏完整联系方式' : '查看完整联系方式' }}</el-button>
        <el-button v-if="auth.hasPermission('customer_order_export')" plain :loading="exporting" @click="exportOrdersXlsx">导出订单 XLSX</el-button>
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="loadErrors.orders || loadErrors.payments || loadErrors.refunds" :type="hasLoaded ? 'warning' : 'error'" :closable="false" show-icon :title="hasLoaded ? '部分数据刷新失败，以下为上次成功加载的数据' : '订单数据加载失败'" :description="[loadErrors.orders && `订单：${loadErrors.orders}`, loadErrors.payments && `支付记录：${loadErrors.payments}`, loadErrors.refunds && `退款记录：${loadErrors.refunds}`].filter(Boolean).join('；') + '。未取得真实接口数据，不以 0 代替。'">
      <template #default><el-button size="small" plain :loading="loading" @click="load">重试</el-button></template>
    </el-alert>
    <el-skeleton v-if="loading && !hasLoaded" :rows="6" animated class="page-skeleton" />
    <template v-else-if="hasLoaded">
    <p class="finance-note">资金口径：平台订阅收入、顾客交易流水与退款分开核算；顾客流水只统计已支付订单，待支付不计入系统记录已支付金额；退款先做财务留痕，真实退款仍需在实际收款账户同步处理。</p>

    <p class="finance-note">以下四张汇总卡随当前筛选变化：订单类汇总按日期、关键词、订单类型与状态筛选；退款卡仅按日期与关键词筛选。均为系统记录金额（含人工确认），非渠道实际到账。</p>
    <section class="summary-strip">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">平台订阅收入（筛选内）</div>
        <strong class="summary-strip__value">{{ formatMoney(platformSubscriptionIncome) }}</strong>
        <p class="summary-strip__hint">商家月付/年付已支付订单。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">顾客交易流水（筛选内）</div>
        <strong class="summary-strip__value">{{ formatMoney(customerTradeIncome) }}</strong>
        <p class="summary-strip__hint">顾客扫码点单已支付金额。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">售后退款（筛选内）</div>
        <strong class="summary-strip__value">{{ loadedModules.refunds ? formatMoney(totalRefunded) : '—' }}</strong>
        <p class="summary-strip__hint">系统记录的退款金额。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">顾客交易净额（筛选内）</div>
        <strong class="summary-strip__value">{{ loadedModules.refunds ? formatMoney(customerTradeNet) : '—' }}</strong>
        <p class="summary-strip__hint">筛选内交易流水减成功退款；退款大于交易时为负，不截断为零。非结算净额、非渠道到账。</p>
      </div>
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

    <DataPanel title="财务明细" description="订单列表、支付记录和退款售后集中管理。">
      <el-tabs>
        <el-tab-pane :label="`订阅收款待确认 ${pendingSubscriptionOrders.length}`">
          <div class="table-scroll">
          <el-table :data="pendingSubscriptionOrders" empty-text="暂无待确认订阅收款">
            <el-table-column prop="order_no" label="订阅订单号" min-width="190" />
            <el-table-column label="商家" min-width="180">
              <template #default="{ row }">{{ row.merchant?.name || row.merchant_id || '-' }}</template>
            </el-table-column>
            <el-table-column label="套餐" width="140">
              <template #default="{ row }">{{ row.merchant_plan?.name || '-' }}</template>
            </el-table-column>
            <el-table-column label="金额" width="120">
              <template #default="{ row }">{{ formatMoney(row.total_amount ?? row.amount ?? 0) }}</template>
            </el-table-column>
            <el-table-column label="支付方式" width="130">
              <template #default="{ row }">{{ paymentChannelLabel(row.payment_channel) }}</template>
            </el-table-column>
            <el-table-column label="状态" width="120">
              <template #default="{ row }">
                <el-tag type="warning">{{ statusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="处理说明" min-width="260">
              <template #default>商家已生成订阅付款单，平台核对收款账户到账后再确认开通。</template>
            </el-table-column>
            <el-table-column label="创建时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="160" fixed="right">
              <template #default="{ row }">
                <el-button
                  size="small"
                  type="primary"
                  plain
                  @click="goSubscriptionRevenue(row)"
                >
                  去确认
                </el-button>
              </template>
            </el-table-column>
          </el-table>
            </div>
        </el-tab-pane>

        
        <el-tab-pane label="订单列表">
          <div class="table-scroll">
          <el-table :data="filteredOrders" empty-text="暂无订单">
            <el-table-column prop="order_no" label="订单号" min-width="190" />
            <el-table-column label="订单类型" width="140">
              <template #default="{ row }">{{ orderTypeLabel(row.order_type) }}</template>
            </el-table-column>
            <el-table-column label="商家 / 用户" min-width="180">
              <template #default="{ row }">{{ row.merchant?.name || row.user?.display_name || row.user?.phone || '-' }}</template>
            </el-table-column>
            <el-table-column label="顾客联系方式" min-width="150">
              <template #default="{ row }">{{ row.customer_phone || row.user?.phone || '-' }}</template>
            </el-table-column>
            <el-table-column label="金额" width="120">
              <template #default="{ row }">{{ formatMoney(row.total_amount ?? row.amount ?? 0) }}</template>
            </el-table-column>
            <el-table-column label="已退款" width="120">
              <template #default="{ row }">{{ formatMoney(row.refunded_amount) }}</template>
            </el-table-column>
            <el-table-column label="退款状态" width="120">
              <template #default="{ row }">
                <el-tag :type="refundType(row.refund_status)">{{ refundLabel(row.refund_status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="190">
              <template #default="{ row }">
                <el-tag :type="statusType(row.status)">{{ statusLabel(row.status) }}</el-tag>
                <el-tag v-if="row.payment_review_required" type="warning" class="payment-review-tag">已付款·待人工核对</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="支付方式" width="120">
              <template #default="{ row }">{{ paymentChannelLabel(row.payment_channel) }}</template>
            </el-table-column>
            <el-table-column label="支付时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.paid_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="170" fixed="right">
              <template #default="{ row }">
                <div class="table-actions">
                  <el-button
                    v-if="canConfirmSubscription(row)"
                    size="small"
                    type="primary"
                    plain
                    @click="goSubscriptionRevenue(row)"
                  >
                    去订阅营收确认
                  </el-button>
                  <el-button size="small" :disabled="!canRefund(row)" @click="openRefund(row)">退款</el-button>
                </div>
              </template>
            </el-table-column>
          </el-table>
            </div>
        </el-tab-pane>

        <el-tab-pane label="支付记录">
          <el-alert
            v-if="paymentExceptionRows.length"
            class="finance-exception-alert"
            type="error"
            show-icon
            :closable="false"
            :title="`${paymentExceptionRows.length} 笔付款异常，待人工对账`"
            :description="paymentExceptionSummary"
          />
          <div class="table-scroll">
          <el-table :data="filteredPayments" :empty-text="loadErrors.payments && !loadedModules.payments ? '支付记录加载失败，请重试' : '暂无支付记录'">
            <el-table-column prop="transaction_no" label="交易号" min-width="220" />
            <el-table-column label="关联订单" min-width="180">
              <template #default="{ row }">{{ row.order?.order_no || row.order_id }}</template>
            </el-table-column>
            <el-table-column label="金额" width="120">
              <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
            </el-table-column>
            <el-table-column label="渠道" width="120">
              <template #default="{ row }">{{ paymentChannelLabel(row.payment_channel) }}</template>
            </el-table-column>
            <el-table-column label="状态" width="170">
              <template #default="{ row }"><el-tag :type="paymentStatusType(row.status)">{{ paymentStatusLabel(row.status) }}</el-tag></template>
            </el-table-column>
            <el-table-column label="创建时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="售后" width="160" fixed="right">
              <template #default="{ row }">
                <el-button size="small" :disabled="!canRefund(row.order || {})" @click="openRefund(row.order)">退款</el-button>
              </template>
            </el-table-column>
          </el-table>
            </div>
        </el-tab-pane>

        <el-tab-pane label="退款记录">
          <div class="table-scroll">
          <el-table :data="filteredRefunds" :empty-text="loadErrors.refunds && !loadedModules.refunds ? '退款记录加载失败，请重试' : '暂无退款记录'">
            <el-table-column prop="refund_no" label="退款单号" min-width="190" />
            <el-table-column label="关联订单" min-width="190">
              <template #default="{ row }">{{ row.order?.order_no || row.order_id }}</template>
            </el-table-column>
            <el-table-column label="商家 / 门店" min-width="180">
              <template #default="{ row }">{{ row.order?.merchant?.name || '-' }} / {{ row.order?.store?.name || '-' }}</template>
            </el-table-column>
            <el-table-column label="退款金额" width="120">
              <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
            </el-table-column>
            <el-table-column prop="reason" label="退款原因" min-width="180" show-overflow-tooltip />
            <el-table-column label="操作方" width="120">
              <template #default="{ row }">{{ row.operator_role === 'admin' ? '平台后台' : '商家端' }}</template>
            </el-table-column>
            <el-table-column label="状态" width="120">
              <template #default="{ row }"><el-tag :type="refundRecordStatusType(row.status)">{{ refundRecordStatusLabel(row.status) }}</el-tag></template>
            </el-table-column>
            <el-table-column label="创建时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
          </el-table>
            </div>
        </el-tab-pane>
      </el-tabs>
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
import { onMounted, ref } from 'vue'
import { useOrders } from './useOrders.js'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { refundRecordStatusLabel, refundRecordStatusType } from '../../utils/refundReview'

const {
  auth, loading, hasLoaded, loadErrors, loadedModules, exporting, includeContact, refundDialogVisible,
  refundSaving, refundOrder, refundableAmount, refundForm, filters,
  filteredOrders, filteredPayments, paymentExceptionRows,
  paymentExceptionSummary, filteredRefunds, platformSubscriptionIncome,
  pendingSubscriptionOrders, customerTradeIncome, totalRefunded,
  customerTradeNet, exceptionQuickFilters, load, toggleCustomerContact,
  resetFilters, canRefund, canConfirmSubscription, goSubscriptionRevenue,
  openRefund, submitRefund, exportOrdersXlsx, formatMoney, formatTime,
  orderTypeLabel, statusLabel, statusType, paymentStatusLabel,
  paymentStatusType, paymentChannelLabel, refundLabel, refundType
} = useOrders()

// 筛选栏默认展开，可折叠（共用 .filter-collapse）。
const filtersOpen = ref(['filters'])

onMounted(() => {
  load()
})
</script>

<style scoped src="./orders.css"></style>
