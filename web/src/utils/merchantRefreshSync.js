// H5-2B1: shared refresh-consistency primitives for merchant mobile pages.
// Pure logic (injectable timers/events) so behaviour is unit-testable;
// pages wire these to real APIs and DOM events.

// Alert data stays "confirmed" while a background refresh is in flight:
// the last successful summary is still the best known state, so the home
// page must not flash 暂不可用 every poll cycle. Only a connection error,
// missing/invalid payload, or never-loaded state makes it unconfirmed.
export const isMerchantAlertConfirmed = ({ generatedAt, connectionError, rawDataValid, total } = {}) =>
  Boolean(generatedAt) && !connectionError && Boolean(rawDataValid) &&
  Number.isFinite(Number(total)) && Number(total) >= 0

// In-flight dedupe with dirty re-run: a refresh requested while one is
// running is not lost (it may carry post-operation state); after the
// current run finishes, exactly the dirty flag triggers one more run.
// Consecutive dirty re-runs are capped so a pathological caller that
// re-triggers from inside the task cannot loop forever.
export const createDirtyRefreshRunner = (task, { maxReruns = 3 } = {}) => {
  let inFlight = null
  let dirty = false
  let nextArg
  const run = (arg) => {
    if (inFlight) {
      dirty = true
      nextArg = arg
      return inFlight
    }
    // Assign inFlight before invoking task so a synchronous re-trigger
    // from inside the task is treated as dirty, not a parallel run.
    let settle
    inFlight = new Promise((resolve, reject) => { settle = { resolve, reject } })
    ;(async () => {
      let reruns = 0
      let result
      let currentArg = arg
      try {
        do {
          dirty = false
          result = await task(currentArg)
          currentArg = nextArg
          nextArg = undefined
          reruns += 1
        } while (dirty && reruns <= maxReruns)
        dirty = false
        settle.resolve(result)
      } catch (error) {
        dirty = false
        settle.reject(error)
      } finally {
        inFlight = null
      }
    })()
    return inFlight
  }
  return { run, get running() { return Boolean(inFlight) }, get dirty() { return dirty } }
}

// Foreground poller + resume refresher. Polls only while visible and
// shouldRun() allows (no dialog open, no submit in flight); returning to
// foreground / pageshow / network recovery triggers an immediate refresh.
export const createForegroundRefresher = ({
  intervalMs = 0,
  task,
  shouldRun = () => true,
  doc = typeof document !== 'undefined' ? document : null,
  win = typeof window !== 'undefined' ? window : null,
  setTimer = (fn, ms) => setInterval(fn, ms),
  clearTimer = (id) => clearInterval(id)
} = {}) => {
  let timer = null
  let started = false
  const visible = () => !doc || !doc.hidden
  const maybeRun = () => {
    if (!started || !visible() || !shouldRun()) return undefined
    return task()
  }
  const onVisibility = () => { if (visible()) maybeRun() }
  const onResume = () => maybeRun()
  const start = () => {
    if (started) return
    started = true
    if (intervalMs > 0) timer = setTimer(maybeRun, intervalMs)
    doc?.addEventListener?.('visibilitychange', onVisibility)
    win?.addEventListener?.('pageshow', onResume)
    win?.addEventListener?.('online', onResume)
  }
  const stop = () => {
    started = false
    if (timer !== null) clearTimer(timer)
    timer = null
    doc?.removeEventListener?.('visibilitychange', onVisibility)
    win?.removeEventListener?.('pageshow', onResume)
    win?.removeEventListener?.('online', onResume)
  }
  return { start, stop, refreshNow: maybeRun, get started() { return started } }
}

// New-order banner signal for the order list: show when the alert summary
// reports work the currently displayed list does not contain yet — either
// the latest alert order is unknown to the list, or the alert total grew
// past the baseline captured at the last successful list load. The list
// itself is never auto-replaced; the merchant taps to refresh.
export const shouldShowNewOrderBanner = ({ baselineTotal = null, total = 0, latestId = null, knownIds = [] } = {}) => {
  if (baselineTotal === null || baselineTotal === undefined) return false
  const known = knownIds instanceof Set ? knownIds : new Set((knownIds || []).map(String))
  if (latestId !== null && latestId !== undefined && latestId !== '' && !known.has(String(latestId))) return true
  return Number(total) > Number(baselineTotal)
}

// First-load failure classification for order detail: only a real 404 is
// "订单不存在"; network/server failures must offer retry instead.
export const classifyOrderLoadError = (error) => {
  const status = Number(error?.response?.status || error?.status || 0)
  return status === 404 ? 'not_found' : 'load_failed'
}

// Pull-to-refresh controller: always calls the server task, exposes a
// refreshing flag for the indicator, and on failure keeps prior data
// while marking it stale (never blanks a good list).
export const createPullRefreshController = (task) => {
  const state = { refreshing: false, stale: false, lastError: null }
  const pull = async () => {
    if (state.refreshing) return false
    state.refreshing = true
    try {
      const ok = await task()
      state.stale = ok === false
      state.lastError = ok === false ? new Error('refresh failed') : null
      return ok !== false
    } catch (error) {
      state.stale = true
      state.lastError = error
      return false
    } finally {
      state.refreshing = false
    }
  }
  return { state, pull }
}
