// System-config completeness rules (1-2G-A P1-2).
// The backend filters platform-payment keys out of GET /admin/configs for
// non-super-admins, so the required key set depends on role: ordinary
// site config for everyone, payment keys only for super-admin. A form may
// only unlock when every required key for the current role was actually
// returned with a string value (empty string is a legitimate unset QR
// code; a missing key or non-string value is an incomplete load).
export const ORDINARY_CONFIG_KEYS = ['site_name', 'filing_info', 'notice']
export const PLATFORM_PAYMENT_CONFIG_KEYS = [
  'payment_gateway',
  'platform_alipay_qr_code',
  'platform_wechat_qr_code',
  'platform_subscription_note'
]

export function requiredConfigKeys(isSuperAdmin) {
  return isSuperAdmin
    ? [...ORDINARY_CONFIG_KEYS, ...PLATFORM_PAYMENT_CONFIG_KEYS]
    : [...ORDINARY_CONFIG_KEYS]
}

export function validateConfigList(list, isSuperAdmin) {
  if (!Array.isArray(list)) return { ok: false, missing: requiredConfigKeys(isSuperAdmin), values: {} }
  const values = {}
  for (const item of list) {
    if (item && typeof item.config_key === 'string' && typeof item.config_value === 'string') {
      values[item.config_key] = item.config_value
    }
  }
  const missing = requiredConfigKeys(isSuperAdmin).filter((key) => !(key in values))
  return { ok: missing.length === 0, missing, values }
}

export const MAINTENANCE_NOTICE_FIELDS = [
  'published', 'title', 'window_start', 'window_end', 'expected_impact', 'preparation'
]

export function validateMaintenanceNotice(data) {
  if (!data || typeof data !== 'object') return { ok: false, missing: [...MAINTENANCE_NOTICE_FIELDS] }
  const missing = MAINTENANCE_NOTICE_FIELDS.filter((field) => {
    if (field === 'published') return typeof data[field] !== 'boolean'
    return typeof data[field] !== 'string'
  })
  return { ok: missing.length === 0, missing }
}
