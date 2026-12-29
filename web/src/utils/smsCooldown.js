// Unified SMS resend cooldown: every register/login/reset send-code entry
// waits 60s before retry, matching the backend per-phone 60s cooldown.
export const SMS_COOLDOWN_SECONDS = 60

export function smsRetryAfterSeconds(response) {
  const value = Number(response?.data?.retry_after_seconds ?? response?.retry_after_seconds)
  return Number.isFinite(value) && value > 0 ? Math.ceil(value) : SMS_COOLDOWN_SECONDS
}

// When the backend rejects a send as too frequent (e.g. code sent from
// another page/scene), the button must still enter the 60s countdown.
export function smsCooldownFromError(error) {
  const message = error?.response?.data?.message || error?.message || ''
  return /频繁|稍后再试|rate/i.test(message) ? SMS_COOLDOWN_SECONDS : 0
}

// Deadline-based countdown: mobile browsers throttle/suspend timers in
// background tabs, so decrementing once per interval drifts far behind
// real time (switching to another app for a minute still showed most of
// the 60s left on return). Remaining time is always derived from the
// wall-clock deadline instead.
export function smsCountdownDeadline(seconds = SMS_COOLDOWN_SECONDS, nowMs = Date.now()) {
  return nowMs + Math.max(0, Number(seconds) || 0) * 1000
}

export function smsCountdownRemaining(deadlineMs, nowMs = Date.now()) {
  if (!deadlineMs) return 0
  return Math.max(0, Math.ceil((deadlineMs - nowMs) / 1000))
}
