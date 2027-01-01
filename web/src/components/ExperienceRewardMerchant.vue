<template>
  <section class="panel reward-merchant">
    <h2>奖励兑换</h2>
    <p class="hint">奖励由门店自主提供（菜品、饮料、小礼品或服务）。顾客提交申请，门店线下交付后手动确认，不代表系统自动核销。每店最多一个启用中的奖励；关闭奖励后，已提交申请仍可按申请时内容兑现。</p>
    <SqState v-if="loading" type="loading" text="正在读取奖励…" />
    <SqState v-else-if="loadError" type="error" text="奖励读取失败，请重试。" @retry="load" />
    <template v-else>
      <template v-if="isOwner">
        <article v-for="r in rewards" :key="r.id" class="item">
          <div class="head"><strong>{{ r.name }}</strong><span class="pill" :class="{ on: r.enabled }">{{ r.enabled ? '启用中' : '未启用' }}</span></div>
          <p v-if="r.description">{{ r.description }}</p>
          <p v-if="r.conditions" class="hint">规则：{{ r.conditions }}</p>
          <p class="hint">申请有效 {{ r.claim_valid_days }} 天<template v-if="r.valid_to"> · 活动至 {{ formatRewardTime(r.valid_to) }}</template></p>
          <div class="row">
            <button class="mini" :disabled="busy" @click="edit(r)">编辑</button>
            <button v-if="!r.enabled" class="mini" :disabled="busy" @click="enable(r)">{{ activeReward ? '切换为此奖励' : '启用' }}</button>
            <button v-else class="mini" :disabled="busy" @click="disable(r)">关闭</button>
          </div>
        </article>
        <SqState v-if="!rewards.length" type="empty" text="暂无奖励，先创建一份门店奖励。" />
        <form class="form" @submit.prevent="save">
          <h3>{{ form.id ? '编辑奖励' : '新建奖励' }}</h3>
          <label class="field">奖励名称<input v-model.trim="form.name" maxlength="60" required placeholder="如：招牌饮料一杯" /></label>
          <label class="field">奖励说明<textarea v-model.trim="form.description" maxlength="300" rows="2" placeholder="顾客能得到什么" /></label>
          <label class="field">兑换规则<textarea v-model.trim="form.conditions" maxlength="300" rows="2" placeholder="如：到店出示凭证兑换，每人限一份" /></label>
          <label class="field">兑现说明<textarea v-model.trim="form.fulfil_note" maxlength="300" rows="2" placeholder="如：请到收银台领取" /></label>
          <label class="field">图片地址（选填）<input v-model.trim="form.image_url" inputmode="url" placeholder="https:// 或 /uploads/ 开头" /></label>
          <div class="dates">
            <label class="field">活动开始（选填）<input v-model="form.valid_from" type="datetime-local" /></label>
            <label class="field">活动结束（选填）<input v-model="form.valid_to" type="datetime-local" /></label>
            <label class="field">申请有效天数<input v-model.number="form.claim_valid_days" type="number" min="1" max="365" /></label>
          </div>
          <div class="row">
            <SqButton :disabled="busy || !form.name">{{ busy ? '保存中…' : '保存奖励' }}</SqButton>
            <button v-if="form.id" type="button" class="mini" @click="resetForm">取消编辑</button>
          </div>
        </form>
      </template>
      <p v-else class="hint">店员可处理兑换申请；奖励配置请由老板操作。</p>

      <h3>兑换申请 <small v-if="pendingCount" class="hint">待处理 {{ pendingCount }} 条</small></h3>
      <div class="seg">
        <button v-for="f in filters" :key="f.key" :class="{ active: filter === f.key }" @click="filter = f.key; loadClaims()">{{ f.label }}</button>
      </div>
      <SqState v-if="claimsError" type="error" text="申请读取失败，请重试。" @retry="loadClaims" />
      <SqState v-else-if="claimsLoaded && !claims.length" type="empty" text="暂无兑换申请。顾客在桌牌页申请奖励后会显示在这里。" />
      <article v-for="c in claims" :key="c.id" class="item">
        <div class="head"><strong>{{ c.reward_name }}</strong><span class="pill">{{ rewardStatusLabel(c.status) }}</span></div>
        <p class="hint">申请编号 {{ c.id }} · {{ formatRewardTime(c.created_at) }} · 有效期至 {{ formatRewardTime(c.expires_at) }}</p>
        <p v-if="c.phone" class="hint">顾客电话 {{ c.phone }}</p>
        <p v-if="c.reject_reason" class="hint">拒绝原因：{{ c.reject_reason }}</p>
        <p class="hint">核对方式：请顾客出示凭证并核对申请编号与奖励名称。</p>
        <div v-if="c.status === 'pending'" class="row">
          <button class="mini" :disabled="busy" @click="detail(c)">查看详情</button>
          <button class="mini primary" :disabled="busy" @click="confirmClaim(c)">已线下交付，手动确认</button>
          <button class="mini danger" :disabled="busy" @click="rejectClaim(c)">拒绝</button>
        </div>
      </article>
      <p v-if="message" role="status" class="hint">{{ message }}</p>
    </template>
  </section>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import SqState from '@/components/mobile/SqState.vue'
