<template>
  <div class="maintenance-page">
    <PageHeader
      title="维护计划"
      description="维护窗口与在途订单安全联动：进行中的维护只拦截新下单，已下单的订单、支付与退款继续完成；窗口结束且未显式完成时不再拦截。"
    >
      <template #actions>
        <el-button type="primary" @click="openCreate">新建维护计划</el-button>
      </template>
    </PageHeader>

    <section class="summary-strip" aria-label="维护计划汇总">
      <div
        v-for="(item, index) in summaryCards"
        :key="item.label"
        class="summary-strip__item"
        :class="{ 'summary-strip__item--hero': index === 0 }"
      >
        <div class="summary-strip__label">{{ item.label }}</div>
        <strong class="summary-strip__value">{{ item.value }}</strong>
        <p class="summary-strip__hint">{{ item.hint }}</p>
      </div>
    </section>

    <section v-if="statusLoadError" class="panel">
      <el-alert type="error" show-icon :closable="false" :title="statusLoadError">
        <el-button size="small" @click="loadStatus">重试</el-button>
      </el-alert>
    </section>

    <section v-if="activePlan" class="panel active-banner">
      <strong>维护进行中：{{ activePlan.title }}</strong>
      <span>窗口 {{ formatDateTime(activePlan.window_start) }} ~ {{ formatDateTime(activePlan.window_end) }} · 影响：{{ maintenanceModulesLabel(activePlan.affected_modules) }}</span>
      <el-button size="small" type="success" @click="setStatus(activePlan, 'completed')">完成维护</el-button>
    </section>

    <section class="panel filters">
      <el-select v-model="filters.status" clearable placeholder="全部状态" @change="onFilterChange">
        <el-option v-for="item in MAINTENANCE_STATUSES" :key="item.value" :label="item.label" :value="item.value" />
      </el-select>
      <el-button type="primary" :loading="loading" @click="loadAll(page)">刷新列表</el-button>
    </section>

    <section class="panel">
      <div class="table-scroll">
      <el-table v-loading="loading" :data="rows" stripe>
        <el-table-column prop="title" label="标题" min-width="180" />
        <el-table-column label="窗口" width="340">
          <template #default="{ row }">{{ formatDateTime(row.window_start) }}<br />~ {{ formatDateTime(row.window_end) }}</template>
        </el-table-column>
        <el-table-column label="影响模块" width="140">
          <template #default="{ row }">{{ maintenanceModulesLabel(row.affected_modules) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'danger' : row.status === 'completed' ? 'success' : row.status === 'cancelled' ? 'info' : 'warning'">{{ maintenanceStatusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.status === 'draft'" size="small" @click="setStatus(row, 'scheduled')">排期</el-button>
            <el-button v-if="row.status === 'scheduled'" size="small" type="danger" @click="setStatus(row, 'active')">开始维护</el-button>
            <el-button v-if="row.status === 'active'" size="small" type="success" @click="setStatus(row, 'completed')">完成维护</el-button>
            <el-button v-if="['draft', 'scheduled', 'active'].includes(row.status)" size="small" @click="setStatus(row, 'cancelled')">取消</el-button>
          </template>
        </el-table-column>
      </el-table>
      </div>
      <el-alert v-if="loadError" class="load-error" type="error" show-icon :closable="false" :title="loadError">
        <el-button size="small" :loading="loading" @click="loadPlans(retryPage)">重试</el-button>
      </el-alert>
      <p v-else-if="!loading && hasLoaded && !rows.length" class="empty-hint">暂无维护计划。</p>
      <div class="pager">
        <el-button size="small" :disabled="loading || page <= 1" @click="loadPlans(page - 1)">上一页</el-button>
        <span>第 {{ page }} 页 · 本页 {{ rows.length }} 条（总数未知）</span>
        <el-button size="small" :disabled="loading || rows.length < PAGE_SIZE" @click="loadPlans(page + 1)">下一页</el-button>
      </div>
    </section>

    <el-dialog v-model="dialogVisible" title="新建维护计划" width="min(560px,calc(100vw - 32px))">
      <el-form :model="form" label-width="110px">
        <el-form-item label="标题">
          <el-input v-model="form.title" maxlength="200" show-word-limit />
        </el-form-item>
        <el-form-item label="开始时间">
          <el-input v-model="form.window_start" placeholder="YYYY-MM-DD HH:mm:ss（北京时间）" />
        </el-form-item>
        <el-form-item label="结束时间">
          <el-input v-model="form.window_end" placeholder="YYYY-MM-DD HH:mm:ss（北京时间）" />
        </el-form-item>
        <el-form-item label="影响模块">
          <el-input v-model="form.affected_modules" placeholder="all 或 ordering,payment，留空为全部" />
        </el-form-item>
        <el-form-item label="关联公告 ID">
          <el-input v-model="form.announcement_id" placeholder="可选，提前告知商家的公告 ID" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import {
  createAdminMaintenancePlan,
  fetchAdminMaintenancePlans,
  fetchAdminMaintenanceStatus,
  setAdminMaintenancePlanStatus,
} from '../../api/modules'
import {
  MAINTENANCE_STATUSES,
  maintenanceModulesLabel,
  maintenanceStatusLabel,
} from '../../utils/maintenance'

const PAGE_SIZE = 20
const rows = ref([])
const activePlan = ref(null)
const loading = ref(false)
const loadError = ref('')
const statusLoadError = ref('')
const hasLoaded = ref(false)
const page = ref(1)
const retryPage = ref(1)
const saving = ref(false)
const dialogVisible = ref(false)
const filters = ref({ status: '' })
const form = ref({ title: '', window_start: '', window_end: '', affected_modules: '', announcement_id: '' })

