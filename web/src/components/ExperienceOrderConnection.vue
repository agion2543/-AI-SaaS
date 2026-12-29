<template>
  <section class="connection">
    <h2>外部收银订单接入</h2>
    <p>配置本店订单字段，外部系统可向商擎导入订单快照。</p>
    <p v-if="loading">正在读取接入配置…</p>
    <template v-else>
      <label>来源名称<input v-model.trim="mapping.provider" placeholder="例如：门店收银系统" /></label>
      <label>金额单位
        <select v-model="mapping.money_unit"><option value="yuan">元</option><option value="cents">分</option></select>
      </label>
      <details open>
        <summary>订单字段路径</summary>
        <label v-for="field in fields" :key="field.key">{{ field.label }}
          <input v-model.trim="mapping[field.key]" :placeholder="field.example" />
        </label>
      </details>
      <p>菜品字段路径相对于每一条菜品。订单时间使用带时区的 RFC3339 格式。</p>
      <button :disabled="busy" @click="save">保存字段映射</button>
      <details>
        <summary>手动导入订单</summary>
        <p>导入会保存订单快照。相同来源和订单编号重复导入时保留首次记录。</p>
        <textarea v-model="payload" rows="10" aria-label="外部订单 JSON"></textarea>
        <button :disabled="busy || !configured" @click="importOrder">导入此订单</button>
      </details>
      <p v-if="message" role="status">{{ message }}</p>
      <a v-if="shareUrl" :href="shareUrl" target="_blank" rel="noopener noreferrer">预览订单分享页</a>
      <p>外部系统向 <code>POST /api/v1/merchant/experience-share/orders/import</code> 提交门店编号和订单对象。</p>
    </template>
  </section>
</template>

<script setup>
import { ref, watch } from 'vue'
import { fetchExperienceOrderMapping, saveExperienceOrderMapping, importExperienceOrder } from '@/api/modules'
const props = defineProps({ storeId: { type: Number, required: true } })
const defaults = () => ({
  provider: '', money_unit: 'yuan', order_ref: 'order_no', ordered_at: 'ordered_at',
  total: 'total', items: 'items', item_name: 'name', item_quantity: 'quantity',
  item_price: 'unit_price', item_amount: 'amount',
})
const fields = [
  { key: 'order_ref', label: '订单编号', example: 'order_no' },
  { key: 'ordered_at', label: '下单时间', example: 'ordered_at' },
  { key: 'total', label: '订单总金额', example: 'total' },
  { key: 'items', label: '菜品列表', example: 'items' },
  { key: 'item_name', label: '菜品名称', example: 'name' },
  { key: 'item_quantity', label: '菜品数量', example: 'quantity' },
  { key: 'item_price', label: '菜品单价', example: 'unit_price' },
  { key: 'item_amount', label: '菜品行金额', example: 'amount' },
]
const mapping = ref(defaults())
const payload = ref(JSON.stringify({
  order_no: '请替换为实际订单编号', ordered_at: '2026-12-29T12:30:00+08:00', total: 38,
  items: [{ name: '牛肉面', quantity: 2, unit_price: 19, amount: 38 }],
}, null, 2))
const loading = ref(true)
const busy = ref(false)
const configured = ref(false)
const message = ref('')
const shareUrl = ref('')
let version = 0
watch(() => props.storeId, async id => {
  const current = ++version
  loading.value = true
  configured.value = false
  message.value = ''
  shareUrl.value = ''
  mapping.value = defaults()
  try {
    const res = await fetchExperienceOrderMapping(id)
    if (current !== version) return
    if (res?.data?.configured) {
      mapping.value = { ...defaults(), ...res.data.connection.mapping }
      configured.value = true
    }
  } catch { if (current === version) message.value = '读取接入配置失败。' }
  finally { if (current === version) loading.value = false }
}, { immediate: true })
async function save() {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    await saveExperienceOrderMapping({ store_id: props.storeId, mapping: mapping.value })
    configured.value = true
    message.value = '字段映射已保存。'
  } catch (err) { message.value = err.response?.data?.message || '保存失败，请检查映射。' }
  finally { busy.value = false }
}
async function importOrder() {
  if (busy.value || !configured.value) return
  shareUrl.value = ''
  let order
  try {
    order = JSON.parse(payload.value)
    if (!order || Array.isArray(order) || typeof order !== 'object') throw new Error()
  } catch { message.value = '请填写有效的订单 JSON 对象。'; return }
  busy.value = true
  try {
    const res = await importExperienceOrder({ store_id: props.storeId, order })
    const code = res?.data?.order?.share_code
    if (code) shareUrl.value = window.location.origin + '/m/experience-order/' + code
    message.value = res?.data?.created ? '订单已导入。' : '已存在该订单，返回首次记录。'
  } catch (err) { message.value = err.response?.data?.message || '导入失败，请检查订单数据。' }
  finally { busy.value = false }
}
</script>

<style scoped>
.connection{margin:12px;padding:15px;border:1px solid #dce5f2;border-radius:16px;background:white;display:grid;gap:10px;color:#172b4d}
h2,p{margin:0}p,summary,label{font-size:13px;line-height:1.6}p{color:#64748b}
label,details{display:grid;gap:6px}summary{cursor:pointer;font-weight:600}
input,select,textarea{box-sizing:border-box;width:100%;padding:9px;border:1px solid #cbd5e1;border-radius:8px;font:inherit}
button{justify-self:start;padding:9px 14px;border:0;border-radius:9px;background:#245ee5;color:white}button:disabled{opacity:.5}
code{overflow-wrap:anywhere}
</style>
