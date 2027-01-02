<template>
  <div class="merchant-register">
    <!-- 背景装饰 -->
    <div class="register-bg">
      <div class="logo-area">
        <h1 class="app-name">免费开通商家版</h1>
        <p class="app-desc">注册后基础功能立即使用，无需等待审核</p>
      </div>
    </div>

    <!-- 注册表单 -->
    <div class="register-form">
      <div class="product-choice" role="radiogroup" aria-label="选择产品">
        <button type="button" :class="{active:form.productLine==='shangqing'}" @click="form.productLine='shangqing'"><strong>商擎经营版</strong><span>扫码点单 + AI经营助手</span></button>
        <button type="button" :class="{active:form.productLine==='zhongcaoka'}" @click="form.productLine='zhongcaoka'"><strong>种草卡独立版</strong><span>评价宣传获客，14 天免费试用</span></button>
      </div>
      <van-form @submit="onSubmit">
        <van-cell-group inset>
          <van-field
            v-model="form.phone"
            name="phone"
            label="手机号"
            placeholder="请输入11位手机号"
            maxlength="11"
            type="tel"
            autocomplete="tel"
            inputmode="numeric"
            @update:model-value="form.phone = sanitizeMerchantPhone($event)"
            :rules="[
              { required: true, message: '请输入手机号' },
              { pattern: /^1\d{10}$/, message: '手机号必须为11位数字' }
            ]"
          />
          <van-field
            v-model="form.code"
            name="code"
            label="验证码"
            placeholder="请输入6位验证码"
            maxlength="6"
            type="digit"
            :rules="[
              { required: true, message: '请输入验证码' },
              { pattern: /^\d{6}$/, message: '验证码必须为6位数字' }
            ]"
          >
            <template #button>
              <van-button
                size="small"
                type="primary"
                :loading="sendingCode"
                :disabled="codeCountdown > 0"
                @click="sendCode"
              >
                {{ codeText }}
              </van-button>
            </template>
          </van-field>
          <van-field
            v-model="form.name"
            name="name"
            label="商家名称"
            placeholder="请输入商家名称"
            :rules="[{ required: true, message: '请输入商家名称' }]"
          />
          <van-field
            v-model="form.password"
            :type="showPassword ? 'text' : 'password'"
            name="password"
            autocomplete="new-password"
            class="password-field"
            :right-icon="showPassword ? 'eye-o' : 'closed-eye'"
            @click-right-icon="showPassword = !showPassword"
            label="密码"
            placeholder="请输入密码（至少6位）"
            :rules="[
              { required: true, message: '请输入密码' },
              { validator: (val) => val.length >= 6 || '密码至少6位' }
            ]"
          />
          <van-field
            v-model="form.confirmPassword"
            :type="showConfirmPassword ? 'text' : 'password'"
            name="confirmPassword"
            autocomplete="new-password"
            class="password-field"
            :right-icon="showConfirmPassword ? 'eye-o' : 'closed-eye'"
            @click-right-icon="showConfirmPassword = !showConfirmPassword"
            label="确认密码"
            placeholder="请再次输入密码"
            :rules="[
              { required: true, message: '请确认密码' },
              {
                validator: (val) => val === form.password || '两次密码不一致'
              }
            ]"
          />
        </van-cell-group>


        <label class="terms-row">
          <input v-model="agreedTerms" type="checkbox" />
          <span>我已阅读并同意
            <router-link to="/m/legal/merchant-agreement">《商家服务协议》</router-link>、
            <router-link to="/m/legal/privacy">《隐私政策》</router-link>、
            <router-link to="/m/legal/subscription-rules">《订阅服务规则》</router-link>、
            <router-link to="/m/legal/data-processing">《商家数据处理与委托协议》</router-link>，
            我们提供软件工具，帮你把门店经营管起来；你的门店与顾客数据归你所有，平台只按协议约定为你处理，随时可在设置里查看与管理。</span>
        </label>

        <div class="form-submit">
          <van-button
            round
            block
            type="primary"
            native-type="submit"
            :loading="registerLoading"
            :disabled="!agreedTerms"
          >
            免费开通，立即使用
          </van-button>
        </div>


        <div class="login-link">
          已有账号？
          <router-link to="/m/merchant/login">立即登录</router-link>
        </div>
      </van-form>
    </div>

  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast } from 'vant'
import { merchantRegister, sendMerchantRegisterSMSCode } from '@/api/modules'
import { smsCooldownFromError } from '@/utils/smsCooldown'
import { useSmsCountdown } from '@/utils/useSmsCountdown'
import { isValidMerchantPhone, sanitizeMerchantPhone } from '@/utils/phone'
import { smsSentMessage } from '@/utils/smsDelivery'
import { LEGAL_DOCS_VERSION } from '@/utils/legalDocs'
import { registerSuccessMessage } from '@/utils/productLine'

const router = useRouter()
const route = useRoute()

const form = ref({
  phone: '',
  code: '',
  name: '',
  password: '',
  confirmPassword: '',
  productLine: route.query.product === 'zhongcaoka' ? 'zhongcaoka' : 'shangqing'
})

