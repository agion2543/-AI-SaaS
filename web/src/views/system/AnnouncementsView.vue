<template>
  <div class="announcements-page">
    <PageHeader
      title="平台公告"
      description="可发布公告：系统更新、活动促销、价格变动。草稿可改，已发布内容不可静默改写，错了请归档后重新发布。"
    >
      <template #actions>
        <el-button type="primary" @click="openCreate">新建公告</el-button>
      </template>
    </PageHeader>

    <section class="summary-strip" aria-label="公告汇总">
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

    <section class="panel filters">
      <el-select v-model="filters.status" clearable placeholder="全部状态" @change="onFilterChange">
        <el-option v-for="item in ANNOUNCEMENT_STATUSES" :key="item.value" :label="item.label" :value="item.value" />
      </el-select>
      <el-button type="primary" :loading="loading" @click="loadAnnouncements(page)">刷新列表</el-button>
    </section>

    <section class="panel">
      <div class="table-scroll">
      <el-table v-loading="loading" :data="rows" stripe>
        <el-table-column prop="title" label="标题" min-width="200" />
        <el-table-column label="类型" width="110">
          <template #default="{ row }">{{ announcementTypeLabel(row.type) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'published' ? 'success' : row.status === 'archived' ? 'info' : 'warning'">{{ announcementStatusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="发布时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.publish_at || row.published_at) }}</template>
        </el-table-column>
        <el-table-column label="生效期" width="320">
          <template #default="{ row }">{{ effectiveRange(row) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.status === 'draft'" size="small" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.status === 'draft'" size="small" type="success" @click="publish(row)">发布</el-button>
            <el-button v-if="row.status === 'published'" size="small" type="info" @click="archive(row)">归档</el-button>
          </template>
        </el-table-column>
      </el-table>
      </div>
      <el-alert v-if="loadError" class="load-error" type="error" show-icon :closable="false" :title="loadError">
        <el-button size="small" :loading="loading" @click="loadAnnouncements(retryPage)">重试</el-button>
      </el-alert>
      <p v-else-if="!loading && hasLoaded && !rows.length" class="empty-hint">暂无公告，先新建一条草稿。</p>
      <div class="pager">
        <el-button size="small" :disabled="loading || page <= 1" @click="loadAnnouncements(page - 1)">上一页</el-button>
        <span>第 {{ page }} 页 · 本页 {{ rows.length }} 条（总数未知）</span>
        <el-button size="small" :disabled="loading || rows.length < PAGE_SIZE" @click="loadAnnouncements(page + 1)">下一页</el-button>
      </div>
    </section>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑草稿公告' : '新建公告'" width="min(560px,calc(100vw - 32px))">
      <el-form :model="form" label-width="110px">
        <el-form-item label="类型">
          <el-select v-model="form.type">
            <el-option v-for="item in ANNOUNCEMENT_TYPES" :key="item.value" :label="item.label" :value="item.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="标题">
          <el-input v-model="form.title" maxlength="200" show-word-limit />
        </el-form-item>
        <el-form-item label="正文">
          <el-input v-model="form.body" type="textarea" :rows="5" maxlength="5000" show-word-limit />
        </el-form-item>
        <el-form-item label="发布时间">
          <el-input v-model="form.publish_at" placeholder="YYYY-MM-DD HH:mm:ss，留空为立即" />
        </el-form-item>
        <el-form-item label="生效开始">
          <el-input v-model="form.effective_from" placeholder="YYYY-MM-DD HH:mm:ss，留空不限" />
        </el-form-item>
        <el-form-item label="生效结束">
          <el-input v-model="form.effective_to" placeholder="YYYY-MM-DD HH:mm:ss，留空不限" />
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
  archiveAdminAnnouncement,
  createAdminAnnouncement,
  fetchAdminAnnouncements,
  publishAdminAnnouncement,
  updateAdminAnnouncement,
} from '../../api/modules'
import {
  ANNOUNCEMENT_STATUSES,
  ANNOUNCEMENT_TYPES,
  announcementStatusLabel,
  announcementTypeLabel,
} from '../../utils/maintenance'

const PAGE_SIZE = 20
const rows = ref([])
const loading = ref(false)
const loadError = ref('')
const hasLoaded = ref(false)
const page = ref(1)
const retryPage = ref(1)
const saving = ref(false)
const dialogVisible = ref(false)
const editingId = ref(null)
const filters = ref({ status: '' })
const form = ref({ type: 'system_update', title: '', body: '', publish_at: '', effective_from: '', effective_to: '' })

