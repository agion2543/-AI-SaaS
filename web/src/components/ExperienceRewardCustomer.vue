<template>
  <section class="reward" aria-label="门店奖励">
    <h2>门店奖励</h2>
    <SqState v-if="loading" type="loading" text="正在读取奖励…" />
    <SqState v-else-if="loadError" type="error" text="奖励读取失败，请重试。" @retry="load" />
    <template v-else>
      <div v-if="claim" class="card claim">
        <strong>{{ claim.reward_name }}</strong>
        <span class="pill" :class="claim.status">{{ rewardStatusLabel(claim.status) }}</span>
        <p v-if="claim.description">{{ claim.description }}</p>
        <p v-if="claim.conditions" class="hint">兑换规则：{{ claim.conditions }}</p>
        <p v-if="claim.fulfil_note" class="hint">兑现说明：{{ claim.fulfil_note }}</p>
        <p class="hint">申请编号 {{ claim.id }} · 有效期至 {{ formatRewardTime(claim.expires_at) }}</p>
        <p v-if="claim.reject_reason" class="hint">商家说明：{{ claim.reject_reason }}</p>
        <template v-if="claim.status === 'pending'">
          <p class="hint">到店出示下面凭证，商家线下交付后手动确认。申请成功不代表奖励已领取。</p>
          <code class="token">{{ token }}</code>
          <div class="row">
            <button class="mini" :disabled="busy" @click="copyToken">复制凭证</button>
            <button class="mini" :disabled="busy" @click="refreshStatus">刷新状态</button>
            <button class="mini danger" :disabled="busy" @click="cancel">取消申请</button>
          </div>
        </template>
        <button v-else class="mini" :disabled="busy" @click="refreshStatus">刷新状态</button>
      </div>
      <div v-else-if="reward" class="card">
        <strong>{{ reward.name }}</strong>
        <p v-if="reward.description">{{ reward.description }}</p>
        <p v-if="reward.conditions" class="hint">兑换规则：{{ reward.conditions }}</p>
        <p v-if="reward.fulfil_note" class="hint">兑现说明：{{ reward.fulfil_note }}</p>
        <p class="hint">申请后 {{ reward.claim_valid_days }} 天内到店兑换，商家线下交付。</p>
        <label class="field">手机号（选填，仅用于奖励交付联系）
          <input v-model.trim="phone" type="tel" inputmode="tel" maxlength="20" placeholder="不填也可以申请" />
        </label>
        <SqButton block :disabled="busy" @click="apply">{{ busy ? '提交中…' : (pending ? '继续提交申请' : '申请奖励') }}</SqButton>
        <p v-if="pending" class="hint">上次提交结果未确认，将用原申请继续，不会重复创建。</p>
      </div>
      <SqState v-else type="empty" text="本店暂无可申请的奖励。" />
      <p v-if="message" role="status" class="hint">{{ message }}</p>
    </template>
  </section>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import SqState from '@/components/mobile/SqState.vue'
import SqButton from '@/components/mobile/SqButton.vue'
import { fetchPublicReward, createRewardClaim, fetchRewardClaimStatus, cancelRewardClaim } from '@/api/modules'
import { rewardStatusLabel, formatRewardTime, loadPendingClaim, savePendingClaim, clearPendingClaim, saveClaimToken, loadClaimToken, newIdempotencyKey, isDeterministicFailure } from '@/utils/experienceReward'

const props = defineProps({ storeId: { type: [Number, String], required: true } })
const loading = ref(true); const loadError = ref(false); const busy = ref(false)
const reward = ref(null); const claim = ref(null); const token = ref('')
const phone = ref(''); const message = ref(''); const pending = ref(null)

