export const merchantProfileRole = (storage) => {
  try {
    return JSON.parse(storage?.getItem('merchant_profile') || 'null')?.role || ''
  } catch {
    return ''
  }
}

export const isMerchantStaff = (storage) => merchantProfileRole(storage) === 'merchant_staff'

export const merchantStaffMobileAllowed = (path) => (
  path === '/m/merchant/home' ||
  path === '/m/merchant/orders' ||
  path.startsWith('/m/merchant/orders/') ||
  path === '/m/merchant/table-board' ||
  path === '/m/merchant/coupons' ||
  path === '/m/merchant/mine' ||
  path === '/m/merchant/settings'
)

export const merchantStaffPCAllowed = (path) => (
  path === '/merchant/orders' ||
  path.startsWith('/merchant/orders/') ||
  path === '/merchant/table-board' ||
  path === '/merchant/coupons'
)
