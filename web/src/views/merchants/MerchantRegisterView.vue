<template>
  <div class="register-shell">
    <section class="page-card register-card">
      <div class="eyebrow">免费开通</div>
      <h1>注册商家账号</h1>
      <p>注册成功即免费开通基础版，可立即配置门店、商品、桌台并处理扫码订单；增长功能按需升级。</p>

      <el-form label-position="top">
        <el-form-item label="商家名称">
          <el-input v-model="form.name" placeholder="请输入店铺或企业名称" maxlength="80" />
        </el-form-item>
        <el-form-item label="联系人手机号">
          <el-input v-model="form.contact_phone" name="merchant_phone" autocomplete="tel" inputmode="numeric" placeholder="请输入 11 位手机号" maxlength="11" @input="form.contact_phone = sanitizeMerchantPhone(form.contact_phone)" />
        </el-form-item>
        <el-form-item label="短信验证码">
          <div class="code-row">
            <el-input v-model="form.sms_code" placeholder="请输入 6 位验证码" maxlength="6" />
            <el-button :disabled="codeCountdown > 0 || sendingCode" :loading="sendingCode" @click="sendCode">
              {{ codeCountdown > 0 ? `${codeCountdown}s 后重发` : '发送验证码' }}
            </el-button>
          </div>
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="form.password" autocomplete="new-password" type="password" show-password placeholder="至少 6 位" />
        </el-form-item>
        <el-form-item label="确认密码">
          <el-input v-model="form.confirm_password" autocomplete="new-password" type="password" show-password placeholder="再次输入密码" />
        </el-form-item>
        <label class="terms-row">
          <input v-model="agreedTerms" type="checkbox" />
          <span>我已阅读并同意
            <router-link to="/legal/merchant-agreement" target="_blank">《商家服务协议》</router-link>、
            <router-link to="/legal/privacy" target="_blank">《隐私政策》</router-link>、
            <router-link to="/legal/subscription-rules" target="_blank">《订阅服务规则》</router-link>、
            <router-link to="/legal/data-processing" target="_blank">《商家数据处理与委托协议》</router-link>，
            知悉本平台提供 SaaS 软件工具服务，门店经营责任由我方自行承担。</span>
        </label>
        <el-button type="primary" size="large" :loading="submitting" :disabled="!agreedTerms" class="full-button" @click="submit">
          免费开通，立即使用
        </el-button>
        <el-button text class="full-button login-link" @click="router.push('/merchant/login')">
          已有账号，返回登录
        </el-button>
      </el-form>
    </section>
  </div>
</template>

<script setup>
import { onBeforeUnmount, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { merchantRegister, sendMerchantRegisterSMSCode } from '../../api/modules'
import { SMS_COOLDOWN_SECONDS, smsCooldownFromError } from '../../utils/smsCooldown'
import { isValidMerchantPhone, sanitizeMerchantPhone } from '../../utils/phone'
import { smsSentMessage } from '../../utils/smsDelivery'
import { LEGAL_DOCS_VERSION } from '../../utils/legalDocs'

const router = useRouter()
const submitting = ref(false)
const agreedTerms = ref(false)
const sendingCode = ref(false)
const codeCountdown = ref(0)
let timer = null

const form = reactive({
  name: '',
  contact_phone: '',
  sms_code: '',
  password: '',
  confirm_password: ''
})

const validPhone = () => isValidMerchantPhone(form.contact_phone)

const startCountdown = () => {
  codeCountdown.value = SMS_COOLDOWN_SECONDS
  timer = window.setInterval(() => {
    codeCountdown.value -= 1
    if (codeCountdown.value <= 0) {
      window.clearInterval(timer)
      timer = null
    }
  }, 1000)
}

const sendCode = async () => {
  if (!validPhone()) {
    ElMessage.warning('请输入 11 位有效手机号')
    return
  }
  sendingCode.value = true
  try {
    const smsRes = await sendMerchantRegisterSMSCode({ phone: form.contact_phone.trim() })
    ElMessage.success(smsSentMessage(smsRes))
    startCountdown()
  } catch (err) {
    if (smsCooldownFromError(err)) startCountdown()
    ElMessage.error(err.response?.data?.message || '验证码发送失败')
  } finally {
    sendingCode.value = false
  }
}

const submit = async () => {
  if (!agreedTerms.value) {
    ElMessage.warning('请先阅读并勾选同意商家服务协议、隐私政策、订阅服务规则与数据处理协议')
    return
  }
  if (!form.name.trim()) {
    ElMessage.warning('请输入商家名称')
    return
  }
  if (!validPhone()) {
    ElMessage.warning('请输入 11 位有效手机号')
    return
  }
  if (!/^\d{6}$/.test(form.sms_code.trim())) {
    ElMessage.warning('请输入 6 位短信验证码')
    return
  }
  if (form.password.length < 6) {
    ElMessage.warning('密码至少 6 位')
    return
  }
  if (form.password !== form.confirm_password) {
    ElMessage.warning('两次输入的密码不一致')
    return
  }

  submitting.value = true
  try {
    await merchantRegister({
      name: form.name.trim(),
      contact_phone: form.contact_phone.trim(),
      sms_code: form.sms_code.trim(),
      password: form.password,
      confirm_password: form.confirm_password,
      agreed_terms: agreedTerms.value,
      agreement_version: LEGAL_DOCS_VERSION
    })
    await ElMessageBox.alert('注册成功，基础免费版已开通，可立即登录使用', '注册成功', {
      confirmButtonText: '去登录',
      type: 'success'
    })
    router.push('/merchant/login')
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '注册失败')
  } finally {
    submitting.value = false
  }
}

onBeforeUnmount(() => {
  if (timer) {
    window.clearInterval(timer)
  }
})
</script>

<style scoped>
.register-shell {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
  background: #f4f8fc;
}

.register-card {
  width: min(520px, 100%);
  padding: 30px;
}

.eyebrow {
  color: var(--brand);
  font-size: 12px;
  font-weight: 900;
  letter-spacing: 0.16em;
}

h1 {
  margin: 8px 0;
  font-size: 34px;
}

p {
  margin: 0 0 22px;
  color: var(--muted);
  line-height: 1.7;
}

.code-row {
  display: grid;
  grid-template-columns: 1fr 128px;
  gap: 10px;
  width: 100%;
}

.full-button {
  width: 100%;
}

.terms-row{display:flex;gap:8px;align-items:flex-start;margin:4px 0 14px;color:#475569;font-size:13px;line-height:1.6}.terms-row input{margin-top:3px}.terms-row a{color:#2563eb;text-decoration:none}
.login-link {
  margin-top: 10px;
}

@media (max-width: 560px) {
  .code-row {
    grid-template-columns: 1fr;
  }
}
</style>
