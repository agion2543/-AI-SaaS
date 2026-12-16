<template>
  <div class="order-detail-page">
    <PageHeader :description="`订单号：${order.order_no || '-'}`">
      <template #actions>
        <el-button plain @click="router.push('/merchant/orders')">返回订单列表</el-button>
        <el-button plain :disabled="!hasLoadedCurrent" @click="copyOrderNo">复制订单号</el-button>
        <el-button v-if="canContactCustomer" plain :disabled="!hasLoadedCurrent" @click="callCustomer">联系顾客</el-button>
        <el-button type="primary" plain :disabled="!hasLoadedCurrent" @click="printOrder">打印订单小票</el-button>
        <el-button v-if="pageActions.orderDetail.refundEntry" type="warning" plain :disabled="!hasLoadedCurrent || (!canRefund(order) && !canManualRefundRecord)" @click="openRefund">售后退款</el-button>
        <el-button :disabled="!hasLoadedCurrent" v-if="pageActions.orderDetail.refundRecordsEntry" plain @click="openRefund">退款记录</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="refreshError && hasLoadedCurrent" type="warning" show-icon :closable="false" :title="refreshError">
      <el-button size="small" plain :loading="loading" @click="load()">重试刷新</el-button>
    </el-alert>
    <section v-if="loading && !hasLoadedCurrent" class="detail-state">
      <el-empty description="正在加载订单详情…" />
    </section>
    <section v-else-if="loadError && !hasLoadedCurrent" class="detail-state">
      <el-empty :description="loadError">
        <el-button type="primary" plain :loading="loading" @click="load()">重试</el-button>
        <el-button plain @click="router.push('/merchant/orders')">返回订单列表</el-button>
      </el-empty>
    </section>
    <template v-else-if="hasLoadedCurrent">
    <section class="transaction-brief" :class="briefTone">
      <div class="brief-main">
        <span>下一步</span>
        <strong>{{ nextStep.title }}</strong>
        <p>{{ nextStep.text }}</p>
      </div>
      <div class="brief-metrics">
        <div>
          <span>付款状态</span>
          <strong>{{ paymentState.title }}</strong>
          <small>{{ paymentState.hint }}</small>
        </div>
        <div>
          <span>退款核对</span>
          <strong>{{ refundRiskTitle }}</strong>
          <small>{{ refundStatusDescription }}</small>
        </div>
        <div>
          <span>结算提示</span>
          <strong>{{ settlementState.title }}</strong>
          <small>{{ settlementState.hint }}</small>
        </div>
      </div>
      <div class="brief-actions">
        <el-button v-if="canWrite && canConfirmReceipt" type="warning" :loading="confirmPaymentSaving" @click="confirmPayment">已核对到账，确认收款</el-button>
        <el-button v-if="canWrite && ['submitted', 'received'].includes(order.status)" type="primary" :loading="acceptSaving" @click="acceptAndPrint">接单并打印</el-button>
        <el-button v-if="canWrite && ['accepted', 'preparing'].includes(order.status) && canCompleteOrder" type="success" :loading="completeSaving" @click="complete">完成订单</el-button>
        <el-button v-if="pageActions.orderDetail.refundEntry && canRefund(order)" type="warning" plain @click="openRefund">记录退款</el-button>
        <el-button plain @click="printOrder">打印小票</el-button>
      </div>
    </section>

    <section v-if="order.status === 'payment_confirming'" class="payment-check-board">
      <div class="payment-check-main">
        <span>核对收款</span>
        <strong>{{ canWrite ? '先核对到账，再确认收款' : '收款信息只读查看' }}</strong>
        <p>{{ canWrite ? '顾客已点击“我已付款”。请打开商家的支付宝/微信收款账户，核对应收金额、订单核对码和顾客手机号，确认到账后再点击确认收款。' : '顾客已点击“我已付款”；订阅到期后仅可查看应收金额、核对码和联系方式，确认收款需续费后恢复。' }}</p>
      </div>
      <div class="payment-check-grid">
        <div class="amount">
          <span>应收金额</span>
          <strong>{{ formatMoney(order.total_amount ?? order.amount ?? 0) }}</strong>
          <small>请与收款账户到账金额一致</small>
        </div>
        <div>
          <span>核对码</span>
          <strong>{{ pickupCode }}</strong>
          <small>与顾客页面核对码一致</small>
        </div>
        <div>
          <span>顾客手机号</span>
          <strong>{{ order.customer_phone || '未留手机号' }}</strong>
          <small>{{ paymentMarkedAt ? `标记付款：${paymentMarkedAt}` : '暂无标记时间' }}</small>
        </div>
        <div>
          <span>商品数量</span>
          <strong>{{ totalQuantity }} 件</strong>
          <small>{{ order.customer_note ? '顾客有备注，处理前请查看' : '顾客无特殊备注' }}</small>
        </div>
      </div>
      <div class="payment-check-note">
        <span>顾客备注</span>
        <strong>{{ order.customer_note || '无特殊备注' }}</strong>
      </div>
      <div class="payment-check-actions">
        <el-button v-if="canWrite" type="warning" size="large" :loading="confirmPaymentSaving" @click="confirmPayment">已核对到账，确认收款</el-button>
        <el-button v-if="canContactCustomer" size="large" @click="callCustomer">联系顾客</el-button>
        <el-button size="large" plain @click="copyText(order.order_no, '订单号已复制')">复制订单号</el-button>
      </div>
    </section>

    <section class="fulfillment-strip">
      <div class="pickup-focus">
        <strong v-if="Number(order.table_no) > 0" class="table-number">{{ order.table_label || `${order.table_no}号桌` }}</strong>
        <span>核对码</span>
        <strong>{{ pickupCode }}</strong>
        <small>{{ order.status === 'received' ? `待接单已等待 ${waitText}` : statusLabel(order.status) }}</small>
      </div>
      <div class="fulfillment-card">
        <span>顾客联系</span>
        <strong>{{ order.customer_phone || '未留手机号' }}</strong>
        <div class="inline-actions">
          <el-button v-if="canContactCustomer" size="small" text type="primary" @click="callCustomer">拨打</el-button>
          <el-button v-if="canContactCustomer" size="small" text @click="copyText(order.customer_phone, '手机号已复制')">复制</el-button>
        </div>
      </div>
      <div class="fulfillment-card">
        <span>下单时间</span>
        <strong>{{ formatTime(order.created_at) }}</strong>
        <small v-if="order.paid_at">支付：{{ formatTime(order.paid_at) }}</small>
      </div>
      <div class="fulfillment-card highlight">
        <span>确认后净额</span>
        <strong>{{ formatMoney(confirmedNetAmount) }}</strong>
        <small>{{ netAmountHint }}</small>
      </div>
    </section>


    <section class="receipt-grid">
      <DataPanel eyebrow="汇总" title="订单小票" description="用于商家核对顾客、门店、应收、收款状态、优惠和退款。">
        <div class="status-row">
          <el-tag size="large" :type="statusType(order.status)" effect="plain">{{ statusLabel(order.status) }}</el-tag>
          <el-tag size="large" :type="refundType(order.refund_status)" effect="plain">{{ refundLabel(order.refund_status) }}</el-tag>
          <el-tag v-if="order.settlement_id" size="large" type="success" effect="plain">已进结算单</el-tag>
        </div>

        <div class="kitchen-check">
          <div>
            <span>订单核对码</span>
            <strong>{{ pickupCode }}</strong>
          </div>
          <div>
            <span>商品总数</span>
            <strong>{{ totalQuantity }} 件</strong>
          </div>
          <div>
            <span>顾客备注</span>
            <strong>{{ order.customer_note || '无特殊备注' }}</strong>
          </div>
        </div>

        <div class="summary-grid printable">
          <div class="summary-item">
            <span>门店</span>
            <strong>{{ order.store?.name || '-' }}</strong>
          </div>
          <div class="summary-item">
            <span>顾客手机号</span>
            <strong>{{ order.customer_phone || '-' }}</strong>
          </div>
          <div class="summary-item">
            <span>订单原价</span>
            <strong>{{ formatMoney(order.amount) }}</strong>
          </div>
          <div class="summary-item">
            <span>优惠金额</span>
            <strong>-{{ formatMoney(order.discount_amount) }}</strong>
          </div>
          <div class="summary-item highlight">
            <span>应收金额</span>
            <strong>{{ formatMoney(receivableAmount) }}</strong>
          </div>
          <div class="summary-item">
            <span>收款状态</span>
            <strong>{{ paymentState.title }}</strong>
          </div>
          <div class="summary-item">
            <span>已退款</span>
            <strong>{{ formatMoney(order.refunded_amount) }}</strong>
          </div>
          <div class="summary-item">
            <span>可退金额</span>
            <strong>{{ formatMoney(refundableAmount) }}</strong>
          </div>
          <div class="summary-item">
            <span>支付时间</span>
            <strong>{{ formatTime(order.paid_at) }}</strong>
          </div>
        </div>
      </DataPanel>

      <DataPanel eyebrow="处理" title="订单处理" :description="canWrite ? (pageActions.isStaff ? '商家可以在这里完成接单和履约完成。' : '商家可以在这里完成接单、履约完成、关闭订单和内部备注。') : '订阅到期后仅可查看订单状态与处理记录，订单处理需续费后恢复。'">
        <div class="handler-card">
          <span>{{ nextStep.label }}</span>
          <strong>{{ nextStep.title }}</strong>
          <small>{{ nextStep.text }}</small>
        </div>
        <div class="fulfillment-checklist">
          <div v-for="item in fulfillmentChecklist" :key="item.label" :class="{ done: item.done }">
            <span>{{ item.done ? '✓' : '·' }}</span>
            <p>{{ item.label }}</p>
          </div>
        </div>
        <div v-if="canWrite" class="action-stack">
          <div class="primary-action-group">
            <span>推荐主动作</span>
            <el-button v-if="order.status === 'payment_confirming'" type="warning" size="large" :loading="confirmPaymentSaving" @click="confirmPayment">已核对到账，确认收款</el-button>
            <el-button v-else-if="['submitted', 'received'].includes(order.status)" type="primary" size="large" :loading="acceptSaving" @click="acceptAndPrint">接单并打印小票</el-button>
            <el-button v-else-if="['accepted', 'preparing'].includes(order.status) && canConfirmReceipt" type="warning" size="large" :loading="confirmPaymentSaving" @click="confirmPayment">先核对到账，再完成履约</el-button>
            <el-button v-else-if="['accepted', 'preparing'].includes(order.status) && canCompleteOrder" type="success" size="large" :loading="completeSaving" @click="complete">履约完成，标记完成</el-button>
            <strong v-else>{{ primaryActionFallback }}</strong>
          </div>
          <div class="secondary-action-group">
            <span>辅助处理</span>
            <div>
              <el-button v-if="['submitted', 'received'].includes(order.status)" plain :loading="acceptSaving" @click="accept">只接单不打印</el-button>
              <el-popconfirm
                v-if="pageActions.orderDetail.closeOrder && canClose(order)"
                title="确认关闭这笔订单吗？"
                confirm-button-text="关闭"
                cancel-button-text="取消"
                @confirm="close"
              >
                <template #reference>
                  <el-button type="danger" plain>关闭订单</el-button>
                </template>
              </el-popconfirm>
              <el-button v-if="pageActions.orderDetail.refundEntry && canRefund(order)" type="warning" plain @click="openRefund">记录售后退款</el-button>
              <el-button v-if="pageActions.orderDetail.noteEdit" plain @click="openNote">编辑内部备注</el-button>
            </div>
          </div>
        </div>
        <div class="process-tip">
          <strong>{{ paymentState.title }}</strong>
          <p>{{ paymentState.hint }}</p>
        </div>
      </DataPanel>
    </section>

    <section class="content-grid">
      <DataPanel eyebrow="进度" title="订单进度" description="按交易流程展示订单当前所在阶段。">
        <el-timeline class="order-timeline">
          <el-timeline-item v-for="item in timeline" :key="item.status" :type="timelineType(item)" :timestamp="item.time">
            <strong>{{ item.title }}</strong>
            <p>{{ item.description }}</p>
          </el-timeline-item>
        </el-timeline>
      </DataPanel>

      <DataPanel eyebrow="备注" title="备注信息" description="区分顾客备注和商家内部备注，避免履约信息遗漏。">
        <div class="note-grid">
          <div>
            <span>顾客备注</span>
            <p>{{ order.customer_note || '顾客暂无备注。' }}</p>
          </div>
          <div>
            <span>商家内部备注</span>
            <p>{{ order.merchant_note || '暂无内部备注。可记录顾客偏好、异常情况或履约提醒。' }}</p>
          </div>
        </div>
      </DataPanel>
    </section>

    <section v-if="appendLogs.length" class="append-board">
      <div class="append-head">
        <div>
          <span>追加商品</span>
          <strong>顾客追加了 {{ appendLogs.length }} 轮商品</strong>
          <p>商品明细已合并到当前订单金额；下方记录用于商家核对哪些内容是后续追加的。</p>
        </div>
        <el-button plain type="primary" @click="printOrder">打印含追加记录小票</el-button>
      </div>
      <div class="append-list">
        <article v-for="(log, index) in appendLogs" :key="`append-${index}`" class="motion-stagger-item" :style="{ '--stagger-delay': Math.min(index, 4) * 50 + 'ms' }">
          <b>第 {{ index + 1 }} 轮追加</b>
          <p>{{ log.text || '顾客追加商品' }}</p>
          <small>{{ formatTime(log.time) }}</small>
        </article>
      </div>
    </section>

    <DataPanel eyebrow="商品" title="商品明细" description="商品以创建订单时的快照为准，后续商品改价不会影响历史订单。">
      <div class="items-summary">
        <span>共 {{ (order.items || []).length }} 个商品条目 / {{ totalQuantity }} 件</span>
        <strong>应收 {{ formatMoney(receivableAmount) }}</strong>
      </div>
      <el-table :data="order.items || []" class="items-table">
        <template #empty>
          <el-empty description="暂无商品明细">
            <el-button type="primary" @click="router.push('/merchant/orders')">返回订单列表</el-button>
          </el-empty>
        </template>
        <el-table-column label="商品" min-width="220">
          <template #default="{ row }">
            <div class="product-cell">
              <img v-if="row.image_url" :src="row.image_url" alt="" />
              <div>
                <strong>{{ row.name }}</strong>
                <p>{{ row.description || '暂无描述' }}</p>
                <small v-if="row.specification" class="product-snapshot">规格：{{ row.specification }}</small>
                <small v-if="row.minimum_order_quantity > 1" class="product-snapshot">下单时最低 {{ row.minimum_order_quantity }}{{ row.sales_unit || '件' }}</small>
                <small v-if="row.applied_tier_min_quantity > 0" class="product-snapshot">实际按 {{ row.applied_tier_min_quantity }}{{ row.sales_unit || '件' }}档计价</small>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="单价" width="140">
          <template #default="{ row }">{{ formatMoney(row.price) }}<span v-if="row.sales_unit"> / {{ row.sales_unit }}</span></template>
        </el-table-column>
        <el-table-column label="数量" width="110">
          <template #default="{ row }">{{ row.quantity }}<span v-if="row.sales_unit"> {{ row.sales_unit }}</span></template>
        </el-table-column>
        <el-table-column label="小计" width="120">
          <template #default="{ row }">{{ formatMoney(itemLineAmount(row)) }}</template>
        </el-table-column>
      </el-table>
    </DataPanel>

    <DataPanel eyebrow="记录" title="内部处理记录" description="接单、完成、关闭、退款等关键动作都会沉淀为后续复盘依据。">
      <el-timeline class="order-timeline">
        <el-timeline-item v-for="(log, index) in order.operation_logs || []" :key="index" type="primary" :timestamp="formatTime(log.time)">
          <strong>{{ log.text || actionLabel(log.action) }}</strong>
          <p>{{ actionLabel(log.action) }}</p>
        </el-timeline-item>
      </el-timeline>
      <el-empty v-if="!(order.operation_logs || []).length" description="暂无处理记录">
        <el-button type="primary" @click="router.push('/merchant/orders')">返回订单列表</el-button>
      </el-empty>
    </DataPanel>

        </template>

    <el-drawer v-model="refundDrawerVisible" :title="pageActions.orderDetail.refundRecordsEntry ? '退款记录' : '售后退款'" size="min(680px, 100%)" destroy-on-close>
      <p class="drawer-desc">{{ pageActions.orderDetail.refundRecordsEntry ? '只读查看退款状态、退款金额和已有退款记录。' : '统一查看退款状态、退款金额、确认后净额和人工处理提示。' }}</p>
      <div class="refund-dashboard">
        <div class="refund-status-card" :class="order.refund_status || 'none'">
          <span>退款状态</span>
          <strong>{{ refundLabel(order.refund_status) }}</strong>
          <p>{{ refundStatusDescription }}</p>
        </div>
        <div class="refund-metric">
          <span>已退金额</span>
          <strong>{{ formatMoney(order.refunded_amount) }}</strong>
        </div>
        <div class="refund-metric">
          <span>可退金额</span>
          <strong>{{ formatMoney(refundableAmount) }}</strong>
        </div>
        <div class="refund-metric highlight">
          <span>确认后净额</span>
          <strong>{{ formatMoney(confirmedNetAmount) }}</strong>
          <small>{{ netAmountHint }}</small>
        </div>
      </div>

      <div v-if="pageActions.orderDetail.refundAdvice" class="refund-advice">
        <strong>{{ refundAdvice.title }}</strong>
        <p>{{ refundAdvice.text }}</p>
        <el-button type="warning" plain :disabled="!canRefund(order)" @click="openRefundForm">{{ refundAdvice.button }}</el-button>
      </div>

      <div v-if="pageActions.orderDetail.manualRefundRecord" class="manual-refund-record">
        <strong>线下已退款，登记</strong>
        <p>平台不退钱，商家线下退款后仅作登记。仅适用于顾客直接付给门店（商户收款码）的订单：先在线下把钱退给顾客，再来这里登记金额和原因。</p>
        <el-button v-if="canWrite" type="success" plain :disabled="!canManualRefundRecord" @click="openManualRefundForm">线下已退款，登记</el-button>
        <small v-if="!canManualRefundRecord">当前订单不符合登记条件：需已付款、商户收款码渠道、状态为待接单 / 已接单 / 已完成 / 已关闭，且仍有可退金额。</small>
      </div>

      <div v-if="refundLogs.length || Number(order.refunded_amount || 0) > 0" class="refund-records">
        <div class="refund-record-head">
          <span>退款记录</span>
          <strong>{{ refundLogs.length || 1 }} 条</strong>
        </div>
        <article v-for="(log, index) in refundLogs" :key="index">
          <div>
            <strong>{{ log.text || '退款记录' }}</strong>
            <small>{{ actionLabel(log.action) }}</small>
            <el-tag v-if="String(log.action || '').startsWith('refund_manual_record')" type="warning" size="small">线下登记</el-tag>
          </div>
          <span>{{ formatTime(log.time) }}</span>
        </article>
        <p v-if="!refundLogs.length">{{ pageActions.orderDetail.refundRecordsEntry ? '系统已有退款金额记录，但暂无更详细的操作日志。' : '系统已有退款金额记录，但暂无更详细的操作日志。建议补充退款原因，方便后续财务核对。' }}</p>
      </div>
      <el-empty v-else :description="pageActions.orderDetail.refundRecordsEntry ? '该订单暂无退款记录' : '该订单暂无退款记录，顾客申请售后后可在这里记录'">
        <el-button v-if="pageActions.orderDetail.refundEntry" type="warning" plain :disabled="!canRefund(order)" @click="openRefundForm">记录退款</el-button>
        <el-button v-if="pageActions.orderDetail.manualRefundRecord" type="success" plain :disabled="!canManualRefundRecord" @click="openManualRefundForm">线下已退款，登记</el-button>
      </el-empty>
    </el-drawer>

    <el-dialog v-model="manualRefundDialogVisible" title="线下退款登记" width="min(560px, calc(100vw - 32px))">
      <el-alert
        class="refund-alert"
        type="warning"
        show-icon
        :closable="false"
        title="平台不退钱，商家线下退款后仅作登记"
        description="请确认已在线下把钱退给顾客；提交后只在平台记账，不会调用任何支付渠道退款。"
      />
      <el-form label-width="100px">
        <el-form-item label="可退金额">
          <el-input :model-value="formatMoney(refundableAmount)" disabled />
        </el-form-item>
        <el-form-item label="登记方式">
          <el-radio-group v-model="manualRefundForm.full">
            <el-radio-button :label="true">全额登记</el-radio-button>
            <el-radio-button :label="false">自定义金额</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="!manualRefundForm.full" label="登记金额">
          <el-input-number v-model="manualRefundForm.amount_yuan" :min="0.01" :max="refundableAmount / 100" :precision="2" />
        </el-form-item>
        <el-form-item label="退款原因">
          <el-input v-model="manualRefundForm.reason" type="textarea" :rows="3" maxlength="255" show-word-limit placeholder="例如：顾客现金退款，已线下退回" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="manualRefundDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="manualRefundSaving" @click="submitManualRefund">确认登记</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="noteDialogVisible" title="订单内部备注" width="min(520px, calc(100vw - 32px))">
      <el-input
        v-model="noteForm.merchant_note"
        type="textarea"
        :rows="4"
        maxlength="500"
        show-word-limit
        placeholder="可记录顾客偏好、异常情况、履约提醒等，仅商家端可见。"
      />
      <template #footer>
        <el-button @click="noteDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveNote">保存备注</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="refundDialogVisible" title="售后退款记录" width="min(560px, calc(100vw - 32px))">
      <el-alert
        class="refund-alert"
        type="warning"
        show-icon
        :closable="false"
        title="系统会先预占可退金额，再调用支付宝退款；若结果不确定，额度将继续预占，请先核对渠道，不要重复发起。"
      />
      <el-form label-width="100px">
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
        <el-button type="primary" :loading="refundSaving" @click="submitRefund">确认记录退款</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness, merchantRoleFromToken } from '../../utils/merchantSubscriptionState'
