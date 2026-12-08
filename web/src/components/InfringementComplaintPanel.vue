<template>
  <section class="infringement-panel">
    <button type="button" class="infringement-panel__toggle" @click="open = !open">侵权投诉</button>
    <div v-if="open" class="infringement-panel__body">
      <p>提交后由平台人工审核，不是自动下架：平台会先核验权属材料并通知商家，必要时临时下架或限制展示，商家可提交申诉材料，处置结果将回复投诉人。</p>
      <label>权利类型
        <select v-model="form.right_type">
          <option value="copyright">著作权</option>
          <option value="trademark">商标权</option>
          <option value="portrait">肖像权</option>
          <option value="patent">专利权</option>
          <option value="other">其他权利</option>
        </select>
      </label>
      <label>联系方式（手机号或邮箱）
        <input v-model="form.contact" maxlength="120" placeholder="用于核验与回复处置结果" />
      </label>
      <label>被投诉内容
        <input v-model="form.target" maxlength="200" placeholder="商品 / 图片 / 文案名称" />
      </label>
      <label>说明（可选）
        <textarea v-model="form.description" rows="2" maxlength="500" placeholder="可填写权属说明，证明材料由客服联系补充"></textarea>
      </label>
      <button type="button" :disabled="submitting || !form.contact.trim() || !form.target.trim()" @click="submit">{{ submitting ? '提交中…' : '提交人工审核' }}</button>
      <p v-if="message" class="infringement-panel__msg">{{ message }}</p>
    </div>
  </section>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { createInfringementComplaint } from '../api/modules'

const props = defineProps({ storeId: { type: [Number, String], required: true } })
const open = ref(false)
const form = reactive({ right_type: 'copyright', contact: '', target: '', description: '' })
const submitting = ref(false)
const message = ref('')
const submit = async () => {
  submitting.value = true
  message.value = ''
  try {
    const res = await createInfringementComplaint({
      store_id: Number(props.storeId),
      right_type: form.right_type,
      contact: form.contact.trim(),
      target: form.target.trim(),
      description: form.description.trim()
    })
    message.value = res.data?.complaint?.note || '投诉已提交人工审核。'
    form.target = ''
    form.description = ''
  } catch (err) {
    message.value = err?.response?.data?.message || '提交失败，请重试'
  } finally { submitting.value = false }
}
</script>

<style scoped>
.infringement-panel{color:#94a3b8;font-size:11px;text-align:center}
.infringement-panel__toggle{background:none;border:0;color:#94a3b8;font-size:11px;padding:2px 0;cursor:pointer}
.infringement-panel__body{text-align:left;margin-top:8px;background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:14px;display:grid;gap:10px;box-sizing:border-box}
.infringement-panel__body p{margin:0;color:#5b6b82;line-height:1.6}
.infringement-panel__body label{display:grid;gap:6px}
.infringement-panel__body select,.infringement-panel__body input,.infringement-panel__body textarea{border:1px solid #cbd5e1;border-radius:8px;padding:9px 10px;font-size:14px;box-sizing:border-box;width:100%}
.infringement-panel__body button{justify-self:start;background:#2563eb;color:#fff;border:0;border-radius:8px;padding:9px 16px;font-size:14px;cursor:pointer}
.infringement-panel__body button:disabled{opacity:.5;cursor:not-allowed}
</style>
