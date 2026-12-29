<template>
  <main class="staff-page">
    <van-nav-bar title="员工账号" left-arrow fixed placeholder @click-left="router.back()" />
    <p class="page-note">新建、停用、启用店员账号与重置密码都在这里。店员只能处理订单、桌台与核销，不能看订阅价格、收款配置等老板权限。</p>
    <section v-if="!access.canManageStaff" class="state-card" role="status">
      <h2>当前状态不能管理员工账号</h2>
      <p>员工管理仅对订阅有效或基础免费版的商家管理员开放；到期、暂停或店员账号下不可操作。</p>
    </section>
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
  </main>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showFailToast, showSuccessToast } from 'vant'
import { fetchMerchantStaff, createMerchantStaff, updateMerchantStaffStatus, resetMerchantStaffPassword } from '@/api/modules'
import { isMerchantStaffByToken } from '@/utils/merchantStaff'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantSettingsAccess } from '@/utils/merchantSettingsAccess'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const access = computed(() => merchantSettingsAccess(mobileSubscriptionState.value, isStaff))
const staffList = ref([])
const staffLoaded = ref(false)
const showCreateStaff = ref(false)
const showResetStaff = ref(false)
const staffForm = ref({ display_name: '', phone: '', password: '' })
const resetTarget = ref(null)
const resetPassword = ref('')
const showStaffPassword = ref(false)
const showResetPassword = ref(false)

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

onMounted(loadStaff)
</script>

<style scoped>
.staff-page { min-height: 100vh; padding: 12px 0 88px; background: #f7f8fa; box-sizing: border-box; }
.page-note { margin: 0 14px 12px; color: #64748b; font-size: 12px; line-height: 1.6; }
.state-card { margin: 0 12px; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; }
.state-card h2 { margin: 0 0 8px; font-size: 16px; }
.state-card p { margin: 0; color: #64748b; font-size: 13px; line-height: 1.65; }
.section { margin-top: 4px; }
</style>