import { merchantPcActionVisibility } from '../../utils/merchantStaff'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  acceptMerchantOrder,
  closeMerchantOrder,
  confirmMerchantOrderPayment,
  completeMerchantOrder,
  fetchMerchantOrderDetail,
  recordManualRefundMerchantOrder,
  refundMerchantOrder,
  updateMerchantOrderNote
} from '../../api/modules'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { orderReceiptPrintability, printStoreOrderReceipt } from '../../utils/orderReceipt'
import { isContactableCustomerPhone } from '../../utils/customerPhone'
import { createSubmitGuard } from '../../utils/submitGuard'
import { createLatestRequestGuard } from '../../utils/latestRequest'
import { merchantPaymentTimelineStage } from '../../utils/merchantPaymentTimeline'
import { clearRefundIdempotency, getOrCreateRefundIdempotency } from '../../utils/refundIdempotency'
import { refundErrorClearsIdempotency, refundSubmitOutcome } from '../../utils/refundReview'
import {
  buildManualRefundPayload,
  canShowManualRefundRecord,
  clearManualRefundIdempotency,
  getOrCreateManualRefundIdempotency,
  manualRefundAmountError,
  manualRefundReasonError,
  manualRefundSubmitMessage
} from '../../utils/manualRefundRecord'

const route = useRoute()
const router = useRouter()
const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const pageActions = computed(() => merchantPcActionVisibility(merchantRoleFromToken(authStore.token), canWrite.value))
const order = ref({})
const loading = ref(false)
const loadError = ref('')
const refreshError = ref('')
const loadedOrderId = ref('')
const detailLoadGuard = createLatestRequestGuard()
const hasLoadedCurrent = computed(() => Boolean(loadedOrderId.value) && String(loadedOrderId.value) === String(route.params.id))
const canContactCustomer = computed(() => isContactableCustomerPhone(order.value.customer_phone))
const noteDialogVisible = ref(false)
const refundDialogVisible = ref(false)
const refundDrawerVisible = ref(false)
const refundSaving = ref(false)
const refundIdempotencyKey = ref('')
const refundIdempotencyPayload = ref('')
const manualRefundDialogVisible = ref(false)
const manualRefundSaving = ref(false)
const manualRefundIdempotencyKey = ref('')
const manualRefundIdempotencyPayload = ref('')
// 订单操作防重复提交：与线下退款提交同一模式（进行中标志 + finally 复位），
// 每操作一个独立 guard，互不阻塞；ref 同时驱动按钮 :loading。
const confirmPaymentSaving = ref(false)
const acceptSaving = ref(false)
const completeSaving = ref(false)
const confirmPaymentGuard = createSubmitGuard(confirmPaymentSaving)
const acceptGuard = createSubmitGuard(acceptSaving)
const completeGuard = createSubmitGuard(completeSaving)
const noteForm = reactive({ merchant_note: '' })
const refundForm = reactive({ full: true, amount_yuan: 0, reason: '' })
const manualRefundForm = reactive({ full: true, amount_yuan: 0, reason: '' })

