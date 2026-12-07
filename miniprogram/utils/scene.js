// 桌码 scene 规则（与 H5 桌码并存）：scene 为 URL 编码的 s=<门店ID>&t=<桌号>&c=<桌码>。
// H5 继续用 /m/store/:id?table_code=...；小程序扫码优先，H5 兜底。
function parseScene(options = {}) {
  let raw = options.scene ? decodeURIComponent(options.scene) : ''
  const out = { storeId: options.store_id || options.storeId || '', tableNo: options.table_no || '', tableCode: options.table_code || '' }
  raw.split('&').forEach((pair) => {
    const [k, v] = pair.split('=')
    if (k === 's') out.storeId = v || out.storeId
    if (k === 't') out.tableNo = v || out.tableNo
    if (k === 'c') out.tableCode = v || out.tableCode
  })
  return out
}
function buildScene({ storeId, tableNo, tableCode }) {
  return encodeURIComponent(`s=${storeId}&t=${tableNo || ''}&c=${tableCode || ''}`)
}
module.exports = { parseScene, buildScene }
