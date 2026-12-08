<template>
  <div class="quick-onboarding">
    <PageHeader
      :description="canWrite ? '一次上门按清单完成门店、商品、桌码和收款配置；状态来自系统实际配置，不手工勾选。' : '订阅到期后可只读查看开通状态；修改配置需续费后恢复。'"
    >
      <template #actions>
        <el-button :loading="loading" @click="load">重新检查</el-button>
      </template>
    </PageHeader>

    <el-alert
      v-if="error"
      type="error"
      show-icon
      :closable="false"
      title="开通清单加载失败"
      :description="error"
    >
      <template #default><el-button size="small" plain @click="load">重试</el-button></template>
    </el-alert>

    <section class="summary-card" :class="{ ready: view.readyToOpen }">
      <div>
        <span>必须项完成度</span>
        <strong>{{ view.requiredCompleted }}/{{ view.requiredTotal }}</strong>
        <p>{{ view.readyToOpen ? '必须项已齐全，可以开始扫码点单试点。' : '先补齐未完成的必须项，再让顾客扫码点单。' }}</p>
      </div>
      <el-progress type="circle" :percentage="view.requiredPercent" :width="104" />
      <div class="summary-meta">
        <span>全部清单 {{ view.completed }}/{{ view.total }}（{{ view.percent }}%）</span>
        <span>可选项 {{ view.optionalCompleted }}/{{ view.optionalTotal }}，不影响正常点单</span>
      </div>
    </section>

    <section class="wizard-card" aria-label="入驻初始化向导">
      <div class="wizard-head">
        <div>
          <h2>入驻初始化向导</h2>
          <p>{{ wizard.currentStep ? `下一步：第 ${wizard.currentStep.step} 步 · ${wizard.currentStep.title}` : '四步已完成，可以开始扫码点单。' }}</p>
        </div>
        <el-button v-if="wizard.currentStep" type="primary" @click="openItem(wizard.currentStep)">
          {{ actionLabel(wizard.currentStep) }}
        </el-button>
      </div>
      <el-steps :active="wizard.activeIndex" finish-status="success" align-center>
        <el-step v-for="step in wizard.steps" :key="step.key" :title="step.title" :description="step.status_text" />
      </el-steps>
    </section>

    <section class="checklist-section">
      <div class="section-heading">
        <h2>必须完成</h2>
        <span>缺一项都可能影响顾客点单或付款</span>
      </div>
      <div class="checklist-grid">
        <article v-for="item in view.requiredItems" :key="item.key" class="check-card" :class="{ done: item.completed }">
          <div class="check-card-head">
            <strong>{{ item.title }}</strong>
            <el-tag :type="item.completed ? 'success' : 'warning'">{{ item.status_text }}</el-tag>
          </div>
          <p>{{ item.reason }}</p>
          <el-button :type="item.completed ? 'default' : 'primary'" plain @click="openItem(item)">
            {{ actionLabel(item) }}
          </el-button>
        </article>
      </div>
    </section>

    <section class="checklist-section">
      <div class="section-heading">
        <h2>可选配置</h2>
        <span>按经营需要再开，不阻塞开通</span>
      </div>
      <div class="checklist-grid">
        <article v-for="item in view.optionalItems" :key="item.key" class="check-card" :class="{ done: item.completed }">
          <div class="check-card-head">
            <strong>{{ item.title }}</strong>
            <el-tag :type="item.completed ? 'success' : 'info'">{{ item.status_text }}</el-tag>
          </div>
          <p>{{ item.reason }}</p>
          <el-switch
            v-if="item.key === 'order_alert_sound'"
            :model-value="soundEnabled"
            active-text="开启"
            inactive-text="关闭"
            aria-label="快速开通订单提示音开关"
            @change="setSoundEnabled"
          />
          <el-button v-else plain @click="openItem(item)">{{ actionLabel(item) }}</el-button>
        </article>
      </div>
    </section>

    <el-alert
      type="info"
      show-icon
      :closable="false"
      title="收款边界"
      description="顾客扫的是商家自己的收款码，平台不代收。顾客点“已付款”不等于到账，商家必须核对实际到账后再确认收款。"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import PageHeader from '../../components/design/PageHeader.vue'