// 路由切换时旧订单的弹窗/抽屉与临时表单必须失效，避免在新订单上下文提交旧订单操作。
const resetOrderActionState = () => {
  refundDrawerVisible.value = false
  refundDialogVisible.value = false
  manualRefundDialogVisible.value = false
  noteDialogVisible.value = false
  noteForm.merchant_note = ''
  refundForm.full = true
  refundForm.amount_yuan = 0
  refundForm.reason = ''
  manualRefundForm.full = true
  manualRefundForm.amount_yuan = 0
  manualRefundForm.reason = ''
  refundIdempotencyKey.value = ''
  refundIdempotencyPayload.value = ''
  manualRefundIdempotencyKey.value = ''
  manualRefundIdempotencyPayload.value = ''
}
const isCurrentOrderContext = (orderId) => hasLoadedCurrent.value
  && String(orderId) === String(route.params.id)
  && String(order.value.id) === String(orderId)
const isStillOnOrderRoute = (orderId) => String(route.params.id) === String(orderId)
const guardCurrentOrderAction = (orderId) => {
  if (isCurrentOrderContext(orderId)) return true
  ElMessage.warning('订单已切换，未提交旧订单操作。')
  return false
}

const receivableAmount = computed(() => Number(order.value.total_amount ?? order.value.amount ?? 0))
const paidAmount = computed(() => Number(order.value.paid_amount ?? order.value.total_amount ?? order.value.amount ?? 0))
const isConfirmedPaid = computed(() => Boolean(order.value.paid_at) && paidAmount.value > 0)
const canCompleteOrder = computed(() => receivableAmount.value <= 0 || isConfirmedPaid.value)
const canConfirmReceipt = computed(() => receivableAmount.value > 0 && !isConfirmedPaid.value && ['payment_confirming', 'submitted', 'preparing', 'accepted'].includes(order.value.status))
const refundableAmount = computed(() => {
  if (!isConfirmedPaid.value) return 0
  return Math.max(paidAmount.value - Number(order.value.refunded_amount || 0), 0)
})
const confirmedNetAmount = computed(() => {
  if (!isConfirmedPaid.value) return 0
  return Math.max(paidAmount.value - Number(order.value.refunded_amount || 0), 0)
})
// 线下登记入口可见条件不依赖后端 can_refund（人工确认收款的订单
// can_refund 为 false）：只看已付款、商户收款码渠道、订单状态与剩余可退金额。
const canManualRefundRecord = computed(() => canShowManualRefundRecord(order.value))
const netAmountHint = computed(() => {
  if (!isConfirmedPaid.value) return '未确认收款，不计入已确认收款'
  if (Number(order.value.refunded_amount || 0) > 0) return '已扣除退款'
  return '已确认收款'
})
const refundLogs = computed(() => (Array.isArray(order.value.operation_logs) ? order.value.operation_logs : []).filter((item) => ['refund', 'refund_manual_record', 'refund_manual_record_pending_review'].includes(item.action)))
const appendLogs = computed(() => (Array.isArray(order.value.operation_logs) ? order.value.operation_logs : []).filter((item) => item.action === 'items_appended'))
const totalQuantity = computed(() => (Array.isArray(order.value.items) ? order.value.items : []).reduce((sum, item) => sum + Number(item.quantity || 0), 0))
const paymentMarkedAt = computed(() => logTime('customer_paid') || logTime('submitted') || '')
const pickupCode = computed(() => {
  const text = String(order.value.order_no || order.value.id || '')
  return text ? text.slice(-4).toUpperCase() : '-'
})
const waitMinutes = computed(() => {
  const baseTime = order.value.paid_at || order.value.created_at
  const timestamp = baseTime ? new Date(baseTime).getTime() : 0
  if (!timestamp) return 0
  return Math.max(Math.floor((Date.now() - timestamp) / 60000), 0)
})
const waitText = computed(() => {
  if (waitMinutes.value < 60) return `${waitMinutes.value} 分钟`
  const hours = Math.floor(waitMinutes.value / 60)
  const minutes = waitMinutes.value % 60
  return minutes ? `${hours} 小时 ${minutes} 分钟` : `${hours} 小时`
})
const paymentState = computed(() => {
  if (receivableAmount.value <= 0) {
    return { title: '无需付款', hint: '本单应付金额为 0 元，不计入已确认收款或对账。' }
  }
  if (order.value.status === 'pending') {
    return { title: '等待顾客支付', hint: '未付款订单不计入已确认收款，也不建议提前处理。' }
  }
  if (order.value.status === 'failed') {
    return { title: '支付未完成', hint: '顾客可在订单状态页重新支付，商家先不要接单处理。' }
  }
  if (order.value.status === 'payment_confirming') {
    return { title: '待确认收款', hint: '顾客已标记付款，请核对商家收款账户到账后再确认。' }
  }
  if (order.value.status === 'submitted') {
    return { title: '稍后结算', hint: '该订单已提交给商家，当前不按已付款处理；标记履约完成前仍须确认实际到账。' }
  }
  if (['preparing', 'accepted'].includes(order.value.status) && !isConfirmedPaid.value) {
    return { title: '待确认收款', hint: '顾客付款声明或返回订单页不代表到账；请核对实际收款后确认，系统才允许标记履约完成。' }
  }
  if (isConfirmedPaid.value) {
    return { title: '付款已确认', hint: '付款成功后订单直接进入商家处理，不需要商家审核付款。' }
  }
  return { title: '待核对', hint: '请核对订单状态和支付记录。' }
})
const refundRiskTitle = computed(() => {
  if (order.value.refund_status === 'full') return '已全额退款'
  if (order.value.refund_status === 'partial') return '部分退款'
  if (Number(order.value.refunded_amount || 0) > 0) return '有退款记录'
  return '暂无退款'
})
const settlementState = computed(() => {
  if (order.value.settlement_id && isConfirmedPaid.value) return { title: '已进结算单', hint: '该订单已被纳入结算记录，退款后需同步核对结算。' }
  if (isConfirmedPaid.value && ['accepted', 'completed'].includes(order.value.status)) return { title: '待结算核对', hint: '可在财务对账中按周期汇总，退款后以确认后净额为准。' }
  return { title: '未进入结算', hint: '未付款或异常订单不会进入已确认收款对账。' }
})
const briefTone = computed(() => {
  if (order.value.status === 'received') return 'primary'
  if (order.value.status === 'submitted') return 'primary'
  if (order.value.status === 'payment_confirming') return 'warning'
  if (order.value.status === 'preparing') return 'success'
  if (order.value.status === 'accepted') return 'success'
  if (['pending', 'failed'].includes(order.value.status)) return 'warning'
  if (Number(order.value.refunded_amount || 0) > 0) return 'refund'
  return 'neutral'
})
const nextStep = computed(() => {
  if (!canWrite.value) return { label: '只读查看', title: '订单详情仅供查看', text: '订阅到期后不能确认收款、接单、完成、关闭、备注或处理退款；续费后恢复经营处理。' }
  if (order.value.status === 'pending') {
    return {
      label: '支付待完成',
      title: '等待顾客完成支付',
      text: '这笔订单还没有形成已确认收款，顾客可在订单状态页继续支付；商家只需核对，不建议提前处理。'
    }
  }
  if (order.value.status === 'failed') {
    return {
      label: '支付异常',
      title: '支付未完成，先不要履约',
      text: '可引导顾客回到订单状态页重新支付。支付成功后系统会自动进入商家处理。'
    }
  }
  if (order.value.status === 'submitted') {
    return {
      label: '建议动作',
      title: '确认订单并处理',
      text: '订单已提交，建议确认后打印小票或进入处理流程。'
    }
  }
  if (order.value.status === 'payment_confirming') {
    return {
      label: '建议动作',
      title: '核对到账并确认收款',
      text: '顾客已点击“我已付款”。请先核对支付宝/微信实际到账，再确认收款；确认后订单才会计入已确认收款。'
    }
  }
  if (order.value.status === 'received') {
    return {
      label: '建议动作',
      title: '接单并打印小票',
      text: '顾客已付款，建议接单后立即打印订单小票，减少漏单和备注遗漏。'
    }
  }
  if (order.value.status === 'accepted' || order.value.status === 'preparing') {
    if (receivableAmount.value > 0 && !isConfirmedPaid.value) {
      return {
        label: '完成前需确认收款',
        title: '先核对到账，再完成履约',
        text: '订单可以继续处理，但只有确认实际收到款项后才能标记完成。顾客点击“我已付款”或从微信返回订单页都不等于到账。'
      }
    }
    return {
      label: '建议动作',
      title: '完成履约后标记完成',
      text: '订单正在处理或履约，完成后及时标记，方便财务对账和后续复购分析。'
    }
  }
  if (order.value.status === 'completed') {
    return {
      label: '复盘动作',
      title: '订单已完成，关注复购',
      text: '可以引导顾客分享领券，并把热销商品用于下一轮活动。'
    }
  }
  if (order.value.status === 'closed') {
    if (pageActions.value.isStaff) {
      return { label: '核对动作', title: '订单已关闭', text: '如有疑问，请联系商家管理员核对。' }
    }
    return {
      label: '核对动作',
      title: '订单已关闭，核对退款和备注',
      text: '如发生退款或取消，请确认退款原因、支付渠道和内部备注都已记录。'
    }
  }
  return {
    label: '核对动作',
    title: '请先核对订单状态',
    text: '当前状态不明确，建议返回订单列表刷新后再处理。'
  }
})
const refundStatusDescription = computed(() => {
  if (!isConfirmedPaid.value) return '订单尚未确认收款，暂不产生可退金额。'
  if (order.value.refund_status === 'processing') return '支付渠道结果尚未确认，退款额度仍被预占；请先核对渠道，不要再次发起退款。'
  if (order.value.refund_status === 'full') return '该订单已记录全额退款，确认后净额为 0。'
  if (order.value.refund_status === 'partial') return '该订单已记录部分退款，仍有剩余确认后净额。'
  if (Number(order.value.refunded_amount || 0) > 0) return '已有退款金额记录，请核对退款状态是否同步。'
  return '该订单暂未记录退款。'
})
const refundAdvice = computed(() => {
  if (order.value.refund_status === 'processing') {
    return {
      title: '退款结果待核查',
      text: '渠道尚未给出可确认结果，系统已保留退款额度；请先对账，不要再次发起退款。',
      button: '待核查'
    }
  }
  if (order.value.refund_status === 'full') {
    return {
      title: '售后已完成',
      text: '当前订单已全额退款，建议核对支付渠道到账状态，并在内部备注中记录顾客沟通结果。',
      button: '已全额退款'
    }
  }
  if (order.value.refund_status === 'partial') {
    return {
      title: '仍可继续退款',
      text: `订单已部分退款，剩余可退 ${formatMoney(refundableAmount.value)}。如后续继续售后，可继续追加退款记录。`,
      button: '追加退款'
    }
  }
  if (canRefund(order.value)) {
    return {
      title: '可发起售后退款',
      text: '当前订单已确认收款且仍有可退金额。如顾客投诉、缺货或取消履约，可先记录退款原因，后续再接真实支付渠道退款。',
      button: '记录退款'
    }
  }
  return {
    title: '暂不可退款',
    text: '订单未进入可退款状态，或已无可退金额。请先确认支付和订单状态。',
    button: '不可退款'
  }
})
const fulfillmentChecklist = computed(() => [
  {
    label: paymentChecklistText.value,
    done: paymentChecklistDone.value
  },
  {
    label: order.value.customer_note ? `已查看顾客备注：${order.value.customer_note}` : '顾客无特殊备注',
    done: true
  },
  {
    label: !['submitted', 'payment_confirming', 'received'].includes(order.value.status) ? '已处理接单动作' : '待处理：建议确认后打印小票',
    done: !['submitted', 'payment_confirming', 'received'].includes(order.value.status)
  },
  {
    label: ['completed', 'closed'].includes(order.value.status) ? '订单已结束，后续只需核对售后/退款' : '履约完成后及时标记完成',
    done: ['completed', 'closed'].includes(order.value.status)
  }
])

