// M-C-B: mobile settings-page section visibility. Role comes from token
// claims and state from the server-confirmed shared subscription state
// (route guard refresh); this only mirrors backend authorization for
// display — the backend remains the final authority on every API call.
//
// Expired admins keep account self-service the backend already allows
// (view account info, change own password, notification prefs, data-exit
// request, logout) but lose management sections the backend rejects when
// expired (staff management, merchant profile edit, payment config).
// Pending/paused/unknown/error admins gain nothing here: the route guard
// still keeps them out of settings, and if the page ever mounts in those
// states the management sections stay hidden and unrequested. Staff keep
// the M-B1 behaviour unchanged in every state.
export const merchantSettingsAccess = (state = 'unknown', isStaff = false) => {
  const adminManage = !isStaff && (state === 'active' || state === 'free')
  return {
    // Merchant account info block (name/phone/email display): admins only.
    showAccountInfo: !isStaff,
    // Name/phone/email/avatar edit entries: writable admins only; expired
    // admins see the same values read-only.
    canEditProfile: adminManage,
    // Staff account management section + its API calls.
    canManageStaff: adminManage,
    // Payment QR configuration entry.
    showPaymentEntry: adminManage,
    // Data-exit request panel: backend allows expired admins.
    showDataExit: !isStaff,
    // Third-party/marketing authorization revocation inside the data-exit
    // panel: account data-control right, not a paid business function
    // (M-C-B-PATCH-2B). Active/free/expired admins who can reach settings
    // keep it; pending/paused/unknown/error gain nothing here (the guard
    // keeps them out of settings; their narrow entry is the subscription
    // page). Staff never see it.
    showAuthorizationPanel: !isStaff && (state === 'active' || state === 'free' || state === 'expired'),
    // Self-service available to every signed-in role/state that can reach
    // the page: change own password, notification prefs, logout.
    canChangePassword: true,
    showNotifications: true,
    canLogout: true
  }
}
