<template>
  <div class="ai-page">
    <PageHeader description="营销工具：不聊天，问经营问题请用手机端 AI 经营助手；这里看本店数据，给可执行动作，生成活动草稿待你确认发布，再到经营看板回看扫码、领券、下单与核销。不承诺获客，不直接做图或做视频。">
      <template #actions>
        <el-button plain @click="load">刷新分析</el-button>
        <el-button type="primary" :disabled="!canUseAI || aiBusy" :loading="copyLoading" @click="generateMarketingCopy('referral_poster')">生成海报文案</el-button>
        <el-button plain :disabled="!canUseAI || aiBusy" :loading="videoLoading" @click="generateVideoScript">生成短视频脚本</el-button>
      </template>
    </PageHeader>

    <AiFirstNotice />
    <DiagnosisDisclaimer />

    <section class="page-card">
      <div class="quota-strip" :class="quotaDisplayStatus">
        <span>本周 AI 用量</span>
        <strong v-if="quotaState === 'loaded'">{{ animatedQuota }}%</strong>
        <strong v-else>—</strong>
        <small v-if="quotaState === 'loaded'">已用 · 每周刷新</small>
        <small v-else>{{ quotaState === 'loading' ? '额度加载中' : '额度暂不可确认' }}</small>
        <div class="quota-progress"><i :style="{ width: quotaPercent + '%' }"></i></div>
        <p>{{ quotaHint }}</p>
        <el-button v-if="quotaState === 'error'" type="primary" plain :loading="quotaLoading" @click="load">重试额度查询</el-button>
        <el-button v-else-if="quotaExhausted" type="primary" plain @click="router.push('/merchant/subscription')">查看订阅额度</el-button>
      </div>
    </section>

    <section v-if="aiError.visible" class="ai-error-card">
      <div>
        <span>{{ aiError.title }}</span>
        <strong>{{ aiError.message }}</strong>
        <p>{{ aiError.suggestion }}</p>
      </div>
      <div class="ai-error-actions">
        <el-button v-if="quotaExhausted" type="primary" @click="router.push('/merchant/subscription')">升级/续费套餐</el-button>
        <el-button v-else-if="aiError.retryable" type="primary" :disabled="!canUseAI || aiBusy" :loading="copyLoading || videoLoading" @click="retryLastAI">{{ aiError.unknown ? '使用原编号确认结果' : '重新生成' }}</el-button>
        <el-button plain @click="load">刷新用量</el-button>
        <el-button text @click="aiError.visible = false">知道了</el-button>
      </div>
    </section>

    <section v-if="scenarioContext.visible" class="scenario-context">
      <div>
        <span>{{ scenarioContext.label }}</span>
        <strong>{{ scenarioContext.title }}</strong>
        <p>{{ scenarioContext.desc }}</p>
      </div>
        <el-button type="primary" :disabled="!canUseAI || aiBusy" :loading="scenarioContext.loading" @click="runCurrentScenario">
        {{ scenarioContext.button }}
      </el-button>
    </section>


    <section class="workbench-grid">
      <div class="studio-row">
        <div class="panel-card generator-card">
          <div class="section-head">
            <div>
              <h2>{{ studioConfig.title }}</h2>
              <p>{{ studioConfig.description }}</p>
            </div>
          </div>
          <el-form label-position="top" class="studio-form">
            <div class="form-row">
              <el-form-item :label="studioConfig.scenarioLabel">
                <el-select v-model="copyForm.scenario">
                  <el-option
                    v-for="option in studioConfig.scenarioOptions"
                    :key="option.value"
                    :label="option.label"
                    :value="option.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item :label="studioConfig.audienceLabel">
                <el-select v-model="copyForm.customer_tag">
                  <el-option label="新顾客" value="new_customer" />
                  <el-option label="复购顾客" value="repeat_customer" />
                  <el-option label="沉睡顾客" value="dormant_customer" />
                  <el-option label="高价值顾客" value="high_value_customer" />
                  <el-option label="附近潜在顾客" value="nearby_customer" />
                </el-select>
              </el-form-item>
            </div>
            <el-form-item :label="studioConfig.subjectLabel">
              <el-input v-model="copyForm.product_name" maxlength="120" show-word-limit :placeholder="studioConfig.subjectPlaceholder" />
            </el-form-item>
            <el-form-item :label="studioConfig.goalLabel">
              <el-input v-model="copyForm.goal" type="textarea" :rows="3" maxlength="500" show-word-limit />
            </el-form-item>
            <div class="form-actions">
              <el-button type="primary" :disabled="!canUseAI || aiBusy" :loading="copyLoading" @click="generateMarketingCopy()">{{ studioConfig.primaryAction }}</el-button>
              <!-- Rule-template draft (no model call, no AI quota): only the shared in-flight lock applies, to avoid duplicate draft rows. -->
              <el-button v-if="studioConfig.showDraftButton" :disabled="aiBusy" :loading="generating" @click="generateDraft()">生成模板活动草稿</el-button>
            </div>
          </el-form>
        </div>

        <div class="panel-card result-card">
          <div class="section-head compact">
            <div>
              <h2>生成结果</h2>
              <p v-if="aiResult.content">草稿待发布：先编辑确认，再填入活动或海报设置。<span v-if="aiResultMeta.scenario">生成场景：{{ scenarioLabel(aiResultMeta.scenario) }} · {{ aiResultMeta.generatedAt }}</span></p>
              <p v-if="aiResult.content" class="draft-default-note">活动草稿中的满 50 减 8、88 折、14 天等参数是默认模板值，不是 AI 根据本店数据生成的方案；请结合客单价、毛利和活动目标自行调整。</p>
            </div>
            <div v-if="aiResult.content" class="result-head-actions">
              <el-button type="primary" :loading="generating" @click="createPromotionFromAI">一键生成活动草稿</el-button>
              <el-button plain @click="prefillShareFromStructured()">填入海报设置</el-button>
            </div>
          </div>
          <div v-if="structuredOutput.length" class="structured-output">
            <article v-for="(item, index) in structuredOutput" :key="item.key" class="motion-stagger-item" :style="{ '--stagger-delay': Math.min(index, 4) * 50 + 'ms' }">
              <span>{{ item.label }}</span>
              <strong>{{ item.title }}</strong>
              <p>{{ item.text }}</p>
              <div class="structured-actions">
                <el-button size="small" type="primary" plain @click="copyText(item.copy || item.text)">复制</el-button>
                <el-button v-if="item.action === 'promotion'" size="small" type="success" plain @click="prefillPromotionFromStructured(item)">填入活动表单</el-button>
                <el-button v-if="item.action === 'share'" size="small" plain @click="prefillShareFromStructured(item)">填入海报设置</el-button>
                </div>
            </article>
          </div>
          <div v-if="aiResult.content" class="copy-box" :class="{ compact: studioConfig.resultCompact }">
            <pre>{{ aiResult.content }}</pre>
            <div class="inline-actions">
              <el-button type="primary" @click="copyText(aiResult.content)">{{ studioConfig.copyAction }}</el-button>
              <el-button v-if="studioConfig.showPromotionActions" plain :loading="generating" @click="createPromotionFromAI">一键生成活动草稿</el-button>
              <el-button v-if="studioConfig.showPromotionActions" plain @click="prefillPromotionFromStructured()">填入活动表单</el-button>
              <el-button v-if="studioConfig.showShareActions" plain @click="prefillShareFromStructured()">填入海报设置</el-button>
              <el-button v-if="studioConfig.showSocialPack" @click="copySocialPack(aiResult.content)">复制朋友圈素材</el-button>
              <el-button v-if="studioConfig.showCouponLink" @click="router.push('/merchant/coupons')">查看券包核销</el-button>
            </div>
          </div>
          <div v-else-if="copyLoading" class="skeleton-stack">
            <div class="motion-skeleton" style="height: 56px"></div>
            <div class="motion-skeleton" style="height: 56px"></div>
            <div class="motion-skeleton" style="height: 56px"></div>
          </div>
          <div v-else class="empty-result">
            <strong>等待生成 AI 方案</strong>
            <p>选择场景后，系统会结合经营数据生成一份可执行的营销动作。</p>
            <el-button type="primary" :disabled="!canUseAI || aiBusy" :loading="copyLoading" @click="generateMarketingCopy()">生成裂变方案</el-button>
          </div>
        </div>
      </div>
    </section>

    <section class="effect-strip">
      <div>
        <strong>经营效果去经营看板看</strong>
        <p>发布后到经营看板回看：扫码、领券、下单、核销都按系统记录统计，不把点击说成到店、不承诺获客效果。</p>
      </div>
      <div class="effect-actions">
        <el-button plain @click="router.push('/merchant/ops-dashboard?tab=daily')">每日总结</el-button>
        <el-button plain @click="router.push('/merchant/ops-dashboard?tab=postmortem')">活动复盘</el-button>
        <el-button plain @click="router.push('/merchant/ops-dashboard?tab=product')">商品体检</el-button>
        <el-button type="primary" plain @click="router.push('/merchant/ops-dashboard?tab=suggestions')">建议执行</el-button>
      </div>
    </section>

    <section class="bottom-grid">
      <div class="panel-card video-card">
        <div class="section-head">
          <div>
            <h2>AI 短视频营销脚本</h2>
            <p>生成手机就能拍的短视频脚本，适合抖音、视频号、小红书和快手。</p>
          </div>
        </div>
        <el-form label-position="top">
          <div class="form-row">
            <el-form-item label="发布平台">
              <el-select v-model="videoForm.platform">
                <el-option label="抖音" value="douyin" />
                <el-option label="视频号" value="wechat_channels" />
                <el-option label="小红书" value="xiaohongshu" />
                <el-option label="快手" value="kuaishou" />
              </el-select>
            </el-form-item>
            <el-form-item label="视频时长">
              <el-select v-model="videoForm.duration">
                <el-option label="15 秒" value="15s" />
                <el-option label="30 秒" value="30s" />
                <el-option label="60 秒" value="60s" />
              </el-select>
            </el-form-item>
          </div>
          <el-form-item label="视频主题">
            <el-input v-model="videoForm.topic" maxlength="120" show-word-limit placeholder="例如：适合下班聚餐的烧烤双人套餐" />
          </el-form-item>
          <el-form-item label="核心卖点">
            <el-input v-model="videoForm.selling_points" type="textarea" :rows="3" maxlength="450" show-word-limit />
          </el-form-item>
          <el-button type="primary" :disabled="!canUseAI || aiBusy" :loading="videoLoading" @click="generateVideoScript">生成短视频脚本</el-button>
        </el-form>
      </div>

      <div class="panel-card">
        <div class="section-head compact">
          <div>
            <h2>短视频脚本结果</h2>
            <p v-if="videoResult.content && videoResultMeta.generatedAt">生成场景：短视频脚本 · {{ videoResultMeta.generatedAt }}</p>
          </div>
        </div>
        <div v-if="videoResult.content" class="copy-box">
          <pre>{{ videoResult.content }}</pre>
          <div class="inline-actions">
            <el-button type="primary" @click="copyText(videoResult.content)">复制脚本</el-button>
            <el-button @click="copyVideoPack(videoResult.content)">复制短视频素材包</el-button>
            <el-button @click="router.push('/merchant/share/settings')">去裂变海报</el-button>
          </div>
        </div>
        <div v-else-if="videoLoading" class="skeleton-stack">
          <div class="motion-skeleton" style="height: 56px"></div>
          <div class="motion-skeleton" style="height: 56px"></div>
          <div class="motion-skeleton" style="height: 56px"></div>
        </div>
        <div v-else class="empty-result">
          <strong>还没有生成脚本</strong>
          <p>填写主题和卖点后，AI 会输出开头钩子、分镜、口播和发布标题。</p>
          <el-button type="primary" :disabled="!canUseAI || aiBusy" :loading="videoLoading" @click="generateVideoScript">生成短视频脚本</el-button>
        </div>
      </div>

    </section>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  fetchMerchantAIQuota,
  createMerchantPromotion,
  generateMerchantAIMarketingCopy,
  generateMerchantPromotionDraft,
} from '../../api/modules'
import { animateCountUp } from '../../utils/countUp'
import PageHeader from '../../components/design/PageHeader.vue'
import DiagnosisDisclaimer from '../../components/design/DiagnosisDisclaimer.vue'
import AiFirstNotice from '../../components/AiFirstNotice.vue'
import { runAIRequest } from '../../utils/aiRequestKey'
import { AI_FIELD_LIMITS, aiQuotaCanGenerate, aiQuotaExhausted, createAIInFlightGuard, describeAIError, describeTemplateDraftError } from '../../utils/aiContract'

