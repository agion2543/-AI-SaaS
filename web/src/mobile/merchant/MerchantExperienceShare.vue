<template>
  <div class="experience-page">
    <van-nav-bar title="种草卡" left-arrow @click-left="router.back()" />
    <header class="hero"><small>获客工具</small><h1>消费体验分享</h1><p>让顾客自愿整理真实体验，按门店配置分享入口。</p></header>
    <section class="panel">
      <h2>门店配置</h2>
      <p v-if="loading" role="status">正在读取配置…</p>
      <p v-else-if="loadError" role="alert">配置读取失败。<button @click="loadConfig()">重试</button></p>
      <template v-else-if="stores.length">
        <label class="field">选择门店
          <select v-model.number="storeId" :disabled="saving" @change="loadConfig(storeId)">
            <option v-for="store in stores" :key="store.id" :value="store.id">{{ store.name }}</option>
          </select>
        </label>
        <label class="toggle"><input v-model="enabled" type="checkbox" /> 开启本店种草卡</label>
        <p class="hint">勾选要展示的平台并填写对应门店页面地址。</p>
        <div v-for="platform in platforms" :key="platform.key" class="platform">
          <label class="toggle"><input v-model="platform.selected" type="checkbox" /> {{ platform.label }}</label>
          <template v-if="platform.selected">
            <label class="field">入口类型
              <select v-model="platform.linkType">
                <option value="profile">商家公开主页</option>
                <option value="store">门店公开页面</option>
                <option value="group_buy">公开团购页面</option>
              </select>
            </label>
            <input v-model.trim="platform.url" type="text" inputmode="url" placeholder="粘贴平台分享链接（可带分享文字）" :aria-label="platform.label + '入口地址'" />
            <a v-if="previewUrl(platform)" class="link-button" :href="previewUrl(platform)" target="_blank" rel="noopener noreferrer">预览链接</a>
          </template>
        </div>
        <p class="hint">分享由顾客自主决定，不与好评、关注或发布绑定。平台跳转仍需实机验证。</p>
        <van-button type="primary" block :loading="saving" @click="save">保存配置</van-button>
        <p v-if="saveMessage" role="status" class="hint">{{ saveMessage }}</p>
      </template>
      <p v-else class="hint">暂无门店，请先完成门店开通。</p>
    </section>
    <ExperienceOrderConnection v-if="storeId && !loading && !loadError" :key="storeId" :store-id="Number(storeId)" />
    <section v-if="savedEnabled && deskUrl" class="panel">
      <h2>独立桌牌入口</h2>
      <p class="hint">可将二维码打印到桌牌。支持读取网址的 NFC 标签也可写入同一链接。</p>
      <img v-if="qrImage" :src="qrImage" class="desk-qr" alt="本店种草卡二维码" />
      <input :value="deskUrl" readonly aria-label="桌牌链接" @focus="$event.target.select()" />
      <a v-if="qrImage" class="link-button" :href="qrImage" :download="'experience-' + storeId + '.png'">下载二维码</a>
      <a class="link-button" :href="deskUrl" target="_blank" rel="noopener noreferrer">预览顾客入口</a>
    </section>
    <section v-if="storeId && !loadError" class="panel">
      <h2>分享过程统计</h2>
      <div class="dates">
        <label class="field">开始日期<input v-model="startDate" type="date" /></label>
        <label class="field">结束日期<input v-model="endDate" type="date" /></label>
      </div>
      <button :disabled="statsLoading" @click="loadStats">{{ statsLoading ? '查询中…' : '查询统计' }}</button>
      <p v-if="statsError" role="alert" class="hint">统计读取失败，请重试。</p>
      <template v-else-if="statsLoaded">
        <div class="metrics">
          <div v-for="metric in metrics" :key="metric.key"><strong>{{ count(metric.key) }}</strong><small>{{ metric.label }}</small></div>
        </div>
        <div v-if="previousRows !== null" class="comparison">
          <strong>与前一等长周期比较</strong>
          <p class="hint">{{ previousRange.start }} 至 {{ previousRange.end }}</p>
          <p v-for="metric in metrics" :key="metric.key" class="hint">
            {{ metric.label }} · {{ experienceCountChange(count(metric.key), experienceEventCount(previousRows, metric.key)) }}
          </p>
        </div>
        <p v-else class="hint">前一周期数据暂不可用，暂不比较。</p>
        <p v-if="!rows.length" class="hint">所选范围暂无已记录事件。顾客入口接入后才会产生记录。</p>
        <p v-for="row in platformRows" :key="row.platform" class="hint">{{ platformLabel(row.platform) }} · 点击 {{ row.count }} 次</p>
      </template>
      <p class="hint">仅统计已记录的操作次数。平台点击不代表发布、成交或新增收入。</p>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import QRCode from 'qrcode'
