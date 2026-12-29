<template>
  <div class="subscription-revenue-page">
    <PageHeader description="订阅到账确认的主操作页：待确认订阅收款、已过期未付款静态码订单与人工核验。确认到账后会把订阅订单改为已确认收入，并同步开通或续期商家工作台。">
      <template #actions>
        <el-button v-if="auth.hasPermission('customer_order_export')" plain :loading="exporting" @click="exportRevenue">导出订阅账单</el-button>
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-skeleton v-if="loading && !pendingOrders.length && !expiredUnpaidOrders.length && !manualReviewedOrders.length" :rows="5" animated class="page-skeleton" />
    <template v-else>
    <section class="summary-strip">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">待确认收款</div>
        <strong class="summary-strip__value">{{ formatMoney(pendingAmount) }}</strong>
        <p class="summary-strip__hint">{{ pendingOrders.length }} 笔待平台核对</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">已过期未付款</div>
        <strong class="summary-strip__value">{{ expiredUnpaidOrders.length }}</strong>
        <p class="summary-strip__hint">静态码订单，待人工核对实际到账</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">人工核验记录</div>
        <strong class="summary-strip__value">{{ manualReviews.length }}</strong>
        <p class="summary-strip__hint">独立台账，不计入已确认收入</p>
      </div>
    </section>

    <section class="scope-alert">
      <strong>本页只处理平台 SaaS 订阅费</strong>
      <span>确认到账后会把订阅订单改为已确认收入，并同步开通或续期商家工作台。顾客扫码点单流水只在订单财务和商家财务中审查，不在这里确认到账。套餐价格为系统配置，尚未经真实商家付费验证。</span>
    </section>

    <section v-if="lastConfirmed" class="confirm-result">
      <div>
        <span>刚刚已开通</span>
        <strong>{{ lastConfirmed.merchant_name }}</strong>
        <small>{{ lastConfirmed.order_no }} / {{ lastConfirmed.plan_name }}</small>
      </div>
      <div>
        <span>到期时间</span>
        <strong>{{ formatTime(lastConfirmed.expire_at) }}</strong>
        <small>已写入商家服务状态和订阅订单记录</small>
      </div>
      <el-button plain @click="lastConfirmed = null">收起</el-button>
    </section>

    <ol class="steps-strip">
      <li v-for="item in workflowCards" :key="item.title">
        <span>{{ item.label }}</span>
        <strong>{{ item.title }}</strong>
        <p>{{ item.text }}</p>
      </li>
    </ol>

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

