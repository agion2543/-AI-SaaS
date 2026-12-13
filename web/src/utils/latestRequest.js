// Latest-request guard: only the most recently started request may apply
// its result. Older requests resolving later (success or failure) are
// dropped, so stale data can never overwrite or mislabel newer data.
export function createLatestRequestGuard() {
  let seq = 0
  return {
    begin() {
      seq += 1
      return seq
    },
    isCurrent(token) {
      return token === seq
    },
    async run(task, { onSuccess, onError, onSettled } = {}) {
      const token = this.begin()
      try {
        const result = await task(token)
        if (this.isCurrent(token)) onSuccess?.(result, token)
        return { applied: this.isCurrent(token), result }
      } catch (error) {
        if (this.isCurrent(token)) onError?.(error, token)
        return { applied: this.isCurrent(token), error }
      } finally {
        if (this.isCurrent(token)) onSettled?.(token)
      }
    }
  }
}