import ExperienceOrderConnection from '@/components/ExperienceOrderConnection.vue'
import { previousExperiencePeriod, experienceEventCount, experienceCountChange } from '@/utils/experienceShareReview'
import { fetchExperienceShareConfig, saveExperienceShareConfig, fetchExperienceShareStats } from '@/api/modules'
import { extractPlatformUrl } from '@/utils/experiencePlatformUrl'
const router = useRouter()
const stores = ref([])
const storeId = ref(0)
const enabled = ref(false)
const savedEnabled = ref(false)
const qrImage = ref('')
const deskUrl = computed(() => savedEnabled.value && storeId.value ? window.location.origin + '/m/experience/' + storeId.value : '')
watch(deskUrl, async (url) => {
  qrImage.value = ''
  if (!url) return
  try {
    const image = await QRCode.toDataURL(url, { width: 320, margin: 2 })
    if (deskUrl.value === url) qrImage.value = image
  } catch { /* The link remains available if QR generation fails. */ }
})
const definitions = [
  { key: 'douyin', label: '抖音' }, { key: 'meituan', label: '美团' },
  { key: 'dianping', label: '大众点评' }, { key: 'red', label: '小红书' },
]
const emptyPlatforms = () => definitions.map(p => ({ ...p, selected: false, url: '', linkType: 'store' }))
const previewUrl = platform => extractPlatformUrl(platform.url)
const platforms = ref(emptyPlatforms())
const loading = ref(true)
const loadError = ref(false)
const saving = ref(false)
const saveMessage = ref('')
const rows = ref([])
const previousRows = ref(null)
const previousRange = ref(null)
const statsLoading = ref(false)
const statsLoaded = ref(false)
const statsError = ref(false)
let requestVersion = 0
let statsVersion = 0
function localDate(date) {
  return [date.getFullYear(), String(date.getMonth() + 1).padStart(2, '0'), String(date.getDate()).padStart(2, '0')].join('-')
}
const today = new Date()
const first = new Date(today)
first.setDate(first.getDate() - 29)
const startDate = ref(localDate(first))
const endDate = ref(localDate(today))
const metrics = [
  { key: 'draft_prepared', label: '草稿整理' },
  { key: 'platform_clicked', label: '平台点击' },
  { key: 'flow_finished', label: '流程结束' },
]
const count = key => experienceEventCount(rows.value, key)
const platformRows = computed(() => rows.value.filter(r => r.event_type === 'platform_clicked' && r.platform))
const platformLabel = key => definitions.find(p => p.key === key)?.label || key
function applyConfig(config) {
  enabled.value = Boolean(config?.enabled)
  savedEnabled.value = enabled.value
  platforms.value = emptyPlatforms().map(p => {
    const saved = (config?.platforms || []).find(item => item.key === p.key)
    return { ...p, selected: Boolean(saved), url: saved?.url || '', linkType: saved?.link_type || 'store' }
  })
}
async function loadConfig(id) {
  const version = ++requestVersion
  ++statsVersion
  loading.value = true
  savedEnabled.value = false
  loadError.value = false
  saveMessage.value = ''
  statsLoaded.value = false
  statsLoading.value = false
  try {
    const res = await fetchExperienceShareConfig(id)
    if (version !== requestVersion) return
    stores.value = Array.isArray(res?.data?.stores) ? res.data.stores : []
    storeId.value = res?.data?.config?.store_id || 0
    applyConfig(res?.data?.config)
    if (storeId.value) await loadStats()
  } catch {
    if (version === requestVersion) loadError.value = true
  } finally {
    if (version === requestVersion) loading.value = false
  }
}
async function save() {
  if (!storeId.value || saving.value) return
  // Merchants paste share text; keep only the pure URL inside it.
  for (const platform of platforms.value) {
    if (platform.selected && platform.url) platform.url = extractPlatformUrl(platform.url) || platform.url
  }
  const invalid = platforms.value.find(p => p.selected && !extractPlatformUrl(p.url))
  if (invalid) {
    saveMessage.value = `「${invalid.label}」链接里没找到网址，请粘贴平台分享的链接后重试。`
    return
  }
  const selected = platforms.value.filter(p => p.selected).map(p => ({ key: p.key, url: extractPlatformUrl(p.url), link_type: p.linkType }))
  if (enabled.value && !selected.length) {
    saveMessage.value = '开启时至少配置一个平台。'
    return
  }
  saving.value = true
  saveMessage.value = ''
  try {
    const res = await saveExperienceShareConfig({ store_id: storeId.value, enabled: enabled.value, platforms: selected })
    applyConfig(res?.data?.config)
    saveMessage.value = '配置已保存。'
  } catch {
    saveMessage.value = '保存失败，请检查配置后重试。'
  } finally { saving.value = false }
}
async function loadStats() {
  const version = ++statsVersion
  statsError.value = false
  statsLoading.value = true
  statsLoaded.value = false
  previousRows.value = null
  previousRange.value = null
  if (!storeId.value || !startDate.value || !endDate.value || startDate.value > endDate.value) {
    statsError.value = true
    statsLoading.value = false
    return
  }
  const range = previousExperiencePeriod(startDate.value, endDate.value)
  if (!range) {
    statsError.value = true
    statsLoading.value = false
    return
  }
  const store = storeId.value
  try {
    const [current, previous] = await Promise.allSettled([
      fetchExperienceShareStats({ store_id: store, start_date: startDate.value, end_date: endDate.value }),
      fetchExperienceShareStats({ store_id: store, start_date: range.start, end_date: range.end }),
    ])
    if (version !== statsVersion) return
    if (current.status !== 'fulfilled' || !Array.isArray(current.value?.data?.rows)) throw new Error('统计读取失败')
    rows.value = current.value.data.rows
    if (previous.status === 'fulfilled' && Array.isArray(previous.value?.data?.rows)) {
      previousRows.value = previous.value.data.rows
      previousRange.value = range
    }
    statsLoaded.value = true
  } catch {
    if (version === statsVersion) statsError.value = true
  } finally { if (version === statsVersion) statsLoading.value = false }
}
watch([startDate, endDate], () => {
  ++statsVersion
  statsLoaded.value = false
  statsLoading.value = false
  statsError.value = false
})
onMounted(() => loadConfig())
</script>

