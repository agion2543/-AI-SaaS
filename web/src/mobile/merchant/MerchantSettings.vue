<template>
  <div class="merchant-settings">
    <!-- 顶部导航 -->
    <van-nav-bar
      title="设置"
      left-arrow
      fixed
      placeholder
      @click-left="router.back()"
    />

    <!-- 用户信息 -->
    <div class="user-section">
      <van-cell-group inset>
        <van-cell
          title="头像"
          :is-link="access.canEditProfile"
          @click="access.canEditProfile && changeAvatar()"
        >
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
          :is-link="access.canEditProfile"
          @click="access.canEditProfile && showNotImplemented('手机号修改')"
        />
      </van-cell-group>
    </div>

    <!-- 账号安全 -->
    <div class="section">
      <van-cell-group inset title="账号安全">
        <van-cell
          title="修改密码"
          is-link
          @click="showChangePassword = true"
        />
        <van-cell
          v-if="access.showAccountInfo"
          title="绑定邮箱"
          :is-link="access.canEditProfile"
          :value="merchantInfo.contact_email || '未绑定'"
          @click="access.canEditProfile && showNotImplemented('邮箱绑定')"
        />
      </van-cell-group>
    </div>

    <!-- 支付设置 -->
    <div v-if="access.showPaymentEntry" class="section">
      <van-cell-group inset title="支付设置">
        <van-cell title="商家收款码" label="查看未配置、待审核、已启用或被拒绝状态" is-link @click="router.push('/m/merchant/quick-onboarding#payment')" />
      </van-cell-group>
    </div>

    <div v-if="access.canManageStaff" class="section">
      <van-cell-group inset title="店员账号">
        <van-cell title="新建店员" label="店员只能处理订单、桌台与核销" is-link @click="showCreateStaff = true" />
        <van-cell v-for="staff in staffList" :key="staff.id" :title="staff.display_name" :label="`${staff.phone} · ${staff.status === 'active' ? '启用中' : '已停用'}`">
          <template #value>
            <van-button size="mini" plain type="primary" @click="resetStaff(staff)">重置密码</van-button>
            <van-button size="mini" plain :type="staff.status === 'active' ? 'danger' : 'success'" @click="toggleStaff(staff)">{{ staff.status === 'active' ? '停用' : '启用' }}</van-button>
          </template>
        </van-cell>
        <van-cell v-if="staffLoaded && !staffList.length" title="暂无店员" label="新建后店员用手机号和密码登录" />
      </van-cell-group>
    </div>

    <div class="section">
      <van-cell-group inset title="通知设置">
        <van-cell title="浏览器通知" :label="notificationLabel" is-link @click="enableBrowserNotification" />
        <van-cell title="订单提示音" label="页面打开时，新待处理订单播放提示音；非系统推送">
          <template #value>
            <van-switch v-model="orderAlertSoundEnabled" size="20" aria-label="订单提示音开关" @change="setOrderAlertSoundEnabled" />
          </template>
        </van-cell>
      </van-cell-group>
    </div>

    <!-- 其他设置 -->
    <div class="section">
      <van-cell-group inset title="其他">
        <van-cell
          title="关于我们"
          is-link
          @click="showAbout = true"
        />
        <van-cell
          title="帮助与反馈"
          is-link
          @click="showNotImplemented('帮助与反馈')"
        />
        <van-cell
          title="清除缓存"
          is-link
          :value="cacheSize"
          @click="showNotImplemented('清除缓存')"
        />
      </van-cell-group>
    </div>

    <div v-if="access.showDataExit" class="section"><DataExitRequestPanel :show-authorization-panel="access.showAuthorizationPanel" /></div>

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
      <span>本地生活商家 AI 运营 SaaS v1.0.0</span>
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

    <van-dialog v-model:show="showCreateStaff" title="新建店员" show-cancel-button @confirm="createStaff">
      <div style="padding: 16px;">
        <van-field v-model="staffForm.display_name" label="姓名" placeholder="店员姓名" />
        <van-field v-model="staffForm.phone" label="手机号" type="tel" maxlength="11" placeholder="11位手机号" />
        <van-field v-model="staffForm.password" label="初始密码" :type="showStaffPassword ? 'text' : 'password'" autocomplete="new-password" placeholder="至少6位" :right-icon="showStaffPassword ? 'eye-o' : 'closed-eye'" @click-right-icon="showStaffPassword = !showStaffPassword" />
      </div>
    </van-dialog>
    <van-dialog v-model:show="showResetStaff" title="重置店员密码" show-cancel-button @confirm="confirmResetStaff">
      <div style="padding: 16px;"><van-field v-model="resetPassword" label="新密码" :type="showResetPassword ? 'text' : 'password'" autocomplete="new-password" placeholder="至少6位" :right-icon="showResetPassword ? 'eye-o' : 'closed-eye'" @click-right-icon="showResetPassword = !showResetPassword" /></div>
    </van-dialog>

    <!-- 关于我们 -->
    <van-popup v-model:show="showAbout" position="bottom" style="height: 60%;">
      <div class="about-content">
        <div class="about-header">
          <van-image
            width="80"
            height="80"
            round
            :src="defaultAvatar"
          />
          <h3>本地生活商家 AI 运营 SaaS</h3>
          <p>版本 1.0.0</p>
        </div>
        <div class="about-desc">
          <p>本地生活商家 AI 运营 SaaS 平台，为本地生活商家提供智能化的运营管理解决方案。</p>
          <p>我们致力于帮助商家提升运营效率，降低经营成本，实现数字化转型升级。</p>
        </div>
        <div class="about-features">
          <h4>核心功能</h4>
          <ul>
            <li>智能点单系统</li>
            <li>订单管理</li>
            <li>营销工具</li>
            <li>商擎 AI 运营助手</li>
            <li>数据分析</li>
          </ul>
        </div>
      </div>
    </van-popup>
  </div>