const router = useRouter()
const route = useRoute()
const aiQuota = ref({})
const quotaState = ref('loading')
const quotaLoading = ref(false)
const aiGuard = createAIInFlightGuard()
const aiBusy = ref(false)
let aiRequestSeq = 0
const aiResultMeta = reactive({ scenario: '', generatedAt: '' })
const videoResultMeta = reactive({ scenario: '', generatedAt: '' })
const generating = ref(false)
const copyLoading = ref(false)
const videoLoading = ref(false)
const aiResult = ref({})
const videoResult = ref({})
const activeModule = ref('review')
const lastAIAction = ref('marketing')
const aiError = reactive({
  visible: false,
  title: 'AI 生成未完成',
  message: '',
  suggestion: '',
  retryable: true
})

const copyForm = reactive({
  scenario: 'referral_poster',
  customer_tag: 'new_customer',
  product_name: '',
  goal: '提升本周到店转化和复购率。'
})

const videoForm = reactive({
  platform: 'douyin',
  duration: '30s',
  topic: '',
  selling_points: '实惠、好吃、方便，适合朋友聚餐或下班消费。'
})

const canUseAI = computed(() => aiQuotaCanGenerate(quotaState.value, aiQuota.value))
const quotaExhausted = computed(() => aiQuotaExhausted(quotaState.value, aiQuota.value))
const quotaPercent = computed(() => quotaState.value === 'loaded'
  ? Math.min(100, Math.max(0, Number(aiQuota.value.used_percent || 0)))
  : 0)
