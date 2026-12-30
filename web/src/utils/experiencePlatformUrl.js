// Merchants usually paste the platform's share text, not a bare URL:
// e.g. "复制打开抖音 https://v.douyin.com/xxxx/ 0@: 看看" or a link with
// trailing punctuation. Extract the first pure http/https URL so only a
// clean link is saved; return '' when no usable URL is present.
const URL_PATTERN = /https?:\/\/[^\s<>"'，。；、）】」』]+/i
const TRAILING_JUNK = /[)\].,;:!?，。；：！？、"'」』】]+$/
const SHARE_TAIL = /\d+@[:：].*$/

export function extractPlatformUrl(text) {
  const match = String(text ?? '').match(URL_PATTERN)
  if (!match) return ''
  const candidate = match[0].replace(SHARE_TAIL, '').replace(TRAILING_JUNK, '')
  let parsed
  try {
    parsed = new URL(candidate)
  } catch {
    return ''
  }
  if ((parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || !parsed.hostname.includes('.')) return ''
  if (parsed.username || parsed.password) return ''
  return parsed.href
}
