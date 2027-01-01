import { recordPublicExperienceEvent } from '@/api/modules'

const labels = { dianping: '大众点评', douyin: '抖音', red: '小红书', meituan: '美团', kuaishou: '快手', gaode: '高德地图' }
export const platformMarks = { dianping: '评', douyin: '抖', red: '红', meituan: '团', kuaishou: '快', gaode: '高' }
export function experiencePlatforms(platforms = []) {
  return (Array.isArray(platforms) ? platforms : [])
    .filter(p => labels[p.key] && /^https?:\/\//i.test(p.url || ''))
    .map(p => ({ ...p, label: labels[p.key] }))
}

export function createExperienceActions(getStoreId, source = 'table') {
  async function record(event) {
    const id = getStoreId()
    if (!id) return
    try {
      await recordPublicExperienceEvent(id, { type: event.type, platform: event.platformKey || '', source })
    } catch { /* The share flow remains usable when a count cannot be recorded. */ }
  }
  function onEvent(event) {
    if (event.type !== 'platform_clicked') void record(event)
  }
  let opening = false
  async function openPlatform(platform) {
    if (opening || !experiencePlatforms([platform]).length) return
    opening = true
    await Promise.race([
      record({ type: 'platform_clicked', platformKey: platform.key }),
      new Promise(resolve => setTimeout(resolve, 1200)),
    ])
    window.location.assign(platform.url)
    setTimeout(() => { opening = false }, 1500)
  }
  return { onEvent, openPlatform, recordEntry: () => record({ type: 'entry_viewed' }) }
}
