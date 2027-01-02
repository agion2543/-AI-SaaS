<template>
  <div class="experience-page">
    <SqTopBar title="种草卡" />
    <header class="hero">
      <small>获客工具</small><h1>消费体验分享</h1>
      <p>顾客自愿整理真实体验，商家看入口、草稿与平台跳转的实际记录。</p>
      <label v-if="stores.length" class="store-select">门店
        <select v-model.number="storeId" :disabled="loading || saving" @change="loadConfig(storeId)">
          <option v-for="store in stores" :key="store.id" :value="store.id">{{ store.name }}</option>
        </select>
      </label>
    </header>
    <nav class="tabs" role="tablist">
      <button v-for="t in tabs" :key="t.key" role="tab" :aria-selected="tab === t.key" :class="{ active: tab === t.key }" @click="tab = t.key">{{ t.label }}<b v-if="t.key === 'feedback' && pendingFeedback" aria-label="待处理反馈数">{{ pendingFeedback }}</b></button>
    </nav>
    <div v-if="loading" class="state-wrap"><SqState type="loading" text="正在读取配置…" /></div>
    <div v-else-if="loadError" class="state-wrap"><SqState type="error" text="配置读取失败，请重试。" @retry="loadConfig()" /></div>
    <div v-else-if="!stores.length" class="state-wrap"><SqState type="empty" text="暂无门店，请先完成门店开通。" /></div>

    <template v-else>
      <section v-if="paused" class="panel paused-panel" role="alert">
        <strong>种草卡已到期，分享已暂停</strong>
        <p class="hint">顾客扫码只显示「谢谢惠顾」，不再进入分享。你的配置、餐品与历史数据都保留，续费后自动恢复；到期期间不能修改配置或下载新物料。</p>
        <button class="link-button" @click="router.push('/m/merchant/subscription')">去续费恢复</button>
      </section>
      <p v-else-if="access === 'trial'" class="hint trial-line">种草卡免费试用中{{ expireText }}，到期未续费顾客扫码将只显示谢谢惠顾。</p>
      <!-- 概览 -->
      <section v-if="tab === 'overview'" class="panel">
        <div class="complete">
          <div class="complete-copy"><strong>配置完成度 {{ completeness.percent }}%</strong>
            <span class="complete-track" aria-hidden="true"><i :style="{ width: completeness.percent + '%' }"></i></span>
            <p v-for="item in completeness.items" :key="item.key" class="hint">{{ item.done ? '✓' : '○' }} {{ item.label }}</p>
          </div>
          <button class="mini" @click="tab = 'config'">去配置</button>
        </div>
        <button v-if="pendingFeedback > 0" class="feedback-alert" @click="tab = 'feedback'">有 {{ pendingFeedback }} 条顾客私下反馈待处理，点击查看 ›</button>
        <SqState v-if="overviewError" type="error" text="概览数据读取失败，请重试。" @retry="loadOverview" />
        <template v-else>
          <h2>今日</h2>
          <div class="metrics today">
            <SqMetric v-for="m in metrics" :key="m.key" :label="m.label" :value="metricTotal(todayRows, m.key)" />
          </div>
          <h2>近 7 日 <small class="hint">较前 7 日</small></h2>
          <div class="metrics">
            <SqMetric v-for="m in metrics" :key="m.key" :label="m.label" :value="metricTotal(weekRows, m.key)" :hint="changeText(m.key)" />
          </div>
          <h2>近 7 日入口打开趋势</h2>
          <div class="trend" aria-label="近7日入口打开趋势">
            <div v-for="d in trend" :key="d.day" class="bar-wrap">
              <span class="bar-value">{{ d.count }}</span>
              <span class="bar" :style="{ height: barHeight(d.count) + 'px' }"></span>
              <span class="bar-label">{{ d.label }}</span>
            </div>
          </div>
          <h2>来源区分（近 7 日）</h2>
          <div v-for="s in sources" :key="s.key" class="source-row">
            <strong>{{ s.label }}</strong><span>入口 {{ s.entry }} · 草稿 {{ s.draft }} · 跳转 {{ s.click }}</span>
          </div>
          <SqNoticeBanner>口径：仅统计已记录的操作次数。平台跳转不代表发布、成交或新增收入；桌牌手动为顾客自行选择菜品，未关联订单。</SqNoticeBanner>
        </template>
      </section>

      <!-- 门店与链接 -->
      <section v-if="tab === 'config'" class="panel">
        <h2>门店与平台链接</h2>
        <label class="toggle"><input v-model="enabled" type="checkbox" /> 开启本店种草卡</label>
        <p class="hint">勾选要展示的平台并填写对应门店页面地址，可粘贴带分享文字的链接。</p>
        <div v-for="platform in platforms" :key="platform.key" class="platform" :class="{ selected: platform.selected }">
          <label class="toggle"><input v-model="platform.selected" type="checkbox" /> <i class="platform-mark" :data-platform="platform.key" aria-hidden="true">{{ platformMark(platform.key) }}</i> {{ platform.label }}</label>
          <template v-if="platform.selected">
            <label class="field">入口类型
              <select v-model="platform.linkType">
                <option value="profile">商家公开主页</option>
                <option value="store">门店公开页面</option>
                <option value="group_buy">公开团购页面</option>
              </select>
            </label>
            <input v-model.trim="platform.url" type="text" inputmode="url" placeholder="粘贴平台分享链接（可带分享文字）" :aria-label="platform.label + '入口地址'" />
            <a v-if="previewUrl(platform)" class="link-button" :href="previewUrl(platform)" target="_blank" rel="noopener noreferrer">预览链接</a>
          </template>
        </div>
        <h2>门店形象（选填）</h2>
        <div class="logo-row">
          <img v-if="logoUrl" :src="logoUrl" class="logo-preview" alt="门店 Logo 预览" />
          <div v-else class="logo-placeholder" aria-hidden="true">{{ storeName.slice(0, 1) }}</div>
          <div class="logo-actions">
            <label class="link-button">{{ logoUploading ? '上传中…' : '上传 Logo' }}
              <input type="file" accept=".jpg,.jpeg,.png,.webp" hidden :disabled="logoUploading" @change="uploadLogo" />
            </label>
            <button v-if="logoUrl" class="mini" @click="logoUrl = ''">移除</button>
            <p class="hint">jpg/png/webp，不超过 3MB。不上传则显示门店首字。</p>
          </div>
        </div>
        <label class="field">门店介绍（200 字内）
          <textarea v-model.trim="intro" maxlength="200" rows="3" placeholder="如：现磨咖啡与手作轻食，堂食外带都可以"></textarea>
        </label>
        <div class="field">品牌色（预设）
          <div class="swatches" role="radiogroup" aria-label="品牌色预设">
            <button v-for="preset in BRAND_PRESETS" :key="preset.key" type="button" role="radio" :aria-checked="brandColor === preset.value" :aria-label="preset.label" :class="{ active: brandColor === preset.value }" :style="{ background: preset.value }" @click="brandColor = preset.value"><span>{{ preset.label }}</span></button>
          </div>
        </div>
        <label class="field">自定义品牌色
          <span class="color-row">
            <input v-model="brandColor" type="color" aria-label="选择品牌色" />
            <input v-model.trim="brandColor" type="text" placeholder="#0f2747（留空用默认深蓝）" aria-label="品牌色色值" />
            <button v-if="brandColor" class="mini" @click="brandColor = ''">恢复默认</button>
          </span>
        </label>
        <p class="hint">品牌色只用于顾客页欢迎区、主按钮与桌牌，过浅的颜色会自动加深保证文字清晰。</p>
        <label class="field">原有点单入口链接（选填）
          <input v-model.trim="orderEntryUrl" type="text" inputmode="url" placeholder="粘贴原有小程序/点单页链接（可带分享文字）" />
        </label>
        <p class="hint">配置后顾客分享页会显示「去点单」入口，与分享流程分开。</p>
        <h2>一码多入口（选填）</h2>
        <p class="hint">顾客扫桌牌先看到这些入口，分享体验保留在下方。只填门店自己的链接。</p>
        <div v-for="entry in entryDefs" :key="entry.key" class="platform" :class="{ selected: entries[entry.key].selected }">
          <label class="toggle"><input v-model="entries[entry.key].selected" type="checkbox" /> {{ entry.label }}</label>
          <template v-if="entries[entry.key].selected">
            <input v-if="entry.key !== 'wifi'" v-model.trim="entries[entry.key].url" type="text" inputmode="url" :placeholder="entry.placeholder" :aria-label="entry.label + '链接'" />
            <input v-if="entry.key === 'wifi'" v-model.trim="entries.wifi.text" type="text" maxlength="100" placeholder="如：WiFi 名称 SQ-Guest，密码 88888888" aria-label="WiFi 信息" />
            <template v-if="entry.key === 'wechat'">
              <div class="logo-row">
                <img v-if="entries.wechat.image_url" :src="entries.wechat.image_url" class="logo-preview" alt="微信二维码预览" />
                <label class="link-button">{{ wechatUploading ? '上传中…' : '上传微信二维码' }}
                  <input type="file" accept=".jpg,.jpeg,.png,.webp" hidden :disabled="wechatUploading" @change="uploadWechatQr" />
                </label>
                <button v-if="entries.wechat.image_url" class="mini" @click="entries.wechat.image_url = ''">移除二维码</button>
              </div>
              <input v-model.trim="entries.wechat.text" type="text" maxlength="40" placeholder="微信号（选填，顾客点击复制）" aria-label="微信号" />
              <p class="hint">加微信可填链接、传二维码、填微信号，或组合填写。</p>
            </template>
          </template>
        </div>
        <template v-if="!zhongcaokaOnly"><h2>领券福利（选填）</h2>
        <label class="toggle"><input v-model="couponEnabled" type="checkbox" /> 开启顾客领券</label>
        <template v-if="couponEnabled">
          <label class="field">券名称<input v-model.trim="couponTitle" type="text" maxlength="60" placeholder="如：到店立减券" /></label>
          <div class="dates coupon-fields">
            <label class="field">优惠金额（元）<input v-model.number="couponAmountYuan" type="number" min="0" step="0.01" inputmode="decimal" /></label>
            <label class="field">使用门槛（元）<input v-model.number="couponThresholdYuan" type="number" min="0" step="0.01" inputmode="decimal" /></label>
            <label class="field">有效天数<input v-model.number="couponValidDays" type="number" min="1" max="365" inputmode="numeric" /></label>
          </div>
          <SqNoticeBanner>口径：领券是到店福利，与分享体验完全分开，不绑评价。使用商擎点单的门店，顾客下单可用手机号查券抵扣；使用外部收银系统的门店，这里只登记领取，顾客到店出示券码后由商家手动核对确认，不与外部系统自动核销。</SqNoticeBanner>
        </template></template>
        <SqButton block :disabled="saving || paused" @click="save">{{ paused ? '已到期，续费后可修改' : saving ? '保存中…' : '保存配置' }}</SqButton>
        <p v-if="saveMessage" role="status" class="hint">{{ saveMessage }}</p>
      </section>
      <ExperienceOrderConnection v-if="tab === 'config' && storeId" :key="storeId" :store-id="Number(storeId)" />

      <!-- 桌牌物料 -->
      <section v-if="tab === 'material'" class="panel">
        <h2>桌牌物料</h2>
        <template v-if="savedEnabled && deskUrl">
          <p class="hint">统一样式模板：选尺寸生成本店桌牌图，下载 PNG 后自己去打印店制作摆放，平台不邮寄。建议哑膜/覆膜防油污；支持读取网址的 NFC 标签也可写入同一链接。</p>
          <div class="seg">
            <button :class="{ active: materialSize === 'desk' }" @click="materialSize = 'desk'">桌面立牌</button>
            <button :class="{ active: materialSize === 'counter' }" @click="materialSize = 'counter'">收银台立牌</button>
            <button :class="{ active: materialSize === 'a5' }" @click="materialSize = 'a5'">A5 海报</button>
            <button :class="{ active: materialSize === 'a4' }" @click="materialSize = 'a4'">A4 海报</button>
          </div>
          <canvas ref="materialCanvas" class="material-preview" aria-label="桌牌预览"></canvas>
          <button class="link-button" :disabled="materialBusy || paused" @click="downloadMaterial">{{ paused ? '已到期，续费后下载' : materialBusy ? '生成中…' : '下载打印图' }}</button>
          <img v-if="qrImage" :src="qrImage" class="desk-qr" alt="本店种草卡二维码" />
          <input :value="deskUrl" readonly aria-label="桌牌链接" @focus="$event.target.select()" />
          <div class="row">
            <a v-if="qrImage" class="link-button" :href="qrImage" :download="'experience-' + storeId + '.png'">下载二维码</a>
            <a class="link-button" :href="deskUrl" target="_blank" rel="noopener noreferrer">预览顾客入口</a>
          </div>
        </template>
        <template v-else>
          <SqState type="empty" text="先在「门店与链接」开启种草卡并保存，桌牌入口生成后可制作物料。" />
          <button class="mini empty-action" @click="tab = 'config'">去开启</button>
        </template>
      </section>

      <!-- 分享统计 -->
      <section v-if="tab === 'stats'" class="panel">
        <template v-if="!zhongcaokaOnly"><h2>券码手动核销确认</h2>
        <p class="hint">顾客到店出示券码后输入确认。商擎点单门店也可在订单中用券；外部收银门店以此处手动确认为准。</p>
        <div class="dates">
          <label class="field">券码<input v-model.trim="redeemCode" type="text" placeholder="如 ZC1A2B3C4D5E6F" aria-label="券码" /></label>
        </div>
        <button class="link-button" :disabled="redeeming || !redeemCode" @click="redeemCoupon">{{ redeeming ? '确认中…' : '确认核销' }}</button>
        <p v-if="redeemMessage" role="status" class="hint">{{ redeemMessage }}</p></template>
        <h2>分享统计</h2>
        <div class="dates">
          <label class="field">开始日期<input v-model="startDate" type="date" /></label>
          <label class="field">结束日期<input v-model="endDate" type="date" /></label>
        </div>
        <button class="link-button" :disabled="statsLoading" @click="loadStats">{{ statsLoading ? '查询中…' : '查询统计' }}</button>
        <SqState v-if="statsError" type="error" text="统计读取失败，请重试。" @retry="loadStats" />
        <template v-else-if="statsLoaded">
          <SqNoticeBanner>{{ experienceConclusion(rows, previousRows) }}</SqNoticeBanner>
          <div class="metrics">
            <SqMetric v-for="m in metrics" :key="m.key" :label="m.label" :value="metricTotal(rows, m.key)" />
          </div>
          <h2>转化漏斗（所选周期）</h2>
          <div class="funnel">
            <div v-for="stage in funnel" :key="stage.key" class="funnel-row">
              <span class="funnel-label">{{ stage.label }}</span>
              <span class="funnel-bar"><i :style="{ width: funnelWidth(stage) + '%' }"></i></span>
              <strong>{{ stage.count }}</strong>
              <small>较上一步 {{ formatRate(stage.rateFromPrevious) }} · 较扫码 {{ formatRate(stage.rateFromEntry) }}</small>
            </div>
          </div>
          <div class="seg">
            <button v-for="src in funnelSources" :key="src.key" :class="{ active: funnelSource === src.key }" @click="funnelSource = src.key">{{ src.label }}</button>
          </div>
          <p class="hint">漏斗只统计已记录的操作次数：入口点击、平台跳转都是点击记录，不代表发布、成交或新增收入<template v-if="!zhongcaokaOnly">；领券登记与核销确认分开计数</template>。</p>
          <div v-if="previousRows !== null" class="comparison">
            <strong>与前一等长周期比较</strong>
            <p class="hint">{{ previousRange.start }} 至 {{ previousRange.end }}</p>
            <p v-for="m in metrics" :key="m.key" class="hint">{{ m.label }} · {{ experienceCountChange(metricTotal(rows, m.key), metricTotal(previousRows, m.key)) }}</p>
          </div>
          <p v-else class="hint">前一周期数据暂不可用，暂不比较。</p>
          <h2>来源区分</h2>
          <div v-for="s in sourceTotals(rows)" :key="s.key" class="source-row">
            <strong>{{ s.label }}</strong><span>入口 {{ s.entry }} · 草稿 {{ s.draft }} · 跳转 {{ s.click }}</span>
          </div>
          <p v-if="!rows.length" class="hint">所选范围暂无已记录事件。顾客入口接入后才会产生记录。</p>
          <p v-for="row in platformRows" :key="row.event_type + row.platform" class="hint">{{ platformLabel(row.platform) }} · 跳转 {{ row.count }} 次</p>
        </template>
        <SqNoticeBanner>口径：仅统计已记录的操作次数。平台跳转不代表发布、成交或新增收入；桌牌手动为顾客自行选择，未关联订单。</SqNoticeBanner>
      </section>

      <!-- 私下反馈 -->
      <section v-if="tab === 'feedback'" class="panel">
        <h2>顾客私下反馈 <small v-if="pendingFeedback" class="hint">待处理 {{ pendingFeedback }} 条</small></h2>
        <p class="hint">顾客通过桌牌直接反馈给门店的沟通渠道。处理好问题、主动联系顾客即可；不要求顾客修改或删除任何平台评价。</p>
        <div class="seg">
          <button v-for="f in feedbackFilters" :key="f.key" :class="{ active: feedbackFilter === f.key }" @click="feedbackFilter = f.key; loadFeedbacks()">{{ f.label }}</button>
        </div>
        <SqState v-if="feedbackError" type="error" text="反馈读取失败，请重试。" @retry="loadFeedbacks" />
        <SqState v-else-if="feedbackLoaded && !feedbacks.length" type="empty" text="暂无私下反馈。顾客在桌牌页点「有意见先跟店里说」提交后会显示在这里。" />
        <article v-for="item in feedbacks" :key="item.id" class="feedback-item">
          <div class="feedback-head">
            <strong>{{ feedbackCategoryLabel(item.category) }}</strong>
            <span class="status-pill" :class="item.status">{{ feedbackStatusLabel(item.status) }}</span>
          </div>
          <p>{{ item.content }}</p>
          <p class="hint">{{ formatFeedbackTime(item.created_at) }} · {{ feedbackSourceLabel(item.source) }}<template v-if="item.phone"> · 顾客电话 {{ item.phone }}</template></p>
          <p v-if="item.handler_note" class="hint">处理备注：{{ item.handler_note }}</p>
          <div class="row">
            <button v-if="item.status === 'pending'" class="mini" :disabled="feedbackBusy === item.id" @click="setFeedbackStatus(item, 'processing')">开始处理</button>
            <button v-if="item.status !== 'resolved'" class="mini" :disabled="feedbackBusy === item.id" @click="setFeedbackStatus(item, 'resolved')">标记已处理</button>
            <button v-if="item.status === 'resolved'" class="mini" :disabled="feedbackBusy === item.id" @click="setFeedbackStatus(item, 'pending')">重新打开</button>
          </div>
        </article>
        <p v-if="feedbackMessage" role="status" class="hint">{{ feedbackMessage }}</p>
      </section>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import SqTopBar from '@/components/mobile/SqTopBar.vue'