const quotaDisplayStatus = computed(() => {
  if (quotaState.value !== 'loaded') return 'unknown'
  if (quotaExhausted.value) return 'exhausted'
  if (aiQuota.value.near_limit || quotaPercent.value >= 80) return 'warning'
  return 'normal'
})
const quotaHint = computed(() => {
  if (quotaState.value === 'loading') return '正在确认本周 AI 额度，确认前暂不能生成。'
  if (quotaState.value === 'error') return '额度暂不可确认，已暂停生成；请重试额度查询，不会按 0% 或 100% 猜测。'
  if (quotaExhausted.value) return '本周 AI 用量已用完，下周自动刷新，或升级/续费获得更高用量。'
  if (quotaDisplayStatus.value === 'warning') return '本周用量接近上限，建议优先生成最需要落地的文字建议。'
  return '按套餐周用量估算，每周一自动刷新。'
})
// 额度数字 Count Up 入场（300ms，复用 utils/countUp.js）。
const animatedQuota = ref(0)
let quotaCountUpCancel = null
watch(() => aiQuota.value.used_percent, (to) => {
  if (quotaCountUpCancel) quotaCountUpCancel()
  quotaCountUpCancel = animateCountUp({
    from: 0,
    to: Number(to || 0),
    onUpdate: (value) => { animatedQuota.value = Math.round(value) },
  })
})
const structuredOutput = computed(() => {
  if (Array.isArray(aiResult.value.structured) && aiResult.value.structured.length) {
    return aiResult.value.structured
  }
  return buildStructuredOutput(aiResult.value.content || '', aiResultMeta.scenario || copyForm.scenario)
})
const posterScenarioGoals = {
  referral_poster: '结合门店码和奖励券，生成一套能直接用的裂变海报文案，方便回填到裂变设置。',
  new_customer: '针对新顾客，生成一套裂变海报和到店领券文案。',
  dormant_recall: '针对沉睡顾客，生成一套召回券、社群话术和复购提醒文案。'
}