const paymentChecklistText = computed(() => {
  if (receivableAmount.value <= 0) return '无需付款，可按门店流程处理订单'
  if (order.value.status === 'payment_confirming') return '顾客已标记付款：等待商家确认到账'
  if (isConfirmedPaid.value) return '付款已确认，无需商家二次审核付款'
  if (['submitted', 'preparing', 'accepted'].includes(order.value.status)) return '先处理后结算订单：标记履约完成前，商家须核对并确认实际到账'
  return '等待顾客完成支付后再履约'
})
const paymentChecklistDone = computed(() => receivableAmount.value <= 0 || isConfirmedPaid.value)
const primaryActionFallback = computed(() => {
  if (['pending', 'failed'].includes(order.value.status)) return '等待顾客完成支付，商家暂不处理履约'
  if (order.value.status === 'completed') return '订单已完成，可继续核对售后或打印小票'
  if (order.value.status === 'closed') return '订单已关闭，只需核对退款和备注'
  return '暂无推荐主动作'
})

const timeline = computed(() => [
  { status: 'pending', title: '订单创建', description: '顾客已提交订单，等待支付。', time: formatTime(order.value.created_at) },
  { status: 'received', ...merchantPaymentTimelineStage(order.value.status, isConfirmedPaid.value), time: formatTime(order.value.paid_at || logTime('submitted') || logTime('customer_paid') || logTime('paid') || order.value.created_at) },
  { status: 'accepted', title: order.value.status === 'payment_confirming' ? '确认收款' : order.value.status === 'preparing' ? '商家处理中' : '商家接单', description: order.value.status === 'payment_confirming' ? '请核对到账后点击确认收款。' : order.value.status === 'preparing' ? '门店已开启自动接单，订单进入处理流程。' : '商家接单后开始处理或履约。', time: logTime('accepted') || logTime('auto_accepted') || logTime('merchant_payment_confirmed') || (['accepted', 'preparing', 'completed'].includes(order.value.status) ? formatTime(order.value.updated_at) : '-') },
  { status: 'completed', title: order.value.status === 'closed' ? '订单关闭' : '订单完成', description: order.value.status === 'closed' ? '订单已关闭或取消。' : '服务或商品已完成交付。', time: logTime(order.value.status === 'closed' ? 'closed' : 'completed') || (order.value.status === 'completed' ? formatTime(order.value.updated_at) : '-') }
])

