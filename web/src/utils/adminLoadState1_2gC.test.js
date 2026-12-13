import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

// 1-2G-A 子集C：系统配置加载成功闸门 + 公告/维护三态与无 total 分页。
const composable = await readFile(new URL('../views/system/system-config/useSystemConfig.js', import.meta.url), 'utf8')
const configView = await readFile(new URL('../views/system/system-config/SystemConfigView.vue', import.meta.url), 'utf8')
const announcements = await readFile(new URL('../views/system/AnnouncementsView.vue', import.meta.url), 'utf8')
const maintenance = await readFile(new URL('../views/system/MaintenancePlansView.vue', import.meta.url), 'utf8')

test('1-2G-C system config: independent load-success states start unloaded', () => {
  for (const name of ['configsLoaded', 'maintenanceNoticeLoaded']) {
    assert.ok(composable.includes(`const ${name} = ref(false)`), name)
  }
  for (const name of ['configsLoadError', 'maintenanceNoticeLoadError', 'configsLoading', 'maintenanceNoticeLoading']) {
    assert.ok(composable.includes(`const ${name} = ref(`), name)
  }
})

test('1-2G-C system config: failed load clears loaded flag and records error, success restores', () => {
  assert.match(composable, /configsLoaded\.value = true\n\s+configsLoadError\.value = ''/)
  assert.match(composable, /configsLoaded\.value = false\n\s+configsLoadError\.value =/)
  assert.match(composable, /maintenanceNoticeLoaded\.value = true\n\s+maintenanceNoticeLoadError\.value = ''/)
  assert.match(composable, /maintenanceNoticeLoaded\.value = false\n\s+maintenanceNoticeLoadError\.value =/)
  // P1-2: load returns whether a complete load was applied
  assert.equal((composable.match(/return applied/g) || []).length, 2)
})

test('1-2G-C system config: save is gated in composable, not only by disabled button', () => {
  assert.match(composable, /const save = async \(\) => \{\n\s+if \(configsSaving\.value\) return\n\s+if \(!configsLoaded\.value\) \{/)
  assert.match(composable, /const saveMaintenanceNotice = async \(\) => \{\n\s+if \(!maintenanceNoticeLoaded\.value\) \{/)
  assert.ok(composable.includes('不能保存，以免默认空值覆盖真实配置'))
  assert.ok(composable.includes('不能保存，以免默认空值覆盖真实公告'))
})

test('1-2G-C system config view: buttons, forms, uploads disabled until loaded; error alert retries', () => {
  assert.ok(configView.includes(':disabled="!configsLoaded || configsSaving" @click="save"'))
  assert.ok(configView.includes(':disabled="!maintenanceNoticeLoaded" @click="saveMaintenanceNotice"'))
  assert.ok(configView.includes(':disabled="!configsLoaded">'))
  assert.ok(configView.includes(':disabled="!maintenanceNoticeLoaded">'))
  assert.equal((configView.match(/:disabled="!configsLoaded">上传收款码/g) || []).length, 2)
  assert.ok(configView.includes('v-if="configsLoadError"'))
  assert.ok(configView.includes('@click="loadConfigs">重新加载</el-button>'))
  assert.ok(configView.includes('v-if="maintenanceNoticeLoadError"'))
  assert.ok(configView.includes('@click="loadMaintenanceNotice">重新加载</el-button>'))
  // 未加载成功前汇总不把默认值当事实
  assert.ok(configView.includes("!isSuperAdmin ? '超管维护'"))
  assert.ok(configView.includes("maintenanceNoticeLoaded ? (maintenanceNoticeForm.published ? '商家可见' : '未发布') : '—'"))
})

for (const [name, page, emptyText] of [
  ['announcements', announcements, '暂无公告，先新建一条草稿。'],
  ['maintenance plans', maintenance, '暂无维护计划。'],
]) {
  test(`1-2G-C ${name}: three states — error alert with retry, empty only after successful load`, () => {
    assert.ok(page.includes('v-if="loadError"'))
    assert.ok(page.includes('@click="load') && page.includes('>重试</el-button>'))
    assert.ok(page.includes(`v-else-if="!loading && hasLoaded && !rows.length"`))
    assert.ok(page.includes(emptyText))
    assert.ok(page.includes('v-loading="loading"'))
    // 失败保留上一成功页：catch 只记错误与重试页，不清 rows/不改 page
    assert.match(page, /catch \(err\) \{\n\s+retryPage\.value = targetPage\n\s+loadError\.value =/)
    assert.doesNotMatch(page, /catch \(err\) \{[^}]*rows\.value = \[\]/)
    // 未成功加载前汇总显示「—」而非 0
    assert.ok(page.includes("const value = (count) => (hasLoaded.value ? count : '—')"))
  })

  test(`1-2G-C ${name}: prev/next paging, next only when page full, total labelled unknown`, () => {
    assert.ok(page.includes('const PAGE_SIZE = 20'))
    assert.ok(page.includes('page_size: PAGE_SIZE'))
    assert.doesNotMatch(page, /page: 1, page_size: 20/)
    assert.ok(page.includes(':disabled="loading || page <= 1"'))
    assert.ok(page.includes(':disabled="loading || rows.length < PAGE_SIZE"'))
    assert.ok(page.includes('第 {{ page }} 页 · 本页 {{ rows.length }} 条（总数未知）'))
    assert.ok(page.includes('>上一页</el-button>') && page.includes('>下一页</el-button>'))
    // 筛选变化回第 1 页；不伪造总数（无 total 字段引用）
    assert.ok(page.includes('const onFilterChange = () => load'))
    assert.ok(page.includes('(1)'))
    assert.doesNotMatch(page, /total_count|rows\.length \*|共 \{\{/)
    assert.ok(page.includes('本页统计'))
  })
}

test('1-2G-C maintenance: status load failure is explicit, never silently hides active plan', () => {
  assert.ok(maintenance.includes('v-if="statusLoadError"'))
  assert.ok(maintenance.includes('@click="loadStatus">重试</el-button>'))
  assert.doesNotMatch(maintenance, /catch \(err\) \{\n\s+activePlan\.value = null/)
})