// 效果类场景（每日总结、复盘、商品体检等）不在 AI 页另算一份，统一指到经营看板对应页签。
const effectScenarioTabs = {
  daily_report: 'daily',
  finance_review: 'daily',
  refund_review: 'daily',
  promotion_review: 'postmortem',
  product_optimize: 'product',
  social_post: 'content'
}

const studioConfig = computed(() => ({
  title: 'AI 裂变海报方案',
  description: '围绕分享海报、好友券和复购奖励生成可编辑文案，方便回填到裂变设置。',
  scenarioLabel: '裂变场景',
  audienceLabel: '目标人群',
  subjectLabel: '主推权益 / 服务',
  subjectPlaceholder: '例如：招牌烤串、双人套餐、到店服务',
  goalLabel: '裂变目标',
  primaryAction: '生成裂变方案',
  copyAction: '复制文案',
  showDraftButton: true,
  showPromotionActions: true,
  showProductActions: false,
  showShareActions: true,
  showSocialPack: true,
  showCouponLink: true,
  resultCompact: false,
  scenarioOptions: [
    { label: '裂变海报', value: 'referral_poster' },
    { label: '新客领券', value: 'new_customer' },
    { label: '老客分享复购', value: 'dormant_recall' }
  ]
}))

const scenarioContext = computed(() => {
  const scenario = String(route.query.scenario || '')
  const contextMap = {
    referral_poster: {
      label: '海报草稿',
      title: '裂变海报文案',
      desc: '已切换到裂变海报场景，可直接生成海报文案并回填到裂变设置。',
      button: '生成裂变方案',
      loading: copyLoading.value
    },
    new_customer: {
      label: '海报草稿',
      title: '新客领券文案',
      desc: '已切换到新客领券场景，可直接生成海报文案并回填到裂变设置。',
      button: '生成新客文案',
      loading: copyLoading.value
    },
    dormant_recall: {
      label: '海报草稿',
      title: '沉睡顾客召回方案',
      desc: '已切换到沉睡顾客召回场景，可生成召回券、社群话术和复购提醒。',
      button: '生成召回方案',
      loading: copyLoading.value
    },
    short_video: {
      label: '短视频脚本',
      title: '短视频脚本建议',
      desc: '已切换到短视频场景，可生成手机就能拍的选题、分镜、口播和标题。',
      button: '生成脚本',
      loading: videoLoading.value
    }
  }
  const context = contextMap[scenario]
  if (!context) return { visible: false }
  return { visible: true, ...context }
})

const scenarioTitle = (scenario) => ({
  referral_poster: 'AI裂变引流活动',
  new_customer: 'AI新客到店活动',
  dormant_recall: 'AI沉睡顾客召回券'
}[scenario] || 'AI经营活动草稿')

const scenarioLabel = (scenario) => ({
  referral_poster: '裂变海报',
  new_customer: '新客领券',
  dormant_recall: '沉睡顾客召回',
  short_video_script: '短视频脚本'
}[scenario] || scenario || '未记录')

const dateString = (date) => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const addDays = (days) => {
  const date = new Date()
  date.setDate(date.getDate() + days)
  return dateString(date)
}

const textValue = (value, max = 500) => String(value || '').trim().slice(0, max)

const pickStructuredItem = (action) => {
  if (action) {
    const matched = structuredOutput.value.find((item) => item.action === action)
    if (matched) return matched
  }
  return structuredOutput.value[0] || null
}

const saveAIDraft = (key, payload) => {
  sessionStorage.setItem(key, JSON.stringify({
    ...payload,
    source: 'merchant_ai_center',
    created_at: new Date().toISOString()
  }))
}

const promotionPayloadFromAI = (item = pickStructuredItem('promotion')) => {
  const resultScenario = aiResultMeta.scenario || copyForm.scenario
  const isVip = resultScenario === 'vip_campaign'
  return {
    title: textValue(item?.title || scenarioTitle(resultScenario), 120),
    description: textValue(item?.copy || item?.text || aiResult.value.content || copyForm.goal, 500),
    type: isVip ? 'discount' : 'amount',
    threshold_yuan: isVip ? 88 : 50,
    discount_yuan: isVip ? 0 : 8,
    discount_rate: isVip ? 88 : 85,
    valid_from: dateString(new Date()),
    valid_to: addDays(14),
    ai_note: textValue(item?.text || item?.copy || aiResult.value.content || '', 800),
    draft_params_source: 'default_template'
  }
}