import { fetchMerchantQuickOnboarding } from '../../api/modules'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness } from '../../utils/merchantSubscriptionState'
import {
  MERCHANT_ORDER_ALERT_SOUND_EVENT,
  readMerchantOrderAlertSoundPreference,
  writeMerchantOrderAlertSoundPreference
} from '../../utils/merchantOrderAlerts'
import {
  buildMerchantOnboardingWizard,
  buildMerchantQuickOnboardingView,
  merchantQuickOnboardingActionLabel,
  merchantQuickOnboardingActionPath
} from '../../utils/merchantQuickOnboarding'

const router = useRouter()
const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const loading = ref(false)
const error = ref('')
const payload = ref(null)
const soundEnabled = ref(readMerchantOrderAlertSoundPreference(window.localStorage))
const view = computed(() => buildMerchantQuickOnboardingView(payload.value, { soundEnabled: soundEnabled.value }))
const wizard = computed(() => buildMerchantOnboardingWizard(view.value))

const actionLabel = (item) => merchantQuickOnboardingActionLabel(item, { canWrite: canWrite.value })
const openItem = (item) => {
  const path = merchantQuickOnboardingActionPath(item, 'pc')
  if (path) router.push(path)
}
const setSoundEnabled = (enabled) => {
  soundEnabled.value = Boolean(enabled)
  writeMerchantOrderAlertSoundPreference(window.localStorage, soundEnabled.value)
  window.dispatchEvent(new CustomEvent(MERCHANT_ORDER_ALERT_SOUND_EVENT, { detail: { enabled: soundEnabled.value } }))
}
const load = async () => {
  loading.value = true
  error.value = ''
  try {
    const response = await fetchMerchantQuickOnboarding()
    payload.value = response.data
  } catch {
    error.value = '暂时无法确认门店、商品、桌码和收款状态，请检查网络后重试。'
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.quick-onboarding { display: grid; gap: 20px; }
.summary-card { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: 24px; padding: 22px; border: 1px solid var(--border); border-radius: 12px; background: #fff; }
.summary-card.ready { border-color: #bbf7d0; background: #f0fdf4; }
.summary-card span { color: var(--muted); font-size: 13px; }
.summary-card strong { display: block; margin: 6px 0; font-size: 34px; line-height: 1; }
.summary-card p { margin: 0; color: var(--muted); line-height: 1.6; }
.summary-meta { display: grid; gap: 8px; }
.wizard-card { display: grid; gap: 18px; padding: 20px 22px; border: 1px solid var(--border); border-radius: 12px; background: #fff; }
.wizard-head { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
.wizard-head h2 { margin: 0 0 6px; font-size: 18px; }
.wizard-head p { margin: 0; color: var(--muted); }
.checklist-section { display: grid; gap: 12px; }
.section-heading { display: flex; align-items: baseline; gap: 12px; }
.section-heading h2 { margin: 0; font-size: 18px; }
.section-heading span { color: var(--muted); font-size: 13px; }
.checklist-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.check-card { display: grid; align-content: start; gap: 12px; padding: 18px; border: 1px solid var(--border); border-radius: 12px; background: #fff; }
.check-card.done { border-color: #bbf7d0; }
.check-card-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.check-card p { min-height: 44px; margin: 0; color: var(--muted); line-height: 1.6; }
.check-card :deep(.el-button) { justify-self: start; }
@media (max-width: 900px) {
  .summary-card { grid-template-columns: 1fr auto; }
  .summary-meta { grid-column: 1 / -1; }
  .checklist-grid { grid-template-columns: 1fr; }
}
</style>
