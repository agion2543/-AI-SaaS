// 前端防重复提交：与线下退款提交（manualRefundRecord 调用处）同一模式——
// 进行中标志拦截重复点击，请求结束（成功或失败）后在 finally 中复位。
// state 为 { value } 形：组件内传 Vue ref（同时驱动按钮 :loading），
// 测试传普通对象。run 返回 true 表示本次真正执行，false 表示被拦截。
export const createSubmitGuard = (state) => ({
  get busy() {
    return Boolean(state?.value)
  },

  async run(task) {
    if (state?.value) return false
    state.value = true
    try {
      await task()
      return true
    } finally {
      state.value = false
    }
  }
})

// Keyed mutex: same key (order id) actions cannot run concurrently,
// different keys independent. state is a ref-like { value: Set } driving
// button loading/disabled. Finally always releases, so page switch or
// exception never leaves a permanent lock. Frontend guard only; it does
// not replace backend idempotency/permission checks.
export const createKeyedSubmitGuard = (state) => ({
  busy(key) {
    return Boolean(state?.value?.has?.(key))
  },
  async run(key, task) {
    if (key === null || key === undefined || state?.value?.has?.(key)) return false
    state.value = new Set([...(state.value || []), key])
    try {
      await task()
      return true
    } finally {
      const next = new Set(state.value || [])
      next.delete(key)
      state.value = next
    }
  }
})