const prefillPromotionFromStructured = (item) => {
  saveAIDraft('merchant_ai_promotion_draft', promotionPayloadFromAI(item))
  ElMessage.success('活动草稿已填入表单；满减/折扣/天数为默认模板值，请按客单价与毛利调整后再保存')
  router.push('/merchant/promotions?ai_prefill=1')
}

const prefillShareFromStructured = (item = pickStructuredItem('share')) => {
  saveAIDraft('merchant_ai_share_draft', {
    poster_title: textValue(item?.title || '好友扫码领券', 80),
    poster_copy: textValue(item?.copy || item?.text || aiResult.value.content || copyForm.goal, 500),
    ai_note: textValue(item?.text || item?.copy || aiResult.value.content || '', 800)
  })
  ElMessage.success('AI 海报文案已填入裂变设置，可先编辑再保存')
  router.push('/merchant/share/settings?ai_prefill=1')
}

async function load() {
  quotaLoading.value = true
  if (quotaState.value !== 'loaded') quotaState.value = 'loading'
  try {
    const quotaRes = await fetchMerchantAIQuota()
    aiQuota.value = quotaRes.data || {}
    quotaState.value = 'loaded'
    if (canUseAI.value) aiError.visible = false
  } catch (_) {
    quotaState.value = 'error'
  } finally {
    quotaLoading.value = false
  }
}

function validateAILengths(fields) {
  for (const [field, value] of Object.entries(fields)) {
    const limit = AI_FIELD_LIMITS[field]
    if (limit && [...String(value || '')].length > limit) {
      ElMessage.warning(`输入过长：${field} 最多 ${limit} 字，请删减后重试（不会自动截断）`)
      return false
    }
  }
  return true
}

function beginAIGeneration(key) {
  if (!aiGuard.tryAcquire(key)) return 0
  aiBusy.value = true
  return ++aiRequestSeq
}

function endAIGeneration(key) {
  aiGuard.release(key)
  aiBusy.value = aiGuard.isBusy()
}

// Rule-template draft: backend GeneratePromotionDraft selects fixed
// template values from lead counts, calls no model, records no AI
// usage and checks no AI quota, so canUseAI must not gate it (quota
// loading/error/exhausted would otherwise block a free template).
// The shared in-flight guard still applies because every successful
// POST creates a new draft row; double clicks must not duplicate it.
async function generateDraft() {
  if (!beginAIGeneration('draft')) return
  generating.value = true
  try {
    await generateMerchantPromotionDraft({})
    ElMessage.success('模板活动草稿已生成（规则模板，未消耗 AI 额度）；请结合客单价与毛利调整后发布')
    router.push('/merchant/promotions')
  } catch (error) {
    const described = describeTemplateDraftError(error)
    if (described.unknown) ElMessage.warning(described.message)
    else ElMessage.error(described.message)
  } finally {
    generating.value = false
    endAIGeneration('draft')
  }
}

async function createPromotionFromAI() {
  generating.value = true
  try {
    const primary = structuredOutput.value.find((item) => item.action === 'promotion') || structuredOutput.value[0]
    const content = primary?.copy || primary?.text || aiResult.value.content || copyForm.goal
    const isVip = (aiResultMeta.scenario || copyForm.scenario) === 'vip_campaign'
    await createMerchantPromotion({
      store_id: null,
      title: primary?.title || scenarioTitle(aiResultMeta.scenario || copyForm.scenario),
      description: String(content || '').slice(0, 500),
      type: isVip ? 'discount' : 'amount',
      threshold: isVip ? 8800 : 5000,
      discount: isVip ? 0 : 800,
      discount_rate: isVip ? 88 : 0,
      status: 'draft',
      valid_from: dateString(new Date()),
      valid_to: addDays(14)
    })
    ElMessage.success('已生成优惠活动草稿；满减/折扣/天数为默认模板值，请按客单价与毛利调整后发布')
    router.push('/merchant/promotions?ai_draft=1')
  } catch (error) {
    ElMessage.error('生成活动草稿失败，请稍后再试')
  } finally {
    generating.value = false
  }
}

async function generateMarketingCopy(scenario, mode = 'begin') {
  lastAIAction.value = 'marketing'
  if (scenario) copyForm.scenario = scenario
  if (!canUseAI.value) {
    showQuotaError()
    return
  }
  if (!validateAILengths({ product_name: copyForm.product_name, goal: copyForm.goal })) return
  const seq = beginAIGeneration('marketing')
  if (!seq) return
  const requestScenario = copyForm.scenario
  copyLoading.value = true
  try {
    const payload = { ...copyForm, scenario: requestScenario }
    const res = await runAIRequest('merchant-ai-marketing', payload, (key) => generateMerchantAIMarketingCopy(payload, key), { mode, retryIfUnknown: true, onUnknownConfirm: (m) => ElMessage.warning(m) })
    if (seq !== aiRequestSeq) return
    aiResult.value = res.data?.result || res.data || {}
    aiResultMeta.scenario = requestScenario
    aiResultMeta.generatedAt = new Date().toLocaleString('zh-CN', { hour12: false })
    if (res.data?.quota) {
      aiQuota.value = res.data.quota
      quotaState.value = 'loaded'
    }
    aiError.visible = false
    ElMessage.success('AI 营销方案已生成')
  } catch (error) {
    if (seq === aiRequestSeq) await handleAIError(error)
  } finally {
    copyLoading.value = false
    endAIGeneration('marketing')
  }
}