// 后端列表无 total：汇总只统计本页，不冒充总数；未成功加载前显示「—」而非 0。
const summaryCards = computed(() => {
  const value = (count) => (hasLoaded.value ? count : '—')
  return [
    { label: '本页计划', value: value(rows.value.length), hint: '当前页 · 总数未知' },
    { label: '已排期', value: value(rows.value.filter((row) => row.status === 'scheduled').length), hint: '本页统计 · 等待开始维护' },
    { label: '进行中', value: value(rows.value.filter((row) => row.status === 'active').length), hint: '本页统计 · 只拦截新下单' },
    { label: '已完成', value: value(rows.value.filter((row) => row.status === 'completed').length), hint: '本页统计 · 维护已结束' },
  ]
})

const formatDateTime = (value) => {
  if (!value) return '—'
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return '—'
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(parsed).replaceAll('/', '-')
}

// 无 total 的上一页/下一页式分页：本页满 PAGE_SIZE 才允许下一页。
// 失败保留上一成功页的数据与页码，错误条重试失败的目标页，不显示空态冒充无数据。
const loadPlans = async (targetPage = page.value) => {
  loading.value = true
  try {
    const response = await fetchAdminMaintenancePlans({ status: filters.value.status || undefined, page: targetPage, page_size: PAGE_SIZE })
    rows.value = response?.data?.rows || []
    page.value = targetPage
    hasLoaded.value = true
    loadError.value = ''
  } catch (err) {
    retryPage.value = targetPage
    loadError.value = err?.response?.data?.message || '加载维护计划失败，当前显示的不是完整结果，请重试。'
  } finally {
    loading.value = false
  }
}

const onFilterChange = () => loadPlans(1)

const loadStatus = async () => {
  try {
    const response = await fetchAdminMaintenanceStatus()
    activePlan.value = response?.data?.plan || null
    statusLoadError.value = ''
  } catch (err) {
    // 失败不清空已有横幅、也不冒充「无进行中维护」，显式报错并可重试。
    statusLoadError.value = err?.response?.data?.message || '维护状态加载失败，无法确认是否有进行中的维护，请重试。'
  }
}

const loadAll = async (targetPage = page.value) => {
  await Promise.all([loadPlans(targetPage), loadStatus()])
}

const openCreate = () => {
  form.value = { title: '', window_start: '', window_end: '', affected_modules: '', announcement_id: '' }
  dialogVisible.value = true
}

const save = async () => {
  if (!form.value.title.trim() || !form.value.window_start || !form.value.window_end) {
    ElMessage.warning('请填写标题与维护窗口')
    return
  }
  saving.value = true
  try {
    const payload = {
      title: form.value.title,
      window_start: form.value.window_start,
      window_end: form.value.window_end,
      affected_modules: form.value.affected_modules || undefined,
    }
    if (form.value.announcement_id) payload.announcement_id = Number(form.value.announcement_id)
    await createAdminMaintenancePlan(payload)
    ElMessage.success('维护计划已创建（草稿），排期后按状态推进')
    dialogVisible.value = false
    await loadAll(page.value)
  } catch (err) {
    ElMessage.error(err?.response?.data?.message || '保存维护计划失败')
  } finally {
    saving.value = false
  }
}

const setStatus = async (row, status) => {
  const labels = { scheduled: '排期', active: '开始维护', completed: '完成维护', cancelled: '取消' }
  try {
    if (status === 'active') {
      await ElMessageBox.confirm(`开始维护后，新下单将被拦截（在途订单不受影响），确定开始「${row.title}」？`, '开始维护')
    } else {
      await ElMessageBox.confirm(`确定把「${row.title}」改为${labels[status]}？`, '变更维护状态')
    }
    await setAdminMaintenancePlanStatus(row.id, { status })
    ElMessage.success('状态已更新')
    await loadAll(page.value)
  } catch (err) {
    if (err !== 'cancel') ElMessage.error(err?.response?.data?.message || '变更状态失败')
  }
}

onMounted(() => loadAll(1))
</script>

<style scoped>
.maintenance-page{display:grid;gap:16px;color:#172b4d}
.maintenance-page .summary-strip{border-radius:12px;box-shadow:none}
.panel{padding:16px;min-width:0;border:1px solid #e2eaf4;border-radius:12px;background:#fff;box-shadow:none}
.active-banner{display:flex;align-items:center;gap:14px;flex-wrap:wrap;border-color:#fca5a5;background:#fef2f2}
.active-banner span{flex:1;min-width:220px;color:#7f1d1d;font-size:13px;overflow-wrap:anywhere}
.filters{display:flex;gap:12px;align-items:center;flex-wrap:wrap}
.filters .el-select{width:180px}
.table-scroll{overflow-x:auto}
.empty-hint{margin:14px 0 0;color:#94a3b8;font-size:13px;text-align:center}
.load-error{margin-top:14px}
.pager{display:flex;align-items:center;justify-content:flex-end;gap:12px;margin-top:14px;color:#64748b;font-size:13px;flex-wrap:wrap}
@media(max-width:650px){.panel{padding:12px}.filters .el-select{flex:1 1 180px;width:auto}.panel :deep(.el-table){font-size:12px}.panel :deep(.el-table .cell){padding-left:5px;padding-right:5px}}
</style>
