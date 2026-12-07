<template>
  <div class="system-health">
    <PageHeader description="只读汇总数据质量与进程运行状态。异常只报告不自动修复；不可用状态如实展示，不展示连接串、密钥或完整手机号。">
      <template #actions>
        <el-button type="primary" :loading="loading" @click="loadAll">刷新</el-button>
      </template>
    </PageHeader>

    <section class="health-strip" aria-label="系统健康汇总">
      <div class="strip-main">
        <span>数据异常总数</span>
        <strong>{{ dataQuality ? summary.totalAnomalies : '—' }}</strong>
        <small>{{ dataQuality ? `${summary.checksWithAnomalies} / ${summary.totalChecks} 项有异常` : '数据质量未加载' }}</small>
      </div>
      <div class="strip-metrics">
        <div><span>数据库</span><strong>{{ healthStatusLabel(runtime?.database?.status) }}</strong><small>Ping {{ formatHealthMs(runtime?.database?.ping_ms) }}</small></div>
        <div><span>请求错误率</span><strong>{{ formatHealthPercent(runtime?.requests?.error_rate) }}</strong><small>5xx {{ runtime?.requests?.status_5xx ?? '—' }} / 总请求 {{ runtime?.requests?.total_requests ?? '—' }}</small></div>
        <div><span>慢请求</span><strong>{{ runtime?.requests?.slow_requests ?? '—' }}</strong><small>阈值 {{ runtime?.requests?.slow_threshold_ms ?? '—' }} ms</small></div>
        <div><span>健康检查</span><strong>{{ healthStatusLabel(runtime?.healthcheck?.state) }}</strong><small>{{ runtime?.healthcheck?.alert_active ? '本机告警文件存在' : '无本机告警文件' }}</small></div>
      </div>
    </section>

    <section class="panel" aria-labelledby="runtime-title">
      <header class="panel-head">
        <div><span class="eyebrow">可观测性</span><h2 id="runtime-title">运行状态</h2><p>进程内指标，重启后清零；备份与演练只汇总本机状态文件白名单字段。</p></div>
        <small v-if="runtime">生成于 {{ formatHealthTime(runtime.generated_at) }}</small>
      </header>
      <el-skeleton v-if="runtimeLoading && !runtime" :rows="4" animated />
      <el-alert v-else-if="runtimeError" type="error" show-icon :closable="false" title="运行状态加载失败" :description="runtimeError">
        <template #default><el-button size="small" type="primary" plain @click="loadRuntime">重试</el-button></template>
      </el-alert>
      <template v-else-if="runtime">
        <div class="runtime-grid">
          <article>
            <header><strong>请求</strong><el-tag size="small" type="info">自进程启动</el-tag></header>
            <dl>
              <div><dt>启动时间</dt><dd>{{ formatHealthTime(runtime.requests.process_started_at) }}</dd></div>
              <div><dt>2xx / 3xx / 4xx / 5xx</dt><dd>{{ runtime.requests.status_2xx }} / {{ runtime.requests.status_3xx }} / {{ runtime.requests.status_4xx }} / {{ runtime.requests.status_5xx }}</dd></div>
              <div><dt>平均 / 最大响应</dt><dd>{{ formatHealthMs(runtime.requests.average_ms) }} / {{ formatHealthMs(runtime.requests.max_ms) }}</dd></div>
              <div><dt>最近 5xx</dt><dd>{{ formatHealthTime(runtime.requests.last_server_error_at) }}</dd></div>
            </dl>
          </article>
          <article>
            <header><strong>数据库连接池</strong><el-tag size="small" :type="healthStatusType(runtime.database.status)">{{ healthStatusLabel(runtime.database.status) }}</el-tag></header>
            <dl>
              <div><dt>打开 / 使用中 / 空闲</dt><dd>{{ runtime.database.open_connections ?? '—' }} / {{ runtime.database.in_use ?? '—' }} / {{ runtime.database.idle ?? '—' }}</dd></div>
              <div><dt>等待次数</dt><dd>{{ runtime.database.wait_count ?? '—' }}</dd></div>
              <div><dt>等待总时长</dt><dd>{{ formatHealthMs(runtime.database.wait_duration_ms) }}</dd></div>
            </dl>
          </article>
          <article>
            <header><strong>备份清单</strong><el-tag size="small" :type="runtime.backup.stale ? 'warning' : healthStatusType(runtime.backup.status)">{{ runtime.backup.stale ? '已超 36 小时' : healthStatusLabel(runtime.backup.status) }}</el-tag></header>
            <dl>
              <div><dt>生成时间</dt><dd>{{ formatHealthTime(runtime.backup.manifest_created_at) }}</dd></div>
              <div><dt>距今</dt><dd>{{ formatHealthAge(runtime.backup.age_hours) }}</dd></div>
              <div><dt>数据库 / 上传密文</dt><dd>{{ formatHealthBytes(runtime.backup.database_backup_bytes) }} / {{ formatHealthBytes(runtime.backup.uploads_backup_bytes) }}</dd></div>
            </dl>
            <p>{{ runtime.backup.note }}</p>
          </article>
          <article>
            <header><strong>恢复演练与健康检查</strong><el-tag size="small" :type="healthStatusType(runtime.restore_drill.status)">{{ healthStatusLabel(runtime.restore_drill.status) }}</el-tag></header>
            <dl>
              <div><dt>演练时间</dt><dd>{{ formatHealthTime(runtime.restore_drill.recorded_at) }}</dd></div>
              <div><dt>演练耗时</dt><dd>{{ runtime.restore_drill.duration_seconds ? `${runtime.restore_drill.duration_seconds} 秒` : '—' }}</dd></div>
              <div><dt>健康状态</dt><dd>{{ healthStatusLabel(runtime.healthcheck.state) }}</dd></div>
            </dl>
            <p>{{ runtime.restore_drill.note }}</p>
          </article>
        </div>
        <div v-if="runtime.requests.top_routes?.length" class="routes">
          <h3>请求量靠前的路由模板</h3>
          <div class="route-rows">
            <div v-for="route in runtime.requests.top_routes.slice(0, 8)" :key="route.route" class="route-row">
              <code>{{ route.route }}</code><span>{{ route.requests }} 次</span><span>5xx {{ route.server_errors }}</span><span>慢 {{ route.slow_requests }}</span>
            </div>
          </div>
        </div>
        <p v-if="runtime.requests.note" class="note">{{ runtime.requests.note }}</p>
      </template>
    </section>

    <section class="panel" aria-labelledby="quality-title">
      <header class="panel-head">
        <div><span class="eyebrow">数据质量</span><h2 id="quality-title">21 项只读检查</h2><p>{{ dataQuality?.note || '异常只报告不自动改数据，样本仅显示记录编号。' }}</p></div>
        <div class="quality-tools">
          <el-radio-group v-model="qualityFilter" size="small">
            <el-radio-button value="anomalies">只看异常</el-radio-button>
            <el-radio-button value="all">全部 21 项</el-radio-button>
          </el-radio-group>
          <small v-if="dataQuality">生成于 {{ formatHealthTime(dataQuality.generated_at) }}</small>
        </div>
      </header>
      <el-skeleton v-if="qualityLoading && !dataQuality" :rows="5" animated />
      <el-alert v-else-if="qualityError" type="error" show-icon :closable="false" title="数据质量加载失败" :description="qualityError">
        <template #default><el-button size="small" type="primary" plain @click="loadDataQuality">重试</el-button></template>
      </el-alert>
      <el-empty v-else-if="dataQuality && qualityFilter === 'anomalies' && !summary.anomalousChecks.length" :image-size="72" description="21 项检查当前均无异常。" />
      <div v-else-if="dataQuality" class="quality-table-wrap table-scroll">
        <el-table :data="visibleChecks" style="width: 100%">
          <el-table-column label="检查项" min-width="260">
            <template #default="{ row }"><strong>{{ row.title }}</strong><p class="check-desc">{{ row.description }}</p></template>
          </el-table-column>
          <el-table-column label="级别" width="76">
            <template #default="{ row }"><el-tag size="small" :type="severityType(row.severity)">{{ severityLabel(row.severity) }}</el-tag></template>
          </el-table-column>
          <el-table-column label="异常数" width="96">
            <template #default="{ row }"><strong :class="{ danger: row.count > 0 }">{{ row.count }}</strong></template>
          </el-table-column>
          <el-table-column label="样本编号（最多 20 个）" min-width="220">
            <template #default="{ row }">{{ row.sample_ids?.length ? row.sample_ids.join('、') : '—' }}</template>
          </el-table-column>
        </el-table>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { fetchAdminDataQuality, fetchAdminRuntimeStatus } from '../../api/modules'