const load = async () => {
  const token = detailLoadGuard.begin()
  const requestedId = String(route.params.id)
  loading.value = true
  try {
    const res = await fetchMerchantOrderDetail(requestedId)
    if (!detailLoadGuard.isCurrent(token)) return false
    const nextOrder = res.data?.order
    if (!nextOrder || typeof nextOrder !== 'object' || nextOrder.id == null) {
      throw new Error('订单详情接口返回数据格式异常')
    }
    order.value = nextOrder
    loadedOrderId.value = String(nextOrder.id)
    loadError.value = ''
    refreshError.value = ''
    return true
  } catch (error) {
    if (!detailLoadGuard.isCurrent(token)) return false
    const status = error?.response?.status
    const message = status === 404
      ? '订单不存在或已被删除。'
      : status === 403
        ? '权限不足：当前账号无权查看该订单。'
        : '订单详情加载失败，无法确认订单状态，请重试。'
    if (String(loadedOrderId.value) === requestedId) {
      refreshError.value = `详情刷新失败，当前展示可能不是最新数据。${message}`
    } else {
      loadError.value = message
    }
    return false
  } finally {
    if (detailLoadGuard.isCurrent(token)) loading.value = false
  }
}
const refreshAfterAction = async (expectedOrderId) => {
  // 请求期间已切换订单时，不用旧订单操作结果刷新新订单页面。
  if (expectedOrderId != null && !isStillOnOrderRoute(expectedOrderId)) return false
  const ok = await load()
  if (!ok) ElMessage.warning('操作已成功，但订单详情刷新失败，当前展示可能不是最新数据，请重试刷新。')
  return ok
}

const accept = async () => {
  const actionOrderId = order.value.id
  if (!guardCurrentOrderAction(actionOrderId)) return
  await acceptGuard.run(async () => {
    await acceptMerchantOrder(actionOrderId)
    ElMessage.success(isStillOnOrderRoute(actionOrderId) ? '订单已接单' : '原订单已接单（当前已切换订单）')
    await refreshAfterAction(actionOrderId)
  })
}

const confirmPayment = async () => {
  const actionOrderId = order.value.id
  if (!guardCurrentOrderAction(actionOrderId)) return
  try {
    await ElMessageBox.confirm(confirmPaymentHtml(), '确认收款核对', {
      type: 'warning',
      dangerouslyUseHTMLString: true,
      confirmButtonText: '已核对到账，确认收款',
      cancelButtonText: '先不确认'
    })
  } catch {
    return
  }
  if (!guardCurrentOrderAction(actionOrderId)) return
  await confirmPaymentGuard.run(async () => {
    await confirmMerchantOrderPayment(actionOrderId)
    ElMessage.success(isStillOnOrderRoute(actionOrderId) ? '已按门店核对结果确认收款' : '原订单已确认收款（当前已切换订单）')
    await refreshAfterAction(actionOrderId)
  })
}

const acceptAndPrint = async () => {
  if (!hasLoadedCurrent.value) { ElMessage.warning('订单尚未加载成功，不能接单打印。'); return }
  const printability = orderReceiptPrintability(order.value)
  if (!printability.ok) {
    ElMessage.warning(printability.message)
    return
  }
  if (printStoreOrderReceipt(order.value)) {
    await accept()
  } else {
    ElMessage.warning('打印窗口打开失败，可能是浏览器拦截弹窗，请允许弹窗后重试')
  }
}

const complete = async () => {
  const actionOrderId = order.value.id
  if (!guardCurrentOrderAction(actionOrderId)) return
  await completeGuard.run(async () => {
    await completeMerchantOrder(actionOrderId)
    ElMessage.success(isStillOnOrderRoute(actionOrderId) ? '订单已完成' : '原订单已完成（当前已切换订单）')
    await refreshAfterAction(actionOrderId)
  })
}

const close = async () => {
  const actionOrderId = order.value.id
  if (!guardCurrentOrderAction(actionOrderId)) return
  await closeMerchantOrder(actionOrderId)
  ElMessage.success(isStillOnOrderRoute(actionOrderId) ? '订单已关闭' : '原订单已关闭（当前已切换订单）')
  await refreshAfterAction(actionOrderId)
}

const openNote = () => {
  if (!hasLoadedCurrent.value) return
  noteForm.merchant_note = order.value.merchant_note || ''
  noteDialogVisible.value = true
}