<DataPanel title="待确认订阅收款" description="这里是订阅到账确认的主操作页。订单财务只做总审查，顾客扫码订单不会在这里确认。">
      <el-alert
        v-if="pendingSnapshotReviewCount"
        class="snapshot-review-alert"
        type="warning"
        show-icon
        :closable="false"
        :title="`${pendingSnapshotReviewCount} 笔待确认订单缺少有效下单快照，不能按当前套餐推断；请人工核对原始付款记录。`"
        description="无快照订单的普通确认已禁用。独立核验流程要求管理员确认已核对原始证据、且历史外部付款确已发生，并按所填原始条款更新订阅；它不会调用支付渠道或伪造渠道支付记录。"
      />
      <div class="table-scroll">
      <el-table :data="pendingOrders" empty-text="暂无待确认订阅收款">
        <el-table-column prop="order_no" label="订阅订单号" min-width="190" />
        <el-table-column label="商家" min-width="160">
          <template #default="{ row }">{{ row.merchant?.name || row.merchant_id || '-' }}</template>
        </el-table-column>
        <el-table-column label="套餐" width="130">
          <template #default="{ row }">{{ planName(row) }}</template>
        </el-table-column>
        <el-table-column label="金额" width="120">
          <template #default="{ row }">
            <span v-if="hasValidSubscriptionSnapshot(row)">{{ formatMoney(orderAmount(row)) }}</span>
            <el-tag v-else type="warning">需人工复核</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="付款方式" width="130">
          <template #default="{ row }">{{ paymentChannelLabel(row.payment_channel) }}</template>
        </el-table-column>
        <el-table-column label="开通后到期" min-width="160">
          <template #default="{ row }">{{ expectedExpireText(row) }}</template>
        </el-table-column>
        <el-table-column label="处理状态" min-width="180">
          <template #default="{ row }">
            <el-tag :type="subscriptionPaymentMarked(row) ? 'primary' : 'warning'">
              {{ subscriptionPaymentMarked(row) ? '商家已标记付款' : '待核对平台账户到账' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="创建时间" min-width="170">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="hasValidSubscriptionSnapshot(row)"
              size="small"
              type="primary"
              :loading="confirmingOrderId === row.id"
              @click="confirmSubscription(row)"
            >
              确认到账并开通
            </el-button>
            <div v-else class="manual-review-actions">
              <el-tag type="warning">需人工复核</el-tag>
              <el-button size="small" disabled>普通确认已禁用</el-button>
              <el-button
                v-if="canOpenManualReviewDraft(row)"
                size="small"
                type="warning"
                plain
                @click="openManualReviewDraft(row)"
              >
                人工复核
              </el-button>
              <el-button v-else size="small" disabled>快照异常，暂不可填草稿</el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>
      </div>
    </DataPanel>

<DataPanel title="已过期未付款订阅订单（平台静态码）" description="10 分钟内未确认付款的静态码订单已关闭；只有管理员核对平台收款账户确认实际到账后，才能在此人工对账并开通权益。">
      <el-alert
        type="warning"
        show-icon
        :closable="false"
        title="这些订单仍是未付款状态"
        description="平台静态二维码不会自动验证付款；页面回跳或商家自报付款均不会确认到账或开通订阅。请先核对平台收款账户的实际流水，再执行人工确认。"
      />
      <div class="table-scroll">
      <el-table :data="expiredUnpaidOrders" empty-text="暂无已过期未付款订阅订单">
        <el-table-column prop="order_no" label="订阅订单号" min-width="190" />
        <el-table-column label="商家" min-width="160">
          <template #default="{ row }">{{ row.merchant?.name || row.merchant_id || '-' }}</template>
        </el-table-column>
        <el-table-column label="套餐" width="130">
          <template #default="{ row }">{{ planName(row) }}</template>
        </el-table-column>
        <el-table-column label="金额" width="120">
          <template #default="{ row }">{{ hasValidSubscriptionSnapshot(row) ? formatMoney(orderAmount(row)) : '需核对原始条款' }}</template>
        </el-table-column>
        <el-table-column label="状态" width="140">
          <template #default><el-tag type="warning">已过期 · 未付款</el-tag></template>
        </el-table-column>
        <el-table-column label="付款方式" width="130">
          <template #default="{ row }">{{ paymentChannelLabel(row.payment_channel) }}</template>
        </el-table-column>
        <el-table-column label="创建时间" min-width="170">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="170" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="canConfirmSubscription(row)"
              size="small"
              type="warning"
              :loading="confirmingOrderId === row.id"
              @click="confirmSubscription(row)"
            >
              核对到账并开通
            </el-button>
            <el-button
              v-else-if="canOpenManualReviewDraft(row)"
              size="small"
              type="danger"
              plain
              @click="openManualReviewDraft(row)"
            >
              核验原始凭证
            </el-button>
            <el-tag v-else-if="!hasValidSubscriptionSnapshot(row)" type="danger">快照缺失，普通确认禁用</el-tag>
            <el-tag v-else type="info">此付款渠道需专属人工核对</el-tag>
          </template>
        </el-table-column>
      </el-table>
      </div>
    </DataPanel>

<DataPanel title="人工核验（外部凭证）" description="本区独立展示管理员核验记录与权益变更审计；该状态不计入已确认支付收入。">
      <div class="table-scroll">
      <el-table :data="manualReviewedOrders" empty-text="暂无已保存的历史订阅人工复核">
        <el-table-column prop="order_no" label="订单号" min-width="175" />
        <el-table-column label="商家 / 原计划" min-width="185">
          <template #default="{ row }"><strong>{{ row.merchant?.name || row.merchant_id || '-' }}</strong><small>{{ row.manual_review.plan_name || '—' }} · {{ row.manual_review.duration_days || '—' }} 天</small></template>
        </el-table-column>
        <el-table-column label="原始金额" width="115" align="right">
          <template #default="{ row }">{{ formatMoney(row.manual_review.amount_cents) }}</template>
        </el-table-column>
        <el-table-column label="复核结果" min-width="160">
          <template #default="{ row }"><el-tag type="warning">人工核验（外部凭证）</el-tag><small>非渠道确认 · {{ statusLabel(row.status) }}</small></template>
        </el-table-column>
        <el-table-column label="证据引用 / 操作者" min-width="210">
          <template #default="{ row }">{{ row.manual_review_audit.evidence_reference || row.manual_review.evidence_reference || '—' }}<small>{{ actorRoleLabel(row.manual_review_audit.actor_role || row.manual_review.actor_role) }} #{{ row.manual_review_audit.actor_id || row.manual_review.actor_id || '—' }}</small></template>
        </el-table-column>
        <el-table-column label="理由 / 前后状态" min-width="260">
          <template #default="{ row }">{{ row.manual_review_audit.reason || row.manual_review.reason || '—' }}<small>订单：{{ statusLabel(row.manual_review_audit.order_status_before) }} → {{ statusLabel(row.manual_review_audit.order_status_after || row.status) }}；订阅：{{ subscriptionStateLabel(row.manual_review_audit.subscription_status_before) }} → {{ subscriptionStateLabel(row.manual_review_audit.subscription_status_after) }}</small></template>
        </el-table-column>
        <el-table-column label="到期时间 / 复核时间" min-width="180">
          <template #default="{ row }">{{ formatTime(row.subscription_end_at) }}<small>复核：{{ formatTime(row.manual_review_audit.reviewed_at || row.manual_review.created_at) }}</small></template>
        </el-table-column>
      </el-table>
      </div>
      <el-alert class="saved-review-note" type="info" :closable="false" show-icon>该标签记录的是管理员对外部凭证的核验声明；系统没有访问或验证外部凭证，也不代表支付渠道回调、自动收款或渠道确认。此区与已确认收入分开，金额不进入渠道确认收入合计。</el-alert>
    </DataPanel>

    </template>

    <el-dialog
      v-model="confirmEvidenceVisible"
      title="确认订阅到账（凭证必填）"
      width="min(560px,calc(100vw-32px))"
      destroy-on-close
    >
      <el-alert type="warning" show-icon :closable="false" title="请先核对平台收款账户实际流水。凭证说明、实际到账金额、收款渠道和商家付款时间都会记录为确认凭证；实际金额与套餐价不一致时不能开通，差额请先线下处理。" />
      <section v-if="confirmEvidenceOrder" class="manual-draft-order">
        <div><span>订单号</span><strong>{{ confirmEvidenceOrder.order_no }}</strong></div>
        <div><span>商家</span><strong>{{ confirmEvidenceOrder.merchant?.name || confirmEvidenceOrder.merchant_id || '-' }}</strong></div>
        <div><span>套餐金额</span><strong>{{ formatMoney(orderAmount(confirmEvidenceOrder)) }}</strong></div>
      </section>
      <el-form label-width="110px" :model="confirmEvidenceForm">
        <el-form-item label="凭证说明" required>
          <el-input v-model="confirmEvidenceForm.evidence_note" type="textarea" :rows="2" maxlength="500" show-word-limit placeholder="例如：支付宝流水尾号 1234，收款人名称一致" />
        </el-form-item>
        <el-form-item label="实际到账金额" required>
          <el-input v-model="confirmEvidenceForm.actual_amount_yuan" inputmode="decimal" placeholder="例如 199.00" />
        </el-form-item>
        <el-form-item label="收款渠道" required>
          <el-select v-model="confirmEvidenceForm.channel">
            <el-option label="支付宝" value="alipay" />
            <el-option label="微信" value="wechat" />
            <el-option label="银行卡" value="bank" />
            <el-option label="其他" value="other" />
          </el-select>
        </el-form-item>
        <el-form-item label="商家付款时间" required>
          <el-date-picker v-model="confirmEvidenceForm.paid_at" type="datetime" value-format="YYYY-MM-DDTHH:mm:ss" placeholder="选择付款时间" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="confirmEvidenceVisible = false">取消</el-button>
        <el-button type="primary" :loading="confirmingOrderId === confirmEvidenceOrder?.id" @click="submitConfirmEvidence">核对无误，确认开通</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="manualReviewDraftVisible"
      title="历史订阅单人工复核"
      width="min(720px,calc(100vw-32px))"
      destroy-on-close
      @closed="clearManualReviewDraft"
    >
      <el-alert
        class="manual-draft-warning"
        type="error"
        show-icon
        :closable="false"
        title="独立人工核验：需确认历史外部付款确已发生"
        description="提交后会保存管理员对原始证据和外部付款发生的明确断言、原始条款、来源、理由及前后状态审计，并按填写期限更新订阅。系统不会调用支付渠道，也不会伪造 provider PaymentRecord、PaidAt 或渠道交易号。不得依据当前可变套餐推断历史条款。"
      />
      <section v-if="manualReviewDraftOrder" class="manual-draft-order">
        <div><span>订单号</span><strong>{{ manualReviewDraftOrder.order_no }}</strong></div>
        <div><span>商家</span><strong>{{ manualReviewDraftOrder.merchant?.name || manualReviewDraftOrder.merchant_id || '-' }}</strong></div>
        <div><span>当前状态</span><el-tag type="warning">{{ statusLabel(manualReviewDraftOrder.status) }} · 需人工复核</el-tag></div>
        <div><span>订单金额（须精确匹配）</span><strong>{{ formatMoney(Number(manualReviewDraftOrder.total_amount ?? manualReviewDraftOrder.amount ?? 0)) }}</strong></div>
      </section>
      <el-form
        ref="manualReviewDraftFormRef"
        :model="manualReviewDraftForm"
        :rules="manualReviewDraftRules"
        label-position="top"
        class="manual-draft-form"
      >
        <el-form-item label="原计划名称（依据原始凭证）" prop="plan_name">
          <el-input v-model="manualReviewDraftForm.plan_name" maxlength="80" show-word-limit placeholder="填写凭证对应的原计划名称" />
        </el-form-item>
        <el-form-item label="原始金额（元，必须与订单金额完全一致）" prop="amount_yuan">
          <el-input v-model="manualReviewDraftForm.amount_yuan" inputmode="decimal" placeholder="例如 199.00；按原始付款凭证核对" />
          <small class="manual-draft-hint">订单记录金额：{{ formatMoney(Number(manualReviewDraftOrder?.total_amount ?? manualReviewDraftOrder?.amount ?? 0)) }}。此草稿校验输入金额与订单 amount、total_amount 两项都一致。</small>
        </el-form-item>
        <el-form-item label="原始订阅期限（天）" prop="duration_days">
          <el-input v-model="manualReviewDraftForm.duration_days" inputmode="numeric" placeholder="填写原付款对应的天数" />
        </el-form-item>
        <el-form-item prop="payment_occurred_attested">
          <el-checkbox v-model="manualReviewDraftForm.payment_occurred_attested">我已核对原始收款证据，并确认历史外部付款已经实际发生。</el-checkbox>
          <small class="manual-draft-hint">这是管理员的明确断言；系统不会访问外部渠道核验该声明。</small>
        </el-form-item>
        <el-form-item label="证据来源 / 原始凭证引用" prop="evidence_reference">
          <el-input v-model="manualReviewDraftForm.evidence_reference" type="textarea" :rows="2" maxlength="255" show-word-limit placeholder="填写可追溯的原始收款凭证或流水引用；不要填写推测值" />
        </el-form-item>
        <el-form-item label="核验原因" prop="reason">
          <el-input v-model="manualReviewDraftForm.reason" type="textarea" :rows="3" maxlength="1000" show-word-limit placeholder="说明为什么需要人工核验，以及依据了哪些原始材料" />
        </el-form-item>
      </el-form>
      <section v-if="manualReviewDraftPreview" class="manual-draft-preview">
        <strong>本地草稿预览（尚未保存）</strong>
        <p>{{ manualReviewDraftPreview.plan_name }} · {{ manualReviewDraftPreview.duration_days }} 天 · {{ formatMoney(manualReviewDraftPreview.amount_cents) }}</p>
        <p>凭证引用：{{ manualReviewDraftPreview.evidence_reference }}</p>
        <p>提交后订单状态会变为人工核验（外部凭证）；管理员声明历史外部付款已发生，但系统仍不生成渠道付款流水，且订阅到期按当前有效期与所填期限计算。</p>
      </section>
      <section v-if="manualReviewSavedResult" class="manual-review-saved">
        <div class="saved-review-heading"><strong>已保存人工核验与审计记录</strong><el-tag type="warning">人工核验（外部凭证） · 非渠道自动确认</el-tag></div>
        <p><b>原始条款：</b>{{ manualReviewSavedResult.manual_review?.plan_name }} · {{ manualReviewSavedResult.manual_review?.duration_days }} 天 · {{ formatMoney(manualReviewSavedResult.manual_review?.amount_cents) }}</p>
        <p><b>付款断言：</b>{{ manualReviewSavedResult.manual_review?.payment_occurred_attested ? '管理员确认历史外部付款已实际发生' : '未声明' }}</p>
        <p><b>证据 / 理由：</b>{{ manualReviewSavedResult.manual_review?.evidence_reference }} · {{ manualReviewSavedResult.manual_review?.reason }}</p>
        <p><b>操作者：</b>{{ actorRoleLabel(manualReviewSavedResult.manual_review?.actor_role) }} #{{ manualReviewSavedResult.manual_review?.actor_id }} · {{ formatTime(manualReviewSavedResult.audit?.reviewed_at) }}</p>
        <p><b>订单状态：</b>{{ statusLabel(manualReviewSavedResult.audit?.order_status_before) }} → {{ statusLabel(manualReviewSavedResult.audit?.order_status_after) }}；渠道付款时间保持空值。</p>
        <p><b>订阅：</b>{{ subscriptionStateLabel(manualReviewSavedResult.audit?.subscription_status_before) }} → {{ subscriptionStateLabel(manualReviewSavedResult.audit?.subscription_status_after) }}；到期 {{ formatTime(manualReviewSavedResult.audit?.subscription_expire_at_before) }} → {{ formatTime(manualReviewSavedResult.audit?.subscription_expire_at_after) }}</p>
        <p>管理员承担所填证据核验与付款发生声明；系统没有验证外部凭证，也未生成渠道交易号、PaidAt 或 provider PaymentRecord。</p>
      </section>
      <template #footer>
        <el-button @click="manualReviewDraftVisible = false">关闭</el-button>
        <el-button v-if="!manualReviewSavedResult" type="warning" :disabled="Boolean(manualReviewDraftPreview)" @click="prepareManualReviewDraft">整理本页草稿</el-button>
        <el-button v-if="manualReviewDraftPreview && !manualReviewSavedResult" type="danger" :loading="savingManualReview" @click="submitManualReview">提交人工复核并更新订阅</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useSubscriptionRevenue } from './useSubscriptionRevenue.js'
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHeader from '../../../components/design/PageHeader.vue'
import { useAuthStore } from '../../../stores/auth'

const auth = useAuthStore()
// 筛选栏默认展开，可折叠（共用 .filter-collapse）。
const filtersOpen = ref(['filters'])
const {
  loading, exporting, confirmingOrderId, pendingOrders, expiredUnpaidOrders,
  pendingSnapshotReviewCount, manualReviewedOrders, pendingAmount,
  manualReviews, dateRange, keyword, statusFilter, lastConfirmed,
  manualReviewDraftVisible, manualReviewDraftFormRef, manualReviewDraftOrder,
  manualReviewDraftPreview, manualReviewSavedResult, savingManualReview,
  manualReviewDraftForm, manualReviewDraftRules, load, resetFilters,
  confirmSubscription, confirmEvidenceVisible, confirmEvidenceOrder, confirmEvidenceForm,
  submitConfirmEvidence, exportRevenue, orderAmount, hasValidSubscriptionSnapshot,
  canConfirmSubscription, canOpenManualReviewDraft, openManualReviewDraft,
  clearManualReviewDraft, prepareManualReviewDraft, submitManualReview,
  planName, expectedExpireText, subscriptionPaymentMarked, formatMoney,
  formatTime, statusLabel, paymentChannelLabel, subscriptionStateLabel, actorRoleLabel, workflowCards
} = useSubscriptionRevenue()

const route = useRoute()
onMounted(() => {
  // 1-2G-A 深链承接：/admin/subscriptions?status=pending、?keyword=商家名
  // 经重定向保 query 到达本页，先初始化筛选再加载；非法 status 不带入筛选。
  const firstQueryValue = value => (Array.isArray(value) ? value[0] : value)
  const queryKeyword = firstQueryValue(route.query.keyword)
  keyword.value = typeof queryKeyword === 'string' ? queryKeyword : ''
  const queryStatus = firstQueryValue(route.query.status)
  statusFilter.value = ['pending', 'expired_unpaid', 'paid', 'manually_verified', 'failed'].includes(queryStatus)
    ? queryStatus
    : ''
  load()
})
</script>

<style scoped src="./subscription-revenue.css"></style>
