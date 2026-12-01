// Count Up —— 看板数字滚动。纯函数，可单测；rAF 循环只在组件里跑。
// 取自视频 2 的 16 种动效之一（小刷AI全栈），只用于商家首页看板数字；
// 顾客下单流程不用。缓动统一用 Ease Out，与 mobile.css 的 --motion-ease 同一条曲线。

export const COUNT_UP_DURATION_MS = 300

// Ease Out（cubic-bezier(0.22, 1, 0.36, 1) 的近似多项式，t 在 0–1 之间）。
export function easeOutCubic(t) {
  const clamped = Math.min(1, Math.max(0, Number(t) || 0))
  return 1 - Math.pow(1 - clamped, 3)
}

// 某一时刻的插值：elapsedMs 到达 durationMs 后恒等于 to；durationMs <= 0 直接到 to。
export function countUpValue(from, to, elapsedMs, durationMs = COUNT_UP_DURATION_MS) {
  const start = Number(from) || 0
  const end = Number(to) || 0
  const duration = Number(durationMs) || 0
  if (duration <= 0) return end
  const elapsed = Math.min(Math.max(Number(elapsedMs) || 0, 0), duration)
  return start + (end - start) * easeOutCubic(elapsed / duration)
}

function prefersReducedMotion() {
  return typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

// 在 durationMs 内把 from 补间到 to，每帧调 onUpdate(当前值)；结束调 onDone(可选)。
// 减少动态设置、没有 rAF、或 durationMs <= 0 时直接跳到 to，不跑动画。
// 返回取消函数；取消后不再调 onUpdate/onDone。
export function animateCountUp({ from = 0, to = 0, durationMs = COUNT_UP_DURATION_MS, onUpdate, onDone } = {}) {
  let cancelled = false
  const finish = (value) => {
    if (cancelled) return
    if (typeof onUpdate === 'function') onUpdate(value)
    if (typeof onDone === 'function') onDone(value)
  }
  const startValue = Number(from) || 0
  const endValue = Number(to) || 0
  if (durationMs <= 0 || prefersReducedMotion() || typeof requestAnimationFrame !== 'function') {
    finish(endValue)
    return () => { cancelled = true }
  }
  const startedAt = performance.now()
  const step = (now) => {
    if (cancelled) return
    const elapsed = now - startedAt
    if (elapsed >= durationMs) {
      finish(endValue)
      return
    }
    if (typeof onUpdate === 'function') onUpdate(countUpValue(startValue, endValue, elapsed, durationMs))
    requestAnimationFrame(step)
  }
  requestAnimationFrame(step)
  return () => { cancelled = true }
}
