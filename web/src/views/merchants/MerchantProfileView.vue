<template>
  <div class="profile-page">
    <PageHeader
      :title="text.title"
      description="查看商家状态与联系方式，维护商家信息，并可修改登录密码。"
    />

    <el-alert
      v-if="isRejected"
      type="error"
      :closable="false"
      title="审核未通过"
      :description="`拒绝原因：${merchant.review_reason || '—'}${merchant.reviewed_at ? `（${formatTime(merchant.reviewed_at)}）` : ''}`"
    />
    <el-alert
      v-else-if="merchant.status === 'pending'"
      :title="text.pendingNotice"
      type="warning"
      :closable="false"
    />
    <div v-if="isRejected" class="resubmit-row">
      <el-button type="primary" :loading="resubmitting" @click="resubmit">重新提交审核</el-button>
      <span class="muted">修改下方资料后，点重新提交可再次进入历史待处理队列。</span>
    </div>

    <section class="summary-strip profile-strip" aria-label="商家信息汇总">
      <div class="summary-strip__item summary-strip__item--hero">
        <span class="summary-strip__label">{{ text.name }}</span>
        <strong class="summary-strip__value">{{ merchant.name || '-' }}</strong>
        <p class="summary-strip__hint">{{ text.status }}：{{ statusLabel(merchant.status) }}</p>
      </div>
      <div class="summary-strip__item">
        <span class="summary-strip__label">{{ text.phone }}</span>
        <strong class="summary-strip__value profile-strip__value">{{ merchant.contact_phone || '-' }}</strong>
        <p class="summary-strip__hint">商家联系电话</p>
      </div>
      <div class="summary-strip__item">
        <span class="summary-strip__label">{{ text.email }}</span>
        <strong class="summary-strip__value profile-strip__value">{{ merchant.contact_email || '-' }}</strong>
        <p class="summary-strip__hint">商家联系邮箱</p>
      </div>
      <div class="summary-strip__item">
        <span class="summary-strip__label">{{ text.createdAt }}</span>
        <strong class="summary-strip__value profile-strip__value">{{ formatTime(merchant.created_at) }}</strong>
        <p class="summary-strip__hint">商家账号创建时间</p>
      </div>
    </section>

    <div class="merchant-profile-grid">
    <div class="page-card">
      <h2 class="panel-title">{{ canEditProfile ? text.editTitle : '商家信息（只读）' }}</h2>
      <el-form :model="form" label-position="top" :disabled="!canEditProfile">
        <el-form-item :label="text.name">
          <el-input v-model="form.name" :placeholder="text.namePlaceholder" />
        </el-form-item>
        <el-form-item :label="text.phone">
          <el-input v-model="form.contact_phone" autocomplete="tel" inputmode="numeric" maxlength="11" :placeholder="text.phonePlaceholder" @input="form.contact_phone = sanitizeMerchantPhone(form.contact_phone)" />
        </el-form-item>
        <el-form-item :label="text.email">
          <el-input v-model="form.contact_email" :placeholder="text.emailPlaceholder" />
        </el-form-item>
        <el-button v-if="canEditProfile" type="primary" @click="submit">{{ text.save }}</el-button>
      </el-form>
    </div>

    <div class="page-card">
      <h2 class="panel-title">修改登录密码</h2>
      <p class="muted">建议定期修改密码。忘记密码时，可在商家登录页通过手机号验证码重置。</p>
      <el-form :model="passwordForm" label-position="top">
        <el-form-item label="原密码">
          <el-input v-model="passwordForm.old_password" type="password" show-password placeholder="请输入当前密码" />
        </el-form-item>
        <el-form-item label="新密码">
          <el-input v-model="passwordForm.new_password" type="password" show-password placeholder="至少 6 位" />
        </el-form-item>
        <el-form-item label="确认新密码">
          <el-input v-model="passwordForm.confirm_password" type="password" show-password placeholder="再次输入新密码" />
        </el-form-item>
        <el-button type="primary" @click="submitPassword">保存新密码</el-button>
      </el-form>
    </div>
    </div>
    <DataExitRequestPanel />
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { changeMerchantPassword, fetchMerchantInfo, resubmitMerchantOnboarding, updateMerchantInfo } from '../../api/modules'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness } from '../../utils/merchantSubscriptionState'
import { isMerchantOnboardingRejected } from '../../utils/merchantOnboarding'
import { isValidMerchantPhone, sanitizeMerchantPhone } from '../../utils/phone'
import PageHeader from '../../components/design/PageHeader.vue'
import DataExitRequestPanel from '../../components/DataExitRequestPanel.vue'

