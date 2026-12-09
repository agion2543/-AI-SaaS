<template>
  <div class="merchant-staff">
    <PageHeader description="店员只能处理订单、桌台与核销，用手机号和初始密码登录；看不到财务、顾客名单和订阅状态。">
      <template #actions>
        <el-button type="primary" plain :loading="loading" @click="loadStaff">刷新</el-button>
      </template>
    </PageHeader>

    <section class="page-card">
      <div class="section-heading"><strong>店员列表</strong><el-tag type="info" effect="light">{{ staffList.length }} 人</el-tag></div>
      <div class="table-scroll">
        <el-table v-loading="loading" :data="staffList" row-key="id">
          <el-table-column label="店员姓名" min-width="160">
            <template #default="{ row }"><strong>{{ row.display_name }}</strong></template>
          </el-table-column>
          <el-table-column label="手机号" min-width="150">
            <template #default="{ row }">{{ row.phone }}</template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">{{ row.status === 'active' ? '启用中' : '已停用' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="190">
            <template #default="{ row }">
              <el-button plain size="small" @click="resetStaff(row)">重置密码</el-button>
              <el-button plain size="small" :type="row.status === 'active' ? 'danger' : 'success'" @click="toggleStaff(row)">{{ row.status === 'active' ? '停用' : '启用' }}</el-button>
            </template>
          </el-table-column>
          <template #empty><el-empty description="暂无店员" /></template>
        </el-table>
      </div>
    </section>

    <section class="page-card">
      <div class="section-heading"><strong>新建店员</strong><span>店员用手机号和初始密码登录商家端。</span></div>
      <el-form :model="staffForm" label-position="top" class="staff-form" @submit.prevent="createStaff">
        <el-form-item label="店员姓名"><el-input v-model="staffForm.display_name" placeholder="店员姓名" /></el-form-item>
        <el-form-item label="手机号"><el-input v-model="staffForm.phone" maxlength="11" placeholder="11位手机号" /></el-form-item>
        <el-form-item label="初始密码"><el-input v-model="staffForm.password" type="password" show-password autocomplete="new-password" placeholder="至少6位" /></el-form-item>
        <el-button type="primary" native-type="submit" :loading="staffCreating">新建店员</el-button>
      </el-form>
    </section>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  createMerchantStaff,
  fetchMerchantStaff,
  resetMerchantStaffPassword,
  updateMerchantStaffStatus
} from '../../api/modules'
import { toggleMerchantStaffStatusWithConfirmation } from '../../utils/merchantStaff'
import PageHeader from '../../components/design/PageHeader.vue'

const staffList = ref([])
const loading = ref(false)
const staffCreating = ref(false)
const staffForm = ref({ display_name: '', phone: '', password: '' })

const loadStaff = async () => {
  loading.value = true
  try {
    const res = await fetchMerchantStaff()
    staffList.value = res.data?.staff || []
  } catch (e) {
    staffList.value = []
    ElMessage.error(e.response?.data?.message || '店员列表加载失败')
  } finally {
    loading.value = false
  }
}

const createStaff = async () => {
  if (staffCreating.value) return
  staffCreating.value = true
  try {
    await createMerchantStaff(staffForm.value)
    ElMessage.success('店员已创建')
    staffForm.value = { display_name: '', phone: '', password: '' }
    await loadStaff()
  } catch (e) {
    ElMessage.error(e.response?.data?.message || '创建失败')
  } finally {
    staffCreating.value = false
  }
}

const toggleStaff = async (staff) => {
  try {
    const result = await toggleMerchantStaffStatusWithConfirmation({
      staff,
      confirmDisable: (row) => ElMessageBox.confirm(`停用后，${row.display_name} 将无法登录商家端。确定停用该店员账号吗？`, '停用店员账号', { type: 'warning', confirmButtonText: '确定停用', cancelButtonText: '取消' }),
      updateStatus: updateMerchantStaffStatus
    })
    if (!result.changed) return
    ElMessage.success(staff.status === 'active' ? '店员已停用' : '店员已启用')
    await loadStaff()
  } catch (e) {
    ElMessage.error(e.response?.data?.message || '操作失败')
  }
}

const resetStaff = async (staff) => {
  try {
    const { value } = await ElMessageBox.prompt('请输入新密码（至少6位）', '重置店员密码', { inputType: 'password', inputValidator: (v) => (v && v.length >= 6) || '密码至少6位' })
    await resetMerchantStaffPassword(staff.id, value)
    ElMessage.success('密码已重置')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(e.response?.data?.message || '重置失败')
  }
}

onMounted(loadStaff)
</script>

<style scoped>
.merchant-staff{display:grid;gap:16px}
.merchant-staff>*{min-width:0}
.section-heading{display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap;margin-bottom:14px}
.section-heading strong{font-size:15px}
.section-heading span{color:#7b8798;font-size:12px}
.table-scroll{overflow-x:auto}
.staff-form{max-width:480px}
</style>
