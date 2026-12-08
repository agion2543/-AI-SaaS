<template>
  <div class="ops-report">
    <PageHeader title="平台矩阵与内容排期" description="平台端手工录入各店外部平台数据与内容计划，为付费经营分析与代运营铺垫。仅超管可见，商家端无入口。">
      <template #actions>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <p v-if="data" class="ops-note">{{ data.note }}</p>

    <section v-if="data?.warnings?.length" class="ops-section">
      <div class="ops-section__head"><h3>关键预警</h3><small>{{ data.warnings.length }} 项 · 先处理 P0</small></div>
      <div v-for="(w, i) in data.warnings" :key="i" class="ops-warn">
        <el-tag size="small" :type="w.level === 'P0' ? 'danger' : w.level === 'P1' ? 'warning' : 'info'">{{ w.level }}</el-tag>
        <strong>{{ w.store_name }}</strong> {{ w.title }}<small>（{{ w.detail }}）</small>
      </div>
    </section>

    <section class="ops-section">
      <div class="ops-section__head"><h3>平台矩阵（手工录入）</h3><small>本月 {{ data?.entries?.length || 0 }} 条 · 未经平台验证</small></div>
      <el-form :inline="true" :model="entryForm" class="ops-form">
        <el-form-item label="门店"><el-select v-model="entryForm.store_id" placeholder="选择门店" style="width:200px"><el-option v-for="s in data?.stores || []" :key="s.store_id" :label="`${s.store_name}（${s.merchant_name}）`" :value="s.store_id" /></el-select></el-form-item>
        <el-form-item label="平台"><el-select v-model="entryForm.platform" style="width:120px"><el-option v-for="(label, key) in data?.platforms || {}" :key="key" :label="label" :value="key" /></el-select></el-form-item>
        <el-form-item label="账号"><el-input v-model="entryForm.account_name" placeholder="账号名" /></el-form-item>
        <el-form-item label="粉丝"><el-input-number v-model="entryForm.followers" :min="0" /></el-form-item>
        <el-form-item label="曝光"><el-input-number v-model="entryForm.exposure" :min="0" /></el-form-item>
        <el-form-item label="互动"><el-input-number v-model="entryForm.interactions" :min="0" /></el-form-item>
        <el-form-item label="团购订单"><el-input-number v-model="entryForm.groupbuy_orders" :min="0" /></el-form-item>
        <el-form-item label="团购金额(元)"><el-input-number v-model="entryForm.groupbuy_amount_yuan" :min="0" :precision="2" /></el-form-item>
        <el-form-item label="数据日期"><el-date-picker v-model="entryForm.data_date" type="date" value-format="YYYY-MM-DD" /></el-form-item>
        <el-form-item label="来源"><el-input v-model="entryForm.source_note" placeholder="如：商家后台截图/口头报数" /></el-form-item>
        <el-form-item class="ops-form__submit"><el-button type="primary" :loading="saving" @click="saveEntry">录入/更新</el-button></el-form-item>
      </el-form>
      <el-table v-loading="loading" :data="data?.entries || []" empty-text="本月暂无手工录入">
        <el-table-column label="门店" min-width="140"><template #default="{ row }">{{ storeName(row.store_id) }}</template></el-table-column>
        <el-table-column label="平台/账号" min-width="150"><template #default="{ row }">{{ platformLabel(row.platform) }}<br /><small>{{ row.account_name || '未填账号' }}</small></template></el-table-column>
        <el-table-column label="粉丝/曝光/互动" min-width="160"><template #default="{ row }">{{ row.followers }} / {{ row.exposure }} / {{ row.interactions }}</template></el-table-column>
        <el-table-column label="团购订单/金额" min-width="150"><template #default="{ row }">{{ row.groupbuy_orders }} 单 / {{ formatCents(row.groupbuy_amount_cents) }}</template></el-table-column>
        <el-table-column label="数据日期/来源" min-width="190"><template #default="{ row }">{{ dateText(row.data_date) }}<br /><small>{{ row.source }}<span v-if="row.source_note"> · {{ row.source_note }}</span></small></template></el-table-column>
        <el-table-column label="操作" width="80"><template #default="{ row }"><el-button link type="danger" @click="removeEntry(row)">删除</el-button></template></el-table-column>
      </el-table>
    </section>

    <section class="ops-section">
      <div class="ops-section__head"><h3>内容月度排期与待办</h3><small>本月 {{ data?.schedules?.length || 0 }} 条</small></div>
      <el-form :inline="true" :model="scheduleForm" class="ops-form">
        <el-form-item label="门店"><el-select v-model="scheduleForm.store_id" placeholder="选择门店" style="width:200px"><el-option v-for="s in data?.stores || []" :key="s.store_id" :label="`${s.store_name}（${s.merchant_name}）`" :value="s.store_id" /></el-select></el-form-item>
        <el-form-item label="标题"><el-input v-model="scheduleForm.title" placeholder="如：招牌菜短视频" /></el-form-item>
        <el-form-item label="平台"><el-select v-model="scheduleForm.platform" style="width:120px"><el-option v-for="(label, key) in data?.platforms || {}" :key="key" :label="label" :value="key" /></el-select></el-form-item>
        <el-form-item label="类型"><el-input v-model="scheduleForm.content_type" placeholder="短视频/图文/直播" /></el-form-item>
        <el-form-item label="计划日期"><el-date-picker v-model="scheduleForm.planned_date" type="date" value-format="YYYY-MM-DD" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="scheduleForm.note" /></el-form-item>
        <el-form-item class="ops-form__submit"><el-button type="primary" :loading="saving" @click="saveSchedule">新增排期</el-button></el-form-item>
      </el-form>
      <el-table v-loading="loading" :data="data?.schedules || []" empty-text="本月暂无内容排期">
        <el-table-column label="计划日期" width="120"><template #default="{ row }">{{ dateText(row.planned_date) }}</template></el-table-column>
        <el-table-column label="门店" min-width="140"><template #default="{ row }">{{ storeName(row.store_id) }}</template></el-table-column>
        <el-table-column label="内容" min-width="220"><template #default="{ row }"><strong>{{ row.title }}</strong><br /><small>{{ platformLabel(row.platform) }}<span v-if="row.content_type"> · {{ row.content_type }}</span><span v-if="row.note"> · {{ row.note }}</span></small></template></el-table-column>
        <el-table-column label="状态" width="150">
          <template #default="{ row }">
            <el-select :model-value="row.status" size="small" @change="(v) => changeStatus(row, v)">
              <el-option label="待办" value="todo" /><el-option label="进行中" value="doing" /><el-option label="已完成" value="done" /><el-option label="已取消" value="cancelled" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="80"><template #default="{ row }"><el-button link type="danger" @click="removeSchedule(row)">删除</el-button></template></el-table-column>
      </el-table>
    </section>
  </div>