import {
  formatHealthAge, formatHealthBytes, formatHealthMs, formatHealthPercent, formatHealthTime,
  healthStatusLabel, healthStatusType, severityLabel, severityType, summarizeDataQuality
} from '../../utils/adminSystemHealth'

const runtime = ref(null)
const dataQuality = ref(null)
const runtimeLoading = ref(false)
const qualityLoading = ref(false)
const runtimeError = ref('')
const qualityError = ref('')
const qualityFilter = ref('anomalies')
const loading = computed(() => runtimeLoading.value || qualityLoading.value)
const summary = computed(() => summarizeDataQuality(dataQuality.value))
const visibleChecks = computed(() => qualityFilter.value === 'all' ? (dataQuality.value?.checks || []) : summary.value.anomalousChecks)

const loadRuntime = async () => {
  runtimeLoading.value = true
  runtimeError.value = ''
  try {
    const res = await fetchAdminRuntimeStatus()
    runtime.value = res.data || null
  } catch (err) {
    runtimeError.value = err?.response?.data?.message || '请稍后重试。'
  } finally { runtimeLoading.value = false }
}
const loadDataQuality = async () => {
  qualityLoading.value = true
  qualityError.value = ''
  try {
    const res = await fetchAdminDataQuality()
    dataQuality.value = res.data || null
  } catch (err) {
    qualityError.value = err?.response?.data?.message || '请稍后重试。'
  } finally { qualityLoading.value = false }
}
const loadAll = () => Promise.all([loadRuntime(), loadDataQuality()])
onMounted(loadAll)
</script>