const saveNote = async () => {
  const actionOrderId = order.value.id
  if (!guardCurrentOrderAction(actionOrderId)) return
  const merchantNote = noteForm.merchant_note
  await updateMerchantOrderNote(actionOrderId, { merchant_note: merchantNote })
  if (!isStillOnOrderRoute(actionOrderId)) {
    ElMessage.success('原订单备注已保存（当前已切换订单）')
    return
  }
  ElMessage.success('备注已保存')
  noteDialogVisible.value = false
  await refreshAfterAction(actionOrderId)
}

const openRefund = () => {
  if (!hasLoadedCurrent.value) return
  refundDrawerVisible.value = true
}

const openRefundForm = () => {
  if (!hasLoadedCurrent.value) return
  refundForm.full = true
  refundForm.amount_yuan = refundableAmount.value / 100
  refundForm.reason = ''
  refundIdempotencyKey.value = ''
  refundIdempotencyPayload.value = ''
  refundDialogVisible.value = true
}

const submitRefund = async () => {
  const actionOrderId = order.value.id
  if (!guardCurrentOrderAction(actionOrderId)) return
  const amount = refundForm.full ? 0 : Math.round(Number(refundForm.amount_yuan || 0) * 100)
  const requestPayload = { full: refundForm.full, amount, reason: refundForm.reason }
  await ElMessageBox.confirm('请确认退款金额和原因。系统将调用支付宝；若结果不确定，需先核对渠道后再处理。', '确认退款', { type: 'warning' })
  if (!guardCurrentOrderAction(actionOrderId)) return
  const orderID = actionOrderId
  const idempotency = getOrCreateRefundIdempotency(orderID, requestPayload, refundIdempotencyKey.value, refundIdempotencyPayload.value)
  if (idempotency.conflict) {
    ElMessage.warning('上一笔退款请求仍待核查或请求内容已改变，请保持原请求内容重试或先完成渠道对账。')
    return
  }
  refundIdempotencyKey.value = idempotency.key
  refundIdempotencyPayload.value = idempotency.fingerprint
  refundSaving.value = true
  try {
    const res = await refundMerchantOrder(orderID, {
      ...requestPayload,
      idempotency_key: refundIdempotencyKey.value
    })
    // M-D-02-A：HTTP 200 不等于退款成功，按后端 refunded/review_pending 判定；
    // 待复核/未知保留幂等键且不关弹窗，绝不提示退款成功。
    const outcome = refundSubmitOutcome(res?.data)
    if (outcome.clearIdempotency) clearRefundIdempotency(orderID)
    if (!isStillOnOrderRoute(orderID)) {
      // 请求已发送：如实提示原订单结果，不关闭新订单弹窗、不刷新新订单页。
      ElMessage[outcome.kind === 'success' ? 'success' : 'warning'](`原订单${outcome.message}（当前已切换订单）`)
      return
    }
    ElMessage[outcome.kind === 'success' ? 'success' : 'warning'](outcome.message)
    if (outcome.clearIdempotency) {
      refundIdempotencyKey.value = ''
      refundIdempotencyPayload.value = ''
      refundDialogVisible.value = false
    }
    await refreshAfterAction(orderID)
  } catch (error) {
    const message = String(error?.response?.data?.message || error?.message || '')
    if (refundErrorClearsIdempotency(message)) {
      clearRefundIdempotency(orderID)
      if (isStillOnOrderRoute(orderID)) {
        refundIdempotencyKey.value = ''
        refundIdempotencyPayload.value = ''
      }
    }
    if (!isStillOnOrderRoute(orderID)) {
      ElMessage.error('原订单退款请求失败（当前已切换订单），请返回原订单核对。')
      return
    }
    throw error
  } finally {
    refundSaving.value = false
  }
}

const openManualRefundForm = () => {
  if (!hasLoadedCurrent.value) return
  manualRefundForm.full = true
  manualRefundForm.amount_yuan = refundableAmount.value / 100
  manualRefundForm.reason = ''
  manualRefundIdempotencyKey.value = ''
  manualRefundIdempotencyPayload.value = ''
  manualRefundDialogVisible.value = true
}

const submitManualRefund = async () => {
  const actionOrderId = order.value.id
  if (!guardCurrentOrderAction(actionOrderId)) return
  const actionOrderNo = order.value.order_no
  const formSnapshot = { full: manualRefundForm.full, amount_yuan: manualRefundForm.amount_yuan, reason: manualRefundForm.reason }
  const amount = formSnapshot.full
    ? refundableAmount.value
    : Math.round(Number(formSnapshot.amount_yuan || 0) * 100)
  const amountError = manualRefundAmountError(amount, refundableAmount.value)
  if (amountError) {
    ElMessage.warning(amountError)
    return
  }
  const reasonError = manualRefundReasonError(formSnapshot.reason)
  if (reasonError) {
    ElMessage.warning(reasonError)
    return
  }
  try {
    await ElMessageBox.confirm(
      `平台不退钱，本次只登记商家已在线下退给顾客的 ${formatMoney(amount)}。提交后仅作记账，不会调用任何支付渠道。`,
      `确认登记线下退款 ${formatMoney(amount)}`,
      { type: 'warning', confirmButtonText: '确认登记', cancelButtonText: '返回检查' }
    )
  } catch {
    return
  }
  if (!guardCurrentOrderAction(actionOrderId)) return
  if (manualRefundSaving.value) return
  const requestPayload = { full: formSnapshot.full, amount, reason: formSnapshot.reason.trim() }
  const orderID = actionOrderId
  const idempotency = getOrCreateManualRefundIdempotency(
    orderID,
    actionOrderNo,
    requestPayload,
    manualRefundIdempotencyKey.value,
    manualRefundIdempotencyPayload.value
  )
  if (idempotency.conflict) {
    ElMessage.warning('上一笔线下退款登记请求内容已改变，请保持原请求内容重试或先核对退款记录。')
    return
  }
  manualRefundIdempotencyKey.value = idempotency.key
  manualRefundIdempotencyPayload.value = idempotency.fingerprint
  manualRefundSaving.value = true
  try {
    const res = await recordManualRefundMerchantOrder(orderID, buildManualRefundPayload({
      amountCents: requestPayload.amount,
      full: requestPayload.full,
      reason: requestPayload.reason,
      idempotencyKey: idempotency.key
    }))
    clearManualRefundIdempotency(orderID)
    if (!isStillOnOrderRoute(orderID)) {
      ElMessage.success('原订单线下退款登记已提交（当前已切换订单）')
      return
    }
    ElMessage.success(manualRefundSubmitMessage(res?.data))
    manualRefundIdempotencyKey.value = ''
    manualRefundIdempotencyPayload.value = ''
    manualRefundDialogVisible.value = false
    await refreshAfterAction(orderID)
  } catch (error) {
    ElMessage.error(!isStillOnOrderRoute(orderID)
      ? '原订单线下退款登记失败（当前已切换订单），请返回原订单核对。'
      : (error?.response?.data?.message || '线下退款登记失败，请核对金额与原因后重试'))
  } finally {
    manualRefundSaving.value = false
  }
}

