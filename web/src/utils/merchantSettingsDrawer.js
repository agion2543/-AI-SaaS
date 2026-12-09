import { merchantPcNavEntries } from './navigation.js'
import { merchantEntryAccess } from './merchantSubscriptionState.js'
import { merchantStaffDrawerAccess, merchantStaffSubscriptionSummary } from './merchantStaff.js'

// A-5: merchant PC settings drawer (账号与店铺). Entries reuse the A-1
// registry判定 so drawer, sidebar and route guard cannot disagree.
// infoFetchState is this session's GET /info result: 'loading' | 'success'
// | 'failed'. Cached merchant data (localStorage / authStore initial
// value) never counts as confirmed: account entries and the staff
// subscription summary only render after a successful fetch.
const DRAWER_ENTRY_DEFS = [
  { id: 'profile', label: '商家资料' },
  { id: 'paymentSettings', label: '收款设置' },
  { id: 'subscription', label: '订阅信息' },
  { id: 'staff', label: '店员账号管理' }
]

export const merchantSettingsDrawerEntries = ({ role = '', merchant = {}, infoFetchState = 'loading', now = Date.now() } = {}) => {
  if (infoFetchState !== 'success' || role !== 'merchant_admin') return []
  const entries = []
  for (const def of DRAWER_ENTRY_DEFS) {
    const entry = merchantPcNavEntries.find((item) => item.id === def.id)
    if (!entry) continue
    if (def.id === 'staff') {
      // A-3 gate preserved: only free/active admins, matching the
      // independent staff page and the backend whitelist.
      const access = merchantStaffDrawerAccess({
        isStaff: role === 'merchant_staff',
        merchant,
        subscriptionConfirmed: true,
        now
      })
      if (!access.visible) continue
    } else if (!merchantEntryAccess(entry, { role, merchant, now }).visible) {
      continue
    }
    entries.push({ id: def.id, label: def.label, path: entry.path })
  }
  return entries
}

// A-5: staff read-only subscription summary for the drawer. Plan, status
// and expiry only — never price, payment or renewal actions, and no
// navigation. Rendered only from this session's successful GET /info;
// loading shows a loading state and failure an unavailable state instead
// of presenting cached values as current.
export const merchantStaffSettingsSummary = ({ role = '', merchant = {}, infoFetchState = 'loading', now = Date.now() } = {}) => {
  if (role !== 'merchant_staff') return { state: 'hidden' }
  if (infoFetchState === 'loading') return { state: 'loading' }
  if (infoFetchState !== 'success') return { state: 'unavailable' }
  const summary = merchantStaffSubscriptionSummary(merchant, now)
  let statusText = summary.statusText
  // Merchant-level status wins over subscription wording: a pending or
  // inactive merchant must never read as开通/服务中 (mobile summary
  // semantics stay unchanged; this gate is PC-drawer only).
  if (merchant?.status === 'pending') statusText = '待处理'
  else if (merchant?.status === 'inactive') statusText = '未开通'
  else if (merchant?.status === 'suspended') statusText = '已暂停'
  return {
    state: 'ready',
    planText: summary.planText,
    statusText,
    expiryText: summary.expiryText || '未设置'
  }
}