import SqButton from '@/components/mobile/SqButton.vue'
import { fetchMerchantRewards, createMerchantReward, updateMerchantReward, enableMerchantReward, disableMerchantReward, fetchMerchantRewardClaims, fetchMerchantRewardClaim, confirmMerchantRewardClaim, rejectMerchantRewardClaim } from '@/api/modules'
import { rewardStatusLabel, formatRewardTime } from '@/utils/experienceReward'

const props = defineProps({ storeId: { type: [Number, String], required: true } })
const isOwner = computed(() => {
  try { return JSON.parse(localStorage.getItem('merchant_profile') || 'null')?.role === 'merchant_admin' } catch { return false }
})
const loading = ref(true); const loadError = ref(false); const busy = ref(false)
const rewards = ref([]); const claims = ref([]); const pendingCount = ref(0)
const claimsLoaded = ref(false); const claimsError = ref(false); const message = ref('')
const filter = ref('')
const filters = [{ key: '', label: '全部' }, { key: 'pending', label: '待处理' }, { key: 'completed', label: '已交付' }, { key: 'rejected', label: '已拒绝' }, { key: 'expired', label: '已过期' }, { key: 'cancelled', label: '已取消' }]
const activeReward = computed(() => rewards.value.find(r => r.enabled))
const emptyForm = () => ({ id: 0, name: '', description: '', conditions: '', fulfil_note: '', image_url: '', valid_from: '', valid_to: '', claim_valid_days: 7 })
const form = ref(emptyForm())
const toInput = v => v ? new Date(v).toISOString().slice(0, 16) : ''
const toApi = v => v ? new Date(v).toISOString() : ''

