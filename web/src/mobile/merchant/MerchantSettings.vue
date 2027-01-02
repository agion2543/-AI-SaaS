<template>
  <div class="merchant-settings">
    <SqTopBar title="设置" />

    <!-- 用户信息 -->
    <div class="user-section">
      <van-cell-group inset>
        <van-cell title="头像">
          <template #value>
            <van-image
              round
              width="48"
              height="48"
              :src="merchantInfo.avatar || defaultAvatar"
            />
          </template>
        </van-cell>
        <van-cell
          v-if="access.showAccountInfo"
          title="商家名称"
          :value="merchantInfo.name || '未设置'"
          :is-link="access.canEditProfile"
          @click="access.canEditProfile && (showEditName = true)"
        />
        <van-cell
          v-if="access.showAccountInfo"
          title="手机号"
          :value="merchantInfo.contact_phone || '未绑定'"
        />
      </van-cell-group>
    </div>

    <!-- 账号安全 -->
    <div class="section">
      <van-cell-group inset title="账号与安全">
        <van-cell title="修改密码" label="登录密码与账号保护" icon="lock" is-link @click="showChangePassword = true" />
      </van-cell-group>
    </div>

    <div v-if="access.canManageStaff || access.showPaymentEntry || access.showAuthorizationPanel" class="section">
      <van-cell-group inset title="门店与收款">
        <van-cell v-if="access.canManageStaff" title="员工账号" label="新建、停用店员与重置密码" icon="friends-o" is-link @click="router.push('/m/merchant/staff')" />
        <van-cell v-if="access.showPaymentEntry" title="商家收款码" label="收款配置与审核状态" icon="balance-o" is-link @click="router.push('/m/merchant/payment-config')" />
        <van-cell v-if="access.showAuthorizationPanel" title="第三方与营销授权" label="抖音、美团团购链接授权" icon="link-o" is-link @click="router.push('/m/merchant/authorization')" />
      </van-cell-group>
    </div>

    <div class="section">
      <van-cell-group inset title="通知与偏好">
        <van-cell title="浏览器通知" icon="bell" :label="notificationLabel" is-link @click="enableBrowserNotification" />
        <van-cell v-if="!zhongcaokaOnly" title="订单提示音" label="页面打开时，新待处理订单播放提示音；非系统推送">
          <template #value>
            <van-switch v-model="orderAlertSoundEnabled" size="20" aria-label="订单提示音开关" @change="setOrderAlertSoundEnabled" />
          </template>
        </van-cell>
      </van-cell-group>
    </div>

    <div class="section">
      <van-cell-group inset title="数据与隐私">
        <van-cell title="隐私政策" label="个人信息收集与使用说明" icon="shield-o" is-link @click="router.push('/m/legal/privacy')" />
        <van-cell title="商家数据处理与委托协议" label="数据处理范围与责任" icon="records-o" is-link @click="router.push('/m/legal/data-processing')" />
      </van-cell-group>
    </div>

    <div class="section">
      <van-cell-group inset title="协议与帮助">
        <van-cell title="商家服务协议" label="商擎平台服务使用说明" icon="description-o" is-link @click="router.push('/m/legal/merchant-agreement')" />
        <van-cell title="订阅服务规则" label="套餐、续费与退款规则" icon="gem-o" is-link @click="router.push('/m/legal/subscription-rules')" />
        <van-cell title="意见反馈" label="我的工单与平台支持" icon="service-o" is-link @click="router.push('/m/merchant/tickets')" />
        <van-cell title="关于商擎" label="版本信息与协议" icon="info-o" is-link @click="router.push('/m/merchant/about')" />
      </van-cell-group>
    </div>

    <div v-if="access.showDataExit" class="section data-exit-section">
      <h2 class="group-title">账号与安全 · 注销与数据</h2>
      <DataExitRequestPanel :show-authorization-panel="false" />
    </div>

    <!-- 退出登录 -->
    <div class="logout-section">
      <van-button
        type="danger"
        plain
        block
        @click="logout"
      >
        退出登录
      </van-button>
    </div>

    <!-- 版本信息 -->
    <div class="version-info">
      <span>{{ zhongcaokaOnly ? '种草卡 · 帮顾客把真实体验分享出去' : '商擎 AI 经营助手 · 让每一次经营决策更简单' }}</span>
    </div>

    <!-- 修改名称弹窗 -->
    <van-dialog
      v-model:show="showEditName"
      title="修改商家名称"
      show-cancel-button
      @confirm="saveName"
    >
      <van-field v-model="editName" placeholder="请输入商家名称" />
    </van-dialog>

    <!-- 修改密码弹窗 -->
    <van-dialog
      v-model:show="showChangePassword"
      title="修改密码"
      show-cancel-button
      @confirm="changePassword"
    >
      <div style="padding: 16px;">
        <van-field
          v-model="passwordForm.oldPassword"
          :type="showOldPassword ? 'text' : 'password'"
          autocomplete="current-password"
          class="password-field"
          :right-icon="showOldPassword ? 'eye-o' : 'closed-eye'"
          @click-right-icon="showOldPassword = !showOldPassword"
          label="原密码"
          placeholder="请输入原密码"
          style="margin-bottom: 12px;"
        />
        <van-field
          v-model="passwordForm.newPassword"
          :type="showNewPassword ? 'text' : 'password'"
          autocomplete="new-password"
          class="password-field"
          :right-icon="showNewPassword ? 'eye-o' : 'closed-eye'"
          @click-right-icon="showNewPassword = !showNewPassword"
          label="新密码"
          placeholder="请输入新密码"
          style="margin-bottom: 12px;"
        />
        <van-field
          v-model="passwordForm.confirmPassword"
          :type="showConfirmPassword ? 'text' : 'password'"
          autocomplete="new-password"
          class="password-field"
          :right-icon="showConfirmPassword ? 'eye-o' : 'closed-eye'"
          @click-right-icon="showConfirmPassword = !showConfirmPassword"
          label="确认密码"
          placeholder="请再次输入新密码"
        />
      </div>
    </van-dialog>


  </div>
