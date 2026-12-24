import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  amplifyMerchantShareOffer,
  createMerchantPromotion,
  disableLowMerchantShareCampaign,
  fetchMerchantShareConfig,
  fetchMerchantShareStats,
  generateMerchantAIReferralCopy,
  generateMerchantAIShareReview,
  optimizeMerchantSharePoster,
  saveMerchantShareConfig,
} from '../../../api/modules'
import { shareConfigAmountYuan } from '../../../utils/merchantShareMoney'
import { createAIInFlightGuard, describeAIError } from '../../../utils/aiContract'
import { runAIRequest } from '../../../utils/aiRequestKey'


export function useMerchantShare() {
const router = useRouter()
const route = useRoute()
const loading = ref(false)
const firstLoading = ref(true)
const saving = ref(false)
const creatingPromotion = ref(false)
const executingAction = ref('')
const stats = ref({})
const campaigns = ref([])
const coupons = ref([])
const config = ref({})
const aiVariants = ref([])
const aiPrefillNote = ref('')
const shareReview = ref(null)
const aiReviewText = ref('')
const generatingReview = ref(false)
const generatingCopy = ref(false)
const aiGuard = createAIInFlightGuard()
const aiBusy = ref(false)
const defaultCopy = '分享给好友，好友扫码领券下单，你也可以获得复购奖励。'

const today = new Date()
const thirtyDaysAgo = new Date(today)
thirtyDaysAgo.setDate(today.getDate() - 29)
const dateRange = ref([formatDate(thirtyDaysAgo), formatDate(today)])

const form = reactive({
  enabled: false,
  poster_title: '好友扫码领券',
  poster_copy: defaultCopy,
  friend_coupon_amount_yuan: 5,
  friend_coupon_threshold_yuan: 30,
  referrer_coupon_amount_yuan: 5,
  referrer_coupon_threshold_yuan: 30,
  valid_days: 30
})

const yuan = (cents) => `¥${(Number(cents || 0) / 100).toFixed(2)}`
const yuanToFen = (amount) => Math.round(Number(amount || 0) * 100)
const fenToYuan = (amount) => Number(((Number(amount || 0)) / 100).toFixed(2))

const couponUsageRate = computed(() => {
  const total = Number(stats.value.reward_coupon_count || 0)
  if (!total) return 0
  return Math.round((Number(stats.value.used_coupon_count || 0) / total) * 100)
})

const rankedCampaigns = computed(() => {
  return [...campaigns.value].sort((a, b) => {
    const orderDiff = Number(b.conversion_count || 0) - Number(a.conversion_count || 0)
    if (orderDiff !== 0) return orderDiff
    const scanDiff = Number(b.scan_count || 0) - Number(a.scan_count || 0)
    if (scanDiff !== 0) return scanDiff
    return Number(b.conversion_amount || 0) - Number(a.conversion_amount || 0)
  })
})

const funnelSteps = computed(() => {
  const posters = Number(stats.value.total_campaigns || 0)
  const scans = Number(stats.value.scan_count || 0)
  const couponsIssued = Number(stats.value.reward_coupon_count || 0)
  const orders = Number(stats.value.conversion_count || 0)
  return [
    { label: '活动数', value: posters, percent: 100, tip: '筛选范围内创建的活动' },
    { label: '扫码请求', value: scans, percent: percent(scans, Math.max(posters, 1)), tip: `请求/活动：${ratio(scans, posters)}；扫码不去重` },
    { label: '奖励券', value: couponsIssued, percent: percent(couponsIssued, Math.max(scans, 1)), tip: `券数/扫码请求：${ratio(couponsIssued, scans)}；仅作计数对比` },
    { label: '关联收款订单', value: orders, percent: percent(orders, Math.max(scans, 1)), tip: `订单/扫码请求：${ratio(orders, scans)}；不是独立顾客转化率` }
  ]
})

const actionCards = computed(() => {
  const bestCampaign = rankedCampaigns.value[0]
  const posterTitle = form.poster_title || '好友扫码领券'
  const friendCoupon = yuan(yuanToFen(form.friend_coupon_amount_yuan))
  const threshold = yuan(yuanToFen(form.friend_coupon_threshold_yuan))
  const bestStore = bestCampaign?.store?.name || '本店'
  return [
    {
      type: '朋友圈文案',
      title: '老客分享领券',
      text: `突出 ${friendCoupon} 好友券，引导老顾客把门店推荐给朋友。`,
      copy: `${posterTitle}\n我在${bestStore}刚下单，体验不错。好友扫码可领${friendCoupon}优惠券，满${threshold}可用，适合第一次来试试。`
    },
    {
      type: '社群话术',
      title: '邀请好友到店体验',
      text: '适合在社群中分享活动信息，邀请好友扫码查看优惠。',
      copy: `本周福利：好友扫码领${friendCoupon}券，满${threshold}可用。带朋友来下单，分享人也有复购奖励，数量有限，先到先得。`
    },
    {
      type: '短视频脚本',
      title: '15 秒门店引流脚本',
      text: '给商家拍手机短视频用，低成本执行。',
      copy: `镜头1：展示门店招牌和热销商品。\n旁白：今天给老顾客准备了一个隐藏福利。\n镜头2：展示扫码海报。\n旁白：把海报发给朋友，朋友扫码领${friendCoupon}券下单。\n镜头3：展示出餐或服务过程。\n旁白：朋友省钱，你也能拿复购奖励，来店直接用。`
    }
  ]
})
const sharePublishChecks = computed(() => buildSharePublishChecks())

const displayActionCards = computed(() => {
  if (aiVariants.value.length) return aiVariants.value
  return actionCards.value
})

function formatDate(date) {
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

const applyConfig = (next = {}) => {
  config.value = next
  form.enabled = Boolean(next.enabled)
  form.poster_title = next.poster_title || '好友扫码领券'
  form.poster_copy = next.poster_copy || defaultCopy
  form.friend_coupon_amount_yuan = shareConfigAmountYuan(next.friend_coupon_amount, 500)
  form.friend_coupon_threshold_yuan = shareConfigAmountYuan(next.friend_coupon_threshold, 3000)
  form.referrer_coupon_amount_yuan = shareConfigAmountYuan(next.referrer_coupon_amount, 500)
  form.referrer_coupon_threshold_yuan = shareConfigAmountYuan(next.referrer_coupon_threshold, 3000)
  form.valid_days = next.valid_days || 30
}

const applyAIShareDraft = () => {
  if (route.query.ai_prefill !== '1') return
  const raw = sessionStorage.getItem('merchant_ai_share_draft')
  if (!raw) return
  try {
    const draft = JSON.parse(raw)
    form.enabled = true
    form.poster_title = String(draft.poster_title || '好友扫码领券').slice(0, 80)
    form.poster_copy = String(draft.poster_copy || '').slice(0, 500) || form.poster_copy
    aiPrefillNote.value = String(draft.ai_note || '已把 AI 建议填入海报标题和分享文案，请确认优惠金额后保存。').slice(0, 800)
    sessionStorage.removeItem('merchant_ai_share_draft')
    router.replace('/merchant/share/settings')
    ElMessage.success('已填入 AI 海报草稿，请确认后保存')
  } catch {
    sessionStorage.removeItem('merchant_ai_share_draft')
    ElMessage.warning('AI 海报草稿读取失败，请重新生成')
  }
}

const buildSharePublishChecks = () => {
  const titleOk = String(form.poster_title || '').trim().length >= 4
  const copyOk = String(form.poster_copy || '').trim().length >= 12
  const friendAmount = Number(form.friend_coupon_amount_yuan || 0)
  const friendThreshold = Number(form.friend_coupon_threshold_yuan || 0)
  const rewardAmount = Number(form.referrer_coupon_amount_yuan || 0)
  const rewardThreshold = Number(form.referrer_coupon_threshold_yuan || 0)
  const friendCouponOk = friendAmount > 0 && (friendThreshold === 0 || friendAmount < friendThreshold)
  const rewardCouponOk = rewardAmount >= 0 && (rewardAmount === 0 || rewardThreshold === 0 || rewardAmount < rewardThreshold)
  const daysOk = Number(form.valid_days || 0) >= 3 && Number(form.valid_days || 0) <= 90
  const items = [
    { ok: titleOk, text: titleOk ? '海报标题清晰。' : '海报标题过短，建议写清顾客能获得什么。' },
    { ok: copyOk, text: copyOk ? '分享文案较完整。' : '海报文案过空，建议补充分享理由和使用方式。' },
    { ok: friendCouponOk, text: friendCouponOk ? '好友券金额和门槛合理。' : '好友券金额需大于 0，且不建议高于使用门槛。' },
    { ok: rewardCouponOk, text: rewardCouponOk ? '分享人奖励设置可用。' : '分享人奖励金额不建议高于使用门槛。' },
    { ok: daysOk, text: daysOk ? '券有效期适合试运营。' : '券有效期建议控制在 3-90 天，避免过短或长期失控。' }
  ]
  return { items, blockers: items.filter((item) => !item.ok) }
}

const confirmSharePublishChecks = async () => {
  if (!form.enabled || !sharePublishChecks.value.blockers.length) return true
  const tips = sharePublishChecks.value.blockers.map((item) => `• ${item.text}`).join('\n')
  await ElMessageBox.confirm(
    `当前裂变海报仍有以下风险：\n\n${tips}\n\n建议先修正后再开启，是否继续保存为未开启状态？`,
    '海报保存前检查',
    {
      confirmButtonText: '保存但先不开启',
      cancelButtonText: '继续编辑',
      type: 'warning'
    }
  )
  form.enabled = false
  return true
}

const load = async () => {
  loading.value = true
  try {
    const params = {
      start_date: dateRange.value?.[0],
      end_date: dateRange.value?.[1]
    }
    const [statsRes, configRes] = await Promise.all([
      fetchMerchantShareStats(params),
      fetchMerchantShareConfig()
    ])
    stats.value = statsRes.data?.stats || {}
    campaigns.value = statsRes.data?.list || []
    coupons.value = statsRes.data?.coupons || []
    applyConfig(configRes.data?.config || statsRes.data?.config || {})
    applyAIShareDraft()
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '裂变看板加载失败')
  } finally {
    firstLoading.value = false
    loading.value = false
  }
}

const save = async () => {
  saving.value = true
  try {
    await confirmSharePublishChecks()
    const payload = {
      enabled: form.enabled,
      poster_title: form.poster_title,
      poster_copy: form.poster_copy,
      friend_coupon_amount: yuanToFen(form.friend_coupon_amount_yuan),
      friend_coupon_threshold: yuanToFen(form.friend_coupon_threshold_yuan),
      referrer_coupon_amount: yuanToFen(form.referrer_coupon_amount_yuan),
      referrer_coupon_threshold: yuanToFen(form.referrer_coupon_threshold_yuan),
      valid_days: form.valid_days
    }
    const res = await saveMerchantShareConfig(payload)
    applyConfig(res.data?.config || {})
    ElMessage.success(form.enabled ? '裂变活动已开启，顾客端将展示分享海报' : '裂变活动已关闭，顾客端不再展示活动')
    await load()
  } catch (err) {
    if (err === 'cancel' || err === 'close') return
    ElMessage.error(err.response?.data?.message || '活动设置保存失败')
  } finally {
    saving.value = false
  }
}

const applyToPoster = async (action) => {
  form.enabled = true
  form.poster_title = action.title || form.poster_title
  form.poster_copy = trimText(action.copy || action.text || defaultCopy, 480)
  await save()
  ElMessage.success('文案已应用到裂变海报，顾客支付成功页会按新海报展示')
}

const createPromotionFromAction = async (action) => {
  creatingPromotion.value = true
  try {
    const now = new Date()
    const end = new Date(now)
    end.setDate(now.getDate() + Number(form.valid_days || 30))
    const payload = {
      title: trimText(action.title || 'AI 裂变优惠活动', 60),
      description: trimText(action.copy || action.text || '由 AI 裂变文案一键生成的优惠活动。', 280),
      type: 'amount',
      threshold: yuanToFen(form.friend_coupon_threshold_yuan),
      discount: yuanToFen(form.friend_coupon_amount_yuan),
      status: 'published',
      valid_from: formatDate(now),
      valid_to: formatDate(end)
    }
    await createMerchantPromotion(payload)
    ElMessage.success('已创建并发布优惠活动，可在“优惠活动”菜单继续调整')
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '创建优惠活动失败')
  } finally {
    creatingPromotion.value = false
  }
}

