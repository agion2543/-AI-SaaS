// Compose only from the dishes and feelings the customer selected.
// Local text assembly, no model call. Templates rotate by a stable hash
// of the selection so drafts read like a person wrote them, while the
// customer can always edit or discard. Nothing here asks for a good
// rating, a follow, or publishing.
const NATURAL_FEELINGS = {
  '口味满意': '味道挺合我口味',
  '口味一般': '味道中规中矩',
  '口味偏淡': '口味偏淡一点',
  '出餐较快': '出餐挺快的',
  '等待较久': '等得有点久',
  '服务友好': '服务态度不错',
  '环境舒适': '环境挺舒服的',
  '味道合口味': '味道挺合我口味',
  '不太合口味': '不太合我的口味',
  '上菜快': '上菜挺快的',
  '不用久等': '不用久等',
  '等得有点久': '等得有点久',
  '服务友好': '服务态度不错',
}

const TEMPLATES = [
  (dishes, feelings) => `这次点了${dishes}${feelings ? `，${feelings}` : ''}。`,
  (dishes, feelings) => `刚吃完${dishes}${feelings ? `，${feelings}` : ''}，记录一下。`,
  (dishes, feelings) => `${dishes}都试了${feelings ? `，${feelings}` : ''}。`,
  (dishes, feelings) => `今天来吃${dishes}${feelings ? `，${feelings}` : ''}。`,
  (dishes, feelings) => `点的${dishes}${feelings ? `，${feelings}` : ''}，就这些。`,
]

function pickTemplate(seedText) {
  let hash = 0
  for (const ch of seedText) hash = (hash * 31 + ch.codePointAt(0)) >>> 0
  return TEMPLATES[hash % TEMPLATES.length]
}

export function makeExperienceDraft(items = [], feelings = [], ownWords = '') {
  const names = items.map(item => { const name = String(item?.name ?? '').trim(); const qty = Number(item?.quantity); return name && Number.isInteger(qty) && qty > 1 ? `${name}×${qty}` : name }).filter(Boolean)
  const chosen = feelings.map(value => String(value).trim()).filter(Boolean)
    .map(value => NATURAL_FEELINGS[value] || value)
  const own = String(ownWords ?? '').trim()
  const parts = []
  if (names.length || chosen.length) {
    const dishes = names.length ? names.join('、') : '这家店'
    parts.push(pickTemplate(names.join('|') + '#' + chosen.join('|'))(dishes, chosen.join('，')))
  }
  if (own) parts.push(own)
  return parts.join('\n').slice(0, 1000)
}