</template>
<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import { fetchAdminPlatformMatrix, saveAdminPlatformMatrixEntry, deleteAdminPlatformMatrixEntry, createAdminContentSchedule, updateAdminContentScheduleStatus, deleteAdminContentSchedule } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const loading = ref(false); const saving = ref(false); const data = ref(null); const month = ref('')
const today = new Date().toISOString().slice(0, 10)
const entryForm = reactive({ store_id: null, platform: 'douyin', account_name: '', followers: 0, exposure: 0, interactions: 0, groupbuy_orders: 0, groupbuy_amount_yuan: 0, data_date: today, source_note: '' })
const scheduleForm = reactive({ store_id: null, title: '', platform: 'douyin', content_type: '', planned_date: today, note: '' })
const storeName = (id) => data.value?.stores?.find((s) => s.store_id === id)?.store_name || `#${id}`
const platformLabel = (key) => data.value?.platforms?.[key] || key
const dateText = (v) => (v || '').slice(0, 10)
const load = async () => { loading.value = true; try { const res = await fetchAdminPlatformMatrix(month.value ? { month: month.value } : {}); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '平台矩阵加载失败') } finally { loading.value = false } }
const saveEntry = async () => {
  if (!entryForm.store_id) return ElMessage.warning('先选择门店')
  saving.value = true
  try {
    await saveAdminPlatformMatrixEntry({ ...entryForm, groupbuy_amount_cents: Math.round((entryForm.groupbuy_amount_yuan || 0) * 100) })
    ElMessage.success('已录入（手工数据）'); await load()
  } catch (e) { ElMessage.error(e?.response?.data?.message || '录入失败') } finally { saving.value = false }
}
const saveSchedule = async () => {
  if (!scheduleForm.store_id || !scheduleForm.title.trim()) return ElMessage.warning('先选择门店并填写标题')
  saving.value = true
  try { await createAdminContentSchedule(scheduleForm); ElMessage.success('排期已新增'); scheduleForm.title = ''; await load() } catch (e) { ElMessage.error(e?.response?.data?.message || '新增排期失败') } finally { saving.value = false }
}
const changeStatus = async (row, status) => { try { await updateAdminContentScheduleStatus(row.id, { status }); await load() } catch (e) { ElMessage.error(e?.response?.data?.message || '状态更新失败') } }
const removeEntry = async (row) => { await ElMessageBox.confirm('删除这条手工录入？', '确认'); await deleteAdminPlatformMatrixEntry(row.id); await load() }
const removeSchedule = async (row) => { await ElMessageBox.confirm('删除这条排期？', '确认'); await deleteAdminContentSchedule(row.id); await load() }
onMounted(load)
</script>
<style scoped>
.ops-report small{color:var(--muted)}
</style>