async function generateVideoScript(mode = 'begin') {
  lastAIAction.value = 'video'
  if (!canUseAI.value) {
    showQuotaError()
    return
  }
  const goal = `发布平台：${videoForm.platform}；视频时长：${videoForm.duration}；核心卖点：${videoForm.selling_points}`
  if (!validateAILengths({ topic: videoForm.topic, selling_points: videoForm.selling_points, goal })) return
  const seq = beginAIGeneration('video')
  if (!seq) return
  videoLoading.value = true
  try {
    const payload = {
      scenario: 'short_video_script',
      customer_tag: copyForm.customer_tag,
      product_name: videoForm.topic || copyForm.product_name,
      goal
    }
    const res = await runAIRequest('merchant-ai-video', payload, (key) => generateMerchantAIMarketingCopy(payload, key), { mode, retryIfUnknown: true, onUnknownConfirm: (m) => ElMessage.warning(m) })
    if (seq !== aiRequestSeq) return
    videoResult.value = res.data?.result || res.data || {}
    videoResultMeta.scenario = 'short_video_script'
    videoResultMeta.generatedAt = new Date().toLocaleString('zh-CN', { hour12: false })
    if (res.data?.quota) {
      aiQuota.value = res.data.quota
      quotaState.value = 'loaded'
    }
    aiError.visible = false
    ElMessage.success('短视频脚本已生成')
  } catch (error) {
    if (seq === aiRequestSeq) await handleAIError(error)
  } finally {
    videoLoading.value = false
    endAIGeneration('video')
  }
}

async function retryLastAI() {
  if (!aiError.retryable || aiBusy.value) return
  aiError.visible = false
  if (lastAIAction.value === 'video') await generateVideoScript('retry')
  else await generateMarketingCopy(null, 'retry')
}

function showQuotaError() {
  aiError.visible = true
  aiError.retryable = false
  if (quotaState.value !== 'loaded') {
    aiError.title = '额度暂不可确认'
    aiError.message = '本周 AI 额度暂时无法确认，已暂停生成。'
    aiError.suggestion = '请先重试额度查询；确认前不会按剩余 100% 或 0% 猜测。'
  } else {
    aiError.title = '本周 AI 用量已用完'
    aiError.message = '本周 AI 用量已经用完。'
    aiError.suggestion = '可以先复制已有结果继续执行，或到订阅页升级/续费，下周用量会自动刷新。'
  }
  ElMessage.warning(aiError.message)
}

async function handleAIError(error) {
  const described = describeAIError(error)
  aiError.visible = true
  aiError.title = described.title
  aiError.message = described.message
  aiError.suggestion = described.suggestion
  aiError.retryable = described.retryable
  try {
    const quotaRes = await fetchMerchantAIQuota()
    aiQuota.value = quotaRes.data || {}
    quotaState.value = 'loaded'
  } catch (_) {
    quotaState.value = 'error'
  }
  ElMessage.error(described.message)
}

async function runCurrentScenario() {
  const scenario = String(route.query.scenario || copyForm.scenario)
  if (scenario === 'short_video') {
    await generateVideoScript()
    return
  }
  await generateMarketingCopy(scenario)
}

async function copyText(text) {
  await navigator.clipboard.writeText(text)
  ElMessage.success('已复制')
}

async function copySocialPack(text) {
  const pack = [
    '【朋友圈/社群素材包】',
    `主推：${copyForm.product_name || '门店招牌商品'}`,
    `人群：${copyForm.customer_tag}`,
    '',
    String(text || '').trim(),
    '',
    '发布建议：配门店环境图、爆款商品图或裂变海报，评论区引导“扫码领券/到店使用”。'
  ].join('\n')
  await copyText(pack)
}

async function copyVideoPack(text) {
  const pack = [
    '【短视频素材包】',
    `平台：${videoForm.platform}`,
    `时长：${videoForm.duration}`,
    `主题：${videoForm.topic || copyForm.product_name || '门店本周主推'}`,
    '',
    String(text || '').trim(),
    '',
    '拍摄建议：前三秒展示成品或优惠，镜头包含门头、制作过程、顾客取餐/用餐和扫码领券。'
  ].join('\n')
  await copyText(pack)
}

function buildStructuredOutput(content, scenario) {
  const text = String(content || '').trim()
  if (!text) return []
  const lines = text.split(/\n+/).map((line) => line.trim()).filter(Boolean)
  const sections = []
  let current = null
  for (const line of lines) {
    const match = line.match(/^(?:\d+[.、]\s*)?【?([^：:】]{2,18})】?[：:]\s*(.*)$/)
    if (match) {
      current = {
        key: `section_${sections.length}`,
        rawTitle: match[1],
        title: cleanTitle(match[2] || match[1]),
        body: match[2] ? [] : []
      }
      sections.push(current)
      continue
    }
    if (current) current.body.push(line)
  }
  const parsed = sections
    .map((section, index) => normalizeStructuredSection(section, index, scenario))
    .filter((item) => item.text)
    .slice(0, 6)
  if (parsed.length >= 3) return parsed
  return fallbackStructuredOutput(text, scenario)
}

