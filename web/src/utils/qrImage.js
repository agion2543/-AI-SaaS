import { reactive } from 'vue'
import QRCode from 'qrcode'

// 二维码一律在浏览器本地生成，不把收款链接、门店链接等内容发给外部生成服务。
// 生成结果按原文缓存；模板里同步读取时先返回空串，异步生成完成后靠响应式缓存回填重渲染。
const generatedQrImages = reactive({})
const pendingQrImages = new Map()

export const buildQrImage = async (value) => {
  const text = String(value || '').trim()
  if (!text) return ''
  if (Object.prototype.hasOwnProperty.call(generatedQrImages, text)) return generatedQrImages[text]
  if (pendingQrImages.has(text)) return pendingQrImages.get(text)

  const pending = QRCode.toDataURL(text, {
    width: 260,
    margin: 2,
    errorCorrectionLevel: 'M'
  }).then((dataUrl) => {
    generatedQrImages[text] = dataUrl
    return dataUrl
  }).catch(() => {
    // 生成失败（如内容过长）缓存空串，避免每次渲染反复重试；页面保留原有空图状态。
    generatedQrImages[text] = ''
    return ''
  }).finally(() => {
    pendingQrImages.delete(text)
  })

  pendingQrImages.set(text, pending)
  return pending
}

// broken=true 表示原图片 URL 已加载失败，此时把原文重新编码成本地二维码兜底，
// 即使原文本身是 data:image/ 或图片 URL 也不再直返。
export const resolveQrDisplayUrl = (value, broken = false) => {
  const text = String(value || '').trim()
  if (!text) return ''
  if (!broken) {
    if (text.startsWith('data:image/')) return text
    if (/\.(png|jpe?g|webp|gif|svg)(\?.*)?$/i.test(text)) return text
  }
  if (Object.prototype.hasOwnProperty.call(generatedQrImages, text)) return generatedQrImages[text]
  void buildQrImage(text)
  return generatedQrImages[text] || ''
}
