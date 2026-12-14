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

// The payment-config endpoint always returns a full MerchantPaymentConfig
// on success: an unconfigured merchant gets a default-shaped config
// (merchant_id set, channel/mode/status/audit_status defaulted, account and
// QR fields empty). A payload missing those identity/state fields, or with
// wrong types, cannot be trusted as a successfully read config — treating
// e.g. { config: {} } as "unconfigured" would let a save overwrite the real
// configuration. Empty account/QR strings stay valid (not yet configured).
const PAYMENT_CONFIG_STRING_FIELDS = [
  'account_name', 'account_no', 'alipay_qr_code', 'wechat_qr_code',
  'app_id', 'audit_remark', 'contact_phone', 'remark'
]
export const parsePaymentConfigResponse = (data) => {
  const config = data?.config
  if (!config || typeof config !== 'object' || Array.isArray(config)) return null
  if (!Number.isInteger(config.merchant_id) || config.merchant_id <= 0) return null
  if (config.id !== undefined && (!Number.isInteger(config.id) || config.id < 0)) return null
  if (typeof config.channel !== 'string' || !config.channel.trim()) return null
  if (typeof config.mode !== 'string' || !config.mode.trim()) return null
  if (config.status !== 'enabled' && config.status !== 'disabled') return null
  if (!['pending', 'approved', 'rejected'].includes(config.audit_status)) return null
  for (const field of PAYMENT_CONFIG_STRING_FIELDS) {
    if (config[field] !== undefined && typeof config[field] !== 'string') return null
  }
  return config
}

// Single-flight guard for QR-code uploads: at most one upload may run at a
// time across both channels, so a finishing upload can never clear the
// state of another still-running upload and prematurely re-enable saving.
export const createQrUploadGuard = () => ({
  activeKey: '',
  get busy() {
    return this.activeKey !== ''
  },
  begin(key) {
    if (this.activeKey) return false
    this.activeKey = key
    return true
  },
  end(key) {
    if (this.activeKey !== key) return false
    this.activeKey = ''
    return true
  }
})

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