async function load() {
  loading.value = true; loadError.value = false
  try {
    const res = await fetchPublicReward(props.storeId)
    reward.value = res?.data?.reward || null
    pending.value = loadPendingClaim(props.storeId)
    if (pending.value?.phone) phone.value = pending.value.phone
    token.value = loadClaimToken(props.storeId)
    if (token.value) await refreshStatus(true)
  } catch { loadError.value = true } finally { loading.value = false }
}
async function apply() {
  if (busy.value || !reward.value) return
  busy.value = true; message.value = ''
  // 结果不确定时保留原幂等键与参数重试，禁止换键重复创建。
  const record = pending.value?.reward_id === reward.value.id
    ? pending.value
    : { reward_id: reward.value.id, idempotency_key: newIdempotencyKey(), phone: phone.value }
  record.phone = phone.value
  pending.value = record
  savePendingClaim(props.storeId, record)
  try {
    const res = await createRewardClaim(props.storeId, record)
    claim.value = res?.data?.claim || null
    token.value = res?.data?.claim_token || ''
    if (token.value) saveClaimToken(props.storeId, token.value)
    clearPendingClaim(props.storeId); pending.value = null; phone.value = ''
    message.value = '申请已提交，到店出示凭证兑换。'
  } catch (err) {
    if (isDeterministicFailure(err)) {
      clearPendingClaim(props.storeId); pending.value = null
      message.value = err?.response?.data?.message || '申请未成功，请查看规则后重试。'
    } else {
      message.value = '网络不稳定，申请结果未确认。请点「继续提交申请」，系统会用原申请恢复，不会重复创建。'
    }
  } finally { busy.value = false }
}
async function refreshStatus(silent = false) {
  if (!token.value || busy.value) return
  busy.value = true
  try {
    const res = await fetchRewardClaimStatus(token.value)
    claim.value = res?.data?.claim || claim.value
  } catch { if (!silent) message.value = '状态查询失败，请稍后重试。' } finally { busy.value = false }
}
async function cancel() {
  if (!token.value || busy.value || !window.confirm('确定取消这次奖励申请吗？')) return
  busy.value = true
  try {
    const res = await cancelRewardClaim(token.value)
    claim.value = res?.data?.claim || claim.value
    message.value = '申请已取消。'
  } catch { message.value = '取消失败，请刷新状态后重试。' } finally { busy.value = false }
}
async function copyToken() {
  try { await navigator.clipboard.writeText(token.value); message.value = '凭证已复制。' }
  catch { message.value = '复制失败，请长按凭证手动复制。' }
}
onMounted(load)
</script>

<style scoped>
.reward{max-width:520px;margin:0 auto;padding:16px;display:grid;gap:10px;box-sizing:border-box}
.reward h2{margin:0;font-size:var(--sq-text-emphasis);color:var(--sq-navy)}
.card{background:var(--sq-card-bg);border:1px solid var(--sq-border);border-radius:var(--sq-radius-card);padding:16px;display:grid;gap:8px;box-shadow:var(--sq-shadow-card)}
.card strong{font-size:17px;color:var(--sq-text)}
.card p{margin:0;color:var(--sq-text)}
.hint{color:var(--sq-text-secondary);font-size:14px;line-height:1.5}
.pill{justify-self:start;padding:2px 10px;border-radius:999px;background:var(--sq-soft-blue-border);color:var(--sq-navy);font-size:13px}
.pill.completed{background:#dcfce7}.pill.rejected,.pill.expired,.pill.cancelled{background:#fee2e2}
.field{display:grid;gap:6px;font-size:14px;color:var(--sq-text-secondary)}
.field input{min-height:44px;border:1px solid var(--sq-border);border-radius:var(--sq-radius-control);padding:0 12px;font:inherit;box-sizing:border-box;width:100%}
.token{display:block;word-break:break-all;background:var(--sq-navy);color:#fff;border-radius:var(--sq-radius-control);padding:12px;font-size:14px}
.row{display:flex;gap:8px;flex-wrap:wrap}
.mini{min-height:44px;padding:0 14px;border:1px solid var(--sq-border);background:var(--sq-card-bg);border-radius:var(--sq-radius-control);font:inherit}
.mini.danger{color:var(--sq-danger)}
</style>
