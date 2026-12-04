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
          is-link
          @click="changeAvatar"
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
          title="商家名称"
          :value="merchantInfo.name || '未设置'"
          is-link
          @click="showEditName = true"
        />
        <van-cell
          title="手机号"
          :value="merchantInfo.phone || '未绑定'"
          is-link
          @click="showNotImplemented('手机号修改')"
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
          title="绑定邮箱"
          is-link
          :value="merchantInfo.email || '未绑定'"
          @click="showNotImplemented('邮箱绑定')"
        />
      </van-cell-group>
    </div>

    <!-- 支付设置 -->
    <div class="section">
      <van-cell-group inset title="支付设置">
        <van-cell title="商家收款码" label="查看未配置、待审核、已启用或被拒绝状态" is-link @click="router.push('/m/merchant/quick-onboarding#payment')" />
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
import { fetchMerchantInfo, updateMerchantInfo, changeMerchantPassword } from '@/api/modules'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'
import { readMerchantOrderAlertSoundPreference, writeMerchantOrderAlertSoundPreference } from '@/utils/merchantOrderAlerts'

const router = useRouter()
const notificationPermission = ref(typeof Notification === 'undefined' ? 'unsupported' : Notification.permission)
const notificationLabel = computed(() => ({ granted: '已开启（页面打开时提醒，非系统推送）', denied: '已被浏览器拒绝，请在浏览器设置中开启', default: '点击主动开启（页面打开时提醒，非系统推送）', unsupported: '当前浏览器不支持' }[notificationPermission.value]))
const enableBrowserNotification = async () => { if (typeof Notification === 'undefined') return showToast('当前浏览器不支持通知'); notificationPermission.value = await Notification.requestPermission(); showToast(notificationPermission.value === 'granted' ? '浏览器通知已开启' : '未开启浏览器通知') }

const merchantInfo = ref({})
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
    merchantInfo.value = res.data || {}
  } catch (e) {
    console.error('加载商家信息失败:', e)
  }
}

function changeAvatar() {
  showNotImplemented('头像上传')
}

function showNotImplemented(feature) {
  showToast(`${feature}功能暂未接入，未执行任何操作`)
}

function saveName() {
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
