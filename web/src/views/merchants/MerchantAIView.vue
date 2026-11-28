<template>
  <div class="ai-page">
    <section class="ai-cockpit">
      <div class="cockpit-copy">
        <div class="eyebrow">AI OPERATING COPILOT</div>
        <h1>AI 生成工具</h1>
        <p>
          只做两件事：生成裂变海报草稿和短视频脚本。
          经营效果（每日总结、商品体检、复盘、建议执行）统一在经营看板查看，本页不再另算一份数。
        </p>
        <div class="cockpit-actions">
          <el-button class="ghost-button" @click="load">刷新分析</el-button>
          <el-button type="primary" :disabled="!canUseAI" :loading="copyLoading" @click="generateMarketingCopy('referral_poster')">生成海报草稿</el-button>
          <el-button type="success" :disabled="!canUseAI" :loading="videoLoading" @click="generateVideoScript">生成短视频脚本</el-button>
        </div>
      </div>

      <div class="quota-orb" :class="quotaStatus">
        <span>今日 AI 可用额度</span>
        <strong>{{ aiQuota.remaining ?? 0 }}</strong>
        <small>/ {{ aiQuota.limit ?? 0 }} 次</small>
        <div class="quota-progress"><i :style="{ width: quotaPercent + '%' }"></i></div>
        <p>{{ quotaHint }}</p>
        <el-button v-if="!canUseAI" type="primary" plain @click="router.push('/merchant/subscription')">查看订阅额度</el-button>
      </div>
    </section>

    <section v-if="aiError.visible" class="ai-error-card">
      <div>
        <span>{{ aiError.title }}</span>
        <strong>{{ aiError.message }}</strong>
        <p>{{ aiError.suggestion }}</p>
      </div>
      <div class="ai-error-actions">
        <el-button v-if="!canUseAI" type="primary" @click="router.push('/merchant/subscription')">升级/续费套餐</el-button>
        <el-button plain @click="load">刷新额度</el-button>
        <el-button text @click="aiError.visible = false">知道了</el-button>
      </div>
    </section>

    <section v-if="scenarioContext.visible" class="scenario-context">
      <div>
        <span>{{ scenarioContext.label }}</span>
        <strong>{{ scenarioContext.title }}</strong>
        <p>{{ scenarioContext.desc }}</p>
      </div>
        <el-button type="primary" :disabled="!canUseAI" :loading="scenarioContext.loading" @click="runCurrentScenario">
        {{ scenarioContext.button }}
      </el-button>
    </section>

    <section class="effect-strip">
      <div>
        <span>EFFECT DASHBOARD</span>
        <strong>经营效果去经营看板看</strong>
        <p>每日总结、活动复盘、商品体检、沉睡顾客和建议执行都在经营看板，本页只做生成工具，不再另算一份数。</p>
      </div>
      <div class="effect-actions">
        <el-button plain @click="router.push('/merchant/ops-dashboard?tab=daily')">每日总结</el-button>
        <el-button plain @click="router.push('/merchant/ops-dashboard?tab=postmortem')">活动复盘</el-button>
        <el-button plain @click="router.push('/merchant/ops-dashboard?tab=product')">商品体检</el-button>
        <el-button type="primary" plain @click="router.push('/merchant/ops-dashboard?tab=suggestions')">建议执行</el-button>
      </div>
    </section>

    <section class="workbench-grid">
      <div class="studio-row">
        <div class="panel-card generator-card">
          <div class="section-head">
            <div>
              <div class="eyebrow dark">{{ studioConfig.eyebrow }}</div>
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
              <el-input v-model="copyForm.product_name" :placeholder="studioConfig.subjectPlaceholder" />
            </el-form-item>
            <el-form-item :label="studioConfig.goalLabel">
              <el-input v-model="copyForm.goal" type="textarea" :rows="3" />
            </el-form-item>
            <div class="form-actions">
              <el-button type="primary" :disabled="!canUseAI" :loading="copyLoading" @click="generateMarketingCopy()">{{ studioConfig.primaryAction }}</el-button>
              <el-button v-if="studioConfig.showDraftButton" :loading="generating" @click="generateDraft()">生成活动草稿</el-button>
            </div>
          </el-form>
        </div>

        <div class="panel-card result-card">
          <div class="section-head compact">
            <div>
              <div class="eyebrow dark">AI OUTPUT</div>
              <h2>生成结果</h2>
            </div>
            <el-tag v-if="aiResult.provider">{{ aiResult.fallback ? '模板兜底' : aiResult.provider }}</el-tag>
          </div>
          <div v-if="aiResult.content" class="output-meta">
            <span>模型：{{ aiResult.model || aiQuota.model || '-' }}</span>
            <span>Token：{{ aiResult.total_tokens || 0 }}</span>
            <span>预估成本：{{ formatCost(aiResult.estimated_cost_cents) }}</span>
          </div>
          <div v-if="structuredOutput.length" class="structured-output">
            <article v-for="item in structuredOutput" :key="item.key">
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
              <el-button v-if="studioConfig.showPromotionActions" type="success" :loading="generating" @click="createPromotionFromAI">一键生成活动草稿</el-button>
              <el-button v-if="studioConfig.showPromotionActions" plain @click="prefillPromotionFromStructured()">填入活动表单</el-button>
              <el-button v-if="studioConfig.showShareActions" plain @click="prefillShareFromStructured()">填入海报设置</el-button>
              <el-button v-if="studioConfig.showSocialPack" @click="copySocialPack(aiResult.content)">复制朋友圈素材</el-button>
              <el-button v-if="studioConfig.showCouponLink" @click="router.push('/merchant/coupons')">查看券包核销</el-button>
            </div>
          </div>
          <div v-else class="empty-result">
            <strong>等待生成 AI 方案</strong>
            <p>选择场景后，系统会结合经营数据生成一份可执行的营销动作。</p>
          </div>
        </div>
      </div>
    </section>

    <section class="bottom-grid">
      <div class="panel-card video-card">
        <div class="section-head">
          <div>
            <div class="eyebrow dark">SHORT VIDEO SCRIPT</div>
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
            <el-input v-model="videoForm.topic" placeholder="例如：适合下班聚餐的烧烤双人套餐" />
          </el-form-item>
          <el-form-item label="核心卖点">
            <el-input v-model="videoForm.selling_points" type="textarea" :rows="3" />
          </el-form-item>
          <el-button type="primary" :disabled="!canUseAI" :loading="videoLoading" @click="generateVideoScript">生成短视频脚本</el-button>
        </el-form>
      </div>

      <div class="panel-card">
        <div class="section-head compact">
          <div>
            <div class="eyebrow dark">VIDEO RESULT</div>
            <h2>短视频脚本结果</h2>
          </div>
        </div>
        <div v-if="videoResult.content" class="copy-box">
          <div class="output-meta dark">
            <span>模型：{{ videoResult.model || aiQuota.model || '-' }}</span>
            <span>Token：{{ videoResult.total_tokens || 0 }}</span>
            <span>预估成本：{{ formatCost(videoResult.estimated_cost_cents) }}</span>
          </div>
          <pre>{{ videoResult.content }}</pre>
          <div class="inline-actions">
            <el-button type="primary" @click="copyText(videoResult.content)">复制脚本</el-button>
            <el-button @click="copyVideoPack(videoResult.content)">复制短视频素材包</el-button>
            <el-button @click="router.push('/merchant/share/settings')">去裂变海报</el-button>
          </div>
        </div>
        <div v-else class="empty-result">
          <strong>还没有生成脚本</strong>
          <p>填写主题和卖点后，AI 会输出开头钩子、分镜、口播和发布标题。</p>
        </div>
      </div>

    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  fetchMerchantAIQuota,
  createMerchantPromotion,
  generateMerchantAIMarketingCopy,
  generateMerchantPromotionDraft
} from '../../api/modules'