async function load() {
  loading.value = true; loadError.value = false
  try {
    if (isOwner.value) {
      const res = await fetchMerchantRewards(props.storeId)
      rewards.value = res?.data?.items || []
    }
    await loadClaims()
  } catch { loadError.value = true } finally { loading.value = false }
}
async function loadClaims() {
  claimsError.value = false
  try {
    const res = await fetchMerchantRewardClaims({ store_id: props.storeId, status: filter.value || undefined, limit: 50 })
    claims.value = res?.data?.items || []
    pendingCount.value = res?.data?.pending_count || 0
    claimsLoaded.value = true
  } catch { claimsError.value = true }
}
function edit(r) {
  form.value = { id: r.id, name: r.name, description: r.description || '', conditions: r.conditions || '', fulfil_note: r.fulfil_note || '', image_url: r.image_url || '', valid_from: toInput(r.valid_from), valid_to: toInput(r.valid_to), claim_valid_days: r.claim_valid_days || 7 }
}
function resetForm() { form.value = emptyForm() }
async function save() {
  if (busy.value) return
  busy.value = true; message.value = ''
  const payload = { store_id: Number(props.storeId), name: form.value.name, description: form.value.description, conditions: form.value.conditions, fulfil_note: form.value.fulfil_note, image_url: form.value.image_url, valid_from: toApi(form.value.valid_from), valid_to: toApi(form.value.valid_to), claim_valid_days: form.value.claim_valid_days }
  try {
    if (form.value.id) await updateMerchantReward(form.value.id, payload)
    else await createMerchantReward(payload)
    message.value = '奖励已保存。新建奖励默认未启用，点「启用」后顾客才可申请。'
    resetForm(); await load()
  } catch (err) { message.value = err?.response?.data?.message || '保存失败，请检查填写后重试。' } finally { busy.value = false }
}
async function enable(r) {
  const switching = activeReward.value && activeReward.value.id !== r.id
  if (switching && !window.confirm(`当前启用的是「${activeReward.value.name}」，切换后旧奖励停止新申请，已提交申请仍可兑现。确定切换吗？`)) return
  busy.value = true
  try { await enableMerchantReward(r.id, !!switching); message.value = '奖励已启用。'; await load() }
  catch (err) { message.value = err?.response?.data?.message || '启用失败，请刷新后重试。' } finally { busy.value = false }
}
async function disable(r) {
  if (!window.confirm('关闭后顾客不能再申请此奖励，已提交申请仍可兑现。确定关闭吗？')) return
  busy.value = true
  try { await disableMerchantReward(r.id); message.value = '奖励已关闭。'; await load() }
  catch { message.value = '关闭失败，请重试。' } finally { busy.value = false }
}
async function detail(c) {
  busy.value = true
  try {
    const res = await fetchMerchantRewardClaim(c.id)
    const d = res?.data?.claim
    if (d) Object.assign(c, d)
    message.value = d?.phone ? `申请 ${c.id} 顾客电话 ${d.phone}（仅待处理时可见）` : `申请 ${c.id} 未留电话，请核对凭证与申请编号。`
  } catch { message.value = '详情读取失败，请重试。' } finally { busy.value = false }
}
async function confirmClaim(c) {
  if (!window.confirm(`确认已线下交付「${c.reward_name}」（申请编号 ${c.id}）吗？这是商家手动确认，不代表系统自动核销。`)) return
  busy.value = true
  try { await confirmMerchantRewardClaim(c.id); message.value = '已手动确认交付。'; await loadClaims() }
  catch (err) { message.value = err?.response?.data?.message || '确认失败，请刷新后重试。'; await loadClaims() } finally { busy.value = false }
}
async function rejectClaim(c) {
  const reason = window.prompt('请填写拒绝原因（顾客可见）')
  if (!reason?.trim()) return
  if (!window.confirm(`确定拒绝申请编号 ${c.id} 吗？`)) return
  busy.value = true
  try { await rejectMerchantRewardClaim(c.id, reason.trim()); message.value = '已拒绝并记录原因。'; await loadClaims() }
  catch (err) { message.value = err?.response?.data?.message || '拒绝失败，请刷新后重试。' } finally { busy.value = false }
}
watch(() => props.storeId, load)
onMounted(load)
</script>

<style scoped>
.panel{margin:12px;padding:16px 12px;background:var(--sq-card-bg);border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);display:grid;gap:10px;box-sizing:border-box}
h2,h3{margin:4px 0;color:var(--sq-navy)} p{margin:0}
.hint{color:var(--sq-text-secondary);font-size:14px;line-height:1.5}
.item{border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);padding:12px;display:grid;gap:6px}
.head{display:flex;justify-content:space-between;gap:8px;align-items:center}
.pill{padding:2px 10px;border-radius:999px;background:var(--sq-soft-blue-border);color:var(--sq-navy);font-size:13px;white-space:nowrap}
.pill.on{background:#dcfce7}
.row{display:flex;gap:8px;flex-wrap:wrap}
.mini{min-height:44px;padding:0 14px;border:1px solid var(--sq-border);background:var(--sq-card-bg);border-radius:var(--sq-radius-control);font:inherit}
.mini.primary{background:var(--sq-navy);color:#fff;border-color:var(--sq-navy)}
.mini.danger{color:var(--sq-danger)}
.form{display:grid;gap:10px;border-top:1px solid var(--sq-border);padding-top:12px}
.field{display:grid;gap:6px;font-size:14px;color:var(--sq-text-secondary)}
.field input,.field textarea{min-height:44px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-control);padding:8px 12px;font:inherit;box-sizing:border-box;width:100%}
.dates{display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:8px}
.seg{display:flex;gap:6px;overflow-x:auto;scrollbar-width:none}
.seg::-webkit-scrollbar{display:none}
.seg button{min-height:44px;padding:0 12px;border:1px solid var(--sq-border);background:var(--sq-card-bg);border-radius:999px;font:inherit;white-space:nowrap}
.seg button.active{background:var(--sq-navy);color:#fff;border-color:var(--sq-navy)}
</style>
