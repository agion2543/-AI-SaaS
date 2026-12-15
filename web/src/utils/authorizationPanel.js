// M-C-B-PATCH-2B: authorization panel load/revoke state machine, shared
// by every AuthorizationPanel mount (PC profile, H5 settings, PC/H5
// subscription pages) so there is exactly one revocation logic.
//
// Credibility rules: a failed list load is an explicit error state with
// retry, never a silent empty list; a refresh failure after a successful
// load (including right after a successful revoke) keeps the previous
// rows, marks them stale, and blocks further revokes until a retry
// succeeds, so unconfirmed data is never presented as the latest state.
export const authorizationSyncLabel = (item = {}) => ({
  link_enabled: '链接已启用（未接入数据同步）',
  stopped: '已撤销，撤销记录已留存',
  not_connected: '未接入',
  not_opened: '未开通'
}[item.sync_status] || '其他状态')

export const createAuthorizationPanelState = () => ({
  rows: [],
  loading: false,
  loaded: false,
  loadError: '',
  stale: false,
  acting: false,
  message: ''
})

export const createAuthorizationPanelController = (state, { fetchList, revoke, confirmText }) => {
  const load = async () => {
    if (state.loading) return false
    state.loading = true
    try {
      const res = await fetchList()
      const list = res?.data?.list
      if (!Array.isArray(list)) throw new Error('授权列表响应格式异常')
      state.rows = list
      state.loaded = true
      state.loadError = ''
      state.stale = false
      return true
    } catch {
      state.loadError = '授权列表加载失败，请重试。'
      if (state.loaded) state.stale = true
      else state.rows = []
      return false
    } finally {
      state.loading = false
    }
  }

  const revokeItem = async (item) => {
    if (state.acting || state.loading || !state.loaded || state.stale) return false
    const text = confirmText(item)
    if (text !== '撤销授权') return false
    state.acting = true
    state.message = ''
    try {
      await revoke({ channel: item.channel, confirm_text: text })
    } catch (err) {
      state.message = err?.response?.data?.message || '撤销失败，请重试'
      state.acting = false
      return false
    }
    state.acting = false
    const refreshed = await load()
    state.message = refreshed
      ? '授权已撤销，记录已留存。'
      : '授权已撤销，但列表刷新失败；以下为撤销前的列表，可能不是最新状态，请重试刷新。'
    return true
  }

  return { load, revokeItem }
}
