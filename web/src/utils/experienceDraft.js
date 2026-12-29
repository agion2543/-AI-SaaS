// Compose only from the dishes and feelings the customer selected.
export function makeExperienceDraft(items = [], feelings = [], ownWords = '') {
  const names = items.map(item => String(item?.name ?? '').trim()).filter(Boolean)
  const chosen = feelings.map(value => String(value).trim()).filter(Boolean)
  return [
    names.length ? '本次体验了' + names.join('、') + '。' : '',
    chosen.length ? '我的感受是' + chosen.join('、') + '。' : '',
    String(ownWords ?? '').trim(),
  ].filter(Boolean).join('\n').slice(0, 1000)
}