</template>

<script setup>
import { computed, ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast, showDialog } from 'vant'
import { fetchMerchantInfo, updateMerchantInfo, changeMerchantPassword } from '@/api/modules'
import { isMerchantStaffByToken } from '@/utils/merchantStaff'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantSettingsAccess } from '@/utils/merchantSettingsAccess'
import { isZhongcaokaOnly } from '@/utils/productLine'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'
import { readMerchantOrderAlertSoundPreference, writeMerchantOrderAlertSoundPreference } from '@/utils/merchantOrderAlerts'
import DataExitRequestPanel from '@/components/DataExitRequestPanel.vue'
import SqTopBar from '@/components/mobile/SqTopBar.vue'


const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
// M-C-B: section visibility from token role + server-confirmed shared
// subscription state (refreshed by the route guard), never from the
// forgeable localStorage profile. Expired admins keep account
// self-service; management sections stay hidden and unrequested.
const zhongcaokaOnly = computed(() => isZhongcaokaOnly(merchantInfo.value))
// 独立种草卡隐藏 2.0 的员工/收款/授权与订单提示音，只留账号与门店基础。
const access = computed(() => { const a = merchantSettingsAccess(mobileSubscriptionState.value, isStaff); return zhongcaokaOnly.value ? { ...a, canManageStaff: false, showPaymentEntry: false, showAuthorizationPanel: false } : a })
const notificationPermission = ref(typeof Notification === 'undefined' ? 'unsupported' : Notification.permission)
const notificationLabel = computed(() => ({ granted: '已开启（页面打开时提醒，非系统推送）', denied: '已被浏览器拒绝，请在浏览器设置中开启', default: '点击主动开启（页面打开时提醒，非系统推送）', unsupported: '当前浏览器不支持' }[notificationPermission.value]))
const enableBrowserNotification = async () => { if (typeof Notification === 'undefined') return showToast('当前浏览器不支持通知'); notificationPermission.value = await Notification.requestPermission(); showToast(notificationPermission.value === 'granted' ? '浏览器通知已开启' : '未开启浏览器通知') }