const copyMaterialPack = async () => {
  const source = displayActionCards.value
  const pack = source.map((item, index) => {
    return `${index + 1}. ${item.type}｜${item.title}\n${item.copy || item.text || ''}`
  }).join('\n\n')
  await copyText(`【${form.poster_title || '裂变营销素材包'}】\n\n${pack}`)
}

const generateAIReview = async () => {
  if (!aiGuard.tryAcquire('share-review')) return
  aiBusy.value = true
  generatingReview.value = true
  try {
    const payload = { start_date: dateRange.value?.[0], end_date: dateRange.value?.[1] }
    const res = await runAIRequest('share-review', payload, (key) => generateMerchantAIShareReview(payload, key), { retryIfUnknown: true, onUnknownConfirm: (m) => ElMessage.warning(m) })
    shareReview.value = res.data?.review || null
    aiReviewText.value = res.data?.raw?.content || ''
    ElMessage.success('AI 复盘已生成，请结合本店数据人工确认后再执行')
  } catch (err) {
    ElMessage.error(describeAIError(err, 'AI 复盘生成失败，请稍后再试').message)
  } finally {
    generatingReview.value = false
    aiGuard.release('share-review')
    aiBusy.value = aiGuard.isBusy()
  }
}

const generateAICopy = async () => {
  if (!aiGuard.tryAcquire('share-copy')) return
  aiBusy.value = true
  generatingCopy.value = true
  try {
    const res = await runAIRequest('share-copy', {}, (key) => generateMerchantAIReferralCopy({}, key), { retryIfUnknown: true, onUnknownConfirm: (m) => ElMessage.warning(m) })
    aiVariants.value = res.data?.variants || []
    if (!aiVariants.value.length) throw { response: { data: { data: { error_code: 'ai_empty_result' } } } }
    ElMessage.success('AI 文案已生成，可复制或应用到海报')
  } catch (err) {
    ElMessage.error(describeAIError(err, 'AI 文案生成失败，请稍后再试').message)
  } finally {
    generatingCopy.value = false
    aiGuard.release('share-copy')
    aiBusy.value = aiGuard.isBusy()
  }
}

