// Experience dimensions for the share flow. Customers pick keywords that
// match their real experience; neutral and negative options are always
// present. No rating, follow, or publishing is asked for anywhere here.
export const EXPERIENCE_DIMENSIONS = [
  { key: 'taste', label: '口味', hint: '只写这次真实的口味感受', max: 1, keywords: ['味道合口味', '中规中矩', '口味偏淡', '偏重口', '不太合口味'] },
  { key: 'pace', label: '上菜节奏', hint: '只写这次真实的出餐感受', max: 1, keywords: ['上菜快', '不用久等', '节奏刚好', '等得有点久'] },
  { key: 'environment', label: '环境', hint: '只写实际感受到的环境', max: 3, keywords: ['环境舒适', '干净整洁', '座位宽敞', '有点吵', '光线舒服'] },
  { key: 'value', label: '分量价格', hint: '只写实际感受到的分量和价格', max: 3, mutex: [['分量足', '分量一般'], ['价格实惠', '价格偏高']], keywords: ['分量足', '分量一般', '价格实惠', '性价比合适', '价格偏高', '丰俭由人'] },
  { key: 'service', label: '服务', hint: '只写实际感受到的服务', max: 3, keywords: ['服务友好', '响应及时', '态度一般', '介绍耐心'] },
  { key: 'transport', label: '交通停车', hint: '只写这次实际的到达感受', max: 2, keywords: ['位置好找', '停车方便', '停车不太方便', '地铁可达'] },
  { key: 'scene', label: '适合场景', hint: '按这次实际同行情况选', max: 2, keywords: ['适合聚餐', '适合一人食', '适合带娃', '适合请客', '不太适合久坐'] },
]

export function dimensionByKey(key) {
  return EXPERIENCE_DIMENSIONS.find(d => d.key === key) || EXPERIENCE_DIMENSIONS[0]
}

// Toggle a keyword inside one dimension selection. Single-choice
// dimensions replace; multi-choice respect max and mutex pairs replace
// each other. Returns a new array, or null when the max blocks adding.
export function toggleDimensionKeyword(dimension, selected, keyword) {
  const current = Array.isArray(selected) ? selected : []
  if (current.includes(keyword)) return current.filter(item => item !== keyword)
  if (dimension.max === 1) return [keyword]
  let next = current
  for (const pair of dimension.mutex || []) {
    if (pair.includes(keyword)) next = next.filter(item => !pair.includes(item))
  }
  if (next.length >= dimension.max) return null
  return [...next, keyword]
}