const merchantInfo = ref({})
const defaultAvatar = computed(() => merchantAvatarDataUri(merchantInfo.value.name))
const orderAlertSoundEnabled = ref(readMerchantOrderAlertSoundPreference(window.localStorage))
const setOrderAlertSoundEnabled = (enabled) => writeMerchantOrderAlertSoundPreference(window.localStorage, enabled)

// 修改名称
const showEditName = ref(false)
const editName = ref('')

// 修改密码
const showChangePassword = ref(false)
const showOldPassword = ref(false)
const showNewPassword = ref(false)
const showConfirmPassword = ref(false)
const passwordForm = ref({
  oldPassword: '',
  newPassword: '',
  confirmPassword: ''
})

async function loadMerchantInfo() {
  try {
    const res = await fetchMerchantInfo()
    merchantInfo.value = res.data?.merchant || res.data || {}
  } catch (e) {
    console.error('加载商家信息失败:', e)
  }
}
function saveName() {
  if (!access.value.canEditProfile) return
  if (!editName.value.trim()) {
    showToast('请输入商家名称')
    return
  }
  doSaveName()
}

async function doSaveName() {
  try {
    await updateMerchantInfo({ name: editName.value })
    showSuccessToast('修改成功')
    merchantInfo.value.name = editName.value
  } catch (e) {
    showFailToast(e.response?.data?.message || '修改失败')
  }
}

function changePassword() {
  if (!passwordForm.value.oldPassword) {
    showToast('请输入原密码')
    return
  }
  if (!passwordForm.value.newPassword) {
    showToast('请输入新密码')
    return
  }
  if (passwordForm.value.newPassword !== passwordForm.value.confirmPassword) {
    showToast('两次输入的密码不一致')
    return
  }
  doChangePassword()
}

async function doChangePassword() {
  try {
    await changeMerchantPassword({
      old_password: passwordForm.value.oldPassword,
      new_password: passwordForm.value.newPassword
    })
    showSuccessToast('密码修改成功')
    passwordForm.value = {
      oldPassword: '',
      newPassword: '',
      confirmPassword: ''
    }
  } catch (e) {
    showFailToast(e.response?.data?.message || '修改失败')
  }
}

function logout() {
  showDialog({
    title: '退出登录',
    message: '确定要退出登录吗？',
    showCancelButton: true,
  }).then(() => {
    localStorage.removeItem('merchant_token')
    localStorage.removeItem('merchant_profile')
    localStorage.removeItem('merchant_current')
    router.replace('/m/merchant/login')
  }).catch(() => {})
}

onMounted(loadMerchantInfo)
</script>

<style scoped>
.merchant-settings {
  min-height: 100vh;
  background: linear-gradient(180deg, var(--sq-tone-blue-bg) 0, var(--sq-soft-blue-bg) 160px, var(--sq-page-bg) 300px);
  padding-bottom: 80px;
}

.user-section {
  margin-top: var(--sq-space-3);
}

.section {
  margin-top: var(--sq-space-3);
}

.logout-section { margin: var(--sq-space-6) var(--sq-page-padding) var(--sq-space-2); }
.logout-section .van-button { border-radius: var(--sq-radius-control); height: var(--sq-button-height); font-size: var(--sq-font-body); background: var(--sq-danger-bg); }

.version-info {
  text-align: center;
  color: var(--sq-text-secondary);
  font-size: var(--sq-font-caption);
  padding: var(--sq-space-4);
}

.group-title { margin: 0 var(--sq-page-padding) var(--sq-space-2); color: var(--sq-text-secondary); font-size: var(--sq-font-secondary); font-weight: var(--sq-weight-normal); }
.data-exit-section { padding: 0 var(--sq-page-padding); }
</style>