function normalizeStructuredSection(section, index, scenario) {
  const titleText = `${section.rawTitle || ''} ${section.title || ''}`
  const body = section.body.join('\n').trim()
  const text = body || section.title || ''
  const label = structuredLabel(titleText, index)
  return {
    key: section.key,
    label,
    title: cleanTitle(section.title || label),
    text,
    copy: `${cleanTitle(section.title || label)}\n${text}`,
    action: structuredAction(titleText, scenario)
  }
}

function fallbackStructuredOutput(text, scenario) {
  const chunks = text.split(/\n{2,}/).map((item) => item.trim()).filter(Boolean)
  const first = chunks[0] || text.slice(0, 220)
  const second = chunks[1] || text.slice(220, 520)
  const third = chunks[2] || text.slice(520, 820)
  return [
    {
      key: 'fallback_promotion',
      label: '活动建议',
      title: scenarioTitle(scenario),
      text: first,
      copy: first,
      action: 'promotion'
    },
    {
      key: 'fallback_copy',
      label: '传播文案',
      title: '可复制文案',
      text: second || first,
      copy: second || first,
      action: 'share'
    },
    {
      key: 'fallback_steps',
      label: '执行步骤',
      title: '下一步动作',
      text: third || '复制文案后，可进入优惠活动或裂变海报继续落地。',
      copy: third || text,
      action: scenario === 'social_post' ? 'share' : 'promotion'
    }
  ].filter((item) => item.text)
}

function structuredLabel(title, index) {
  if (/标题|活动/.test(title)) return '活动标题'
  if (/海报|朋友圈|社群|文案|话术/.test(title)) return '传播文案'
  if (/优惠|奖励|券|机制/.test(title)) return '优惠建议'
  if (/步骤|执行|动作|下一步/.test(title)) return '执行步骤'
  if (/风险|成本|提醒/.test(title)) return '风险提醒'
  return ['活动建议', '传播文案', '优惠建议', '执行步骤', '风险提醒'][index] || '建议'
}

function structuredAction(title, scenario) {
  if (/海报|朋友圈|社群|裂变|分享/.test(title)) return 'share'
  if (/优惠|活动|券|奖励|标题|方案/.test(title)) return 'promotion'
  return 'promotion'
}

function cleanTitle(value) {
  return String(value || '').replace(/^[-*\s\d.、]+/, '').replace(/[。；;：:]+$/, '').trim() || 'AI 建议'
}

function applyScenarioPreset(scenario) {
  if (!scenario) return false
  if (scenario === 'short_video') {
    videoForm.topic = '门店本周引流的短视频选题'
    videoForm.selling_points = '突出门店特色、爆款商品、优惠券和到店体验。'
    ElMessage.info('已切换到短视频脚本场景')
    return false
  }
  if (Object.prototype.hasOwnProperty.call(posterScenarioGoals, scenario)) {
    copyForm.scenario = scenario
    copyForm.customer_tag = scenario === 'dormant_recall' ? 'dormant_customer' : copyForm.customer_tag
    copyForm.goal = posterScenarioGoals[scenario]
    ElMessage.info('已根据来源页面预填海报草稿场景')
    return false
  }
  const tab = effectScenarioTabs[scenario]
  if (tab) {
    ElMessage.info('经营效果统一在经营看板查看，已为你跳转')
    router.replace({ path: '/merchant/ops-dashboard', query: { tab } })
    return true
  }
  return false
}

onMounted(async () => {
  const scenario = String(route.query.scenario || '')
  await load()
  const redirected = applyScenarioPreset(scenario)
  if (!redirected && route.query.auto === '1') {
    await runCurrentScenario()
  }
})

watch(() => route.query.scenario, (scenario) => {
  applyScenarioPreset(String(scenario || ''))
})

onBeforeUnmount(() => {
  aiRequestSeq += 1
  aiGuard.release()
  aiBusy.value = false
})
</script>

