<template>
  <div v-if="visible" class="legal-reconsent" role="dialog" aria-modal="true" aria-label="协议更新重新同意">
    <div class="legal-reconsent__card">
      <strong>协议已更新，请重新确认</strong>
      <p>《商家服务协议》《隐私政策》《订阅服务规则》《商家数据处理与委托协议》已更新至 {{ LEGAL_DOCS_VERSION }}。涉及费用、责任或数据处理等重大变更时，需商家重新阅读并同意后继续使用；不同意可申请注销或数据退出。</p>
      <p class="legal-reconsent__links">
        <router-link :to="legalPath('merchant-agreement')">商家服务协议</router-link>
        <router-link :to="legalPath('privacy')">隐私政策</router-link>
        <router-link :to="legalPath('subscription-rules')">订阅服务规则</router-link>
        <router-link :to="legalPath('data-processing')">数据处理协议</router-link>
      </p>
      <label class="legal-reconsent__check">
        <input v-model="agreed" type="checkbox" />
        <span>我已阅读并同意最新版上述文件</span>
      </label>
      <p v-if="error" class="legal-reconsent__error">{{ error }}</p>
      <button type="button" :disabled="!agreed || submitting" @click="submit">{{ submitting ? '提交中…' : '同意并继续' }}</button>
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { fetchMerchantLegalConsent, reagreeMerchantLegalTerms } from '../api/modules'
import { LEGAL_DOCS_VERSION } from '../utils/legalDocs'
import { isMerchantStaffByToken } from '../utils/merchantStaff'

const route = useRoute()
const visible = ref(false)
const agreed = ref(false)
const submitting = ref(false)
const error = ref('')
const legalPath = (doc) => (route.path.startsWith('/m/') ? `/m/legal/${doc}` : `/legal/${doc}`)

onMounted(async () => {
  if (isMerchantStaffByToken(window.localStorage) || !localStorage.getItem('merchant_token')) return
  try {
    const res = await fetchMerchantLegalConsent()
    visible.value = Boolean(res.data?.consent?.needs_reconsent)
  } catch {
    // Consent check failure must not fabricate consent; retry next entry.
  }
})

const submit = async () => {
  submitting.value = true
  error.value = ''
  try {
    await reagreeMerchantLegalTerms({ agreed_terms: true, agreement_version: LEGAL_DOCS_VERSION })
    visible.value = false
  } catch (err) {
    error.value = err?.response?.data?.message || '提交失败，请重试'
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.legal-reconsent{position:fixed;inset:0;z-index:3100;display:grid;place-items:center;background:rgba(15,23,42,.5);padding:20px;box-sizing:border-box}
.legal-reconsent__card{width:min(480px,100%);background:#fff;border-radius:12px;padding:22px;color:#172b4d;box-sizing:border-box}
.legal-reconsent__card p{color:#475569;line-height:1.75;font-size:14px}
.legal-reconsent__links{display:flex;flex-wrap:wrap;gap:12px}
.legal-reconsent__links a{color:#2563eb;font-size:13px;text-decoration:none}
.legal-reconsent__check{display:flex;gap:8px;align-items:flex-start;font-size:14px;margin:14px 0}
.legal-reconsent__error{color:#dc2626!important}
.legal-reconsent__card button{width:100%;border:0;border-radius:8px;background:#2563eb;color:#fff;padding:11px 18px;cursor:pointer}
.legal-reconsent__card button:disabled{background:#94a3b8;cursor:not-allowed}
</style>
