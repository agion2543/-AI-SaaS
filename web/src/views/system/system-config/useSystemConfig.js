import { computed, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../../../stores/auth'
import { createLatestRequestGuard } from '../../../utils/latestRequest.js'
import { validateConfigList, validateMaintenanceNotice } from '../../../utils/systemConfigCompleteness.js'
import { fetchAdminAIConfigStatus, fetchAdminAIUsageOverview, fetchAdminMaintenanceNotice, fetchConfigs, fetchSecurityCheck, saveAdminAIConfigPolicy, saveAdminMaintenanceNotice, saveConfigs, uploadPlatformPaymentQRCode } from '../../../api/modules'

// 系统配置共享逻辑：3 个系统配置子页共用。
// 由 SystemView.vue 的 <script setup> 原样迁移：接口、计算逻辑、权限口径均未改，
// 只去掉整页统一加载，各子页在 onMounted 里只加载自己需要的数据。
// AI 状态页读取服务端真实配置状态；密钥只在服务器环境，不进后台页面。
export function useSystemConfig() {
  const authStore = useAuthStore()
  const isSuperAdmin = computed(() => authStore.isSuperAdmin)
  const configsGuard = createLatestRequestGuard()
  const maintenanceGuard = createLatestRequestGuard()
  const configsSaving = ref(false)
  const checking = ref(false)
  const aiChecking = ref(false)
  // 1-2G-A 子集C：系统配置与维护公告各自独立的加载成功状态。
  // 完整加载成功前禁止保存，避免以默认空值覆盖服务端真实配置；
  // 任一必要请求失败只锁对应表单，重新加载成功后恢复。
  const configsLoading = ref(false)
  const configsLoaded = ref(false)
  const configsLoadError = ref('')
  const maintenanceNoticeLoading = ref(false)
  const maintenanceNoticeLoaded = ref(false)
  const maintenanceNoticeLoadError = ref('')
  const uploadingQr = ref('')
  const pendingPlatformQrUploads = reactive({ alipay: '', wechat: '' })
  const maintenanceNoticeSaving = ref(false)
  const maintenanceNoticeForm = reactive({
    published: false,
    title: '',
    window_start: '',
    window_end: '',
    expected_impact: '',
    preparation: ''
  })
  const router = useRouter()
  const guideDialogVisible = ref(false)
  const activeGuide = ref(null)
  const report = ref({ overall_status: 'warning', items: [] })
  const aiStatus = ref({})
  const aiUsage = ref({})
  const aiSaving = ref(false)
  const aiPolicyForm = reactive({
    enabled: false,
    provider: 'deepseek',
    base_url: 'https://api.deepseek.com/v1',
    model: 'deepseek-chat',
    daily_quota_per_merchant: 30,
    daily_cost_limit_cents: 5000,
    failure_rate_alert_percent: 20,
    timeout_seconds: 20,
    remark: 'API Key 保存在服务器环境变量；后台只维护供应商、模型、额度和告警策略。'
  })
  const form = reactive({
    site_name: '本地生活商家 AI 运营 SaaS',
    payment_gateway: JSON.stringify({
      strategy: 'merchant_direct_mvp',
      platform_subscription: 'platform_account',
      customer_store_order: 'merchant_own_account',
      settlement_role: 'reconciliation_record_only',
      refund_role: 'record_first_channel_manual_or_future_api',
      split_payment: 'future_service_provider_required'
    }, null, 2),
    platform_alipay_qr_code: '',
    platform_wechat_qr_code: '',
    platform_subscription_note: '付款后请点击“我已付款”，平台确认到账后会开通或续期订阅。',
    filing_info: '请填写真实备案号',
    notice: '欢迎使用本地生活商家 AI 运营 SaaS。'
  })

  const repairGuides = {
    admin_password: {
      summary: '检查管理员密码配置与账号安全。',
      steps: ['确认已有管理员使用独立强密码。', '新数据库首次创建管理员前，在部署环境显式设置至少 12 位的 INITIAL_ADMIN_PASSWORD。', '已有管理员账号不需要为启动而重置密码。'],
      commands: ['INITIAL_ADMIN_USERNAME=admin', 'INITIAL_ADMIN_PASSWORD=在部署环境设置的强密码']
    },
    app_env: {
      summary: '切换 APP_ENV，关闭开发测试能力。',
      steps: ['复制 .env.production.example 为生产 .env。', '设置 APP_ENV=production。', '重启后端并重新检查。'],
      commands: ['APP_ENV=production']
    },
    secrets: {
      summary: '生成强 JWT/AES 密钥，禁止使用默认值。',
      steps: ['JWT_SECRET 使用至少 32 位随机字符串。', 'AES_SECRET 必须为 32 个字符。', '不要把生产密钥提交到 GitHub。'],
      commands: [
        'powershell -Command "[guid]::NewGuid().ToString(\\"N\\") + [guid]::NewGuid().ToString(\\"N\\")"',
        'powershell -Command "[guid]::NewGuid().ToString(\\"N\\").Substring(0,32)"'
      ]
    },
    database: {
      summary: '生产数据库使用独立账号和最小权限。',
      steps: ['不要用 root 连接业务库。', '创建独立 MySQL 用户。', '数据库不要暴露公网。', '配置每日自动备份。']
    },
    alipay: {
      summary: '切换正式支付宝配置和 HTTPS 回调。',
      steps: ['准备支付宝正式应用资质。', '填写正式 APPID、私钥和支付宝公钥。', '设置 ALIPAY_SANDBOX=false。', '使用公网 HTTPS 回调地址。'],
      commands: ['ALIPAY_SANDBOX=false', 'ALIPAY_NOTIFY_URL=https://your-domain.com/api/v1/payments/callback/alipay']
    },
    ai: {
      summary: 'AI 已接入试用；免费额度仅供测试演示，正式商用待付费额度与经营主体落地。',
      steps: ['在成本中心核对真实调用、用量、估算成本与预算硬闸。', '确认商家端不展示模型、Token 或成本，生成内容须人工确认后发布。', '正式商用前切换付费额度，并完成主体、备案与合规告知。', '密钥只保存在服务器环境，不在后台录入或展示。']
    },
    backup: {
      summary: '系统没有备份执行或恢复演练记录，不能判断实际部署环境是否已配置或可恢复。',
      steps: ['当前系统不检查 Windows 计划任务或 Linux cron，也不记录备份成功时间、文件校验、保留情况或恢复结果。', '在实际部署环境确认备份任务和备份产物；脚本文件存在不等于已配置或已成功执行。', '通过隔离环境的恢复演练验证备份可用，并由部署方保留结果。'],
      commands: ['powershell.exe -ExecutionPolicy Bypass -File scripts/backup-mysql.ps1']
    },
    rate_limit: {
      summary: '开启接口限流，保护登录、短信和支付接口。',
      steps: ['设置 RATE_LIMIT_PER_MINUTE。', '初期可设置 120-300。', '上线后观察 429 响应和用户反馈。'],
      commands: ['RATE_LIMIT_PER_MINUTE=180']
    },
    cors: {
      summary: '只允许正式前端域名访问 API。',
      steps: ['把 FRONTEND_URL 改为正式 HTTPS 域名。', '不要使用 * 作为跨域来源。', '拆分域名时逐个加入可信来源。'],
      commands: ['FRONTEND_URL=https://your-domain.com']
    },
    bootstrap_safety: {
      summary: '生产环境关闭开发期自动激活逻辑。',
      steps: ['确认 .env.production 中 APP_ENV=production。', '重启后端服务。', '注册一个测试商家，确认不会绕过平台审核自动变为 active。'],
      commands: ['APP_ENV=production']
    },
    logging: {
      summary: '保留请求日志、错误日志和关键操作审计。',
      steps: ['保留登录、支付、退款、开通订阅、冻结商家等操作审计。', '配置日志轮转。', '关键错误接入告警。']
    }
  }

  const checks = computed(() => report.value.items || [])
  const healthSections = computed(() => report.value.health_sections || [])
  const dangerSectionCount = computed(() => healthSections.value.filter((item) => item.status === 'danger').length)
  const sectionMap = computed(() => Object.fromEntries(healthSections.value.map((item) => [item.key, item])))
  const configRiskCount = computed(() => checks.value.filter((item) => ['danger', 'warning'].includes(item.status)).length)
  const laneStatus = (...items) => {
    const validItems = items.flat().filter(Boolean)
    if (validItems.some((item) => item.status === 'danger')) return 'danger'
    if (validItems.some((item) => item.status === 'warning')) return 'warning'
    return 'pass'
  }
  const patrolLanes = computed(() => {
    const transaction = sectionMap.value.transaction
    const merchantOps = sectionMap.value.merchant_ops
    const productReadiness = sectionMap.value.product_readiness
    const paymentRefund = sectionMap.value.payment_refund
    const settlement = sectionMap.value.settlement
    const deployment = sectionMap.value.deployment
    return [
      {
        key: 'transaction',
        label: '交易闭环',
        title: laneTitle(transaction, '看订单是否卡住'),
        summary: transaction?.summary || '聚合待支付、支付失败、待确认收款、待接单和履约超时。',
        status: laneStatus(transaction),
        actionText: '看订单异常',
        actionPath: transaction?.action_path || '/admin/orders?exception=all'
      },
      {
        key: 'merchant',
        label: '商家运营',
        title: laneTitle(merchantOps, '看商家是否可经营'),
        summary: merchantOps?.summary || '聚合冻结、审核、订阅到期、跟进事项和门店商品准备情况。',
        status: laneStatus(merchantOps, productReadiness),
        actionText: '看商家运营',
        actionPath: merchantOps?.action_path || '/admin/merchants'
      },
      {
        key: 'cashier',
        label: '资金与收款',
        title: laneTitle(settlement, '看收款和结算风险'),
        summary: `${paymentRefund?.summary || '退款与支付配置待巡检。'} ${settlement?.summary || '结算和收款审核待巡检。'}`,
        status: laneStatus(paymentRefund, settlement),
        actionText: '看订阅营收',
        actionPath: '/admin/subscriptions'
      },
      {
        key: 'deploy',
        label: '上线配置',
        title: configRiskCount.value ? `还有 ${configRiskCount.value} 项配置要复核` : laneTitle(deployment, '生产配置已就绪'),
        summary: deployment?.summary || '聚合环境变量、域名、密钥、备份、限流、跨域和日志审计。',
        status: laneStatus(deployment, checks.value),
        actionText: '看配置检查',
        actionPath: '/admin/system'
      }
    ]
  })
  const priorityItems = computed(() => {
    const health = healthSections.value
      .filter((item) => ['danger', 'warning'].includes(item.status))
      .map((item) => ({
        source: 'health',
        group: groupLabel(item.key),
        key: item.key,
        title: item.title,
        status: item.status,
        summary: item.suggestion || item.summary,
        actionText: item.action_text || '去处理',
        actionPath: item.action_path || '/admin/system'
      }))
    const config = checks.value
      .filter((item) => ['danger', 'warning'].includes(item.status))
      .map((item) => ({
        source: 'config',
        group: '上线配置',
        key: item.key,
        title: item.title,
        status: item.status,
        summary: item.suggestion || item.description,
        actionText: '查看步骤',
        configItem: item
      }))
    return [...health, ...config]
      .sort((a, b) => statusScore(b.status) - statusScore(a.status))
      .slice(0, 8)
  })
  const overallType = computed(() => statusType(report.value.overall_status))
  const overallLabel = computed(() => ({ pass: '可上线', warning: '需复核', danger: '暂不建议上线' })[report.value.overall_status] || '需复核')
  const platformQrReady = computed(() => Boolean(form.platform_alipay_qr_code || form.platform_wechat_qr_code))
  const overallDescription = computed(() => ({
    pass: '当前没有发现阻塞运行的风险，继续保持每日巡检。',
    warning: '存在需要复核的配置或运营风险，建议按板块逐项处理。',
    danger: '存在会影响收款、履约、结算或安全的风险，请优先处理。'
  })[report.value.overall_status] || '请重新检查系统状态。')

  const loadConfigs = async () => {
    // P1-2: lock first; only a complete load (every required key for the
    // current role returned as a string) unlocks saving. Partial or
    // role-filtered responses never count as loaded.
    configsLoaded.value = false
    configsLoading.value = true
    let applied = false
    await configsGuard.run(() => fetchConfigs(), {
      onSuccess: (res) => {
        const { ok, missing, values } = validateConfigList(res.data, isSuperAdmin.value)
        if (!ok) {
          configsLoaded.value = false
          configsLoadError.value = `系统配置加载不完整（缺少 ${missing.join('、')}），不能保存，以免默认空值覆盖真实配置；请重新加载。`
          return
        }
        for (const key of Object.keys(values)) {
          if (key in form) form[key] = values[key]
        }
        configsLoaded.value = true
        configsLoadError.value = ''
        applied = true
      },
      onError: (error) => {
        configsLoaded.value = false
        configsLoadError.value = error?.response?.data?.message || '系统配置加载失败，当前表单为默认值，不能保存，请重试加载。'
      },
      onSettled: () => { configsLoading.value = false }
    })
    return applied
  }

  const loadMaintenanceNotice = async () => {
    maintenanceNoticeLoaded.value = false
    maintenanceNoticeLoading.value = true
    let applied = false
    await maintenanceGuard.run(() => fetchAdminMaintenanceNotice(), {
      onSuccess: (res) => {
        const { ok, missing } = validateMaintenanceNotice(res.data)
        if (!ok) {
          maintenanceNoticeLoaded.value = false
          maintenanceNoticeLoadError.value = `维护公告加载不完整（缺少 ${missing.join('、')}），不能保存，请重新加载。`
          return
        }
        Object.assign(maintenanceNoticeForm, res.data)
        maintenanceNoticeLoaded.value = true
        maintenanceNoticeLoadError.value = ''
        applied = true
      },
      onError: (error) => {
        maintenanceNoticeLoaded.value = false
        maintenanceNoticeLoadError.value = error?.response?.data?.message || '维护公告加载失败，当前表单为默认值，不能保存，请重试加载。'
      },
      onSettled: () => { maintenanceNoticeLoading.value = false }
    })
    return applied
  }

  const loadSecurityCheck = async () => {
    checking.value = true
    try {
      const res = await fetchSecurityCheck()
      report.value = res.data || { overall_status: 'warning', items: [] }
    } finally {
      checking.value = false
    }
  }

  const loadAIStatus = async () => {
    aiChecking.value = true
    try {
      const [res, usageRes] = await Promise.all([fetchAdminAIConfigStatus(), fetchAdminAIUsageOverview()])
      aiStatus.value = res.data || {}
      aiUsage.value = usageRes.data || {}
      applyAIPolicy(aiStatus.value.policy || {})
    } finally {
      aiChecking.value = false
    }
  }

  const applyAIPolicy = (policy = {}) => {
    aiPolicyForm.enabled = Boolean(policy.enabled)
    aiPolicyForm.provider = policy.provider || aiPolicyForm.provider
    aiPolicyForm.base_url = policy.base_url || aiPolicyForm.base_url
    aiPolicyForm.model = policy.model || aiPolicyForm.model
    aiPolicyForm.daily_quota_per_merchant = policy.daily_quota_per_merchant || aiPolicyForm.daily_quota_per_merchant
    aiPolicyForm.daily_cost_limit_cents = policy.daily_cost_limit_cents ?? aiPolicyForm.daily_cost_limit_cents
    aiPolicyForm.failure_rate_alert_percent = policy.failure_rate_alert_percent || aiPolicyForm.failure_rate_alert_percent
    aiPolicyForm.timeout_seconds = policy.timeout_seconds || aiPolicyForm.timeout_seconds
    aiPolicyForm.remark = policy.remark || aiPolicyForm.remark
  }

  const selectAIPreset = (preset) => {
    aiPolicyForm.provider = preset.provider || aiPolicyForm.provider
    aiPolicyForm.base_url = preset.base_url || aiPolicyForm.base_url
    aiPolicyForm.model = preset.model || aiPolicyForm.model
  }

  const saveAIPolicy = async () => {
    aiSaving.value = true
    try {
      const res = await saveAdminAIConfigPolicy(aiPolicyForm)
      applyAIPolicy(res.data?.policy || aiPolicyForm)
      await loadAIStatus()
      ElMessage.success('AI 运行策略已保存')
    } finally {
      aiSaving.value = false
    }
  }

  const save = async () => {
    if (configsSaving.value) return
    if (!configsLoaded.value) {
      ElMessage.warning('系统配置尚未成功加载，不能保存，以免默认空值覆盖真实配置；请先重新加载。')
      return
    }
    const payload = {
      ...form,
      platform_alipay_qr_upload_id: pendingPlatformQrUploads.alipay,
      platform_wechat_qr_upload_id: pendingPlatformQrUploads.wechat
    }
    configsSaving.value = true
    try {
      await saveConfigs(payload)
    } catch (error) {
      configsSaving.value = false
      const hadStagedQRCode = Boolean(payload.platform_alipay_qr_upload_id || payload.platform_wechat_qr_upload_id)
      pendingPlatformQrUploads.alipay = ''
      pendingPlatformQrUploads.wechat = ''
      ElMessage.error(hadStagedQRCode ? '保存请求失败；请重新加载配置核对状态，如新二维码未生效请重新上传后再保存' : (error?.response?.data?.message || '配置保存失败'))
      return
    }
    pendingPlatformQrUploads.alipay = ''
    pendingPlatformQrUploads.wechat = ''
    const reloaded = await loadConfigs()
    configsSaving.value = false
    if (reloaded) {
      ElMessage.success('配置已保存')
    } else {
      ElMessage.warning('配置已提交保存，但回读未完整加载，表单已锁定，请重新加载核对后再保存。')
    }
  }

  const saveMaintenanceNotice = async () => {
    if (!maintenanceNoticeLoaded.value) {
      ElMessage.warning('维护公告尚未成功加载，不能保存，以免默认空值覆盖真实公告；请先重新加载。')
      return
    }
    maintenanceNoticeSaving.value = true
    try {
      const res = await saveAdminMaintenanceNotice({ ...maintenanceNoticeForm })
      if (!validateMaintenanceNotice(res.data?.notice).ok) {
        maintenanceNoticeLoaded.value = false
        maintenanceNoticeLoadError.value = '维护公告已提交保存，但回读不完整，表单已锁定，请重新加载核对。'
        ElMessage.warning('维护公告已提交保存，但回读不完整，请重新加载核对后再保存。')
        return
      }
      Object.assign(maintenanceNoticeForm, res.data.notice)
      ElMessage.success(maintenanceNoticeForm.published ? '维护公告已发布' : '维护公告已保存 / 撤回')
    } catch (error) {
      ElMessage.error(error?.response?.data?.message || '维护公告保存失败')
    } finally {
      maintenanceNoticeSaving.value = false
    }
  }

  const copyText = async (text) => {
    if (!text) return
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制')
  }

  const formatMoney = (cents = 0) => `¥${(Number(cents || 0) / 100).toFixed(2)}`

  const uploadPlatformQr = async (options, key) => {
    if (!isSuperAdmin.value || !configsLoaded.value) {
      ElMessage.warning('平台收款码仅超管可维护，且须在配置完整加载后上传。')
      options.onError?.(new Error('config not fully loaded'))
      return
    }
    const file = options.file
    if (!file) return
    if (!file.type?.startsWith('image/')) {
      ElMessage.warning('请上传图片格式的收款码')
      options.onError?.(new Error('invalid file type'))
      return
    }
    if (file.size > 3 * 1024 * 1024) {
      ElMessage.warning('收款码图片建议小于 3MB')
      options.onError?.(new Error('file too large'))
      return
    }
    uploadingQr.value = key
    try {
      const formData = new FormData()
      formData.append('file', file)
      formData.append('channel', key)
      const res = await uploadPlatformPaymentQRCode(formData)
      pendingPlatformQrUploads[key] = res.data.upload_id || ''
      ElMessage.success('收款码已安全暂存，点击保存配置后生效')
      options.onSuccess?.(res.data)
    } catch (error) {
      options.onError?.(error)
      ElMessage.error(error?.response?.data?.message || '收款码上传失败')
    } finally {
      uploadingQr.value = ''
    }
  }

  const goAction = (path) => {
    router.push(path)
  }

  const handlePriority = (item) => {
    if (item.source === 'health') {
      goAction(item.actionPath)
      return
    }
    openGuide(item.configItem)
  }

  const guideFor = (key) => repairGuides[key] || {
    summary: '按提示完成配置修复。',
    steps: ['查看当前检查项说明。', '按建议修复配置。', '重启后端并重新检查。']
  }

  const openGuide = (item) => {
    const guide = guideFor(item.key)
    activeGuide.value = {
      title: item.title,
      description: item.suggestion,
      ...guide
    }
    guideDialogVisible.value = true
  }

  const statusType = (status) => ({ pass: 'success', warning: 'warning', danger: 'danger' }[status] || 'info')
  const statusLabel = (status) => ({ pass: '通过', warning: '警告', danger: '危险' }[status] || '其他状态')
  const statusScore = (status) => ({ danger: 3, warning: 2, pass: 1 }[status] || 0)
  const groupLabel = (key) => ({
    transaction: '交易闭环',
    payment_refund: '资金与收款',
    settlement: '资金与收款',
    merchant_ops: '商家运营',
    product_readiness: '顾客下单',
    deployment: '上线配置'
  }[key] || '其他板块')
  const laneTitle = (section, fallback) => {
    if (!section) return fallback
    if (section.status === 'danger') return '有高优先级风险'
    if (section.status === 'warning') return '有事项需要复核'
    return fallback
  }


    return {
      checking, aiChecking, isSuperAdmin, configsSaving, configsLoading, configsLoaded, configsLoadError,
      maintenanceNoticeLoading, maintenanceNoticeLoaded, maintenanceNoticeLoadError,
      uploadingQr, pendingPlatformQrUploads,
      maintenanceNoticeSaving, maintenanceNoticeForm, guideDialogVisible,
      activeGuide, report, aiStatus, aiUsage, aiSaving, aiPolicyForm, form,
      repairGuides, checks, healthSections, dangerSectionCount, sectionMap,
      configRiskCount, laneStatus, patrolLanes, priorityItems, overallType,
      overallLabel, platformQrReady, overallDescription, loadConfigs,
      loadMaintenanceNotice, loadSecurityCheck, loadAIStatus, applyAIPolicy,
      selectAIPreset, saveAIPolicy, save, saveMaintenanceNotice, copyText,
      formatMoney, uploadPlatformQr, goAction, handlePriority, guideFor,
      openGuide, statusType, statusLabel, statusScore, groupLabel, laneTitle
    }
}