</template>

<script setup>
import { computed, ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast, showDialog } from 'vant'
import { fetchMerchantInfo, updateMerchantInfo, changeMerchantPassword, fetchMerchantStaff, createMerchantStaff, updateMerchantStaffStatus, resetMerchantStaffPassword } from '@/api/modules'
import { isMerchantStaffByToken } from '@/utils/merchantStaff'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantSettingsAccess } from '@/utils/merchantSettingsAccess'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'
import { readMerchantOrderAlertSoundPreference, writeMerchantOrderAlertSoundPreference } from '@/utils/merchantOrderAlerts'
import DataExitRequestPanel from '@/components/DataExitRequestPanel.vue'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
// M-C-B: section visibility from token role + server-confirmed shared
// subscription state (refreshed by the route guard), never from the
// forgeable localStorage profile. Expired admins keep account
// self-service; management sections stay hidden and unrequested.
const access = computed(() => merchantSettingsAccess(mobileSubscriptionState.value, isStaff))
const notificationPermission = ref(typeof Notification === 'undefined' ? 'unsupported' : Notification.permission)
const notificationLabel = computed(() => ({ granted: '已开启（页面打开时提醒，非系统推送）', denied: '已被浏览器拒绝，请在浏览器设置中开启', default: '点击主动开启（页面打开时提醒，非系统推送）', unsupported: '当前浏览器不支持' }[notificationPermission.value]))
const enableBrowserNotification = async () => { if (typeof Notification === 'undefined') return showToast('当前浏览器不支持通知'); notificationPermission.value = await Notification.requestPermission(); showToast(notificationPermission.value === 'granted' ? '浏览器通知已开启' : '未开启浏览器通知') }

const merchantInfo = ref({})
const staffList = ref([])
const staffLoaded = ref(false)
const showCreateStaff = ref(false)
const showResetStaff = ref(false)
const staffForm = ref({ display_name: '', phone: '', password: '' })
const resetTarget = ref(null)
const resetPassword = ref('')
const showStaffPassword = ref(false)
const showResetPassword = ref(false)
const defaultAvatar = computed(() => merchantAvatarDataUri(merchantInfo.value.name))
const cacheSize = '未统计'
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

// 其他
const showAbout = ref(false)

async function loadMerchantInfo() {
  try {
    const res = await fetchMerchantInfo()
    merchantInfo.value = res.data?.merchant || res.data || {}
  } catch (e) {
    console.error('加载商家信息失败:', e)
  }
}
async function loadStaff() {
  if (!access.value.canManageStaff) return
  try {
    const res = await fetchMerchantStaff()
    staffList.value = res.data?.staff || []
  } catch {
    staffList.value = []
  } finally {
    staffLoaded.value = true
  }
}
async function createStaff() {
  if (!access.value.canManageStaff) return
  try {
    await createMerchantStaff(staffForm.value)
    showSuccessToast('店员已创建')
    staffForm.value = { display_name: '', phone: '', password: '' }
    await loadStaff()
  } catch (e) {
    showFailToast(e.response?.data?.message || '创建失败')
  }
}
async function toggleStaff(staff) {
  if (!access.value.canManageStaff) return
  try {
    await updateMerchantStaffStatus(staff.id, staff.status === 'active' ? 'disabled' : 'active')
    showSuccessToast(staff.status === 'active' ? '店员已停用' : '店员已启用')
    await loadStaff()
  } catch (e) {
    showFailToast(e.response?.data?.message || '操作失败')
  }
}
function resetStaff(staff) {
  resetTarget.value = staff
  resetPassword.value = ''
  showResetStaff.value = true
}
async function confirmResetStaff() {
  if (!access.value.canManageStaff) return
  try {
    await resetMerchantStaffPassword(resetTarget.value.id, resetPassword.value)
    showSuccessToast('密码已重置')
  } catch (e) {
    showFailToast(e.response?.data?.message || '重置失败')
  }
}

function changeAvatar() {
  showNotImplemented('头像上传')
}

function showNotImplemented(feature) {
  showToast(`${feature}功能暂未接入，未执行任何操作`)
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

onMounted(() => {
  loadMerchantInfo()
  loadStaff()
})
</script>

<style scoped>
.merchant-settings {
  min-height: 100vh;
  background: #f7f8fa;
  padding-bottom: 76px;
}

.user-section {
  margin-top: 12px;
}

.section {
  margin-top: 12px;
}

.logout-section {
  margin: 24px 16px;
}

.version-info {
  text-align: center;
  color: #999;
  font-size: 12px;
  padding: 16px;
}

.about-content {
  padding: 24px;
}

.about-header {
  text-align: center;
  margin-bottom: 24px;
}

.about-header h3 {
  margin: 16px 0 8px;
  font-size: 18px;
}

.about-header p {
  color: #999;
  margin: 0;
}

.about-desc {
  margin-bottom: 24px;
}

.about-desc p {
  font-size: 14px;
  line-height: 1.8;
  color: #666;
  margin-bottom: 12px;
}

.about-features h4 {
  margin-bottom: 12px;
}

.about-features ul {
  padding-left: 20px;
  color: #666;
}

.about-features li {
  margin-bottom: 8px;
}
</style>