<style scoped>
.system-health{display:grid;grid-template-columns:minmax(0,1fr);gap:16px}
.system-health>*{min-width:0}
.health-strip{display:grid;grid-template-columns:minmax(200px,.75fr) 2.6fr;background:#fff;border:1px solid var(--border,#e2e8f0);border-radius:12px;overflow:hidden}
.strip-main{padding:18px 22px;border-right:1px solid var(--border,#e2e8f0)}
.strip-main span,.strip-metrics span{display:block;color:var(--muted,#64748b);font-size:13px}
.strip-main strong{display:block;margin:7px 0 5px;font-size:30px;line-height:1.1;color:#0f172a}
.strip-main small,.strip-metrics small{display:block;color:var(--muted,#64748b);font-size:12px;line-height:1.5}
.strip-metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr))}
.strip-metrics>div{padding:18px 20px}
.strip-metrics>div+div{border-left:1px solid #eef2f7}
.strip-metrics strong{display:block;margin:7px 0 5px;font-size:20px;line-height:1.15;color:#0f172a;white-space:nowrap}
.panel{padding:18px;background:#fff;border:1px solid #dce8f5;border-radius:12px}
.panel-head{display:flex;justify-content:space-between;gap:16px;align-items:flex-start;margin-bottom:14px}
.panel-head h2{margin:4px 0 6px;color:#0f172a;font-size:17px}
.panel-head p,.note{margin:0;color:#64748b;font-size:13px;line-height:1.6}
.panel-head small{flex:none;color:#94a3b8;font-size:12px}
.eyebrow{color:#2563eb;font-size:12px;font-weight:600}
.runtime-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
.runtime-grid article{padding:16px;border:1px solid #e2e8f0;border-radius:12px;background:#f8fafc;min-width:0}
.runtime-grid header{display:flex;justify-content:space-between;gap:10px;align-items:center;margin-bottom:10px}
.runtime-grid dl{display:grid;gap:8px;margin:0}
.runtime-grid dl div{display:flex;justify-content:space-between;gap:16px;font-size:13px}
.runtime-grid dt{color:#64748b}.runtime-grid dd{margin:0;color:#0f172a;font-weight:600;text-align:right;font-variant-numeric:tabular-nums}
.runtime-grid p{margin:10px 0 0;color:#64748b;font-size:12px;line-height:1.6}
.routes{margin-top:16px}.routes h3{margin:0 0 8px;font-size:15px}
.route-rows{overflow-x:auto}
.route-row{display:grid;grid-template-columns:minmax(280px,1fr) repeat(3,minmax(76px,auto));gap:14px;min-width:620px;padding:9px 4px;border-top:1px solid #eef2f7;color:#334155;font-size:13px}
.route-row code{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.note{margin-top:12px;font-size:12px}
.quality-tools{display:grid;gap:8px;justify-items:end}
.table-scroll{max-width:100%;overflow-x:auto}.table-scroll .el-table{min-width:720px}
.check-desc{margin:4px 0 0;color:#64748b;font-size:12px;line-height:1.55}
.danger{color:#dc2626}
@media(max-width:1180px){.health-strip{grid-template-columns:1fr}.strip-main{border-right:0;border-bottom:1px solid var(--border,#e2e8f0)}.strip-metrics{grid-template-columns:repeat(2,minmax(0,1fr))}.strip-metrics>div:nth-child(odd){border-left:0}.strip-metrics>div:nth-child(n+3){border-top:1px solid #eef2f7}}
@media(max-width:900px){.runtime-grid{grid-template-columns:1fr}.panel-head{flex-direction:column}.quality-tools{justify-items:start}}
@media(max-width:640px){.strip-metrics{grid-template-columns:1fr}.strip-metrics>div+div{border-left:0;border-top:1px solid #eef2f7}.panel{padding:14px}}
</style>