const registerLoading = ref(false)
const sendingCode = ref(false)
const { countdown: codeCountdown, start: startCodeCountdown } = useSmsCountdown()
const agreedTerms = ref(false)
const showPassword = ref(false)
const showConfirmPassword = ref(false)

const codeText = computed(() => {
  if (codeCountdown.value > 0) {
    return `${codeCountdown.value}s 后重新发送`
  }
  return '发送验证码'
})

async function sendCode() {
  if (sendingCode.value || codeCountdown.value > 0) return
  form.value.phone = sanitizeMerchantPhone(form.value.phone)
  const phone = form.value.phone
  if (!isValidMerchantPhone(phone)) {
    showToast('请先输入正确的11位手机号')
    return
  }

  sendingCode.value = true
  try {
    const smsRes = await sendMerchantRegisterSMSCode({ phone })
    showSuccessToast(smsSentMessage(smsRes))

    startCodeCountdown()
  } catch (e) {
    if (smsCooldownFromError(e)) startCodeCountdown()
    showFailToast(e.response?.data?.message || '发送失败')
  } finally {
    sendingCode.value = false
  }
}

async function onSubmit() {
  if (!agreedTerms.value) {
    showToast('请先阅读并勾选同意商家服务协议、隐私政策、订阅服务规则与数据处理协议')
    return
  }
  // 前端二次校验
  form.value.phone = sanitizeMerchantPhone(form.value.phone)
  if (!isValidMerchantPhone(form.value.phone)) {
    showToast('手机号必须为11位数字')
    return
  }
  if (!/^\d{6}$/.test(form.value.code)) {
    showToast('验证码必须为6位数字')
    return
  }
  if (form.value.password.length < 6) {
    showToast('密码至少6位')
    return
  }
  if (form.value.password !== form.value.confirmPassword) {
    showToast('两次密码不一致')
    return
  }

  registerLoading.value = true
  try {
    const res = await merchantRegister({
      contact_phone: form.value.phone,
      sms_code: form.value.code,
      name: form.value.name,
      password: form.value.password,
      confirm_password: form.value.confirmPassword,
      agreed_terms: agreedTerms.value,
      product_line: form.value.productLine,
      agreement_version: LEGAL_DOCS_VERSION
    })

    showSuccessToast(registerSuccessMessage(form.value.productLine))

    // 注册成功后自动保存 token 并跳转
    localStorage.setItem('merchant_token', res.data.token)
    localStorage.setItem('merchant_profile', JSON.stringify(res.data.user))
    localStorage.setItem('merchant_current', JSON.stringify(res.data.merchant))

    router.replace('/m/merchant/home')
  } catch (e) {
    // 提取后端返回的具体错误信息
    const errMsg = e.response?.data?.message
      || e.message
      || '注册失败，请稍后重试'
    console.error('[注册失败]', e.response?.data || e.message || e)
    showFailToast(errMsg)
  } finally {
    registerLoading.value = false
  }
}

</script>

<style scoped>
.merchant-register {
  min-height: 100vh;
  background: #f7f8fa;
}

.register-bg {
  background: #2563eb;
  padding: 48px 20px 40px;
  color: white;
}

.logo-area {
  text-align: center;
}

.app-name {
  font-size: 24px;
  font-weight: bold;
  margin: 0 0 8px;
}

.app-desc {
  font-size: 14px;
  opacity: 0.9;
  margin: 0;
}

.register-form {
  background: white;
  border-radius: 16px 16px 0 0;
  padding: 24px 16px;
  margin-top: -20px;
  min-height: calc(100vh - 180px);
}

.form-submit {
  padding: 24px 16px 0;
}


.terms-row{display:flex;gap: 8px;align-items:flex-start;margin: 16px 16px 0;padding: 8px 0;min-height:44px;box-sizing:border-box;color:#475569;font-size: 14px;line-height:1.6;cursor:pointer}.terms-row input{flex:none;width:20px;height:20px;margin: 0;accent-color:#2563eb}.terms-row a{color:#2563eb;text-decoration:none}
.agreement {
  text-align: center;
  font-size: 12px;
  color: #999;
  margin-top: 16px;
  padding: 0 16px;
}

.agreement a {
  color: #2563eb;
  text-decoration: none;
}

.login-link {
  text-align: center;
  margin-top: 20px;
  font-size: 14px;
  color: #666;
}

.login-link a {
  color: #2563eb;
  text-decoration: none;
}

.agreement-content {
  padding: 24px;
}

.agreement-content h3 {
  text-align: center;
  margin-bottom: 16px;
}

.agreement-content p {
  font-size: 14px;
  line-height: 1.8;
  color: #666;
}
.product-choice{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin:0 16px 12px}.product-choice button{min-height:64px;border:1px solid var(--sq-border,#e5e7eb);border-radius:16px;background:#fff;text-align:left;padding:12px}.product-choice button.active{border-color:#123a6d;background:#eef4ff}.product-choice strong{display:block;font-size:15px}.product-choice span{font-size:12px;color:#667085}
</style>
