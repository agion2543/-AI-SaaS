// Load-state guard for merchant config sections (payment / tables) on the
// mobile quick-onboarding page. A config may only be edited or saved after
// it has been read successfully; a failed read leaves the state unknown and
// must never be treated as "not configured" or as a real zero value.
// Each begin() issues a token so a stale response (e.g. from a previously
// selected store) cannot overwrite the current one.
export const createConfigLoadGuard = () => {
  let seq = 0
  return {
    state: 'loading', // 'loading' | 'loaded' | 'error'
    loadedKey: null,
    lastLoadedAt: null,
    begin() {
      seq += 1
      this.state = 'loading'
      return seq
    },
    isCurrent(token) {
      return token === seq
    },
    succeed(token, key = null, at = new Date()) {
      if (token !== seq) return false
      this.state = 'loaded'
      this.loadedKey = key
      this.lastLoadedAt = at
      return true
    },
    fail(token) {
      if (token !== seq) return false
      // Keep loadedKey/lastLoadedAt so the UI can mark retained data as
      // possibly stale instead of pretending it is current.
      this.state = 'error'
      return true
    },
    canSave(key) {
      if (this.state !== 'loaded') return false
      return key === undefined || this.loadedKey === key
    }
  }
}

// The payment-config endpoint always returns a config object on success
// (an unconfigured merchant gets a default-shaped config), so a missing or
// malformed config means the payload cannot be trusted as "not configured".
export const parsePaymentConfigResponse = (data) => {
  const config = data?.config
  if (!config || typeof config !== 'object' || Array.isArray(config)) return null
  return config
}

// Table config must carry an explicit integer table_count; a missing or
// malformed field is unknown, never a real 0.
export const parseTableCountResponse = (data) => {
  const count = data?.table_count
  if (typeof count !== 'number' || !Number.isInteger(count) || count < 0) return null
  return count
}

// User input: an empty field is not 0 tables.
export const parseTableCountInput = (text) => {
  const trimmed = String(text ?? '').trim()
  if (!/^\d+$/.test(trimmed)) return null
  const count = Number(trimmed)
  if (!Number.isInteger(count) || count < 0 || count > 300) return null
  return count
}