<style scoped>
.ai-page {
  --motion-ease: cubic-bezier(0.22, 1, 0.36, 1);
  width: min(100%, 1440px);
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.ai-page :deep(.el-button) { transition: transform 150ms var(--motion-ease); }
.ai-page :deep(.el-button:active) { transform: scale(0.98); }

.page-card { padding: 20px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; }
.quota-strip { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.quota-strip span { color: #64748b; font-size: 13px; }
.quota-strip strong { font-size: 28px; font-weight: 600; line-height: 1; font-variant-numeric: tabular-nums; }
.quota-strip small { color: #2563eb; font-weight: 600; }
.quota-strip p { margin: 0; color: #64748b; font-size: 13px; }
.quota-strip.warning strong { color: #b45309; }
.quota-strip.unknown strong { color: #64748b; }
.draft-default-note { color: #b45309; }
.quota-strip.exhausted strong { color: #b91c1c; }
.quota-progress { flex: 1; min-width: 120px; height: 8px; overflow: hidden; border-radius: 999px; background: #e2e8f0; }
.quota-progress i { display: block; height: 100%; border-radius: inherit; background: #2563eb; }
.quota-strip.warning .quota-progress i { background: #f59e0b; }
.quota-strip.exhausted .quota-progress i { background: #ef4444; }
.form-actions,
.inline-actions,
.result-head-actions { display: flex; flex-wrap: wrap; gap: 12px; }

.ai-error-card {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  padding: 16px 20px;
  border: 1px solid #fecaca;
  border-radius: 12px;
  background: #fff7ed;
}

.ai-error-card span,
.ai-error-card strong,
.ai-error-card p {
  display: block;
}

.ai-error-card span {
  color: #ea580c;
  font-size: 12px;
  font-weight: 600;
}

.ai-error-card strong {
  margin-top: 6px;
  color: #0f172a;
  font-size: 18px;
  font-weight: 600;
}

.ai-error-card p {
  margin: 6px 0 0;
  color: #64748b;
}

.ai-error-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  justify-content: flex-end;
}

.scenario-context {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  padding: 16px 20px;
  border: 1px solid #dce8f5;
  border-radius: 12px;
  background: #fff;
}

.effect-strip {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  padding: 16px 20px;
  border: 1px solid #dce8f5;
  border-radius: 12px;
  background: #fff;
}

.effect-strip span,
.effect-strip strong,
.effect-strip p {
  display: block;
}

.effect-strip span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.effect-strip strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 18px;
  font-weight: 600;
}

.effect-strip p {
  margin: 7px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.effect-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  justify-content: flex-end;
}

.scenario-context span,
.scenario-context strong,
.scenario-context p {
  display: block;
}

.scenario-context span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.scenario-context strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 18px;
  font-weight: 600;
}

.scenario-context p {
  margin: 7px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.metric-card,
.panel-card {
  border: 1px solid #dce8f5;
  border-radius: 12px;
  background: #fff;
}

.workbench-grid {
  display: grid;
  gap: 16px;
}

.studio-row {
  display: grid;
  grid-template-columns: minmax(420px, 0.88fr) minmax(560px, 1.12fr);
  gap: 16px;
  align-items: start;
}

.panel-card {
  padding: 20px;
}

.assist-card {
  min-height: 0;
}

.section-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
}

.section-head.compact {
  align-items: center;
}

.section-head h2 {
  margin: 0 0 8px;
  color: #0f172a;
  font-size: 18px;
  font-weight: 600;
}

.section-head p {
  margin: 0;
  color: #64748b;
  line-height: 1.75;
}

.form-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.studio-form :deep(.el-input__wrapper),
.studio-form :deep(.el-textarea__inner),
.video-card :deep(.el-input__wrapper),
.video-card :deep(.el-textarea__inner) {
  border-radius: 12px;
}

.result-card {
  min-height: 0;
}


.structured-output {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 12px;
  margin-bottom: 14px;
}

.structured-output article {
  min-height: 132px;
  padding: 14px;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  background: #f8fbff;
}

.structured-output span,
.structured-output strong,
.structured-output p {
  display: block;
}

.structured-output span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.structured-output strong {
  margin-top: 6px;
  color: #0f172a;
  font-size: 16px;
  font-weight: 600;
}

.structured-output p {
  display: -webkit-box;
  min-height: 52px;
  margin: 8px 0 12px;
  overflow: hidden;
  color: #64748b;
  line-height: 1.55;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
}

.structured-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.copy-box {
  min-height: 210px;
  border-radius: 12px;
  padding: 16px;
  color: #1e293b;
  border: 1px solid #dbeafe;
  background: #f8fbff;
}

.copy-box.compact {
  min-height: 180px;
}

.copy-box.compact pre {
  max-height: 260px;
  overflow: auto;
}

.copy-box pre {
  margin: 0 0 16px;
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.75;
  font-family: inherit;
}

.empty-result {
  display: grid;
  min-height: 190px;
  place-content: center;
  justify-items: center;
  border: 1px dashed #bfd4ef;
  border-radius: 12px;
  background: #f8fafc;
  text-align: center;
  color: #64748b;
}

.empty-result strong {
  color: #0f172a;
  font-size: 16px;
  font-weight: 600;
}

.empty-result .el-button { margin-top: 12px; }

.bottom-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

@media (prefers-reduced-motion: reduce) {
  .ai-page :deep(.el-button) { transition: none; }
}

@media (max-width: 1320px) {
  .bottom-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .studio-row {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 820px) {
  .ai-page { gap: 12px; }
  .page-card, .panel-card { padding: 16px; }
  .quota-strip { display: grid; grid-template-columns: auto auto 1fr; }
  .quota-strip p { grid-column: 1 / -1; }
  .quota-progress { min-width: 0; }
  .effect-actions .el-button, .form-actions .el-button { flex: 1 1 42%; margin-left: 0; }
  .copy-box { min-height: 0; padding: 14px; }
  .structured-output article { min-height: 0; }
  .structured-output p { min-height: 0; -webkit-line-clamp: 5; }
  .bottom-grid,
  .form-row,
  .structured-output {
    grid-template-columns: 1fr;
  }

  .ai-error-card,
  .effect-strip,
  .scenario-context {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
