export const legacyMobileHashToCleanPath = ({ pathname = '', search = '', hash = '' } = {}) => {
  if (!['/mobile.html', '/mobile', '/'].includes(pathname)) return ''
  if (!String(hash).startsWith('#/m/')) return ''
  const cleanPath = String(hash).slice(1)
  if (!search) return cleanPath
  if (!cleanPath.includes('?')) return `${cleanPath}${search}`
  return `${cleanPath}&${String(search).replace(/^\?/, '')}`
}

export const normalizeLegacyMobileHashUrl = (location = window.location, history = window.history) => {
  const cleanPath = legacyMobileHashToCleanPath(location)
  if (!cleanPath) return false
  history.replaceState(history.state, '', cleanPath)
  return true
}

export const pcMobileFallbackUrl = (fullPath = '') => (
  String(fullPath).startsWith('/m/') ? `/mobile.html#${fullPath}` : ''
)
