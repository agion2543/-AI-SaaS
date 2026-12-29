import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { fetchMerchantOrderAlertSummary } from '../api/modules'
import {
  findNewMerchantOrderSoundAlerts,
  merchantOrderAlertBadgeText,
  merchantOrderAlertKey,
  merchantOrderAlertRetryDelay,
  MERCHANT_ORDER_ALERT_SOUND_EVENT,
  merchantOrderAlertSummaryText,
  extractMerchantOrderAlertSummary,
  normalizeMerchantOrderAlertSummary,
  readMerchantOrderAlertSoundPreference,
  writeMerchantOrderAlertSoundPreference
} from './merchantOrderAlerts'
import { createDirtyRefreshRunner } from './merchantRefreshSync'

const emptySummary = () => normalizeMerchantOrderAlertSummary({})

export const useMerchantOrderAlerts = ({ enabled, expired, suppressSound } = {}) => {
  const summary = ref(emptySummary())
  const soundEnabled = ref(readMerchantOrderAlertSoundPreference(window.localStorage))
  const soundPlayCount = ref(0)
  const lastSoundAt = ref('')
  const connectionError = ref('')
  const refreshing = ref(false)
  const rawDataValid = ref(false)
  const rawCategories = ref({})
  const lastSuccessAt = ref('')
  let initialized = false
  let seenKeys = new Set()
  let seenOrderIds = new Set()
  let pollTimer = null
  let audioContext = null
  let stopped = false

  const isEnabled = () => Boolean(typeof enabled === 'function' ? enabled() : enabled?.value)
  const isExpired = () => Boolean(typeof expired === 'function' ? expired() : expired?.value)
  const shouldSuppressSound = () => Boolean(typeof suppressSound === 'function' ? suppressSound() : suppressSound?.value)

  const total = computed(() => summary.value.total)
  const badgeText = computed(() => merchantOrderAlertBadgeText(total.value))
  const alertText = computed(() => merchantOrderAlertSummaryText(summary.value, { expired: isExpired() }))
  const latestAlert = computed(() => summary.value.latest)

  const playSound = async () => {
    if (!soundEnabled.value) return false
    try {
      const AudioContextClass = window.AudioContext || window.webkitAudioContext
      if (!AudioContextClass) return false
      audioContext ||= new AudioContextClass()
      if (audioContext.state === 'suspended') await audioContext.resume()
      const oscillator = audioContext.createOscillator()
      const gain = audioContext.createGain()
      oscillator.type = 'sine'
      oscillator.frequency.value = 880
      gain.gain.setValueAtTime(0.0001, audioContext.currentTime)
      gain.gain.exponentialRampToValueAtTime(0.08, audioContext.currentTime + 0.02)
      gain.gain.exponentialRampToValueAtTime(0.0001, audioContext.currentTime + 0.22)
      oscillator.connect(gain).connect(audioContext.destination)
      oscillator.start()
      oscillator.stop(audioContext.currentTime + 0.24)
      soundPlayCount.value += 1
      lastSoundAt.value = new Date().toISOString()
      return true
    } catch {
      // Browser autoplay/audio failures must never hide the visual reminder.
      return false
    }
  }

  const setSoundEnabled = async (enabledValue) => {
    soundEnabled.value = Boolean(enabledValue)
    writeMerchantOrderAlertSoundPreference(window.localStorage, soundEnabled.value)
    if (soundEnabled.value) await playSound()
  }

  const reset = () => {
    summary.value = emptySummary()
    rawDataValid.value = false
    rawCategories.value = {}
    connectionError.value = ''
    lastSuccessAt.value = ''
    initialized = false
    seenKeys = new Set()
    seenOrderIds = new Set()
  }

  const schedule = (failed = false) => {
    window.clearTimeout(pollTimer)
    if (stopped || !isEnabled()) return
    pollTimer = window.setTimeout(() => {
      refresh()
    }, merchantOrderAlertRetryDelay(failed, document.hidden))
  }

  // Dirty re-run: a refresh requested during an in-flight poll (e.g. right
  // after an order operation) must not reuse the pre-operation result;
  // the runner补发 one more round after the current one settles.
  const refreshRunner = createDirtyRefreshRunner(async () => {
    let refreshFailed = false
    refreshing.value = true
    try {
        const response = await fetchMerchantOrderAlertSummary()
        const raw = extractMerchantOrderAlertSummary(response)
        const validCount = (v) => typeof v === 'number' && Number.isFinite(v) && v >= 0
        rawCategories.value = { payment_confirmation: raw.payment_confirmation, acceptance: raw.acceptance, fulfillment: raw.fulfillment }
        rawDataValid.value = validCount(raw.total) && ['payment_confirmation','acceptance','fulfillment'].every((k) => raw[k] === undefined || validCount(raw[k]))
        const nextSummary = normalizeMerchantOrderAlertSummary(response)
        const newSoundAlerts = findNewMerchantOrderSoundAlerts(
          seenKeys,
          seenOrderIds,
          nextSummary.alerts,
          { initialized }
        )
        summary.value = nextSummary
        for (const alert of nextSummary.alerts) {
          const key = merchantOrderAlertKey(alert)
          if (key) seenKeys.add(key)
          seenOrderIds.add(String(alert.id))
        }
        initialized = true
        connectionError.value = ''
        lastSuccessAt.value = new Date().toISOString()
        if (newSoundAlerts.length && !shouldSuppressSound()) {
          await playSound()
          if (typeof Notification !== 'undefined' && Notification.permission === 'granted') {
            try { new Notification('商擎新待处理订单', { body: `有 ${newSoundAlerts.length} 单需要处理`, tag: 'shangqing-order-alert' }) } catch {}
          }
        }
      } catch {
        refreshFailed = true
        // Keep the last known reminder and tell the merchant it may be stale.
        connectionError.value = initialized
          ? '订单提醒刷新失败，当前显示上一次成功读取的待处理订单，可能不是最新状态。请检查网络，系统会自动重试。'
          : '订单提醒暂时无法读取，当前不能确认是否有新订单。请检查网络，系统会自动重试。'
      } finally {
        refreshing.value = false
        schedule(refreshFailed)
      }
      return summary.value
  })

  const refresh = async () => {
    if (!isEnabled()) {
      reset()
      schedule()
      return summary.value
    }
    return refreshRunner.run()
  }

  const handleSoundPreferenceChange = (event) => {
    soundEnabled.value = Boolean(event?.detail?.enabled)
  }

  const handleVisibilityChange = () => {
    if (document.hidden) {
      schedule()
      return
    }
    // Returning from background: pull immediately so the banner/badge show
    // the current unprocessed count. Seen order keys persist, so alerts
    // already sounded do not ring again; only genuinely new ones do.
    refresh()
  }

  const handlePageShow = () => { if (!document.hidden) refresh() }
  const handleOnline = () => refresh()
  const handleFocus = () => { if (!document.hidden) refresh() }

  if (enabled && typeof enabled !== 'function') {
    watch(enabled, (value) => {
      if (value) refresh()
      else {
        reset()
        schedule()
      }
    })
  }

  onMounted(() => {
    stopped = false
    document.addEventListener('visibilitychange', handleVisibilityChange)
    window.addEventListener('pageshow', handlePageShow)
    window.addEventListener('online', handleOnline)
    window.addEventListener('focus', handleFocus)
    window.addEventListener(MERCHANT_ORDER_ALERT_SOUND_EVENT, handleSoundPreferenceChange)
    refresh()
  })
  onBeforeUnmount(() => {
    stopped = true
    document.removeEventListener('visibilitychange', handleVisibilityChange)
    window.removeEventListener('pageshow', handlePageShow)
    window.removeEventListener('online', handleOnline)
    window.removeEventListener('focus', handleFocus)
    window.removeEventListener(MERCHANT_ORDER_ALERT_SOUND_EVENT, handleSoundPreferenceChange)
    window.clearTimeout(pollTimer)
  })

  return {
    summary,
    total,
    badgeText,
    alertText,
    latestAlert,
    soundEnabled,
    soundPlayCount,
    lastSoundAt,
    connectionError,
    refreshing,
    rawDataValid,
    rawCategories,
    lastSuccessAt,
    setSoundEnabled,
    refresh
  }
}