const executeReviewAction = async (action) => {
  executingAction.value = action
  try {
    if (action === 'amplify') {
      const res = await amplifyMerchantShareOffer()
      applyConfig(res.data?.config || {})
      ElMessage.success('已加大好友券和分享人奖励，新的顾客海报会使用更新后的优惠')
    }
    if (action === 'optimize') {
      const res = await optimizeMerchantSharePoster()
      applyConfig(res.data?.config || {})
      ElMessage.success('已优化裂变海报文案，可在海报预览中查看')
    }
    if (action === 'disable') {
      await disableLowMerchantShareCampaign()
      ElMessage.success('已停用一张有扫码但无下单的低效海报')
    }
    await load()
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '执行复盘动作失败')
  } finally {
    executingAction.value = ''
  }
}

const trimText = (value, max) => {
  const text = String(value || '').trim()
  if (text.length <= max) return text
  return `${text.slice(0, max - 1)}…`
}

const copyText = async (text) => {
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制，可直接发朋友圈、社群或短视频脚本')
  } catch {
    ElMessage.error('复制失败，请手动选择内容复制')
  }
}

const percent = (value, base) => {
  if (!base) return 0
  return Math.max(0, Math.min(100, Math.round((Number(value || 0) / Number(base)) * 100)))
}

const ratio = (value, base) => {
  if (!base) return '0%'
  return `${Math.round((Number(value || 0) / Number(base)) * 100)}%`
}