import { useRoute, useRouter } from 'vue-router'
import QRCode from 'qrcode'
import ExperienceOrderConnection from '@/components/ExperienceOrderConnection.vue'
import { previousExperiencePeriod, experienceCountChange } from '@/utils/experienceShareReview'
import { visibleExperienceMetrics, metricTotal, sourceTotals, dailySeries, configCompleteness, splitEventType, funnelStages, formatRate, experienceConclusion } from '@/utils/experienceStats'
import { fetchExperienceShareConfig, saveExperienceShareConfig, fetchExperienceShareStats, uploadMerchantProductImage, redeemExperienceCoupon, fetchExperienceFeedbacks, updateExperienceFeedbackStatus } from '@/api/modules'
import { safeBrandColor, normalizeBrandColor, BRAND_PRESETS } from '@/utils/experienceBrand'
import SqMetric from '@/components/mobile/SqMetric.vue'
import SqState from '@/components/mobile/SqState.vue'
import SqButton from '@/components/mobile/SqButton.vue'
import SqNoticeBanner from '@/components/mobile/SqNoticeBanner.vue'
import { extractPlatformUrl } from '@/utils/experiencePlatformUrl'
import { platformMarks } from '@/utils/experienceShareClient'
import { isZhongcaokaOnly } from '@/utils/productLine'
import { mobileSubscriptionMerchant } from '@/utils/mobileMerchantSubscription'
const router = useRouter()
const zhongcaokaOnly = computed(() => isZhongcaokaOnly(mobileSubscriptionMerchant.value))
const tabs = [
  { key: 'overview', label: '概览' }, { key: 'config', label: '门店与链接' },
  { key: 'material', label: '桌牌物料' }, { key: 'stats', label: '分享统计' }, { key: 'feedback', label: '私下反馈' },
]
const route = useRoute()
const tab = ref(['overview','config','material','stats','feedback'].includes(route.query.tab) ? route.query.tab : 'overview')
const stores = ref([]); const storeId = ref(0)
const access = ref(''); const paused = computed(() => access.value === 'expired'); const expireAt = ref('')
const expireText = computed(() => expireAt.value ? '，到期 ' + String(expireAt.value).slice(0, 10) : '')
const enabled = ref(false); const savedEnabled = ref(false)
const qrImage = ref('')
const deskUrl = computed(() => savedEnabled.value && storeId.value ? window.location.origin + '/m/experience/' + storeId.value : '')
const storeName = computed(() => stores.value.find(s => s.id === storeId.value)?.name || '本店')
watch(deskUrl, async (url) => {
  qrImage.value = ''
  if (!url) return
  try {
    const image = await QRCode.toDataURL(url, { width: 480, margin: 2 })
    if (deskUrl.value === url) qrImage.value = image
  } catch { /* link remains available */ }
})
const definitions = [
  { key: 'dianping', label: '大众点评' }, { key: 'douyin', label: '抖音' },
  { key: 'red', label: '小红书' }, { key: 'meituan', label: '美团' },
  { key: 'kuaishou', label: '快手' }, { key: 'gaode', label: '高德地图' },
]
const emptyPlatforms = () => definitions.map(p => ({ ...p, selected: false, url: '', linkType: 'store' }))
const previewUrl = platform => extractPlatformUrl(platform.url)
const platformMark = key => platformMarks[key] || '去'
const platforms = ref(emptyPlatforms())
const logoUrl = ref(''); const intro = ref(''); const brandColor = ref(''); const orderEntryUrl = ref('')
const entryDefs = [
  { key: 'group_buy', label: '团购入口', placeholder: '粘贴门店团购链接（可带分享文字）' },
  { key: 'wechat', label: '加微信', placeholder: '粘贴加微信链接（选填）' },
  { key: 'member', label: '会员入口', placeholder: '粘贴会员页链接（可带分享文字）' },
  { key: 'wifi', label: '门店 WiFi', placeholder: '' },
  { key: 'order', label: '点单入口', placeholder: '粘贴点单链接（可带分享文字）' },
]
const emptyEntries = () => Object.fromEntries(entryDefs.map(e => [e.key, { selected: false, url: '', image_url: '', text: '' }]))
const entries = ref(emptyEntries())
const wechatUploading = ref(false)
async function uploadWechatQr(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file || wechatUploading.value) return
  if (file.size > 3 * 1024 * 1024) { saveMessage.value = '二维码图片不能超过 3MB。'; return }
  wechatUploading.value = true
  try {
    const form = new FormData(); form.append('file', file)
    const res = await uploadMerchantProductImage(form)
    entries.value.wechat.image_url = res?.data?.url || ''
    saveMessage.value = entries.value.wechat.image_url ? '二维码已上传，保存配置后生效。' : '二维码上传失败，请重试。'
  } catch { saveMessage.value = '二维码上传失败，请检查图片后重试。' } finally { wechatUploading.value = false }
}
const couponEnabled = ref(false); const couponTitle = ref('')
const couponAmountYuan = ref(5); const couponThresholdYuan = ref(0); const couponValidDays = ref(30)
const redeemCode = ref(''); const redeeming = ref(false); const redeemMessage = ref('')
async function redeemCoupon() {
  if (!redeemCode.value || redeeming.value) return
  redeeming.value = true; redeemMessage.value = ''
  try {
    const res = await redeemExperienceCoupon(redeemCode.value)
    redeemMessage.value = `券码 ${res?.data?.coupon?.coupon_no || redeemCode.value} 已手动核销确认。`
    redeemCode.value = ''
    void loadStats()
  } catch { redeemMessage.value = '核销失败：券码不存在、已核销或已过期，请核对后重试。' } finally { redeeming.value = false }
}
const logoUploading = ref(false)
const savedBrand = ref(''); const savedLogo = ref('')
async function uploadLogo(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file || logoUploading.value) return
  if (file.size > 3 * 1024 * 1024) { saveMessage.value = 'Logo 图片不能超过 3MB。'; return }
  logoUploading.value = true
  try {
    const form = new FormData(); form.append('file', file)
    const res = await uploadMerchantProductImage(form)
    logoUrl.value = res?.data?.url || ''
    saveMessage.value = logoUrl.value ? 'Logo 已上传，保存配置后生效。' : 'Logo 上传失败，请重试。'
  } catch { saveMessage.value = 'Logo 上传失败，请检查图片后重试。' } finally { logoUploading.value = false }
}
const loading = ref(true); const loadError = ref(false)
const saving = ref(false); const saveMessage = ref('')
const metrics = computed(() => visibleExperienceMetrics(zhongcaokaOnly.value))
const completeness = computed(() => configCompleteness({
  enabled: savedEnabled.value,
  platformCount: platforms.value.filter(p => p.selected && extractPlatformUrl(p.url)).length,
  hasDeskUrl: Boolean(deskUrl.value),
}))
function localDate(date) {
  return [date.getFullYear(), String(date.getMonth() + 1).padStart(2, '0'), String(date.getDate()).padStart(2, '0')].join('-')
}
function daysAgo(n) { const d = new Date(); d.setDate(d.getDate() - n); return localDate(d) }
const todayRows = ref([]); const weekRows = ref([]); const prevWeekRows = ref([])
const weekDaily = ref([]); const overviewError = ref(false)
const trend = computed(() => dailySeries(weekDaily.value, 'entry_viewed', 7))
const sources = computed(() => sourceTotals(weekRows.value))
const barHeight = count => {
  const max = Math.max(1, ...trend.value.map(d => d.count))
  return Math.max(4, Math.round(count / max * 72))
}
const changeText = key => experienceCountChange(metricTotal(weekRows.value, key), metricTotal(prevWeekRows.value, key))
let requestVersion = 0
async function loadOverview() {
  if (!storeId.value) return
  const version = requestVersion
  overviewError.value = false
  try {
    const [today, week, prev] = await Promise.all([
      fetchExperienceShareStats({ store_id: storeId.value, start_date: daysAgo(0), end_date: daysAgo(0) }),
      fetchExperienceShareStats({ store_id: storeId.value, start_date: daysAgo(6), end_date: daysAgo(0) }),
      fetchExperienceShareStats({ store_id: storeId.value, start_date: daysAgo(13), end_date: daysAgo(7) }),
    ])
    if (version !== requestVersion) return
    todayRows.value = today?.data?.rows || []
    weekRows.value = week?.data?.rows || []
    weekDaily.value = week?.data?.daily || []
    prevWeekRows.value = prev?.data?.rows || []
  } catch { if (version === requestVersion) overviewError.value = true }
}
const rows = ref([]); const previousRows = ref(null); const previousRange = ref(null)
const statsLoading = ref(false); const statsLoaded = ref(false); const statsError = ref(false)
let statsVersion = 0
const startDate = ref(daysAgo(29)); const endDate = ref(daysAgo(0))
const platformRows = computed(() => rows.value.filter(r => splitEventType(r.event_type).type === 'platform_clicked' && r.platform))
const platformLabel = key => definitions.find(p => p.key === key)?.label || key
function applyConfig(config) {
  enabled.value = Boolean(config?.enabled)
  savedEnabled.value = enabled.value
  logoUrl.value = config?.logo_url || ''; savedLogo.value = logoUrl.value
  intro.value = config?.intro || ''
  brandColor.value = config?.brand_color || ''; savedBrand.value = brandColor.value
  orderEntryUrl.value = config?.order_entry_url || ''
  entries.value = emptyEntries()
  for (const saved of config?.entries || []) {
    if (entries.value[saved.key]) entries.value[saved.key] = { selected: true, url: saved.url || '', image_url: saved.image_url || '', text: saved.text || '' }
  }
  couponEnabled.value = Boolean(config?.coupon_enabled)
  couponTitle.value = config?.coupon_title || ''
  couponAmountYuan.value = config?.coupon_amount ? config.coupon_amount / 100 : 5
  couponThresholdYuan.value = config?.coupon_threshold ? config.coupon_threshold / 100 : 0
  couponValidDays.value = config?.coupon_valid_days || 30
  platforms.value = emptyPlatforms().map(p => {
    const saved = (config?.platforms || []).find(item => item.key === p.key)
    return { ...p, selected: Boolean(saved), url: saved?.url || '', linkType: saved?.link_type || 'store' }
  })
}
const funnelSource = ref('')
const funnelSources = [{ key: '', label: '全部来源' }, { key: 'table', label: '桌牌手动' }, { key: 'order', label: '商擎订单' }, { key: 'external', label: '外部订单' }]
const funnel = computed(() => funnelStages(rows.value, funnelSource.value, zhongcaokaOnly.value))
const funnelWidth = stage => {
  const max = Math.max(1, ...funnel.value.map(x => x.count))
  return Math.max(2, Math.round(stage.count / max * 100))
}
const feedbacks = ref([]); const pendingFeedback = ref(0)
const feedbackFilter = ref(''); const feedbackLoaded = ref(false); const feedbackError = ref(false)
const feedbackBusy = ref(0); const feedbackMessage = ref('')
const feedbackFilters = [{ key: '', label: '全部' }, { key: 'pending', label: '待处理' }, { key: 'processing', label: '处理中' }, { key: 'resolved', label: '已处理' }]
const feedbackCategoryLabel = key => ({ taste: '口味', service: '服务', hygiene: '卫生', wait: '等待时间', price: '价格', other: '其他' })[key] || '其他'
const feedbackStatusLabel = key => ({ pending: '待处理', processing: '处理中', resolved: '已处理' })[key] || key
const feedbackSourceLabel = key => ({ table: '桌牌手动', order: '商擎订单', external: '外部订单' })[key] || '桌牌手动'
const formatFeedbackTime = value => value ? String(value).slice(0, 16).replace('T', ' ') : ''
async function loadFeedbacks() {
  if (!storeId.value) return
  feedbackError.value = false
  try {
    const res = await fetchExperienceFeedbacks({ store_id: storeId.value, status: feedbackFilter.value || undefined })
    feedbacks.value = res?.data?.items || []
    pendingFeedback.value = res?.data?.pending_count || 0
    feedbackLoaded.value = true
  } catch { feedbackError.value = true }
}
async function setFeedbackStatus(item, status) {
  if (feedbackBusy.value) return
  feedbackBusy.value = item.id; feedbackMessage.value = ''
  try {
    await updateExperienceFeedbackStatus(item.id, { status })
    feedbackMessage.value = '处理状态已更新。'
    await loadFeedbacks()
  } catch { feedbackMessage.value = '更新失败：只有商家管理员可处理反馈，请重试。' } finally { feedbackBusy.value = 0 }
}
async function loadConfig(id) {
  const version = ++requestVersion
  ++statsVersion
  loading.value = true; savedEnabled.value = false; loadError.value = false
  saveMessage.value = ''; statsLoaded.value = false; statsLoading.value = false
  try {
    const res = await fetchExperienceShareConfig(id)
    if (version !== requestVersion) return
    access.value = res?.data?.access || ''; expireAt.value = res?.data?.expire_at || ''
    stores.value = Array.isArray(res?.data?.stores) ? res.data.stores : []
    storeId.value = res?.data?.config?.store_id || 0
    applyConfig(res?.data?.config)
    if (storeId.value) { await loadOverview(); await loadStats(); await loadFeedbacks() }
  } catch {
    if (version === requestVersion) loadError.value = true
  } finally { if (version === requestVersion) loading.value = false }
}
async function save() {
  if (!storeId.value || saving.value) return
  for (const platform of platforms.value) {
    if (platform.selected && platform.url) platform.url = extractPlatformUrl(platform.url) || platform.url
  }
  const invalid = platforms.value.find(p => p.selected && !extractPlatformUrl(p.url))
  if (invalid) { saveMessage.value = `「${invalid.label}」链接里没找到网址，请粘贴平台分享的链接后重试。`; return }
  if (brandColor.value && !normalizeBrandColor(brandColor.value)) { saveMessage.value = '品牌色格式无效，请用颜色选择器或填写如 #0f2747。'; return }
  if (orderEntryUrl.value) orderEntryUrl.value = extractPlatformUrl(orderEntryUrl.value) || orderEntryUrl.value
  if (orderEntryUrl.value && !extractPlatformUrl(orderEntryUrl.value)) { saveMessage.value = '原有点单入口链接里没找到网址，请粘贴完整链接后重试。'; return }
  const selected = platforms.value.filter(p => p.selected).map(p => ({ key: p.key, url: extractPlatformUrl(p.url), link_type: p.linkType }))
  const entryPayload = []
  for (const def of entryDefs) {
    const entry = entries.value[def.key]
    if (!entry.selected) continue
    if (def.key === 'wifi') {
      if (!entry.text) { saveMessage.value = '请填写 WiFi 信息，或取消勾选门店 WiFi。'; return }
      entryPayload.push({ key: 'wifi', text: entry.text })
    } else if (def.key === 'wechat') {
      const url = entry.url ? extractPlatformUrl(entry.url) : ''
      if (entry.url && !url) { saveMessage.value = '加微信链接里没找到网址，请粘贴完整链接后重试。'; return }
      if (!url && !entry.image_url && !entry.text) { saveMessage.value = '加微信入口请填写链接、上传二维码或填写微信号。'; return }
      entryPayload.push({ key: 'wechat', url, image_url: entry.image_url, text: entry.text })
    } else {
      const url = extractPlatformUrl(entry.url)
      if (!url) { saveMessage.value = `「${def.label}」链接里没找到网址，请粘贴完整链接后重试。`; return }
      entryPayload.push({ key: def.key, url })
    }
  }
  if (couponEnabled.value && (!(couponAmountYuan.value > 0) || couponThresholdYuan.value < 0 || !(couponValidDays.value >= 1 && couponValidDays.value <= 365))) {
    saveMessage.value = '领券金额、门槛或有效天数不合理，请检查。'; return
  }
  if (enabled.value && !selected.length && !entryPayload.length && !couponEnabled.value) { saveMessage.value = '开启时至少配置一个平台、多入口或领券。'; return }
  saving.value = true; saveMessage.value = ''
  try {
    const res = await saveExperienceShareConfig({ store_id: storeId.value, enabled: enabled.value, platforms: selected, logo_url: logoUrl.value, intro: intro.value, brand_color: brandColor.value, order_entry_url: orderEntryUrl.value ? extractPlatformUrl(orderEntryUrl.value) : '', entries: entryPayload, coupon_enabled: zhongcaokaOnly.value ? false : couponEnabled.value, coupon_title: couponTitle.value, coupon_amount: Math.round(couponAmountYuan.value * 100), coupon_threshold: Math.round(couponThresholdYuan.value * 100), coupon_valid_days: couponValidDays.value })
    applyConfig(res?.data?.config)
    saveMessage.value = '配置已保存。'
    void loadOverview()
  } catch { saveMessage.value = '保存失败，请检查配置后重试。' } finally { saving.value = false }
}
async function loadStats() {
  const version = ++statsVersion
  statsError.value = false; statsLoading.value = true; statsLoaded.value = false
  previousRows.value = null; previousRange.value = null
  if (!storeId.value || !startDate.value || !endDate.value || startDate.value > endDate.value) {
    statsError.value = true; statsLoading.value = false; return
  }
  const range = previousExperiencePeriod(startDate.value, endDate.value)
  if (!range) { statsError.value = true; statsLoading.value = false; return }
  const store = storeId.value
  try {
    const [current, previous] = await Promise.allSettled([
      fetchExperienceShareStats({ store_id: store, start_date: startDate.value, end_date: endDate.value }),
      fetchExperienceShareStats({ store_id: store, start_date: range.start, end_date: range.end }),
    ])
    if (version !== statsVersion) return
    if (current.status !== 'fulfilled' || !Array.isArray(current.value?.data?.rows)) throw new Error('统计读取失败')
    rows.value = current.value.data.rows
    if (previous.status === 'fulfilled' && Array.isArray(previous.value?.data?.rows)) {
      previousRows.value = previous.value.data.rows; previousRange.value = range
    }
    statsLoaded.value = true
  } catch { if (version === statsVersion) statsError.value = true }
  finally { if (version === statsVersion) statsLoading.value = false }
}
watch([startDate, endDate], () => { ++statsVersion; statsLoaded.value = false; statsLoading.value = false; statsError.value = false })

