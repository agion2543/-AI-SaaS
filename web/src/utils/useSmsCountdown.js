import { onUnmounted, ref } from 'vue'
import { SMS_COOLDOWN_SECONDS, smsCountdownDeadline, smsCountdownRemaining } from './smsCooldown.js'

// SMS resend countdown driven by a wall-clock deadline, not by counting
// interval ticks: when the merchant switches to another app during the
// 60s wait, background timers are throttled/suspended, and on return the
// remaining time must reflect real elapsed time (often already 0).
export function useSmsCountdown() {
  const countdown = ref(0)
  let deadline = 0
  let timer = null

  const stop = () => {
    if (timer) clearInterval(timer)
    timer = null
    deadline = 0
    countdown.value = 0
  }

  const refresh = () => {
    countdown.value = smsCountdownRemaining(deadline)
    if (countdown.value <= 0 && timer) {
      clearInterval(timer)
      timer = null
      deadline = 0
    }
  }

  const start = (seconds = SMS_COOLDOWN_SECONDS) => {
    if (timer) clearInterval(timer)
    deadline = smsCountdownDeadline(seconds)
    refresh()
    timer = setInterval(refresh, 250)
  }

  // Returning to the page must resync immediately instead of waiting for
  // the next (possibly long-delayed) interval tick.
  const onVisible = () => { if (document.visibilityState === 'visible') refresh() }
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', refresh)
    window.addEventListener('pageshow', refresh)
  }
  onUnmounted(() => {
    if (timer) clearInterval(timer)
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', refresh)
      window.removeEventListener('pageshow', refresh)
    }
  })

  return { countdown, start, stop, refresh }
}