// 后端列表无 total：汇总只统计本页，不冒充总数；未成功加载前显示「—」而非 0。
const summaryCards = computed(() => {
  const value = (count) => (hasLoaded.value ? count : '—')
  return [
    { label: '本页公告', value: value(rows.value.length), hint: '当前页 · 总数未知' },
    { label: '草稿', value: value(rows.value.filter((row) => row.status === 'draft').length), hint: '本页统计 · 发布后商家可见' },
    { label: '已发布', value: value(rows.value.filter((row) => row.status === 'published').length), hint: '本页统计 · 商家可查看' },
    { label: '已归档', value: value(rows.value.filter((row) => row.status === 'archived').length), hint: '本页统计 · 商家不再看到' },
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

const effectiveRange = (row) => {
  const from = row.effective_from ? formatDateTime(row.effective_from) : '不限'
  const to = row.effective_to ? formatDateTime(row.effective_to) : '不限'
  if (from === '不限' && to === '不限') return '长期有效'
  return `${from} ~ ${to}`
}

// 无 total 的上一页/下一页式分页：本页满 PAGE_SIZE 才允许下一页。
// 失败保留上一成功页的数据与页码，错误条重试失败的目标页，不显示空态冒充无数据。
const loadAnnouncements = async (targetPage = page.value) => {
  loading.value = true
  try {
    const response = await fetchAdminAnnouncements({ status: filters.value.status || undefined, page: targetPage, page_size: PAGE_SIZE })
    rows.value = response?.data?.rows || []
    page.value = targetPage
    hasLoaded.value = true
    loadError.value = ''
  } catch (err) {
    retryPage.value = targetPage
    loadError.value = err?.response?.data?.message || '加载公告列表失败，当前显示的不是完整结果，请重试。'
  } finally {
    loading.value = false
  }
}

const onFilterChange = () => loadAnnouncements(1)

const openCreate = () => {
  editingId.value = null
  form.value = { type: 'system_update', title: '', body: '', publish_at: '', effective_from: '', effective_to: '' }
  dialogVisible.value = true
}

const openEdit = (row) => {
  editingId.value = row.id
  form.value = {
    type: row.type,
    title: row.title,
    body: row.body,
    publish_at: row.publish_at || '',
    effective_from: row.effective_from || '',
    effective_to: row.effective_to || '',
  }
  dialogVisible.value = true
}

const save = async () => {
  if (!form.value.title.trim() || !form.value.body.trim()) {
    ElMessage.warning('请填写标题与正文')
    return
  }
  saving.value = true
  try {
    if (editingId.value) {
      await updateAdminAnnouncement(editingId.value, form.value)
      ElMessage.success('草稿已更新')
    } else {
      await createAdminAnnouncement(form.value)
      ElMessage.success('草稿已创建，发布后商家可见')
    }
    dialogVisible.value = false
    await loadAnnouncements(page.value)
  } catch (err) {
    ElMessage.error(err?.response?.data?.message || '保存公告失败')
  } finally {
    saving.value = false
  }
}

const publish = async (row) => {
  try {
    await ElMessageBox.confirm(`发布「${row.title}」后商家即可看到，确定发布？`, '发布公告')
    await publishAdminAnnouncement(row.id)
    ElMessage.success('已发布')
    await loadAnnouncements(page.value)
  } catch (err) {
    if (err !== 'cancel') ElMessage.error(err?.response?.data?.message || '发布失败')
  }
}

const archive = async (row) => {
  try {
    await ElMessageBox.confirm(`归档「${row.title}」后商家不再看到，确定归档？`, '归档公告')
    await archiveAdminAnnouncement(row.id)
    ElMessage.success('已归档')
    await loadAnnouncements(page.value)
  } catch (err) {
    if (err !== 'cancel') ElMessage.error(err?.response?.data?.message || '归档失败')
  }
}

onMounted(() => loadAnnouncements(1))
</script>

<style scoped>
.announcements-page{display:grid;gap:16px;color:#172b4d}
.announcements-page .summary-strip{border-radius:12px;box-shadow:none}
.panel{padding:16px;min-width:0;border:1px solid #e2eaf4;border-radius:12px;background:#fff;box-shadow:none}
.filters{display:flex;gap:12px;align-items:center;flex-wrap:wrap}
.filters .el-select{width:180px}
.table-scroll{overflow-x:auto}
.empty-hint{margin:14px 0 0;color:#94a3b8;font-size:13px;text-align:center}
.load-error{margin-top:14px}
.pager{display:flex;align-items:center;justify-content:flex-end;gap:12px;margin-top:14px;color:#64748b;font-size:13px;flex-wrap:wrap}
@media(max-width:650px){.panel{padding:12px}.filters .el-select{flex:1 1 180px;width:auto}.panel :deep(.el-table){font-size:12px}.panel :deep(.el-table .cell){padding-left:5px;padding-right:5px}}
</style>