// 桌牌物料：canvas 生成可打印图片（门店名+二维码+引导文案）
const materialSize = ref('desk')
const materialCanvas = ref(null)
const materialBusy = ref(false)
async function drawMaterial() {
  const canvas = materialCanvas.value
  if (!canvas || !qrImage.value) return
  const counter = materialSize.value === 'counter'
  const sizes = { desk: [750, 1050], counter: [900, 720], a5: [1240, 1748], a4: [1748, 2480] }
  const [W, H] = sizes[materialSize.value] || sizes.desk
  canvas.width = W; canvas.height = H
  const ctx = canvas.getContext('2d')
  const brand = safeBrandColor(savedBrand.value)
  const grad = ctx.createLinearGradient(0, 0, W, H)
  grad.addColorStop(0, brand); grad.addColorStop(1, '#0f2747')
  ctx.fillStyle = grad; ctx.fillRect(0, 0, W, H)
  ctx.fillStyle = '#ffffff'
  const pad = 36
  ctx.beginPath(); ctx.roundRect(pad, pad, W - pad * 2, H - pad * 2, 32); ctx.fill()
  ctx.fillStyle = brand; ctx.textAlign = 'center'
  let titleY = pad + 86
  if (savedLogo.value) {
    const logo = new Image(); logo.crossOrigin = 'anonymous'
    const loaded = await new Promise(resolve => { logo.onload = () => resolve(true); logo.onerror = () => resolve(false); logo.src = savedLogo.value })
    if (loaded) {
      const size = counter ? 84 : 110
      ctx.save(); ctx.beginPath(); ctx.roundRect((W - size) / 2, pad + 28, size, size, 20); ctx.clip()
      ctx.drawImage(logo, (W - size) / 2, pad + 28, size, size); ctx.restore()
      titleY = pad + 28 + size + 58
    }
  }
  ctx.font = 'bold 54px sans-serif'
  ctx.fillText(storeName.value, W / 2, titleY, W - pad * 4)
  ctx.font = '34px sans-serif'; ctx.fillStyle = '#64748b'
  ctx.fillText(counter ? '扫码整理本次消费体验' : '吃得怎么样？扫码说说', W / 2, titleY + 56, W - pad * 4)
  const img = new Image()
  await new Promise(resolve => { img.onload = resolve; img.onerror = resolve; img.src = qrImage.value })
  const qrSize = Math.round(Math.min(W, H) * (counter ? 0.36 : 0.58))
  const qrY = titleY + 94
  ctx.drawImage(img, (W - qrSize) / 2, qrY, qrSize, qrSize)
  ctx.fillStyle = '#334155'; ctx.font = 'bold 32px sans-serif'
  ctx.fillText('扫码 → 选菜品 → 整理草稿', W / 2, qrY + qrSize + 58, W - pad * 4)
  ctx.fillStyle = '#64748b'; ctx.font = '28px sans-serif'
  ctx.fillText('按真实感受填写即可', W / 2, qrY + qrSize + 104, W - pad * 4)
  if (storeName.value.includes('验收') || storeName.value.includes('演示')) {
    ctx.fillStyle = '#b45309'; ctx.font = 'bold 28px sans-serif'
    ctx.fillText('演示数据', W / 2, H - pad - 28)
  }
}
watch([tab, materialSize, qrImage, storeName, savedBrand, savedLogo], async () => {
  if (tab.value !== 'material') return
  await nextTick(); void drawMaterial()
})
async function downloadMaterial() {
  if (materialBusy.value) return
  materialBusy.value = true
  try {
    await drawMaterial()
    const a = document.createElement('a')
    a.href = materialCanvas.value.toDataURL('image/png')
    a.download = `zhongcaoka-${materialSize.value}-${storeId.value}.png`
    a.click()
  } finally { materialBusy.value = false }
}
onMounted(() => loadConfig())
</script>

