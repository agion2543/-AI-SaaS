// 商家默认标识：内联 SVG 首字头像，不依赖外部占位图服务。
function escapeXml(value) {
return String(value).replace(/[<>&'"]/g, (char) => ({
'<': '&lt;', '>': '&gt;', '&': '&amp;', "'": '&apos;', '"': '&quot;'
}[char]))
}

export function merchantInitial(name) {
const cleaned = String(name || '').replace(/^/, '').trim()
return Array.from(cleaned)[0] || '商'
}

export function merchantAvatarDataUri(name) {
const initial = escapeXml(merchantInitial(name))
const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96" viewBox="0 0 96 96"><rect width="96" height="96" rx="24" fill="#2563eb"/><text x="48" y="62" text-anchor="middle" font-family="PingFang SC, Microsoft YaHei, sans-serif" font-size="42" font-weight="700" fill="#ffffff">${initial}</text></svg>`
return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
}

export const DEFAULT_MERCHANT_LOGO = merchantAvatarDataUri('商擎')