const router = useRouter()
const route = useRoute()
const aiQuota = ref({})
const generating = ref(false)
const copyLoading = ref(false)
const videoLoading = ref(false)
const aiResult = ref({})
const videoResult = ref({})
const activeModule = ref('review')
const aiError = reactive({
  visible: false,
  title: 'AI 生成未完成',
  message: '',
  suggestion: ''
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

const canUseAI = computed(() => Number(aiQuota.value.remaining ?? 0) > 0)
const quotaPercent = computed(() => {
  const limit = Number(aiQuota.value.limit || 0)
  const used = Number(aiQuota.value.used || 0)
  if (!limit) return 0
  return Math.min(100, Math.round((used / limit) * 100))
})
const quotaStatus = computed(() => {
  if (!canUseAI.value) return 'exhausted'
  if (aiQuota.value.near_limit || quotaPercent.value >= 80) return 'warning'
  return 'normal'
})
const quotaHint = computed(() => {
  if (!canUseAI.value) return '今日 AI 额度已用完，可明天继续使用，或升级/续费获得更高额度。'
  if (quotaStatus.value === 'warning') return `已使用 ${aiQuota.value.used ?? 0} 次，接近今日额度，建议优先生成最需要落地的内容。`
  return `已使用 ${aiQuota.value.used ?? 0} 次，当前套餐今日额度正常。`
})
const structuredOutput = computed(() => {
  if (Array.isArray(aiResult.value.structured) && aiResult.value.structured.length) {
    return aiResult.value.structured
  }
  return buildStructuredOutput(aiResult.value.content || '', copyForm.scenario)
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
  eyebrow: 'AI REFERRAL STUDIO',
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

const formatCost = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const scenarioTitle = (scenario) => ({
  referral_poster: 'AI裂变引流活动',
  new_customer: 'AI新客到店活动',
  dormant_recall: 'AI沉睡顾客召回券'
}[scenario] || 'AI经营活动草稿')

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
  const isVip = copyForm.scenario === 'vip_campaign'
  return {
    title: textValue(item?.title || scenarioTitle(copyForm.scenario), 120),
    description: textValue(item?.copy || item?.text || aiResult.value.content || copyForm.goal, 500),
    type: isVip ? 'discount' : 'amount',
    threshold_yuan: isVip ? 88 : 50,
    discount_yuan: isVip ? 0 : 8,
    discount_rate: isVip ? 88 : 85,
    valid_from: dateString(new Date()),
    valid_to: addDays(14),
    ai_note: textValue(item?.text || item?.copy || aiResult.value.content || '', 800)
  }
}

const prefillPromotionFromStructured = (item) => {
  saveAIDraft('merchant_ai_promotion_draft', promotionPayloadFromAI(item))
  ElMessage.success('AI 活动建议已填入活动表单，可先编辑再保存')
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
  const quotaRes = await fetchMerchantAIQuota()
  aiQuota.value = quotaRes.data || {}
  if (canUseAI.value) aiError.visible = false
}

async function generateDraft() {
  generating.value = true
  try {
    await generateMerchantPromotionDraft({})
    ElMessage.success('优惠活动草稿已生成')
    router.push('/merchant/promotions')
  } finally {
    generating.value = false
  }
}

async function createPromotionFromAI() {
  generating.value = true
  try {
    const primary = structuredOutput.value.find((item) => item.action === 'promotion') || structuredOutput.value[0]
    const content = primary?.copy || primary?.text || aiResult.value.content || copyForm.goal
    const isVip = copyForm.scenario === 'vip_campaign'
    await createMerchantPromotion({
      store_id: null,
      title: primary?.title || scenarioTitle(copyForm.scenario),
      description: String(content || '').slice(0, 500),
      type: isVip ? 'discount' : 'amount',
      threshold: isVip ? 8800 : 5000,
      discount: isVip ? 0 : 800,
      discount_rate: isVip ? 88 : 0,
      status: 'draft',
      valid_from: dateString(new Date()),
      valid_to: addDays(14)
    })
    ElMessage.success('已生成优惠活动草稿，可继续编辑后发布')
    router.push('/merchant/promotions?ai_draft=1')
  } catch (error) {
    ElMessage.error(error?.response?.data?.message || '生成活动草稿失败')
  } finally {
    generating.value = false
  }
}

async function generateMarketingCopy(scenario) {
  if (!canUseAI.value) {
    showQuotaError()
    return
  }
  if (scenario) copyForm.scenario = scenario
  copyLoading.value = true
  try {
    const res = await generateMerchantAIMarketingCopy(copyForm)
    aiResult.value = res.data?.result || res.data || {}
    if (res.data?.quota) aiQuota.value = res.data.quota
    aiError.visible = false
    ElMessage.success('AI 营销方案已生成')
  } catch (error) {
    await handleAIError(error)
  } finally {
    copyLoading.value = false
  }
}

async function generateVideoScript() {
  if (!canUseAI.value) {
    showQuotaError()
    return
  }
  videoLoading.value = true
  try {
    const res = await generateMerchantAIMarketingCopy({
      scenario: 'short_video_script',
      customer_tag: copyForm.customer_tag,
      product_name: videoForm.topic || copyForm.product_name,
      goal: `发布平台：${videoForm.platform}；视频时长：${videoForm.duration}；核心卖点：${videoForm.selling_points}`
    })
    videoResult.value = res.data?.result || res.data || {}
    if (res.data?.quota) aiQuota.value = res.data.quota
    aiError.visible = false
    ElMessage.success('短视频脚本已生成')
  } catch (error) {
    await handleAIError(error)
  } finally {
    videoLoading.value = false
  }
}

function showQuotaError() {
  aiError.visible = true
  aiError.title = 'AI 额度已用完'
  aiError.message = '今日 AI 生成次数已经用完。'
  aiError.suggestion = '可以先复制已有结果继续执行，或到订阅页升级/续费，明天额度会自动恢复。'
  ElMessage.warning(aiError.message)
}

async function handleAIError(error) {
  const message = error?.response?.data?.message || 'AI 生成失败，请稍后再试'
  aiError.visible = true
  aiError.title = message.includes('额度') || message.includes('次数') ? 'AI 额度不足' : 'AI 暂时不可用'
  aiError.message = message
  aiError.suggestion = message.includes('额度') || message.includes('次数')
    ? '优先使用已有生成结果；如果需要继续生成，可升级套餐或等待次日额度恢复。'
    : '系统已保留页面内容，可稍后重试；如果连续失败，请联系平台检查模型 Key、额度和网络。'
  try {
    const quotaRes = await fetchMerchantAIQuota()
    aiQuota.value = quotaRes.data || aiQuota.value
  } catch (_) {}
  ElMessage.error(message)
}

async function runCurrentScenario() {
  const scenario = String(route.query.scenario || copyForm.scenario)
  if (scenario === 'short_video') {
    await generateVideoScript()
    return
  }
  await generateMarketingCopy()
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
</script>

<style scoped>
.ai-page {
  width: min(100%, 1680px);
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.ai-cockpit {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 330px;
  gap: 24px;
  min-height: 260px;
  padding: 30px;
  overflow: hidden;
  border: 1px solid rgba(147, 197, 253, 0.34);
  border-radius: 32px;
  background:
    radial-gradient(circle at 72% 16%, rgba(56, 189, 248, 0.42), transparent 28%),
    radial-gradient(circle at 8% 88%, rgba(37, 99, 235, 0.35), transparent 32%),
    linear-gradient(135deg, #061a33 0%, #0f4da8 56%, #06b6d4 100%);
  box-shadow: 0 28px 70px rgba(15, 39, 71, 0.18);
  color: #fff;
}

.ai-cockpit::after {
  content: "";
  position: absolute;
  inset: 18px;
  border-radius: 26px;
  border: 1px solid rgba(255, 255, 255, 0.12);
  pointer-events: none;
}

.cockpit-copy,
.quota-orb {
  position: relative;
  z-index: 1;
}

.cockpit-copy {
  display: flex;
  flex-direction: column;
  justify-content: center;
  max-width: 840px;
}

.eyebrow {
  color: #a7f3d0;
  font-size: 12px;
  font-weight: 900;
  letter-spacing: 0.16em;
  text-transform: uppercase;
}

.eyebrow.dark {
  color: #2563eb;
}

.cockpit-copy h1 {
  margin: 12px 0;
  font-size: clamp(32px, 4vw, 54px);
  line-height: 1.05;
  letter-spacing: -0.06em;
}

.cockpit-copy p {
  max-width: 760px;
  margin: 0;
  color: rgba(255, 255, 255, 0.78);
  font-size: 16px;
  line-height: 1.9;
}

.cockpit-actions,
.form-actions,
.inline-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.cockpit-actions {
  margin-top: 24px;
}

.ghost-button {
  color: #fff;
  border-color: rgba(255, 255, 255, 0.38);
  background: rgba(255, 255, 255, 0.12);
}

.quota-orb {
  align-self: stretch;
  display: flex;
  flex-direction: column;
  justify-content: center;
  border-radius: 28px;
  padding: 24px;
  background: rgba(255, 255, 255, 0.92);
  color: #0f172a;
  box-shadow: inset 0 0 0 1px rgba(37, 99, 235, 0.08);
}

.quota-orb span,
.metric-card span,
.poster-card span,
.action-card span {
  color: #64748b;
  font-size: 13px;
}

.quota-orb strong {
  margin-top: 8px;
  font-size: 64px;
  line-height: 0.95;
  letter-spacing: -0.07em;
}

.quota-orb small {
  margin-top: 6px;
  color: #2563eb;
  font-weight: 800;
}

.quota-orb p {
  margin: 12px 0 0;
  color: #64748b;
}

.quota-orb.warning {
  border: 1px solid #f59e0b;
  background: #fffbeb;
}

.quota-orb.exhausted {
  border: 1px solid #fecaca;
  background: #fff1f2;
}

.quota-progress {
  height: 8px;
  margin-top: 14px;
  overflow: hidden;
  border-radius: 999px;
  background: #e2e8f0;
}

.quota-progress i {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, #2563eb, #06b6d4);
}

.quota-orb.warning .quota-progress i {
  background: linear-gradient(90deg, #f59e0b, #f97316);
}

.quota-orb.exhausted .quota-progress i {
  background: linear-gradient(90deg, #ef4444, #f97316);
}

.ai-error-card {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  padding: 16px 18px;
  border: 1px solid #fecaca;
  border-radius: 8px;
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
  font-weight: 900;
}

.ai-error-card strong {
  margin-top: 6px;
  color: #0f172a;
  font-size: 18px;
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
  padding: 18px 20px;
  border: 1px solid #bfdbfe;
  border-radius: 8px;
  background:
    radial-gradient(circle at 100% 0%, rgba(14, 165, 233, 0.13), transparent 34%),
    #eff6ff;
}

.effect-strip {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  padding: 18px 20px;
  border: 1px solid #bfdbfe;
  border-radius: 8px;
  background:
    radial-gradient(circle at 100% 0%, rgba(14, 165, 233, 0.13), transparent 34%),
    #eff6ff;
}

.effect-strip span,
.effect-strip strong,
.effect-strip p {
  display: block;
}

.effect-strip span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 900;
}

.effect-strip strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 20px;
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
  font-weight: 900;
}

.scenario-context strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 20px;
}

.scenario-context p {
  margin: 7px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.metric-card,
.panel-card {
  border: 1px solid #dce8f5;
  border-radius: 26px;
  background: rgba(255, 255, 255, 0.9);
  box-shadow: 0 18px 46px rgba(15, 39, 71, 0.07);
}

.workbench-grid {
  display: grid;
  gap: 18px;
}

.studio-row {
  display: grid;
  grid-template-columns: minmax(420px, 0.88fr) minmax(560px, 1.12fr);
  gap: 18px;
  align-items: start;
}

.panel-card {
  padding: 22px;
}

.assist-card {
  min-height: 0;
}

.section-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}

.section-head.compact {
  align-items: center;
}

.section-head h2 {
  margin: 6px 0 8px;
  color: #0f172a;
  font-size: 24px;
  letter-spacing: -0.03em;
}

.section-head p {
  margin: 0;
  color: #64748b;
  line-height: 1.75;
}

.generator-card {
  background:
    radial-gradient(circle at right top, rgba(37, 99, 235, 0.08), transparent 34%),
    #fff;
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
  border-radius: 14px;
}

.result-card {
  min-height: 0;
}

.output-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: -6px 0 14px;
}

.output-meta span {
  padding: 5px 9px;
  border: 1px solid #dbeafe;
  border-radius: 999px;
  color: #2563eb;
  background: #eff6ff;
  font-size: 12px;
  font-weight: 700;
}

.output-meta.dark {
  margin: 0 0 12px;
}

.output-meta.dark span {
  color: #dbeafe;
  border-color: rgba(219, 234, 254, 0.24);
  background: rgba(255, 255, 255, 0.08);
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
  border-radius: 8px;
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
  font-weight: 900;
}

.structured-output strong {
  margin-top: 6px;
  color: #0f172a;
  font-size: 17px;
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
  border-radius: 22px;
  padding: 18px;
  color: #dbeafe;
  background:
    radial-gradient(circle at top right, rgba(37, 99, 235, 0.36), transparent 26%),
    #0f172a;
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
  border: 1px dashed #bfd4ef;
  border-radius: 22px;
  background: linear-gradient(135deg, #f8fbff, #eef6ff);
  text-align: center;
  color: #64748b;
}

.empty-result strong {
  color: #0f172a;
  font-size: 18px;
}

.bottom-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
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
  .ai-cockpit,
  .bottom-grid,
  .form-row,
  .structured-output {
    grid-template-columns: 1fr;
  }

  .ai-cockpit {
    padding: 22px;
  }

  .ai-error-card,
  .effect-strip {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