<style scoped>
.experience-page{min-height:100vh;background:var(--sq-page-bg);padding-bottom: 80px;color:var(--sq-text)}
.hero{padding: 12px 16px;background:var(--sq-hero-gradient);color:white}
h1,h2,p{margin: 0}h1{font-size: 24px;margin: 4px 0}h2{font-size: 17px;margin-top: 6px}.hero p,.hint{font-size: 14px;line-height:1.6}.hero small{color:var(--sq-text-on-hero)}
.store-select{display:flex;align-items:center;gap: 8px;margin-top: 12px;font-size: 13px}
.store-select select{flex:1;min-height:44px;border-radius: var(--sq-radius-control);border:0;padding: 8px;font:inherit;color:var(--sq-text)}
.tabs{display:flex;gap: 8px;padding: 10px 12px 0}
.tabs button{flex:1;padding: 0 4px;min-height:44px;border:1px solid var(--sq-border);background:var(--sq-card-bg);border-radius: var(--sq-radius-control);font:inherit;font-size: 14px;color:var(--sq-text-secondary)}
.tabs button.active{background:var(--sq-primary);border-color:var(--sq-primary);color:white;font-weight:600}
.paused-panel{border-color:var(--sq-warning,#b45309)}
.trial-line{margin:12px 12px 0}
.panel{margin: 12px;padding: 16px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg);display:grid;gap: 12px;box-shadow:var(--sq-shadow-card)}
.state-wrap{margin: 12px}.state-wrap .sq-state{margin-top: 0}
.field{display:grid;gap: 4px;font-size: 14px;color:var(--sq-text-secondary)}.toggle{display:flex;align-items:center;gap: 8px;font-size: 15px;min-height:44px}
select,input[type=text],input[type=date]{width:100%;box-sizing:border-box;border:1px solid var(--sq-input-border);border-radius: var(--sq-radius-control);padding: 8px;background:var(--sq-card-bg);color:var(--sq-text);font:inherit;min-height:44px}
.platform{display:grid;gap: 8px;padding: 12px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-control)}.hint{color:var(--sq-text-secondary)}
.complete{display:flex;justify-content:space-between;gap: 12px;background:var(--sq-soft-blue-bg);border-radius: var(--sq-radius-control);padding: 12px}
.metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap: 8px}
.metrics .sq-metric{background:var(--sq-soft-blue-bg);padding: 12px 8px;border-radius: var(--sq-radius-control);text-align:center}
.metrics.today .sq-metric{background:var(--sq-hero-gradient)}
.metrics.today .sq-metric :deep(span),.metrics.today .sq-metric :deep(small){color:var(--sq-text-on-hero)}
.metrics.today .sq-metric :deep(strong){color:white;font-size: 24px}
.trend{display:flex;align-items:flex-end;gap: 8px;height:110px;padding: 8px 4px 0}
.bar-wrap{flex:1;display:grid;justify-items:center;align-content:end;gap: 4px;height:100%}
.bar{width:70%;background:var(--sq-primary);border-radius: 8px 8px 0 0;min-height:4px}
.bar-value{font-size: 12px;color:var(--sq-primary);font-weight:600}.bar-label{font-size: 12px;color:var(--sq-text-weak)}
.source-row{display:flex;justify-content:space-between;gap: 12px;padding: 12px;background:var(--sq-page-bg);border-radius: var(--sq-radius-control);font-size: 13px}
.source-row span{color:var(--sq-text-secondary)}
.dates{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap: 8px}
.comparison{display:grid;gap: 4px;background:var(--sq-soft-blue-bg);border-radius: var(--sq-radius-control);padding: 10px}
.desk-qr{width:180px;max-width:100%;justify-self:center}
.seg{display:flex;gap: 6px}.seg button{flex:1;min-height:44px;border:1px solid var(--sq-border);background:var(--sq-card-bg);border-radius: var(--sq-radius-control);font:inherit;color:var(--sq-text-secondary)}
.seg button.active{background:var(--sq-soft-blue-bg);border-color:var(--sq-primary);color:var(--sq-primary);font-weight:600}
.material-preview{width:100%;max-width:340px;justify-self:center;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);box-shadow:var(--sq-shadow-card)}
.row{display:flex;gap: 8px;flex-wrap:wrap}
.logo-row{display:flex;gap: 12px;align-items:flex-start}
.logo-preview,.logo-placeholder{width:64px;height:64px;border-radius: var(--sq-radius-card);object-fit:cover;flex:0 0 auto}
.logo-placeholder{background:var(--sq-navy);color:white;display:flex;align-items:center;justify-content:center;font-size: 24px;font-weight:700}
.logo-actions{display:grid;gap: 8px;justify-items:start}
.color-row{display:flex;gap: 8px;align-items:center}
.color-row input[type=color]{width:52px;height:44px;padding: 4px;border:1px solid var(--sq-input-border);border-radius: var(--sq-radius-control);background:var(--sq-card-bg);flex:0 0 auto}
textarea{width:100%;box-sizing:border-box;border:1px solid var(--sq-input-border);border-radius: var(--sq-radius-control);padding: 8px;background:var(--sq-card-bg);color:var(--sq-text);font:inherit;font-size: 17px;line-height:1.6;resize:vertical}
.mini{color:var(--sq-primary-dark);background:var(--sq-soft-blue-bg);border:1px solid var(--sq-soft-blue-border);border-radius: var(--sq-radius-control);padding: 8px 12px;min-height:36px;font:inherit;font-size: 13px}
.link-button{justify-self:start;display:inline-flex;align-items:center;min-height:44px;color:var(--sq-primary-dark);background:var(--sq-soft-blue-bg);border:1px solid var(--sq-soft-blue-border);border-radius: var(--sq-radius-control);padding: 8px 16px;font-size: 14px;text-decoration:none;font-family:inherit}
.feedback-alert{width:100%;text-align:left;min-height:48px;padding: 12px 16px;border:1px solid var(--sq-warning);border-radius: var(--sq-radius-control);background:var(--sq-soft-blue-bg);color:var(--sq-text);font:inherit;font-size: 14px;font-weight:600}
.funnel{display:grid;gap: 8px}
.funnel-row{display:grid;grid-template-columns:64px 1fr 36px;gap: 8px;align-items:center;font-size: 13px}
.funnel-row small{grid-column:2/4;color:var(--sq-text-secondary);font-size: 12px}
.funnel-label{color:var(--sq-text-secondary)}
.funnel-bar{height:14px;background:var(--sq-page-bg);border-radius: 999px;overflow:hidden}
.funnel-bar i{display:block;height:100%;background:var(--sq-primary);border-radius: 999px}
.funnel-row strong{text-align:right;font-variant-numeric:tabular-nums}
.feedback-item{display:grid;gap: 8px;padding: 12px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-control)}
.feedback-head{display:flex;justify-content:space-between;align-items:center;gap: 10px}
.status-pill{font-size: 12px;padding: 4px 12px;border-radius: 999px;background:var(--sq-soft-blue-bg);color:var(--sq-primary-dark)}
.status-pill.pending{background:var(--sq-soft-blue-border)}
.status-pill.resolved{color:var(--sq-success)}
.swatches{display:flex;gap: 8px;flex-wrap:wrap}
.swatches button{width:52px;height:52px;border-radius: var(--sq-radius-control);border:2px solid transparent;color:white;font:inherit;font-size: 12px;display:flex;align-items:flex-end;justify-content:center;padding-bottom: 4px;cursor:pointer}
.swatches button.active{border-color:var(--sq-primary);outline:2px solid var(--sq-soft-blue-border)}

