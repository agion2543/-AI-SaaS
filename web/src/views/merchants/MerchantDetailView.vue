<template>
  <div class="detail-stack">
    <el-skeleton v-if="loading && !merchant.id" :rows="8" animated class="page-skeleton" />
    <template v-else>
      <PageHeader :title="merchant.name || '商家详情'" description="集中处理订阅、收款审核、人工结算、订单流水、退款售后、风险备注和操作审计。">
        <template #actions>
          <el-tag size="large" :type="statusType(merchant.status)">{{ statusLabel(merchant.status) }}</el-tag>
          <el-button type="primary" :loading="loading" @click="load">刷新档案</el-button>
        </template>
      </PageHeader>

      <section class="summary-strip">
        <div v-for="item in summaryCards" :key="item.label" class="summary-strip__item" :class="{ 'summary-strip__item--hero': item.label === '系统记录订单金额' }">
          <span class="summary-strip__label">{{ item.label }}</span>
          <strong class="summary-strip__value">{{ item.value }}</strong>
          <small class="summary-strip__hint">{{ item.hint }}</small>
        </div>
      </section>

    <section class="page-card detail-body">
      <div class="detail-layout">
        <el-menu :default-active="activeTab" class="detail-subnav" @select="activeTab = $event">
          <el-menu-item index="overview">
            <div class="menu-item"><strong>运营概览</strong><span>订阅、收款与风险</span></div>
          </el-menu-item>
          <el-menu-item v-if="canFinance" index="settlements">
            <div class="menu-item"><strong>结算记录</strong><span>人工结算单</span></div>
          </el-menu-item>
          <el-menu-item v-if="canFinance" index="orders">
            <div class="menu-item"><strong>门店订单</strong><span>扫码订单流水</span></div>
          </el-menu-item>
          <el-menu-item v-if="canFinance" index="refunds">
            <div class="menu-item"><strong>退款记录</strong><span>退款售后留痕</span></div>
          </el-menu-item>
          <el-menu-item v-if="canFinance" index="subscriptionOrders">
            <div class="menu-item"><strong>订阅记录</strong><span>套餐开通记录</span></div>
          </el-menu-item>
          <el-menu-item v-if="canSystem" index="audit">
            <div class="menu-item"><strong>操作审计</strong><span>关键操作留痕</span></div>
          </el-menu-item>
          <el-menu-item index="followUps">
            <div class="menu-item"><strong>跟进记录</strong><span>人工处理记录</span></div>
          </el-menu-item>
          <el-menu-item v-if="canViewSuggestions" index="suggestions">
            <div class="menu-item"><strong>诊断建议</strong><span>审核后发布给商家</span></div>
          </el-menu-item>
        </el-menu>
        <div class="detail-content">
          <div v-show="activeTab === 'overview'">
          <div class="grid-2">
            <div class="inner-card">
              <div class="toolbar">
                <div>
                  <h3>订阅权限</h3>
                  <p>平台可手动开通、调整或停用；暂停会立即撤销付费权限但不改变到期日，未到期才可恢复，过期需续费。</p>
                </div>
                <div class="action-row">
                  <el-button v-if="canFinance" type="primary" @click="openSubscriptionDialog">开通 / 调整</el-button>
                  <el-button v-if="canFinance && subscriptionValid" type="warning" plain @click="pauseSubscriptionNow">暂停订阅</el-button>
                  <el-button v-if="canFinance && isSubscriptionPaused" type="success" plain :disabled="!canResumeSubscription" @click="resumeSubscriptionNow">恢复订阅</el-button>
                  <el-button v-if="canFinance && merchant.subscription_status === 'active'" type="danger" plain @click="stopSubscriptionNow">停用</el-button>
                </div>
              </div>
              <div class="info-list">
                <div><span>当前套餐</span><strong>{{ currentMerchantPlanName }}</strong></div>
                <div><span>订阅状态</span><strong>{{ subscriptionStatusLabel }}</strong></div>
                <div><span>到期时间</span><strong>{{ formatTime(merchant.subscription_expire_at || merchant.subscription_expired_at) }}</strong></div>
                <div v-if="isSubscriptionPaused"><span>暂停原因</span><strong>{{ merchant.subscription_pause_reason || '-' }}</strong></div>
                <div><span>最近开通记录</span><strong>{{ latestSubscriptionSummary }}</strong></div>
                <div><span>订阅备注</span><strong>{{ merchant.subscription_note || '-' }}</strong></div>
              </div>
            </div>

            <div v-if="canFinance" class="inner-card">
              <div class="toolbar">
                <div>
                  <h3>收款资料审核</h3>
                  <p>当前阶段建议作为商家自有收款资料和人工对账依据；平台不做资金清分，后续接入服务商/分账后再自动切换。</p>
                </div>
                <el-tag :type="paymentAuditType(paymentConfig.audit_status)" size="large">
                  {{ paymentAuditLabel(paymentConfig.audit_status) }}
                </el-tag>
              </div>
              <el-alert
                class="payment-review-note"
                :type="paymentReviewTip.type"
                show-icon
                :closable="false"
                :title="paymentReviewTip.title"
                :description="paymentReviewTip.description"
              />
              <div class="payment-grid">
                <div><span>收款渠道</span><strong>{{ paymentChannelLabel(paymentConfig.channel) }}</strong></div>
                <div><span>收款模式</span><strong>{{ paymentModeLabel(paymentConfig.mode) }}</strong></div>
                <div><span>账户名称</span><strong>{{ paymentConfig.account_name || '-' }}</strong></div>
                <div><span>收款账号</span><strong>{{ maskAccount(paymentConfig.account_no) }}</strong></div>
                <div><span>支付宝收款码</span><strong>{{ paymentConfig.alipay_qr_code ? '已填写' : '未填写' }}</strong></div>
                <div><span>微信收款码</span><strong>{{ paymentConfig.wechat_qr_code ? '已填写' : '未填写' }}</strong></div>
                <div><span>联系电话</span><strong>{{ paymentConfig.contact_phone || '-' }}</strong></div>
                <div><span>审核备注</span><strong>{{ paymentConfig.audit_remark || '-' }}</strong></div>
              </div>
              <div v-if="paymentQrItems.length" class="payment-qr-review">
                <article v-for="item in paymentQrItems" :key="item.key">
                  <div class="qr-review-head">
                    <strong>{{ item.label }}</strong>
                    <el-button text type="primary" @click="copyText(item.value, `${item.label}已复制`)">复制链接</el-button>
                  </div>
                  <div class="qr-review-box">
                    <img :src="qrDisplayUrl(item.value, item.key)" :alt="item.label" @error="markQrBroken(item.key)" />
                  </div>
                  <small>{{ qrBrokenMap[item.key] ? '图片加载失败，已按链接内容生成二维码预览。' : '审核时请核对二维码主体与账户名称是否一致。' }}</small>
                </article>
              </div>
              <div class="action-row payment-actions">
                <el-button type="success" :disabled="!canApprovePayment" @click="reviewPayment('approved')">审核通过并启用</el-button>
                <el-button type="danger" plain :disabled="!paymentConfig.id" @click="reviewPayment('rejected')">驳回</el-button>
                <el-button plain :disabled="!paymentConfig.id" @click="reviewPayment('pending')">设为待审核</el-button>
              </div>
            </div>
          </div>

          <section class="risk-desk">
            <div class="risk-header">
              <div>
                <h3>风险画像</h3>
                <p>{{ riskSummary }}</p>
              </div>
              <div class="risk-actions">
                <el-tag size="large" :type="riskLevelType">{{ riskLevel }}</el-tag>
                <el-button v-if="canOperate" type="primary" plain @click="openFollowUpDialog()">新增跟进</el-button>
                <el-button v-if="canOperate && merchant.status !== 'suspended'" type="danger" plain @click="changeMerchantStatus('suspended')">冻结商家</el-button>
                <el-button v-else-if="canOperate" type="success" plain @click="changeMerchantStatus('active')">恢复营业</el-button>
              </div>
            </div>

            <div class="risk-metrics">
              <div v-for="item in riskMetricCards" :key="item.label" :class="item.tone">
                <span>{{ item.label }}</span>
                <strong>{{ item.value }}</strong>
                <small>{{ item.hint }}</small>
              </div>
            </div>

            <div class="risk-columns">
              <div class="risk-panel">
                <div class="mini-title">
                  <h4>处理清单</h4>
                  <span>{{ riskTasks.length }} 项</span>
                </div>
                <div v-if="riskTasks.length" class="task-list">
                  <div v-for="task in riskTasks" :key="task.title" class="task-item" :class="task.tone">
                    <strong>{{ task.title }}</strong>
                    <p>{{ task.desc }}</p>
                  </div>
                </div>
                <el-empty v-else description="暂无需要立即处理的事项" />
              </div>

              <div class="risk-panel">
                <div class="mini-title">
                  <h4>最近处理记录</h4>
                  <span>人工跟进</span>
                </div>
                <div v-if="followUpPreviewRows.length" class="audit-list">
                  <div v-for="item in followUpPreviewRows" :key="item.id" class="audit-item">
                    <strong>{{ followUpTypeLabel(item.type) }} · {{ followUpPriorityLabel(item.priority) }}</strong>
                    <p>{{ item.content }}</p>
                    <small>{{ followUpStatusLabel(item.status) }} · {{ formatTime(item.created_at) }}</small>
                  </div>
                </div>
                <el-empty v-else description="暂无人工跟进记录" />
              </div>
            </div>
          </section>
          </div>

        <div v-if="canFinance" v-show="activeTab === 'settlements'">
          <div class="toolbar settlement-toolbar">
            <div>
              <h3>人工结算</h3>
              <p>MVP 阶段结算单主要用于订单归集和人工对账；如后续启用平台统一收款，需先完成服务商/分账资质和支付通道配置。</p>
            </div>
            <el-button type="primary" @click="openSettlementDialog">发起结算</el-button>
          </div>

          <section class="settlement-stats">
            <div><span>待结算订单</span><strong>{{ settlementPrepare.order_count || 0 }}</strong></div>
            <div><span>系统记录订单金额</span><strong>{{ formatMoney(settlementPrepare.total_amount_cents) }}</strong></div>
            <div><span>系统记录退款金额</span><strong>{{ formatMoney(settlementPrepare.refund_amount_cents) }}</strong></div>
            <div><span>系统记录待结算净额</span><strong>{{ formatMoney(settlementPrepare.net_amount_cents) }}</strong></div>
          </section>
          <el-alert
            class="settlement-net-alert"
            type="info"
            show-icon
            :closable="false"
            title="结算口径：仅归集具有系统支付记录且符合结算条件的门店订单；系统记录待结算净额 = 系统记录订单金额合计 - 系统记录退款金额，非渠道实际到账金额，也不等于商家完整经营净收入。"
          />

          <div class="table-scroll">
          <el-table :data="settlements" empty-text="暂无结算记录">
            <el-table-column prop="id" label="结算ID" width="90" />
            <el-table-column label="周期" min-width="220">
              <template #default="{ row }">{{ formatDate(row.settlement_period_start) }} - {{ formatDate(row.settlement_period_end) }}</template>
            </el-table-column>
            <el-table-column prop="order_count" label="订单数" width="90" />
            <el-table-column label="系统记录订单金额" width="120"><template #default="{ row }">{{ formatMoney(row.total_amount_cents) }}</template></el-table-column>
            <el-table-column label="系统记录退款金额" width="120"><template #default="{ row }">{{ formatMoney(row.refund_amount_cents) }}</template></el-table-column>
            <el-table-column label="系统记录待结算净额" width="130"><template #default="{ row }"><strong>{{ formatMoney(row.net_amount_cents) }}</strong></template></el-table-column>
            <el-table-column label="退款影响" min-width="150">
              <template #default="{ row }">
                <el-tag :type="Number(row.refund_amount_cents || 0) > 0 ? 'warning' : 'success'">
                  {{ Number(row.refund_amount_cents || 0) > 0 ? '已扣退款' : '无退款' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="110">
              <template #default="{ row }">
                <el-tag :type="row.status === 'paid' ? 'success' : 'warning'">{{ row.status === 'paid' ? '已付款' : '待付款' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="付款时间" min-width="170"><template #default="{ row }">{{ formatTime(row.paid_at) }}</template></el-table-column>
            <el-table-column label="操作" width="170" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canExportSettlement" size="small" @click="downloadSettlement(row)">导出</el-button>
                <el-button v-if="row.status === 'pending'" size="small" type="success" @click="markSettlementPaid(row)">标记已付款</el-button>
              </template>
            </el-table-column>
          </el-table>
          </div>
          </div>

        <div v-if="canFinance" v-show="activeTab === 'orders'">
          <div class="store-order-contact-actions">
            <span>顾客手机号默认脱敏；查看完整号码会记录审计。</span>
            <el-button v-if="canViewCustomerContact" size="small" plain :loading="storeOrderLoading" @click="toggleStoreOrderContacts">{{ showStoreOrderContacts ? '隐藏完整手机号' : '查看完整手机号' }}</el-button>
          </div>
          <div class="table-scroll">
          <el-table :data="storeOrders" empty-text="暂无门店订单">
            <el-table-column prop="order_no" label="订单号" min-width="180" />
            <el-table-column label="门店" min-width="130"><template #default="{ row }">{{ row.store?.name || '-' }}</template></el-table-column>
            <el-table-column prop="customer_phone" label="顾客手机号" min-width="130" />
            <el-table-column label="系统记录订单金额" width="120"><template #default="{ row }">{{ formatMoney(orderGrossAmount(row)) }}</template></el-table-column>
            <el-table-column label="优惠" width="110"><template #default="{ row }">{{ formatMoney(row.discount_amount) }}</template></el-table-column>
            <el-table-column label="系统记录退款金额" width="110"><template #default="{ row }">{{ formatMoney(row.refunded_amount) }}</template></el-table-column>
            <el-table-column label="系统记录退款后净额" width="130"><template #default="{ row }"><strong>{{ formatMoney(orderNetAmount(row)) }}</strong></template></el-table-column>
            <el-table-column label="结算状态" width="110">
              <template #default="{ row }">
                <el-tag :type="row.settlement_id ? 'success' : 'info'">{{ row.settlement_id ? '已归集' : '未结算' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="订单状态" width="110">
              <template #default="{ row }"><el-tag :type="orderStatusType(row.status)">{{ orderStatusLabel(row.status) }}</el-tag></template>
            </el-table-column>
            <el-table-column label="创建时间" min-width="170"><template #default="{ row }">{{ formatTime(row.created_at) }}</template></el-table-column>
          </el-table>
          </div>
          </div>

        <div v-if="canFinance" v-show="activeTab === 'refunds'">
          <div class="table-scroll">
          <el-table :data="merchantRefunds" empty-text="暂无退款记录">
            <el-table-column prop="refund_no" label="退款号" min-width="160" />
            <el-table-column label="关联订单" min-width="180"><template #default="{ row }">{{ row.order?.order_no || '-' }}</template></el-table-column>
            <el-table-column label="门店" min-width="120"><template #default="{ row }">{{ row.order?.store?.name || '-' }}</template></el-table-column>
            <el-table-column label="系统记录退款金额" width="120"><template #default="{ row }">{{ formatMoney(row.amount) }}</template></el-table-column>
            <el-table-column prop="reason" label="退款原因" min-width="180" show-overflow-tooltip />
            <el-table-column prop="operator_role" label="操作方" width="100" />
            <el-table-column prop="status" label="状态" width="100" />
            <el-table-column label="时间" min-width="170"><template #default="{ row }">{{ formatTime(row.created_at) }}</template></el-table-column>
          </el-table>
          </div>
          </div>

        <div v-if="canFinance" v-show="activeTab === 'subscriptionOrders'">
          <div class="table-scroll">
          <el-table :data="subscriptionOrders" empty-text="暂无订阅记录">
            <el-table-column prop="order_no" label="订单号" min-width="180" />
            <el-table-column label="套餐" min-width="120"><template #default="{ row }">{{ merchantPlanName(row.merchant_plan || row.merchantPlan || {}) }}</template></el-table-column>
            <el-table-column label="金额" width="120"><template #default="{ row }">{{ formatMoney(row.total_amount ?? row.amount ?? 0) }}</template></el-table-column>
            <el-table-column label="状态" width="110"><template #default="{ row }"><el-tag :type="orderStatusType(row.status)">{{ orderStatusLabel(row.status) }}</el-tag></template></el-table-column>
            <el-table-column label="开通到期" min-width="170"><template #default="{ row }">{{ formatTime(row.subscription_end_at) }}</template></el-table-column>
            <el-table-column label="付款时间" min-width="170"><template #default="{ row }">{{ formatTime(row.paid_at) }}</template></el-table-column>
            <el-table-column label="创建时间" min-width="170"><template #default="{ row }">{{ formatTime(row.created_at) }}</template></el-table-column>
          </el-table>
          </div>
          </div>

        <div v-if="canSystem" v-show="activeTab === 'audit'">
          <div class="table-scroll">
          <el-table :data="auditLogs" empty-text="暂无审计记录">
            <el-table-column prop="actor_name" label="操作人" width="130" />
            <el-table-column label="动作" min-width="150"><template #default="{ row }">{{ auditActionLabel(row.action) }}</template></el-table-column>
            <el-table-column prop="target_name" label="对象" min-width="160" show-overflow-tooltip />
            <el-table-column label="订阅变更详情" min-width="360">
              <template #default="{ row }">
                <div v-if="isSubscriptionAudit(row)" class="subscription-audit-detail">
                  <span><strong>原因：</strong>{{ auditDetail(row).reason || '-' }}</span>
                  <span><strong>状态：</strong>{{ subscriptionAuditStateLabel(auditDetail(row).before?.status) }} → {{ subscriptionAuditStateLabel(auditDetail(row).after?.status) }}</span>
                  <span><strong>到期：</strong>{{ formatTime(auditDetail(row).before?.expire_at) }} → {{ formatTime(auditDetail(row).after?.expire_at) }}</span>
                </div>
                <span v-else>-</span>
              </template>
            </el-table-column>
            <el-table-column prop="ip" label="IP" width="130" />
            <el-table-column label="时间" min-width="170"><template #default="{ row }">{{ formatTime(row.created_at) }}</template></el-table-column>
          </el-table>
          </div>
          </div>

        <div v-show="activeTab === 'followUps'">
          <div class="toolbar settlement-toolbar">
            <div>
              <h3>异常工单 / 跟进记录</h3>
              <p>记录平台人工处理过程，例如电话联系商家、要求补充退款说明、暂停活动或安排复查。</p>
            </div>
            <el-button v-if="canOperate" type="primary" @click="openFollowUpDialog()">新增跟进</el-button>
          </div>
          <div class="table-scroll">
          <el-table :data="followUps" empty-text="暂无跟进记录">
            <el-table-column label="类型" width="110">
              <template #default="{ row }">{{ followUpTypeLabel(row.type) }}</template>
            </el-table-column>
            <el-table-column label="优先级" width="100">
              <template #default="{ row }">
                <el-tag :type="followUpPriorityType(row.priority)">{{ followUpPriorityLabel(row.priority) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="content" label="跟进内容" min-width="260" show-overflow-tooltip />
            <el-table-column label="下次复查" width="160">
              <template #default="{ row }">{{ formatTime(row.next_follow_at) }}</template>
            </el-table-column>
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag :type="row.status === 'closed' ? 'success' : 'warning'">{{ followUpStatusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="创建时间" width="160">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="160" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canOperate && row.status !== 'closed'" size="small" text type="success" @click="closeFollowUp(row)">标记处理</el-button>
                <el-button v-else-if="canOperate" size="small" text @click="reopenFollowUp(row)">重新打开</el-button>
              </template>
            </el-table-column>
          </el-table>
          </div>
          </div>
        <div v-if="canViewSuggestions" v-show="activeTab === 'suggestions'">
          <div class="toolbar settlement-toolbar">
            <div>
              <h3>经营诊断建议</h3>
              <p>平台诊断默认内部待审核，人工核对证据后发布；内部备注不会下发商家。数据不足时不要编造建议。</p>
            </div>
            <el-button type="primary" @click="loadSuggestions">刷新建议</el-button>
          </div>
          <el-form label-width="92px" class="suggestion-form">
            <el-form-item label="标题"><el-input v-model="suggestionForm.title" maxlength="200" placeholder="建议标题" /></el-form-item>
            <el-form-item label="建议内容"><el-input v-model="suggestionForm.content_snapshot" type="textarea" :rows="3" maxlength="2000" placeholder="可执行动作" /></el-form-item>
            <el-form-item label="数据证据"><el-input v-model="suggestionForm.evidence_snapshot" type="textarea" :rows="2" maxlength="2000" placeholder="系统记录依据；无证据写数据不足" /></el-form-item>
            <el-form-item label="时间范围"><el-input v-model="suggestionForm.evidence_period" maxlength="120" placeholder="例如 近30天" /></el-form-item>
            <el-form-item label="内部备注"><el-input v-model="suggestionForm.internal_note" maxlength="1000" placeholder="仅平台可见" /></el-form-item>
            <el-form-item><el-button type="primary" :disabled="!suggestionForm.title.trim()" @click="createSuggestion">保存为待审核</el-button></el-form-item>
          </el-form>
          <div class="table-scroll">
          <el-table :data="suggestions" empty-text="暂无诊断建议">
            <el-table-column prop="title" label="标题" min-width="180" />
            <el-table-column label="可见范围" width="130"><template #default="{ row }"><el-tag :type="row.visibility === 'merchant_visible' ? 'success' : 'warning'">{{ row.visibility === 'merchant_visible' ? '商家可见' : '内部待审核' }}</el-tag></template></el-table-column>
            <el-table-column prop="status" label="状态" width="110" />
            <el-table-column prop="evidence_snapshot" label="证据" min-width="220" show-overflow-tooltip />
            <el-table-column prop="internal_note" label="内部备注" min-width="160" show-overflow-tooltip />
            <el-table-column prop="merchant_feedback" label="商家反馈" min-width="160" show-overflow-tooltip />
            <el-table-column label="操作" width="130" fixed="right">
              <template #default="{ row }">
                <el-button v-if="row.visibility !== 'merchant_visible'" size="small" text type="success" @click="publishSuggestion(row)">审核发布</el-button>
              </template>
            </el-table-column>
          </el-table>
          </div>
          </div>

        </div>
      </div>
    </section>
    </template>

    <el-dialog v-if="canFinance" v-model="settlementDialogVisible" title="发起人工结算" width="min(760px,calc(100vw-32px))">
      <section class="settlement-stats compact">
        <div><span>订单数</span><strong>{{ settlementPrepare.order_count || 0 }}</strong></div>
        <div><span>系统记录订单金额</span><strong>{{ formatMoney(settlementPrepare.total_amount_cents) }}</strong></div>
        <div><span>系统记录退款金额</span><strong>{{ formatMoney(settlementPrepare.refund_amount_cents) }}</strong></div>
        <div><span>系统记录待结算净额</span><strong>{{ formatMoney(settlementPrepare.net_amount_cents) }}</strong></div>
      </section>
      <el-alert
        class="settlement-net-alert"
        type="warning"
        show-icon
        :closable="false"
        title="请按系统记录待结算净额人工打款，并先核对实际到账；系统记录退款金额会从本次结算中扣除。"
      />
      <el-input v-model="settlementRemark" class="remark-input" placeholder="结算备注，例如：2026年5月第一期人工转账" />
      <el-table :data="settlementPrepare.orders || []" max-height="320" empty-text="暂无可结算订单">
        <el-table-column prop="order_no" label="订单号" min-width="180" />
        <el-table-column label="门店" min-width="120"><template #default="{ row }">{{ row.store?.name || '-' }}</template></el-table-column>
        <el-table-column label="系统记录订单金额" width="110"><template #default="{ row }">{{ formatMoney(orderGrossAmount(row)) }}</template></el-table-column>
        <el-table-column label="系统记录退款金额" width="110"><template #default="{ row }">{{ formatMoney(row.refunded_amount) }}</template></el-table-column>
        <el-table-column label="系统记录净额" width="110"><template #default="{ row }"><strong>{{ formatMoney(orderNetAmount(row)) }}</strong></template></el-table-column>
        <el-table-column label="状态" width="100"><template #default="{ row }">{{ orderStatusLabel(row.status) }}</template></el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="settlementDialogVisible = false">取消</el-button>
        <el-button type="primary" :disabled="!settlementPrepare.order_count" @click="createSettlement">确认生成结算单</el-button>
      </template>
    </el-dialog>

    <el-dialog v-if="canFinance" v-model="subscriptionDialogVisible" title="开通 / 调整订阅" width="min(520px,calc(100vw-32px))">
      <el-form label-width="100px">
        <el-form-item label="套餐">
          <el-select v-model="subscriptionForm.plan">
            <el-option label="月付" value="month" />
            <el-option label="年付" value="year" />
          </el-select>
        </el-form-item>
        <el-form-item label="调整天数">
          <el-input-number v-model="subscriptionForm.duration_days" :min="-3650" :max="3650" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="subscriptionForm.note" maxlength="120" placeholder="例如：测试开通、补偿延长、线下付款" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="subscriptionDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitSubscription">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-if="canOperate" v-model="followUpDialogVisible" title="新增跟进记录" width="min(560px,calc(100vw-32px))">
      <el-form label-width="92px">
        <el-form-item label="类型">
          <el-select v-model="followUpForm.type">
            <el-option label="风险处理" value="risk" />
            <el-option label="结算跟进" value="settlement" />
            <el-option label="退款售后" value="refund" />
            <el-option label="支付异常" value="payment" />
            <el-option label="订阅续费" value="subscription" />
            <el-option label="运营沟通" value="operation" />
          </el-select>
        </el-form-item>
        <el-form-item label="优先级">
          <el-select v-model="followUpForm.priority">
            <el-option label="普通" value="normal" />
            <el-option label="较低" value="low" />
            <el-option label="较高" value="high" />
            <el-option label="紧急" value="urgent" />
          </el-select>
        </el-form-item>
        <el-form-item label="下次复查">
          <el-date-picker v-model="followUpForm.next_follow_at" type="date" value-format="YYYY-MM-DD" placeholder="可选" />
        </el-form-item>
        <el-form-item label="跟进内容">
          <el-input
            v-model="followUpForm.content"
            type="textarea"
            :rows="5"
            maxlength="1000"
            show-word-limit
            placeholder="例如：已电话联系商家，要求今晚前确认退款原因；明天复查待接单订单是否清空。"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="followUpDialogVisible = false">取消</el-button>
        <el-button type="primary" :disabled="!followUpForm.content.trim()" @click="submitFollowUp">保存记录</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAuthStore } from '../../stores/auth'
import PageHeader from '../../components/design/PageHeader.vue'
import { resolveQrDisplayUrl } from '../../utils/qrImage.js'
import {
  createAdminMerchantSettlement,
  createAdminMerchantFollowUp,
  exportAdminMerchantSettlement,
  fetchAdminMerchantPaymentConfig,
  fetchAdminMerchantFollowUps,
  fetchAdminMerchantSettlementPrepare,
  fetchAdminMerchantSettlements,
  fetchAdminMerchantStoreOrders,
  fetchAdminMerchantStores,
  fetchAdminMerchantSubscriptionOrders,
  fetchAuditLogs,
  fetchAdminSuggestionExecutions,
  fetchMerchantDetail,
  fetchRefunds,
  markAdminMerchantSettlementPaid,
  openMerchantSubscription,
  pauseMerchantSubscription,
  reviewAdminMerchantPaymentConfig,
  resumeMerchantSubscription,
  stopMerchantSubscription,
  updateAdminMerchantFollowUpStatus,
  recordAdminSuggestionExecution,
  updateAdminSuggestionExecution,
  updateMerchantStatus
} from '../../api/modules'

const route = useRoute()
const authStore = useAuthStore()
const canFinance = computed(() => authStore.isSuperAdmin || authStore.hasPermission('finance'))
const canOperate = computed(() => authStore.isSuperAdmin || authStore.hasPermission('operations'))
const canSystem = computed(() => authStore.isSuperAdmin || authStore.hasPermission('system_admin'))
const canViewCustomerContact = computed(() => authStore.hasPermission('customer_contact_view'))
const canViewSuggestions = computed(() => authStore.isSuperAdmin)
const canExportSettlement = computed(() => authStore.isSuperAdmin ||
  (authStore.hasPermission('finance') && authStore.hasPermission('customer_order_export')))
const loading = ref(false)
const storeOrderLoading = ref(false)
const showStoreOrderContacts = ref(false)
const activeTab = ref('overview')
const merchant = ref({})
const paymentConfig = ref({})
const qrBrokenMap = ref({})
const stores = ref([])
const subscriptionOrders = ref([])
const storeOrders = ref([])
const refunds = ref([])
const auditLogs = ref([])
const settlements = ref([])
const followUps = ref([])
const suggestions = ref([])
const suggestionForm = reactive({ title: '', content_snapshot: '', evidence_snapshot: '', evidence_period: '', internal_note: '' })
const settlementPrepare = ref({})
const subscriptionDialogVisible = ref(false)
const settlementDialogVisible = ref(false)
const followUpDialogVisible = ref(false)
const settlementRemark = ref('')
const subscriptionForm = reactive({ plan: 'month', duration_days: 30, note: '' })
const followUpForm = reactive({ type: 'risk', priority: 'normal', content: '', next_follow_at: '' })
const merchantID = () => route.params.id

const merchantRefunds = computed(() => refunds.value.filter((item) => Number(item.merchant_id || item.order?.merchant_id || 0) === Number(merchantID())))
const subscriptionValid = computed(() => {
  const expire = merchant.value.subscription_expire_at || merchant.value.subscription_expired_at
  return merchant.value.subscription_status === 'active' && expire && new Date(expire).getTime() > Date.now()
})
const isSubscriptionPaused = computed(() => merchant.value.subscription_status === 'paused')
const canResumeSubscription = computed(() => {
  const expire = merchant.value.subscription_expire_at || merchant.value.subscription_expired_at
  return isSubscriptionPaused.value && expire && new Date(expire).getTime() > Date.now()
})
const subscriptionStatusLabel = computed(() => {
  if (isSubscriptionPaused.value) return canResumeSubscription.value ? '暂停中' : '暂停中，已过期'
  return subscriptionValid.value ? '订阅有效' : '未订阅 / 已过期'
})
const storeOrderAmount = computed(() => storeOrders.value.reduce((sum, item) => sum + orderGrossAmount(item), 0))
const refundedAmount = computed(() => merchantRefunds.value.reduce((sum, item) => sum + Number(item.amount || 0), 0))
const refundRate = computed(() => storeOrderAmount.value ? refundedAmount.value / storeOrderAmount.value : 0)
const cancelRate = computed(() => {
  if (!storeOrders.value.length) return 0
  return storeOrders.value.filter((item) => item.status === 'closed').length / storeOrders.value.length
})
const pendingPayCount = computed(() => storeOrders.value.filter((item) => item.status === 'pending').length)
const failedPayCount = computed(() => storeOrders.value.filter((item) => item.status === 'failed').length)
const waitingAcceptCount = computed(() => storeOrders.value.filter((item) => item.status === 'received').length)
const completedCount = computed(() => storeOrders.value.filter((item) => item.status === 'completed').length)
const unsettledCount = computed(() => storeOrders.value.filter((item) => item.order_type === 'store_order' && !item.settlement_id && ['accepted', 'completed'].includes(item.status)).length)
const pendingSettlementCount = computed(() => settlements.value.filter((item) => item.status === 'pending').length)
const riskLevel = computed(() => {
  if (merchant.value.status === 'suspended') return '高风险'
  if (!canFinance.value) return subscriptionValid.value ? '部分可见' : '关注'
  if (refundRate.value >= 0.35 || cancelRate.value >= 0.3 || failedPayCount.value >= 3) return '高风险'
  if (!subscriptionValid.value || refundRate.value >= 0.15 || merchantRefunds.value.length > 0 || cancelRate.value >= 0.15 || waitingAcceptCount.value > 0 || pendingSettlementCount.value > 0) return '关注'
  return '正常'
})
const riskLevelType = computed(() => riskLevel.value === '高风险' ? 'danger' : riskLevel.value === '关注' ? 'warning' : riskLevel.value === '部分可见' ? 'info' : 'success')
const riskSummary = computed(() => {
  if (merchant.value.status === 'suspended') return canFinance.value
    ? '商家已被冻结，建议复核收款、订单和售后记录。'
    : '商家已被冻结；当前账号无财务权限，财务风险未评估。'
  if (!canFinance.value) return '当前账号无财务权限，风险画像仅显示商家状态、订阅与跟进信息，财务风险未评估。'
  if (refundRate.value >= 0.35) return '退款率明显偏高，优先核对退款原因、顾客投诉和结算金额。'
  if (cancelRate.value >= 0.3) return '近期取消率偏高，建议检查履约能力、支付体验或商品信息准确性。'
  if (failedPayCount.value >= 3) return '支付失败订单偏多，建议检查支付配置、顾客端提示和门店收款链路。'
  if (waitingAcceptCount.value > 0) return '存在待接单订单，需要提醒商家尽快处理，避免顾客等待。'
  if (!subscriptionValid.value) return '商家订阅未生效或已过期，业务功能可能受限。'
  if (merchantRefunds.value.length > 0) return '存在退款记录，建议结合退款原因判断是否需要售后跟进。'
  return '当前未发现明显风险，可保持正常观察。'
})

const riskMetricCards = computed(() => canFinance.value ? [
  { label: '退款率', value: percent(refundRate.value), hint: `${merchantRefunds.value.length} 笔退款 / ${formatMoney(refundedAmount.value)}`, tone: refundRate.value >= 0.2 ? 'danger' : 'safe' },
  { label: '取消率', value: percent(cancelRate.value), hint: `${storeOrders.value.filter((item) => item.status === 'closed').length} 单关闭`, tone: cancelRate.value >= 0.3 ? 'danger' : cancelRate.value >= 0.15 ? 'warning' : 'safe' },
  { label: '待接单', value: `${waitingAcceptCount.value} 单`, hint: '系统记录已支付，等待商家处理', tone: waitingAcceptCount.value ? 'warning' : 'safe' },
  { label: '待结算', value: `${unsettledCount.value} 单`, hint: `${pendingSettlementCount.value} 张结算单待付款`, tone: pendingSettlementCount.value || unsettledCount.value ? 'warning' : 'safe' },
  { label: '支付异常', value: `${failedPayCount.value} 单`, hint: `${pendingPayCount.value} 单仍待支付`, tone: failedPayCount.value ? 'danger' : 'safe' },
  { label: '打开跟进', value: `${openFollowUps.value.length} 条`, hint: `${completedCount.value} 单近期完成`, tone: openFollowUps.value.length ? 'warning' : 'safe' }
] : [
  { label: '商家状态', value: statusLabel(merchant.value.status), hint: '平台档案状态', tone: merchant.value.status === 'suspended' ? 'danger' : 'safe' },
  { label: '订阅状态', value: subscriptionStatusLabel.value, hint: formatTime(merchant.value.subscription_expire_at || merchant.value.subscription_expired_at), tone: subscriptionValid.value ? 'safe' : 'warning' },
  { label: '门店数量', value: `${stores.value.length} 家`, hint: '当前商家门店', tone: 'safe' },
  { label: '打开跟进', value: `${openFollowUps.value.length} 条`, hint: '待处理人工跟进', tone: openFollowUps.value.length ? 'warning' : 'safe' }
])

const riskTasks = computed(() => {
  const tasks = []
  if (merchant.value.status === 'suspended') {
    tasks.push({ title: '复核冻结原因', desc: canFinance.value ? '核对最近退款、支付失败、顾客投诉和结算记录，再决定恢复或下线。' : '核对冻结原因与跟进记录；财务风险需财务权限评估。', tone: 'danger' })
  }
  if (canFinance.value && (refundRate.value >= 0.2)) {
    tasks.push({ title: '核对退款异常', desc: '查看退款记录里的原因、操作方和关联订单，必要时暂停该商家营销活动。', tone: 'danger' })
  }
  if (canFinance.value && (cancelRate.value >= 0.15)) {
    tasks.push({ title: '检查履约能力', desc: '重点看商品上下架状态、营业时间和商家接单速度，减少顾客下单后关闭。', tone: 'warning' })
  }
  if (canFinance.value && (waitingAcceptCount.value > 0)) {
    tasks.push({ title: '催办待接单', desc: '系统记录已支付，建议联系商家尽快接单或主动退款。', tone: 'warning' })
  }
  if (canFinance.value && (failedPayCount.value > 0)) {
    tasks.push({ title: '排查支付失败', desc: '检查支付配置、回跳页提示和订单状态流转，避免顾客重复付款。', tone: 'danger' })
  }
  if (!subscriptionValid.value) {
    tasks.push({ title: '确认订阅状态', desc: '订阅过期可能影响商家继续经营，需确认续费、停用或测试开通。', tone: 'warning' })
  }
  if (canFinance.value && (pendingSettlementCount.value > 0 || unsettledCount.value > 0)) {
    tasks.push({ title: '处理结算', desc: '核对待结算订单、退款抵扣和人工转账状态，确保资金账能对上。', tone: 'primary' })
  }
  return tasks
})

const openFollowUps = computed(() => followUps.value.filter((item) => item.status !== 'closed'))
const followUpPreviewRows = computed(() => followUps.value.slice(0, 5))
const latestSubscriptionOrder = computed(() => [...subscriptionOrders.value]
  .filter((item) => item.status === 'paid')
  .sort((a, b) => dateValue(b.paid_at || b.updated_at || b.created_at) - dateValue(a.paid_at || a.updated_at || a.created_at))[0] || null)
const currentMerchantPlanName = computed(() => {
  if (merchant.value.merchant_plan?.name || merchant.value.merchantPlan?.name) {
    return merchantPlanName(merchant.value.merchant_plan || merchant.value.merchantPlan)
  }
  if (latestSubscriptionOrder.value?.merchant_plan || latestSubscriptionOrder.value?.merchantPlan) {
    return merchantPlanName(latestSubscriptionOrder.value.merchant_plan || latestSubscriptionOrder.value.merchantPlan)
  }
  return planLabel(merchant.value.subscription_plan)
})
const latestSubscriptionSummary = computed(() => {
  if (!latestSubscriptionOrder.value) return '暂无已确认开通记录'
  return `${merchantPlanName(latestSubscriptionOrder.value.merchant_plan || latestSubscriptionOrder.value.merchantPlan || {})} · ${formatTime(latestSubscriptionOrder.value.paid_at)}`
})
const paymentHasAnyQr = computed(() => Boolean(paymentConfig.value.alipay_qr_code || paymentConfig.value.wechat_qr_code))
const paymentQrItems = computed(() => {
  const items = []
  if (paymentConfig.value.alipay_qr_code) items.push({ key: 'alipay', label: '支付宝收款码', value: paymentConfig.value.alipay_qr_code })
  if (paymentConfig.value.wechat_qr_code) items.push({ key: 'wechat', label: '微信收款码', value: paymentConfig.value.wechat_qr_code })
  return items
})
const canApprovePayment = computed(() => {
  if (!paymentConfig.value.id) return false
  if (paymentConfig.value.mode === 'direct') return paymentHasAnyQr.value
  return true
})
const paymentReviewTip = computed(() => {
  if (!paymentConfig.value.id) {
    return {
      type: 'info',
      title: '商家还未提交收款资料',
      description: '商家未提交前，顾客端不会展示商家收款码。可提醒商家到收款设置上传支付宝或微信收款码。'
    }
  }
  if (paymentConfig.value.mode === 'direct' && !paymentHasAnyQr.value) {
    return {
      type: 'warning',
      title: '商家收款码模式缺少收款码',
      description: '请先让商家上传支付宝或微信收款码，再审核通过；否则顾客订单页无法展示付款入口。'
    }
  }
  if (paymentConfig.value.audit_status === 'approved' && paymentConfig.value.status === 'enabled') {
    return {
      type: 'success',
      title: '收款配置已启用',
      description: '顾客端订单页会展示已通过审核的商家收款码，顾客付款后由商家核对到账并确认收款。'
    }
  }
  if (paymentConfig.value.audit_status === 'rejected') {
    return {
      type: 'error',
      title: '收款资料已驳回',
      description: '当前不会对顾客展示收款码。请商家按审核备注修改后重新提交。'
    }
  }
  return {
    type: 'warning',
    title: '收款资料待审核',
    description: '审核通过并启用后，顾客端才会展示商家收款码；平台端不处理顾客订单确认到账。'
  }
})

const summaryCards = computed(() => [
  { label: '联系人手机号', value: merchant.value.contact_phone || '-', hint: '商家注册联系人' },
  { label: '订阅状态', value: subscriptionStatusLabel.value, hint: formatTime(merchant.value.subscription_expire_at || merchant.value.subscription_expired_at) },
  { label: '门店数量', value: stores.value.length, hint: '当前商家门店' },
  ...(canFinance.value ? [
    { label: '近期订单', value: storeOrders.value.length, hint: '最近门店订单' },
    { label: '系统记录订单金额', value: formatMoney(storeOrderAmount.value), hint: '近 50 单系统记录订单金额合计' },
    { label: '系统记录退款金额', value: formatMoney(refundedAmount.value), hint: '当前商家系统记录退款' }
  ] : [
    { label: '打开跟进', value: openFollowUps.value.length, hint: '待处理人工跟进' }
  ])
])

const load = async () => {
  loading.value = true
  try {
    const [merchantRes, storesRes, followUpsRes] = await Promise.all([
      fetchMerchantDetail(merchantID()),
      fetchAdminMerchantStores(merchantID(), { page: 1, page_size: 50 }),
      fetchAdminMerchantFollowUps(merchantID())
    ])
    merchant.value = merchantRes.data || {}
    stores.value = storesRes.data.list || []
    followUps.value = followUpsRes.data.list || []
    if (canFinance.value) {
      const [paymentRes, subscriptionRes, ordersRes, prepareRes, settlementsRes, refundsRes] = await Promise.all([
        fetchAdminMerchantPaymentConfig(merchantID()),
        fetchAdminMerchantSubscriptionOrders(merchantID()),
        fetchAdminMerchantStoreOrders(merchantID(), { limit: 50, include_contact: showStoreOrderContacts.value ? 'true' : undefined }),
        fetchAdminMerchantSettlementPrepare(merchantID()),
        fetchAdminMerchantSettlements(merchantID()),
        fetchRefunds()
      ])
      paymentConfig.value = paymentRes.data.config || {}
      subscriptionOrders.value = subscriptionRes.data.list || []
      storeOrders.value = ordersRes.data.list || []
      settlementPrepare.value = prepareRes.data || {}
      settlements.value = settlementsRes.data.list || []
      refunds.value = refundsRes.data || []
    } else {
      paymentConfig.value = {}
      subscriptionOrders.value = []
      storeOrders.value = []
      settlementPrepare.value = {}
      settlements.value = []
      refunds.value = []
    }
    if (canSystem.value) {
      const auditRes = await fetchAuditLogs({ merchant_id: merchantID(), page: 1, page_size: 50 })
      auditLogs.value = auditRes.data.list || []
    } else {
      auditLogs.value = []
    }
  } finally {
    loading.value = false
  }
}

const toggleStoreOrderContacts = async () => {
  if (!canViewCustomerContact.value) return
  showStoreOrderContacts.value = !showStoreOrderContacts.value
  storeOrders.value = []
  storeOrderLoading.value = true
  try {
    const res = await fetchAdminMerchantStoreOrders(merchantID(), {
      limit: 50,
      include_contact: showStoreOrderContacts.value ? 'true' : undefined
    })
    storeOrders.value = res.data.list || []
  } catch (error) {
    showStoreOrderContacts.value = false
    storeOrders.value = []
    ElMessage.error(error?.response?.data?.message || '门店订单联系方式加载失败')
  } finally {
    storeOrderLoading.value = false
  }
}

const openSettlementDialog = async () => {
  const res = await fetchAdminMerchantSettlementPrepare(merchantID())
  settlementPrepare.value = res.data || {}
  settlementRemark.value = ''
  settlementDialogVisible.value = true
}

const createSettlement = async () => {
  await createAdminMerchantSettlement(merchantID(), { remark: settlementRemark.value })
  ElMessage.success('结算单已生成')
  settlementDialogVisible.value = false
  load()
}

const markSettlementPaid = async (row) => {
  const { value } = await ElMessageBox.prompt(`本次应按系统记录待结算净额 ${formatMoney(row.net_amount_cents)} 打款（请先核对实际到账）。请输入人工转账备注，例如付款流水号`, '标记已付款', {
    confirmButtonText: '确认',
    cancelButtonText: '取消',
    inputValue: row.remark || ''
  })
  await markAdminMerchantSettlementPaid(row.id, { remark: value || '' })
  ElMessage.success('已标记为已付款')
  load()
}

const downloadSettlement = async (row) => {
  const res = await exportAdminMerchantSettlement(row.id)
  const blob = new Blob([res.data], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = `merchant-settlement-${row.id}.xlsx`
  link.click()
  URL.revokeObjectURL(link.href)
}

const openSubscriptionDialog = () => {
  subscriptionForm.plan = merchant.value.subscription_plan === 'year' ? 'year' : 'month'
  subscriptionForm.duration_days = subscriptionForm.plan === 'year' ? 365 : 30
  subscriptionForm.note = merchant.value.subscription_note || ''
  subscriptionDialogVisible.value = true
}

const submitSubscription = async () => {
  await openMerchantSubscription(merchantID(), { ...subscriptionForm })
  ElMessage.success('订阅已调整')
  subscriptionDialogVisible.value = false
  load()
}

const pauseSubscriptionNow = async () => {
  try {
    const { value } = await ElMessageBox.prompt('暂停会立即撤销商家付费权限，但不会冻结或延长原到期日。请填写暂停原因。', '暂停订阅', {
      confirmButtonText: '确认暂停',
      cancelButtonText: '取消',
      inputType: 'textarea',
      inputPlaceholder: '例如：商家申请暂停售后服务，待核实后恢复',
      inputValidator: (value) => Boolean(value && value.trim()),
      inputErrorMessage: '请填写暂停原因',
      inputAttrs: { maxlength: 255 }
    })
    await pauseMerchantSubscription(merchantID(), { reason: value.trim() })
    ElMessage.success('订阅已暂停；到期时间保持不变')
    await load()
  } catch (error) {
    if (error === 'cancel' || error === 'close') return
    ElMessage.error(error.response?.data?.message || '暂停订阅失败')
  }
}

const resumeSubscriptionNow = async () => {
  try {
    await ElMessageBox.confirm('确认恢复该订阅？恢复将立即重新开放付费权限，但不会改变原到期时间。', '恢复订阅', { type: 'warning' })
    await resumeMerchantSubscription(merchantID())
    ElMessage.success('订阅已恢复；到期时间保持不变')
    await load()
  } catch (error) {
    if (error === 'cancel' || error === 'close') return
    ElMessage.error(error.response?.data?.message || '恢复订阅失败')
  }
}

const stopSubscriptionNow = async () => {
  await ElMessageBox.confirm('确认停用该商家的订阅权限吗？', '停用订阅', { type: 'warning' })
  await stopMerchantSubscription(merchantID())
  ElMessage.success('订阅已停用')
  load()
}

const reviewPayment = async (auditStatus) => {
  if (auditStatus === 'approved' && !canApprovePayment.value) {
    ElMessage.warning('商家收款码模式需要先上传支付宝或微信收款码')
    return
  }
  const status = auditStatus === 'approved' ? 'enabled' : 'disabled'
  const remark = auditStatus === 'approved'
    ? '平台审核通过，顾客端可展示商家收款码；平台只记录订单与对账，不代收资金。'
    : auditStatus === 'rejected'
      ? '平台审核驳回，请商家修改后重新提交。'
      : '平台已重新设为待审核。'
  await reviewAdminMerchantPaymentConfig(merchantID(), { audit_status: auditStatus, status, audit_remark: remark })
  ElMessage.success('收款资料审核状态已更新')
  load()
}

const changeMerchantStatus = async (status) => {
  const actionText = status === 'suspended' ? '冻结' : '恢复'
  await ElMessageBox.confirm(`确认${actionText}该商家吗？`, `${actionText}商家`, { type: status === 'suspended' ? 'warning' : 'success' })
  await updateMerchantStatus(merchantID(), { status })
  ElMessage.success(`商家已${actionText}`)
  load()
}

const openFollowUpDialog = (preset = {}) => {
  followUpForm.type = preset.type || 'risk'
  followUpForm.priority = preset.priority || (riskLevel.value === '高风险' ? 'high' : 'normal')
  followUpForm.content = preset.content || ''
  followUpForm.next_follow_at = preset.next_follow_at || ''
  followUpDialogVisible.value = true
}

const submitFollowUp = async () => {
  await createAdminMerchantFollowUp(merchantID(), { ...followUpForm, content: followUpForm.content.trim() })
  ElMessage.success('跟进记录已保存')
  followUpDialogVisible.value = false
  load()
}

const closeFollowUp = async (row) => {
  await updateAdminMerchantFollowUpStatus(row.id, { status: 'closed' })
  ElMessage.success('已标记为处理完成')
  load()
}

const reopenFollowUp = async (row) => {
  await updateAdminMerchantFollowUpStatus(row.id, { status: 'open' })
  ElMessage.success('跟进记录已重新打开')
  load()
}

const isSubscriptionAudit = (row) => ['merchant_subscription_pause', 'merchant_subscription_resume'].includes(row?.action)
const auditDetail = (row) => {
  const detail = row?.detail
  if (detail && typeof detail === 'object') return detail
  try {
    return JSON.parse(detail || '{}')
  } catch {
    return {}
  }
}
const auditActionLabel = (action) => ({
  merchant_subscription_pause: '暂停订阅',
  merchant_subscription_resume: '恢复订阅'
}[action] || action || '-')
const subscriptionAuditStateLabel = (status) => ({ active: '有效', paused: '已暂停', inactive: '未开通', pending: '待支付' }[status] || status || '-')
const statusLabel = (status) => ({ pending: '待审核', active: '正常', suspended: '已冻结' }[status] || status || '-')
const statusType = (status) => ({ pending: 'warning', active: 'success', suspended: 'danger' }[status] || 'info')
const planLabel = (plan) => {
  const name = String(plan || '')
  if (!name || name === 'none') return '未开通'
  if (name === 'year' || name.includes('年')) return '年付服务版'
  if (name === 'month' || name.includes('月')) return '月付服务版'
  if (name.includes('技术')) return '技术支持版'
  return name
}
const merchantPlanName = (plan = {}) => {
  const name = String(plan.name || '')
  const duration = Number(plan.duration_days || 0)
  if (duration >= 365 || name.includes('年')) return '年付服务版'
  if (duration >= 30 || name.includes('月')) return '月付服务版'
  if (name.includes('技术')) return '技术支持版'
  return name || '-'
}
const paymentAuditLabel = (value) => ({ pending: '待审核', approved: '审核通过', rejected: '审核驳回' }[value] || '未提交')
const paymentAuditType = (value) => ({ pending: 'warning', approved: 'success', rejected: 'danger' }[value] || 'info')
const paymentChannelLabel = (value) => ({ alipay: '支付宝', wechat: '微信支付', bank: '银行卡' }[value] || '-')
const paymentModeLabel = (value) => ({ direct: '商家收款码模式', platform: '平台统一收款', service_provider: '服务商分账模式' }[value] || '-')
const maskAccount = (value) => {
  const text = String(value || '')
  if (text.length <= 4) return text || '-'
  return `${text.slice(0, 3)}****${text.slice(-4)}`
}
const qrDisplayUrl = (value, key = '') => resolveQrDisplayUrl(value, Boolean(key && qrBrokenMap.value[key]))
const markQrBroken = (key) => {
  qrBrokenMap.value = { ...qrBrokenMap.value, [key]: true }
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
const orderGrossAmount = (row = {}) => {
  const amount = Number(row.total_amount ?? row.amount ?? row.total_amount_cents ?? 0)
  return Boolean(row.paid_at) && amount > 0 ? amount : 0
}
const orderNetAmount = (row = {}) => Math.max(orderGrossAmount(row) - Number(row.refunded_amount || 0), 0)
const orderStatusLabel = (status) => ({
  pending: '待支付',
  paid: '已支付',
  received: '待接单',
  accepted: '已接单',
  completed: '已完成',
  closed: '已关闭',
  failed: '支付失败'
}[status] || status || '-')
const orderStatusType = (status) => ({
  pending: 'warning',
  paid: 'success',
  received: 'primary',
  accepted: 'success',
  completed: 'success',
  closed: 'info',
  failed: 'danger'
}[status] || 'info')
const followUpTypeLabel = (type) => ({
  risk: '风险处理',
  settlement: '结算跟进',
  refund: '退款售后',
  payment: '支付异常',
  subscription: '订阅续费',
  operation: '运营沟通'
}[type] || type || '-')
const followUpPriorityLabel = (priority) => ({ low: '较低', normal: '普通', high: '较高', urgent: '紧急' }[priority] || priority || '-')
const followUpPriorityType = (priority) => ({ low: 'info', normal: 'info', high: 'warning', urgent: 'danger' }[priority] || 'info')
const followUpStatusLabel = (status) => ({ open: '待处理', closed: '已处理' }[status] || status || '-')
const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const percent = (value) => `${Math.round(Number(value || 0) * 100)}%`
const formatTime = (value) => value ? String(value).replace('T', ' ').slice(0, 19) : '-'
const formatDate = (value) => value ? String(value).slice(0, 10) : '-'
const dateValue = (value) => value ? new Date(value).getTime() || 0 : 0

const loadSuggestions = async () => {
  if (!canViewSuggestions.value) return
  try {
    const res = await fetchAdminSuggestionExecutions({ merchant_id: merchantID(), page_size: 50 })
    suggestions.value = res.data.rows || []
  } catch (error) {
    ElMessage.error(error?.response?.data?.message || '诊断建议加载失败')
  }
}
const createSuggestion = async () => {
  if (!canViewSuggestions.value) return
  await recordAdminSuggestionExecution(merchantID(), { source: 'ai_diagnosis', ...suggestionForm })
  ElMessage.success('已保存为内部待审核，商家尚不可见')
  Object.assign(suggestionForm, { title: '', content_snapshot: '', evidence_snapshot: '', evidence_period: '', internal_note: '' })
  loadSuggestions()
}
const publishSuggestion = async (row) => {
  if (!canViewSuggestions.value) return
  await updateAdminSuggestionExecution(row.id, { status: row.status, visibility: 'merchant_visible' })
  ElMessage.success('已审核发布给商家')
  loadSuggestions()
}

onMounted(() => { load(); if (canViewSuggestions.value) loadSuggestions() })
</script>

<style scoped>
.detail-stack {
  display: grid;
  gap: 16px;
}

.detail-layout {
  display: grid;
  grid-template-columns: 216px minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}

/* 左侧二级导航：深色纯色底 + 白字，缩小一号（菜单项 58px→52px，标题 15px→14px）。 */
.detail-subnav {
  position: sticky;
  top: 20px;
  padding: 12px;
  border: none;
  border-radius: 12px;
  background: #0f2747;
}

.detail-subnav :deep(.el-menu-item) {
  height: auto;
  min-height: 52px;
  margin: 4px 0;
  padding: 8px 12px;
  border-radius: 12px;
  color: #c7d2e5;
  line-height: 1.2;
}

.detail-subnav :deep(.el-menu-item:hover) {
  color: #fff !important;
  background: rgba(37, 99, 235, .18);
}

.detail-subnav :deep(.el-menu-item.is-active) {
  color: #fff !important;
  background: #2563eb;
}

.detail-subnav .menu-item {
  display: grid;
  gap: 4px;
  line-height: 1.2;
}

.detail-subnav .menu-item strong {
  font-size: 14px;
}

.detail-subnav .menu-item span {
  font-size: 12px;
  opacity: .74;
}

.detail-content {
  min-width: 0;
}

.toolbar {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: flex-start;
}

.store-order-contact-actions {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
  color: #64748b;
  font-size: 13px;
}

.page-desc,
.toolbar p,
.risk-desk p {
  margin: 8px 0 0;
  color: #64748b;
  line-height: 1.7;
}

.grid-2,
.payment-grid,
.settlement-stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 16px;
}

.inner-card,
.info-list div,
.payment-grid div,
.settlement-stats div {
  padding: 16px;
  border: 1px solid #e5edf9;
  border-radius: 12px;
  background: #f8fbff;
}

.inner-card {
  display: grid;
  gap: 16px;
}

.info-list span,
.payment-grid span,
.settlement-stats span {
  display: block;
  color: #64748b;
  font-size: 13px;
}

.summary-strip__item {
  min-width: 0;
}

.summary-strip__value,
.info-list strong,
.payment-grid strong,
.settlement-stats strong {
  display: block;
  margin-top: 8px;
  font-size: 20px;
}

.settlement-stats div:last-child strong {
  color: #16a34a;
}

.info-list {
  display: grid;
  gap: 12px;
}

.action-row {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.payment-actions,
.remark-input,
.risk-desk {
  margin-top: 16px;
}

.payment-review-note {
  margin-top: 4px;
}
.subscription-audit-detail {
  display: grid;
  gap: 4px;
  color: #475569;
  font-size: 12px;
  line-height: 1.45;
}
.subscription-audit-detail strong {
  color: #0f172a;
}
.payment-qr-review {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.payment-qr-review article {
  display: grid;
  gap: 12px;
  padding: 16px;
  border: 1px solid #e5edf9;
  border-radius: 12px;
  background: #ffffff;
}

.qr-review-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.qr-review-head strong {
  color: #0f172a;
}

.qr-review-box {
  display: grid;
  place-items: center;
  min-height: 180px;
  padding: 10px;
  border: 1px dashed #bfdbfe;
  border-radius: 12px;
  background: #f8fbff;
}

.qr-review-box img {
  max-width: 180px;
  max-height: 180px;
  object-fit: contain;
}

.payment-qr-review small {
  color: #64748b;
  line-height: 1.5;
}

.settlement-net-alert {
  margin: 12px 0;
}

.risk-desk {
  display: grid;
  gap: 16px;
  padding: 20px;
  border: 1px solid #e5edf9;
  border-radius: 12px;
  background: #ffffff;
}

.risk-header {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: flex-start;
}

.risk-actions {
  display: flex;
  gap: 12px;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.risk-header h3,
.mini-title h4 {
  margin: 0;
}

.risk-metrics {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 12px;
}

.risk-metrics div,
.risk-panel {
  padding: 16px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #f8fbff;
}

.risk-metrics div.safe {
  border-color: #bbf7d0;
  background: #f8fff9;
}

.risk-metrics div.warning {
  border-color: #fed7aa;
  background: #fffaf3;
}

.risk-metrics div.danger {
  border-color: #fecaca;
  background: #fff7f7;
}

.risk-metrics span {
  display: block;
  color: #64748b;
  font-size: 12px;
  font-weight: 600;
}

.risk-metrics strong {
  display: block;
  margin-top: 8px;
  color: #0f172a;
  font-size: 22px;
}

.risk-metrics small {
  display: block;
  margin-top: 8px;
  color: #64748b;
  line-height: 1.45;
}

.risk-columns {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.8fr);
  gap: 16px;
}

.mini-title {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: center;
  margin-bottom: 12px;
}

.mini-title span {
  color: #64748b;
  font-size: 12px;
  font-weight: 600;
}

.task-list,
.audit-list {
  display: grid;
  gap: 12px;
}

.task-item,
.audit-item {
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #fff;
}

.task-item strong,
.audit-item strong {
  color: #0f172a;
}

.task-item p,
.audit-item p {
  margin-top: 4px;
  font-size: 13px;
}

.task-item.danger {
  border-color: #fecaca;
}

.task-item.warning {
  border-color: #fed7aa;
}

.task-item.primary {
  border-color: #bfdbfe;
}

.settlement-toolbar {
  margin-bottom: 16px;
}

.compact {
  margin-bottom: 16px;
}

.detail-body {
  border-radius: 12px;
  box-shadow: none;
  padding: 16px;
}

.table-scroll {
  max-width: 100%;
  overflow-x: auto;
}

.detail-stack :deep(.el-dialog) {
  border-radius: 12px;
  box-shadow: none;
}

.inner-card,
.risk-desk,
.risk-panel,
.task-item,
.audit-item {
  box-shadow: none;
}

.info-list div,
.payment-grid div,
.settlement-stats div,
.risk-metrics div,
.payment-qr-review article {
  min-width: 0;
}

.info-list strong,
.payment-grid strong,
.settlement-stats strong,
.risk-metrics strong,
.toolbar p,
.risk-desk p,
.task-item p,
.audit-item p,
.subscription-audit-detail span,
.payment-qr-review small {
  overflow-wrap: anywhere;
  word-break: break-word;
}

@media (max-width: 1100px) {
  .grid-2 {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 768px) {
  .detail-layout {
    grid-template-columns: 1fr;
  }

  .detail-subnav {
    position: static;
  }

  .toolbar,
  .risk-header,
  .risk-columns {
    display: grid;
  }

  .risk-actions {
    justify-content: flex-start;
  }

  .risk-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (min-width: 769px) and (max-width: 1280px) {
  .risk-metrics {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
</style>