const printOrder = () => {
  if (!hasLoadedCurrent.value) { ElMessage.warning('订单尚未加载成功，不能打印。'); return }
  const printability = orderReceiptPrintability(order.value)
  if (!printability.ok) {
    ElMessage.warning(printability.message)
    return
  }
  if (!printStoreOrderReceipt(order.value)) {
    ElMessage.warning('打印窗口打开失败，可能是浏览器拦截弹窗，请允许弹窗后重试')
  }
}
const copyText = async (text, message = '已复制') => {
  if (!text) return
  try {
    await navigator.clipboard.writeText(String(text))
    ElMessage.success(message)
  } catch {
    ElMessage.warning('当前浏览器不支持自动复制，请手动复制')
  }
}
const copyOrderNo = () => copyText(order.value.order_no, '订单号已复制')
const callCustomer = () => {
  if (!isContactableCustomerPhone(order.value.customer_phone)) return
  window.location.href = `tel:${order.value.customer_phone}`
}
const canClose = (row) => ['submitted', 'payment_confirming', 'received', 'preparing', 'accepted'].includes(row.status)
const canRefund = (row) => Boolean(row?.can_refund)
const itemLineAmount = (row) => Number(row.line_amount ?? row.amount ?? (Number(row.price || 0) * Number(row.quantity || 0)))
const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const formatTime = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const escapeHtml = (value) => String(value ?? '').replace(/[&<>"']/g, (char) => ({
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;'
}[char]))
const confirmPaymentHtml = () => `
  <div class="confirm-payment-card">
    <p>请先打开商家的收款账户核对实际到账。顾客点击“我已付款”或从微信返回订单页都不代表收款成功；只有核实到账后再确认。</p>
    <div><span>应收金额</span><strong>${escapeHtml(formatMoney(order.value.total_amount ?? order.value.amount ?? 0))}</strong></div>
    <div><span>订单号</span><strong>${escapeHtml(order.value.order_no || '-')}</strong></div>
    <div><span>核对码</span><strong>${escapeHtml(pickupCode.value)}</strong></div>
    <div><span>顾客手机号</span><strong>${escapeHtml(order.value.customer_phone || '未留手机号')}</strong></div>
    <div><span>商品数量</span><strong>${escapeHtml(totalQuantity.value)} 件</strong></div>
    <div><span>标记付款</span><strong>${escapeHtml(paymentMarkedAt.value || '-')}</strong></div>
    <div><span>顾客备注</span><strong>${escapeHtml(order.value.customer_note || '无')}</strong></div>
  </div>
`
const statusLabel = (status) => ({
  pending: '待支付',
  submitted: '已提交',
  payment_confirming: '待确认收款',
  preparing: '处理中',
  received: '待接单',
  accepted: '已接单',
  completed: '已完成',
  closed: '已关闭',
  failed: '支付失败'
}[status] || status || '-')
const statusType = (status) => ({
  pending: 'warning',
  submitted: 'primary',
  payment_confirming: 'warning',
  preparing: 'success',
  received: 'primary',
  accepted: 'success',
  completed: 'success',
  closed: 'info',
  failed: 'danger'
}[status] || 'info')
const refundLabel = (status) => ({
  none: '未退款',
  partial: '部分退款',
  full: '全额退款',
  processing: '退款待核查'
}[status] || '未退款')
const refundType = (status) => ({
  partial: 'warning',
  full: 'success',
  processing: 'danger'
}[status] || 'info')
const actionLabel = (action) => ({
  paid: '支付成功',
  stock_deducted: '旧库存记录',
  accepted: '商家已接单',
  submitted: '订单已提交',
  customer_paid: '顾客标记已付款',
  items_appended: '顾客追加商品',
  merchant_payment_confirmed: '商家确认收款',
  auto_accepted: '自动接单',
  completed: '商家已完成订单',
  closed: '订单已关闭',
  refund: '已记录退款',
  refund_manual_record: '线下退款已登记',
  refund_manual_record_pending_review: '线下退款登记待复核',
  note: '更新内部备注'
}[action] || action || '处理记录')
const logTime = (action) => {
  const logs = Array.isArray(order.value.operation_logs) ? order.value.operation_logs : []
  const log = logs.find((item) => item.action === action)
  return log?.time ? formatTime(log.time) : ''
}

const timelineType = (item) => {
  const normalizedStatus = order.value.status === 'closed' ? 'completed' : order.value.status === 'payment_confirming' ? 'accepted' : order.value.status
  const orderIndex = ['pending', 'received', 'accepted', 'completed'].indexOf(normalizedStatus)
  const itemIndex = ['pending', 'received', 'accepted', 'completed'].indexOf(item.status)
  return itemIndex >= 0 && itemIndex <= orderIndex ? 'success' : 'info'
}

watch(() => route.params.id, (id, prev) => {
  if (String(id) !== String(prev)) {
    resetOrderActionState()
    loadError.value = ''
    refreshError.value = ''
    void load()
  }
})
onMounted(load)
</script>

<style scoped>
.detail-state { padding: 48px 0; }
.order-detail-page {
  display: grid;
  gap: 16px;
}

.transaction-brief {
  display: grid;
  grid-template-columns: minmax(260px, 1fr) minmax(0, 1.6fr) auto;
  gap: 16px;
  align-items: stretch;
  padding: 20px;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  background: #fff;
}

.transaction-brief.primary {
  border-color: #93c5fd;
  background: #eff6ff;
}

.transaction-brief.success {
  border-color: #bbf7d0;
  background: #ecfdf5;
}

.transaction-brief.warning,
.transaction-brief.refund {
  border-color: #fed7aa;
  background: #fff7ed;
}

.brief-main,
.brief-metrics div {
  min-height: 104px;
  padding: 16px;
  border: 1px solid rgba(203, 213, 225, 0.82);
  border-radius: 12px;
  background: #fff;
}

.brief-main span,
.brief-main strong,
.brief-main p,
.brief-metrics span,
.brief-metrics strong,
.brief-metrics small {
  display: block;
}

.brief-main span,
.brief-metrics span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.brief-main strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 20px;
  line-height: 1.25;
}

.brief-main p {
  margin: 8px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.brief-metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.brief-metrics strong {
  margin-top: 7px;
  color: #0f2747;
  font-size: 16px;
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}

.brief-metrics small {
  margin-top: 6px;
  color: #64748b;
  line-height: 1.45;
}

.brief-actions {
  display: grid;
  align-content: center;
  gap: 12px;
  min-width: 136px;
}

.fulfillment-strip {
  display: grid;
  grid-template-columns: 1.1fr repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.pickup-focus,
.fulfillment-card {
  min-height: 118px;
  padding: 16px;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  background: #ffffff;
}

.pickup-focus {
  border-color: #93c5fd;
  background: #eff6ff;
}

.fulfillment-card.highlight {
  border-color: #bbf7d0;
  background: #ecfdf5;
}

.pickup-focus span,
.pickup-focus strong,
.pickup-focus small,
.fulfillment-card span,
.fulfillment-card strong,
.fulfillment-card small {
  display: block;
}

.pickup-focus span,
.fulfillment-card span {
  color: #64748b;
  font-size: 12px;
  font-weight: 600;
}

.pickup-focus strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 36px;
  line-height: 1;
  letter-spacing: 0;
  font-variant-numeric: tabular-nums;
}

.pickup-focus strong.table-number {
  margin-top: 0;
  margin-bottom: 8px;
  color: #b45309;
  font-size: 18px;
  letter-spacing: 0;
}

.fulfillment-card strong {
  margin-top: 8px;
  color: #0f2747;
  font-size: 16px;
  line-height: 1.3;
  word-break: break-all;
  font-variant-numeric: tabular-nums;
}

.pickup-focus small,
.fulfillment-card small {
  margin-top: 8px;
  color: #64748b;
}

.inline-actions {
  display: flex;
  gap: 8px;
  margin-top: 6px;
}

.payment-check-board {
  display: grid;
  grid-template-columns: minmax(260px, 0.95fr) minmax(0, 1.45fr) minmax(220px, 0.7fr);
  gap: 16px;
  align-items: stretch;
  padding: 20px;
  border: 1px solid #fbbf24;
  border-radius: 12px;
  background: #fffbeb;
}

.payment-check-main span,
.payment-check-main strong,
.payment-check-main p,
.payment-check-grid span,
.payment-check-grid strong,
.payment-check-grid small,
.payment-check-note span,
.payment-check-note strong {
  display: block;
}

.payment-check-main span,
.payment-check-grid span,
.payment-check-note span {
  color: #d97706;
  font-size: 12px;
  font-weight: 600;
}

.payment-check-main strong {
  margin-top: 6px;
  color: #78350f;
  font-size: 20px;
  line-height: 1.25;
}

.payment-check-main p {
  margin: 8px 0 0;
  color: #92400e;
  line-height: 1.65;
}

.payment-check-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.payment-check-grid div,
.payment-check-note {
  padding: 12px;
  border: 1px solid #fde68a;
  border-radius: 12px;
  background: #fff;
}

.payment-check-grid div.amount {
  border-color: #f59e0b;
  background: #fff7ed;
}

.payment-check-grid strong,
.payment-check-note strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 16px;
  line-height: 1.3;
  word-break: break-all;
}

.payment-check-grid div.amount strong {
  color: #b45309;
  font-size: 20px;
  font-variant-numeric: tabular-nums;
}

.payment-check-grid small {
  margin-top: 6px;
  color: #92400e;
  line-height: 1.45;
}

.payment-check-note {
  min-height: 100%;
}

.payment-check-actions {
  display: grid;
  align-content: center;
  gap: 12px;
}



.receipt-grid,
.content-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.7fr) minmax(320px, 0.9fr);
  gap: 16px;
  align-items: start;
}

.status-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 16px;
}

.kitchen-check {
  display: grid;
  grid-template-columns: 130px 120px 1fr;
  gap: 12px;
  margin-bottom: 16px;
}

.kitchen-check div,
.handler-card,
.items-summary {
  padding: 12px;
  border: 1px solid #bfdbfe;
  border-radius: 12px;
  background: #eff6ff;
}