<style scoped>
.experience-page{min-height:100vh;background:#f3f6fc;padding-bottom:80px;color:#172b4d}
.hero{padding:18px;background:linear-gradient(135deg,#102b66,#2463d5);color:white;border-radius:0 0 18px 18px}
h1,h2,p{margin:0}h1{font-size:24px;margin:4px 0}h2{font-size:18px}.hero p,.hint{font-size:13px;line-height:1.6}.hero small{color:#c9ddff}
.panel{margin:12px;padding:15px;border:1px solid #dce5f2;border-radius:16px;background:white;display:grid;gap:12px}
.field{display:grid;gap:5px;font-size:13px;color:#475569}.toggle{display:flex;align-items:center;gap:8px;font-size:15px}
select,input[type=url],input[type=date]{width:100%;box-sizing:border-box;border:1px solid #cbd5e1;border-radius:9px;padding:9px;background:white;color:#172b4d;font:inherit}
.platform{display:grid;gap:8px;padding:10px;border:1px solid #e2e8f0;border-radius:10px}.hint{color:#64748b}
.desk-qr{width:180px;max-width:100%;justify-self:center}
.dates,.metrics{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.metrics{grid-template-columns:repeat(3,minmax(0,1fr))}
.metrics div{background:#eef4ff;padding:10px;border-radius:10px}.metrics strong,.metrics small{display:block}.metrics strong{font-size:20px;color:#245ee5}.metrics small{color:#64748b}
.comparison{display:grid;gap:4px;background:#f5f8ff;border-radius:10px;padding:10px}
button:not(.van-button){justify-self:start;color:#2456a8;background:#eff6ff;border:1px solid #cbdaf1;border-radius:8px;padding:8px 12px}
.link-button{justify-self:start;display:inline-flex;align-items:center;min-height:44px;color:#2456a8;background:#eff6ff;border:1px solid #cbdaf1;border-radius:8px;padding:8px 14px;font-size:14px;text-decoration:none}
</style>