/* 种草卡商家端 UI 打磨：深蓝令牌、页签层级与 44px 触控 */
.experience-page{font-family:var(--sq-font-family);letter-spacing:.01em}
.hero{padding: 12px 16px 16px;border-radius: 0 0 var(--sq-radius-hero-bottom) var(--sq-radius-hero-bottom);box-shadow:var(--sq-shadow-raised)}
.hero small{font-size: var(--sq-text-sm);font-weight:var(--sq-weight-medium);letter-spacing:.08em}
h1{font-size: var(--sq-text-hero);line-height:1.25}
.hero p{color:var(--sq-text-on-hero);max-width:34em}
.store-select select{min-height:44px;background:var(--sq-glass-on-hero);color:white;border:1px solid var(--sq-glass-on-hero)}
.store-select select option{color:var(--sq-text)}
.tabs{position:sticky;top:var(--sq-topbar-total);z-index:5;gap: 4px;margin: 12px 12px 0;padding: 4px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg);box-shadow:var(--sq-shadow-card);overflow-x:auto;scrollbar-width:none}
.tabs::-webkit-scrollbar{display:none}
.tabs button{position:relative;flex:1 1 0;min-width:0;min-height:44px;padding: 0;font-size:clamp(12px,3.3vw,14px);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;border:0;border-radius: var(--sq-radius-control);background:transparent;font-weight:var(--sq-weight-medium)}
.tabs button.active{background:var(--sq-navy);color:white;box-shadow:var(--sq-shadow-card)}
.tabs button b{position:absolute;top:2px;right:2px;display:inline-flex;align-items:center;justify-content:center;min-width:18px;height:18px;padding: 0 4px;border-radius: var(--sq-radius-pill);background:var(--sq-danger);color:white;font-size: 12px;vertical-align:2px}
.panel{gap: 16px;padding: 16px;border-radius: var(--sq-radius-card-lg)}
.panel h2{display:flex;align-items:center;gap: 8px;font-size: var(--sq-text-emphasis);color:var(--sq-navy);line-height:1.35}
.panel h2::before{content:"";width:4px;height:18px;border-radius: var(--sq-radius-pill);background:var(--sq-primary)}
.complete{align-items:flex-start;border:1px solid var(--sq-soft-blue-border)}
.complete-copy{flex:1;min-width:0;display:grid;gap: 6px}
.complete-track{display:block;height:8px;overflow:hidden;border-radius: var(--sq-radius-pill);background:var(--sq-card-bg)}
.complete-track i{display:block;height:100%;border-radius: inherit;background:linear-gradient(90deg,var(--sq-primary),var(--sq-navy))}
.metrics{gap: 9px}
.metrics .sq-metric{border:1px solid var(--sq-border-soft);border-radius: var(--sq-radius-card);padding: 12px 8px}
.metrics.today .sq-metric{border-color:transparent;box-shadow:var(--sq-shadow-card)}
.trend{border:1px solid var(--sq-border-soft);border-radius: var(--sq-radius-card);background:var(--sq-page-bg);padding: 12px 8px 8px}
.bar{background:linear-gradient(180deg,var(--sq-primary),var(--sq-navy));border-radius: 7px 7px 3px 3px}
.source-row{border:1px solid var(--sq-border-soft);align-items:center}
.platform{padding: 12px;border-radius: var(--sq-radius-card);background:var(--sq-page-bg);transition:border-color .18s ease,background .18s ease,box-shadow .18s ease}
.platform.selected{border-color:var(--sq-soft-blue-border);background:var(--sq-soft-blue-bg);box-shadow:var(--sq-shadow-card)}
.toggle{font-weight:var(--sq-weight-medium);color:var(--sq-text)}
.toggle input{width:20px;height:20px;accent-color:var(--sq-primary);flex:0 0 auto}
.field{gap: 8px;font-weight:var(--sq-weight-medium)}
select,input[type=text],input[type=date],input[type=number]{min-height:48px;padding: 12px 12px;font-size: 17px;outline:none}
textarea{padding: 12px 12px;outline:none}
select:focus,input:focus,textarea:focus{border-color:var(--sq-primary);box-shadow:var(--sq-focus-ring)}
button:focus-visible,a:focus-visible{outline:none;box-shadow:var(--sq-focus-ring)}
.logo-placeholder{background:var(--sq-navy);box-shadow:var(--sq-shadow-card)}
.swatches button{min-width:52px;min-height:52px}
.seg{padding: 4px;border-radius: var(--sq-radius-card);background:var(--sq-page-bg)}
.seg button{min-height:44px;border:0;background:transparent;font-weight:var(--sq-weight-medium)}
.seg button.active{background:var(--sq-navy);color:white;box-shadow:var(--sq-shadow-card)}
.material-preview{padding: 8px;background:var(--sq-page-bg);box-shadow:var(--sq-shadow-raised)}
.desk-qr{padding: 12px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-card);background:var(--sq-card-bg)}
.mini,.link-button{min-height:44px;display:inline-flex;align-items:center;justify-content:center;font-weight:var(--sq-weight-medium)}
.empty-action{justify-self:start}
.feedback-alert{border-color:var(--sq-warning-bg);background:var(--sq-warning-bg);color:var(--sq-warning-strong);box-shadow:var(--sq-shadow-card)}
.funnel{gap: 12px;padding: 16px;border:1px solid var(--sq-border-soft);border-radius: var(--sq-radius-card);background:var(--sq-page-bg)}
.funnel-bar{height:16px;background:var(--sq-card-bg)}
.funnel-bar i{background:linear-gradient(90deg,var(--sq-primary),var(--sq-navy))}
.comparison{border:1px solid var(--sq-soft-blue-border);padding: 12px}
.feedback-item{border-radius: var(--sq-radius-card);background:var(--sq-card-bg);box-shadow:var(--sq-shadow-card)}
.status-pill{font-weight:var(--sq-weight-medium)}
.status-pill.pending{background:var(--sq-warning-bg);color:var(--sq-warning-strong)}
.status-pill.processing{background:var(--sq-soft-blue-bg);color:var(--sq-primary-dark)}
.status-pill.resolved{background:var(--sq-success-bg);color:var(--sq-success)}
@media (max-width:420px){.panel{margin: 12px;padding: 12px}.tabs{margin: 8px 12px 0}.metrics{grid-template-columns:repeat(4,minmax(0,1fr));gap: 8px}.metrics .sq-metric{padding: 12px 0}.hero{padding: 8px 16px 12px}.hero h1{font-size: var(--sq-font-section);margin: 0}.hero p{font-size: var(--sq-font-caption);line-height:1.45}.store-select{margin-top: 8px}}
@media (prefers-reduced-motion:reduce){.platform{transition:none}}