.kitchen-check span,
.handler-card span,
.items-summary span {
  display: block;
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.kitchen-check strong {
  display: block;
  margin-top: 6px;
  color: #0f2747;
  font-size: 16px;
  line-height: 1.35;
  word-break: break-all;
}

.summary-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.summary-item {
  min-height: 82px;
  padding: 12px;
  border: 1px solid #e5edf9;
  border-radius: 12px;
  background: #f8fbff;
}

.summary-item.highlight {
  border-color: #93c5fd;
  background: #eff6ff;
}

.summary-item span,
.note-grid span {
  display: block;
  color: #64748b;
  font-size: 12px;
}

.summary-item strong {
  display: block;
  margin-top: 7px;
  color: #0f2747;
  font-size: 16px;
  line-height: 1.35;
  font-variant-numeric: tabular-nums;
}

.action-stack {
  display: grid;
  gap: 12px;
}

.primary-action-group,
.secondary-action-group {
  display: grid;
  gap: 12px;
  padding: 12px;
  border: 1px solid #dbeafe;
  border-radius: 8px;
  background: #f8fbff;
}

.primary-action-group span,
.secondary-action-group span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.primary-action-group strong {
  color: #0f2747;
  line-height: 1.5;
}

.secondary-action-group {
  border-color: #e2e8f0;
  background: #ffffff;
}

.secondary-action-group div {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.handler-card {
  margin-bottom: 12px;
}

.fulfillment-checklist {
  display: grid;
  gap: 8px;
  margin-bottom: 16px;
}

.fulfillment-checklist div {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid #e5edf9;
  border-radius: 12px;
  background: #f8fbff;
}

.fulfillment-checklist div.done {
  border-color: #bbf7d0;
  background: #f0fdf4;
}

.fulfillment-checklist span {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 999px;
  color: #2563eb;
  background: #dbeafe;
  font-weight: 600;
  flex: 0 0 auto;
}

.fulfillment-checklist div.done span {
  color: #166534;
  background: #bbf7d0;
}

.fulfillment-checklist p {
  margin: 0;
  color: #475569;
  line-height: 1.45;
}

.handler-card strong {
  display: block;
  margin-top: 6px;
  color: #0f2747;
  line-height: 1.55;
}

.handler-card small {
  display: block;
  margin-top: 6px;
  color: #64748b;
}

.process-tip {
  margin-top: 16px;
  padding: 14px;
  border: 1px solid #bbf7d0;
  border-radius: 12px;
  background: #ecfdf5;
  color: #0f766e;
}

.process-tip p,
.note-grid p,
.order-timeline p,
.product-cell p {
  margin: 6px 0 0;
  color: #64748b;
  line-height: 1.65;
}

.note-grid {
  display: grid;
  gap: 12px;
}

.note-grid div {
  padding: 16px;
  border: 1px solid #e5edf9;
  border-radius: 12px;
  background: #f8fbff;
}

.append-board {
  display: grid;
  gap: 12px;
  padding: 16px 20px;
  border: 1px solid #bfdbfe;
  border-radius: 12px;
  background: #fff;
}

.append-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
}

.append-head span,
.append-head strong,
.append-head p {
  display: block;
}

.append-head span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.append-head strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 18px;
}

.append-head p {
  margin: 7px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.append-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 12px;
}

.append-list article {
  padding: 12px;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  background: #f8fbff;
}

.append-list b,
.append-list p,
.append-list small {
  display: block;
}

.append-list b {
  color: #1d4ed8;
}

.append-list p {
  margin: 6px 0 0;
  color: #334155;
  line-height: 1.55;
}

.append-list small {
  margin-top: 7px;
  color: #94a3b8;
}

.items-table,
.order-timeline {
  margin-top: 4px;
}

.items-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.items-summary strong {
  color: #0f2747;
  font-size: 16px;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.product-cell {
  display: flex;
  gap: 12px;
  align-items: center;
}

.product-snapshot {
  display: block;
  margin-top: 3px;
  color: #8b6b30;
  font-size: 12px;
}

.product-cell img {
  width: 54px;
  height: 54px;
  border-radius: 8px;
  object-fit: cover;
  background: #eef4fb;
}

.drawer-desc {
  margin: 0 0 16px;
  color: #64748b;
  line-height: 1.7;
}

.refund-dashboard {
  display: grid;
  grid-template-columns: 1.4fr repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.refund-status-card,
.refund-metric {
  min-height: 112px;
  padding: 16px;
  border: 1px solid #e5edf9;
  border-radius: 12px;
  background: #f8fbff;
}

.refund-status-card {
  background: #eff6ff;
}

.refund-status-card.partial {
  border-color: #fed7aa;
  background: #fff7ed;
}

.refund-status-card.full {
  border-color: #bbf7d0;
  background: #ecfdf5;
}

.refund-status-card span,
.refund-metric span {
  display: block;
  color: #64748b;
  font-size: 12px;
}

.refund-status-card strong,
.refund-metric strong {
  display: block;
  margin-top: 7px;
  color: #0f2747;
  font-size: 20px;
  line-height: 1.2;
  font-variant-numeric: tabular-nums;
}

.refund-status-card p {
  margin: 8px 0 0;
  color: #64748b;
  line-height: 1.55;
}

.refund-metric.highlight {
  border-color: #93c5fd;
  background: #eff6ff;
}

.refund-advice {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-top: 16px;
  padding: 16px;
  border: 1px solid #bfdbfe;
  border-radius: 12px;
  background: #f8fbff;
}

.refund-advice strong {
  display: block;
  color: #0f2747;
}

.refund-advice p {
  margin: 6px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.manual-refund-record {
  display: grid;
  gap: 8px;
  margin-top: 16px;
  padding: 16px;
  border: 1px solid #bbf7d0;
  border-radius: 12px;
  background: #f0fdf4;
}

.manual-refund-record strong {
  color: #166534;
}

.manual-refund-record p {
  margin: 0;
  color: #475569;
  line-height: 1.6;
}

.manual-refund-record small {
  color: #64748b;
  line-height: 1.5;
}

.refund-alert {
  margin-bottom: 16px;
}

.refund-records {
  display: grid;
  gap: 8px;
  margin-bottom: 16px;
  padding: 12px;
  border: 1px solid #fed7aa;
  border-radius: 12px;
  background: #fff7ed;
}

.refund-record-head,
.refund-records article {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.refund-records article small {
  display: block;
  margin-top: 4px;
  color: #c2410c;
}

.refund-record-head span,
.refund-records article span,
.refund-records p {
  color: #9a3412;
}

.refund-records p {
  margin: 0;
}

:global(.confirm-payment-card) {
  display: grid;
  gap: 8px;
  color: #1f2937;
}

:global(.confirm-payment-card p) {
  margin: 0 0 4px;
  color: #92400e;
  line-height: 1.6;
}

:global(.confirm-payment-card div) {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 10px;
  border: 1px solid #fde68a;
  border-radius: 10px;
  background: #fffbeb;
}

:global(.confirm-payment-card span) {
  color: #6b7280;
}

:global(.confirm-payment-card strong) {
  text-align: right;
  color: #111827;
}

@media (max-width: 1180px) {
  .transaction-brief,
  .payment-check-board {
    grid-template-columns: 1fr;
  }

  .brief-actions,
  .payment-check-actions {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .receipt-grid,
  .fulfillment-strip,
  .content-grid {
    grid-template-columns: 1fr;
  }

  .refund-dashboard {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .kitchen-check {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .summary-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .brief-metrics,
  .brief-actions,
  .payment-check-grid,
  .payment-check-actions,
  .summary-grid,
  .kitchen-check,
  .refund-dashboard {
    grid-template-columns: 1fr;
  }

  .items-summary {
    align-items: flex-start;
    flex-direction: column;
  }

  .refund-advice {
    align-items: flex-start;
    flex-direction: column;
  }

  .append-head {
    flex-direction: column;
  }
}

@media print {
  :global(.merchant-sidebar),
  :global(.el-button),
  :global(.el-dialog),
  .action-stack,
  .process-tip {
    display: none !important;
  }

  .order-detail-page {
    display: block;
    background: #fff;
  }

  .receipt-grid,
  .content-grid {
    display: block;
  }
}

/* UI V1：退款抽屉汇总改为一条带，不堆卡片 */
.order-detail-page { min-width: 0; font-variant-numeric: tabular-nums; }
.order-detail-page > * { min-width: 0; }
.refund-dashboard { gap: 0; border: 1px solid var(--border); border-radius: 12px; overflow: hidden; background: #fff; }
.refund-status-card, .refund-metric { min-height: 0; border: 0; border-radius: 0; background: #fff; }
.refund-dashboard > div + div { border-left: 1px solid #eef2f7; }
.refund-status-card.partial, .refund-status-card.full, .refund-metric.highlight { background: #fff; }
.refund-advice, .manual-refund-record, .refund-records { background: #fff; }
@media (max-width: 1180px) {
  .refund-dashboard > div:nth-child(odd) { border-left: 0; }
  .refund-dashboard > div:nth-child(n+3) { border-top: 1px solid #eef2f7; }
}
@media (max-width: 720px) {
  .refund-dashboard > div + div { border-left: 0; border-top: 1px solid #eef2f7; }
}
</style>