const percentText = (value) => `${Math.round(Number(value || 0) * 100)}%`

const reviewTagType = (level) => {
  const map = { success: 'success', warning: 'warning', danger: 'danger', info: 'info' }
  return map[level] || 'primary'
}

const formatTime = (value) => {
  if (!value) return '-'
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

const ownerTypeLabel = (type) => {
  if (type === 'referrer') return '分享奖励'
  if (type === 'new_customer') return '好友券'
  return type || '-'
}

const couponStatusLabel = (status) => {
  const map = { unused: '未使用', locked: '订单占用', used: '已核销', expired: '已过期', voided: '已作废' }
  return map[status] || status || '-'
}

const couponStatusType = (status) => {
  const map = { unused: 'success', locked: 'warning', used: 'info', expired: 'warning', voided: 'danger' }
  return map[status] || 'info'
}

onMounted(load)

  return {
    loading, firstLoading, saving, creatingPromotion,
    executingAction, stats, campaigns, coupons, config, aiVariants, aiPrefillNote,
    shareReview, aiReviewText, generatingReview, generatingCopy, aiBusy, generateAIReview, generateAICopy,
    defaultCopy, dateRange, form, yuan, yuanToFen, fenToYuan,
    couponUsageRate, rankedCampaigns, funnelSteps, actionCards, sharePublishChecks,
    displayActionCards, formatDate, applyConfig, applyAIShareDraft,
    buildSharePublishChecks, confirmSharePublishChecks, load, save,
    applyToPoster, createPromotionFromAction, copyMaterialPack,
    executeReviewAction, trimText, copyText, percent, ratio,
    percentText, reviewTagType, formatTime, ownerTypeLabel, couponStatusLabel,
    couponStatusType, router, route
  }
}