/* 比例修复（仅防横向溢出/宫格撑破，视觉沿用已部署 90b5537 深蓝现版） */
.experience-page{width:100%;max-width:100%;overflow-x:clip;box-sizing:border-box}
.store-select select{flex:1 1 auto;min-width:0;width:auto}
.tabs{max-width:calc(100% - 24px);box-sizing:border-box}
.panel,.platform,.field,.complete,.funnel,.feedback-item{box-sizing:border-box;width:100%;max-width:100%;min-width:0}
.panel{width:auto}
.field{min-width:0}
input[type=number]{width:100%;max-width:100%;min-width:0;box-sizing:border-box}
.dates{grid-template-columns:repeat(2,minmax(0,1fr));width:100%;max-width:100%}
.dates .field{min-width:0}
.coupon-fields .field:last-child{grid-column:1/-1}
.color-row{width:100%;max-width:100%;min-width:0}
.color-row input[type=text]{flex:1 1 auto;min-width:0;width:auto}
.color-row .mini{flex:none}
.logo-row{max-width:100%;min-width:0}
.logo-actions{flex:1 1 auto;min-width:0}
.metrics{grid-template-columns:repeat(4,minmax(0,1fr));width:100%;max-width:100%}
.metrics .sq-metric{box-sizing:border-box;min-width:0}
.metrics .sq-metric :deep(span){overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.funnel-row{grid-template-columns:64px minmax(0,1fr) 36px}
.swatches{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:8px;width:100%;max-width:100%}
.swatches button{box-sizing:border-box;width:100%;min-width:0}
.source-row{flex-wrap:wrap;min-width:0}
.source-row span{min-width:0;overflow-wrap:anywhere}
.seg{width:100%;max-width:100%;box-sizing:border-box}
.seg button{flex:1 1 0;min-width:0}
.trend{box-sizing:border-box;width:100%;max-width:100%}
.bar-wrap{min-width:0}
.platform-mark{display:inline-flex;align-items:center;justify-content:center;width:32px;height:32px;border-radius: 8px;background:var(--sq-navy);color:white;font-style:normal;font-weight:700;font-size: 14px;flex:0 0 auto;box-shadow:var(--sq-shadow-card)}
.platform-mark[data-platform=dianping]{background:linear-gradient(145deg,var(--sq-tone-orange),var(--sq-danger))}
.platform-mark[data-platform=douyin]{background:linear-gradient(145deg,var(--sq-text),var(--sq-navy))}
.platform-mark[data-platform=red]{background:linear-gradient(145deg,var(--sq-tone-pink),var(--sq-danger))}
.platform-mark[data-platform=meituan]{background:linear-gradient(145deg,var(--sq-tone-yellow-bg),var(--sq-tone-yellow));color:var(--sq-text)}
.platform-mark[data-platform=kuaishou]{background:linear-gradient(145deg,var(--sq-tone-yellow),var(--sq-tone-orange))}
.platform-mark[data-platform=gaode]{background:linear-gradient(145deg,var(--sq-tone-cyan),var(--sq-primary))}
</style>