const text = {
  title: '\u6211\u7684\u5546\u5bb6',
  pendingNotice: '历史待处理账号需平台处置；新注册商家默认直接开通基础免费版',
  name: '\u5546\u5bb6\u540d\u79f0',
  phone: '\u8054\u7cfb\u7535\u8bdd',
  email: '\u8054\u7cfb\u90ae\u7bb1',
  status: '\u72b6\u6001',
  createdAt: '\u521b\u5efa\u65f6\u95f4',
  editTitle: '\u7f16\u8f91\u5546\u5bb6\u4fe1\u606f',
  namePlaceholder: '\u8bf7\u8f93\u5165\u5546\u5bb6\u540d\u79f0',
  phonePlaceholder: '\u8bf7\u8f93\u5165\u8054\u7cfb\u7535\u8bdd',
  emailPlaceholder: '\u8bf7\u8f93\u5165\u8054\u7cfb\u90ae\u7bb1',
  save: '\u4fdd\u5b58\u4fee\u6539',
  saved: '\u5546\u5bb6\u4fe1\u606f\u5df2\u66f4\u65b0',
  failed: '\u4fdd\u5b58\u5931\u8d25',
  pending: '历史待处理',
  active: '\u5df2\u542f\u7528',
  suspended: '\u5df2\u7981\u7528'
}

const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const merchant = ref({})
const resubmitting = ref(false)
const isRejected = computed(() => isMerchantOnboardingRejected(merchant.value))
// Server status (GET /info) is the only source of truth; never let a
// cached merchant_current copy re-enable editing.
// Server status (GET /info) is the only source of truth; a cached
// merchant_current copy must not re-enable editing.
const canEditProfile = computed(() => canWrite.value || merchant.value.status === 'pending')
const formatTime = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '—'
const form = reactive({
  name: '',
  contact_phone: '',
  contact_email: ''
})
const passwordForm = reactive({
  old_password: '',
  new_password: '',
  confirm_password: ''
})

const statusLabel = (status) => ({
  pending: text.pending,
  active: text.active,
  suspended: text.suspended
}[status] || (status ? '未知状态' : '-'))

const syncForm = (data) => {
  merchant.value = data
  form.name = data.name || ''
  form.contact_phone = data.contact_phone || ''
  form.contact_email = data.contact_email || ''
}

const load = async () => {
  const res = await fetchMerchantInfo()
  syncForm(res.data.merchant)
  authStore.merchant = res.data.merchant
  localStorage.setItem('merchant_current', JSON.stringify(res.data.merchant))
}

const submit = async () => {
  form.contact_phone = sanitizeMerchantPhone(form.contact_phone)
  if (!isValidMerchantPhone(form.contact_phone)) {
    ElMessage.warning('请输入 11 位有效手机号')
    return
  }
  try {
    const res = await updateMerchantInfo(form)
    syncForm(res.data.merchant)
    authStore.merchant = res.data.merchant
    localStorage.setItem('merchant_current', JSON.stringify(res.data.merchant))
    ElMessage.success(text.saved)
  } catch (error) {
    ElMessage.error(error.response?.data?.message || text.failed)
  }
}

const submitPassword = async () => {
  try {
    await changeMerchantPassword(passwordForm)
    passwordForm.old_password = ''
    passwordForm.new_password = ''
    passwordForm.confirm_password = ''
    ElMessage.success('登录密码已修改')
  } catch (error) {
    ElMessage.error(error.response?.data?.message || '密码修改失败')
  }
}

const resubmit = async () => {
  if (resubmitting.value) return
  try {
    await ElMessageBox.confirm(
      '重新提交后本次拒绝原因将被清空，商家重新进入历史待处理队列。',
      '重新提交审核？',
      { type: 'warning', confirmButtonText: '确认重新提交', cancelButtonText: '取消' }
    )
  } catch { return }
  resubmitting.value = true
  try {
    const res = await resubmitMerchantOnboarding()
    syncForm(res.data.merchant)
    authStore.merchant = res.data.merchant
    localStorage.setItem('merchant_current', JSON.stringify(res.data.merchant))
    ElMessage.success('已重新提交审核，请耐心等待')
  } catch (error) {
    ElMessage.error(error.response?.data?.message || '重新提交失败')
  } finally {
    resubmitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.profile-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}

.profile-page > * {
  min-width: 0;
}

.profile-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border-radius: 12px;
  box-shadow: none;
  overflow: hidden;
}

.profile-strip .summary-strip__item {
  padding: 16px 18px;
}

.profile-strip .summary-strip__item + .summary-strip__item {
  border-left: 1px solid var(--border, #e2e8f0);
}

.profile-strip .summary-strip__value {
  font-size: 22px;
  overflow-wrap: anywhere;
}

.profile-strip .profile-strip__value {
  font-size: 16px;
  line-height: 1.4;
}

.merchant-profile-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  align-items: start;
}

.merchant-profile-grid .page-card {
  border-radius: 12px;
  box-shadow: none;
}

.panel-title {
  margin: 0 0 16px;
  color: #0f172a;
  font-size: 17px;
  font-weight: 600;
}

.resubmit-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}

.resubmit-row .muted {
  margin: 0;
}

.muted {
  color: #64748b;
  line-height: 1.7;
  margin: 0 0 16px;
}

@media (max-width: 1000px) {
  .profile-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .profile-strip .summary-strip__item:nth-child(odd) {
    border-left: 0;
  }

  .profile-strip .summary-strip__item:nth-child(n+3) {
    border-top: 1px solid var(--border, #e2e8f0);
  }
}

@media (max-width: 960px) {
  .merchant-profile-grid {
    grid-template-columns: 1fr;
  }
}
</style>
