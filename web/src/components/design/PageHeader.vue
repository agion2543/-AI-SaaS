<template>
  <header class="page-header">
    <nav v-if="crumbs.length > 1" class="page-header__breadcrumb" aria-label="面包屑">
      <template v-for="(crumb, index) in crumbs" :key="`${crumb.label}-${index}`">
        <router-link v-if="crumb.to && index < crumbs.length - 1" :to="crumb.to">{{ crumb.label }}</router-link>
        <span v-else :aria-current="index === crumbs.length - 1 ? 'page' : undefined">{{ crumb.label }}</span>
        <span v-if="index < crumbs.length - 1" class="page-header__sep" aria-hidden="true">/</span>
      </template>
    </nav>
    <div class="page-header__row">
      <div class="page-header__text">
        <h1 class="page-header__title">{{ title }}</h1>
        <p v-if="description" class="page-header__subtitle">{{ description }}</p>
      </div>
      <div v-if="$slots.actions" class="page-header__actions">
        <slot name="actions" />
      </div>
    </div>
  </header>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'

// PageContainer 页头规矩（Ant Design Pro 做法转译）：面包屑 + 标题 + 副标题 +
// 右侧主操作。面包屑与标题跟路由走，不在各页手写。
// 唯一事实来源是侧边菜单（超管端 layout/AdminLayout.vue 的 visibleSections；
// 商家端 layout/MerchantLayout.vue 的 text），这里按路由集中映射一次。路由目前没有 meta.title（router/index.js 只有权限 meta），
// 后续把 title 收进路由 meta 后，本组件优先读 route.meta.title，映射只作兜底。
// 已知局限：只读账号在菜单里看到的同一路由是另一套标签（如“商家资料”），
// 映射用的是主标签（“商家运营”）；等 title 进路由 meta 后该差异自然消失。
const ROUTE_CRUMBS = {
  '/admin/dashboard': [
    { label: '平台总览' },
    { label: '运营总览', to: '/admin/dashboard' }
  ],
  '/admin/merchants': [
    { label: '商家管理' },
    { label: '商家运营', to: '/admin/merchants' }
  ],
  '/admin/subscriptions/pending': [
    { label: '财务' },
    { label: '订阅营收', to: '/admin/subscriptions/pending' },
    { label: '待确认收款' }
  ],
  '/admin/subscriptions/income': [
    { label: '财务' },
    { label: '订阅营收', to: '/admin/subscriptions/pending' },
    { label: '收入记录' }
  ],
  '/admin/subscriptions/expiring': [
    { label: '财务' },
    { label: '订阅营收', to: '/admin/subscriptions/pending' },
    { label: '到期与续费' }
  ],
  '/admin/orders': [
    { label: '财务' },
    { label: '订单与支付', to: '/admin/orders' }
  ],
  '/admin/orders/anomalies': [
    { label: '财务' },
    { label: '订单与支付', to: '/admin/orders' },
    { label: '异常中心' }
  ],
  '/admin/platform-costs/expenses': [
    { label: '成本与经营' },
    { label: '平台支出' }
  ],
  '/admin/platform-costs/ai-usage': [
    { label: '成本与经营' },
    { label: 'AI 用量与账单' }
  ],
  '/admin/platform-costs/ai-budget': [
    { label: '成本与经营' },
    { label: 'AI 预算与风控' }
  ],
  '/admin/platform-costs/time-logs': [
    { label: '成本与经营' },
    { label: '时间成本' }
  ],
  '/admin/platform-costs/income': [
    { label: '成本与经营' },
    { label: '收入台账' }
  ],
  '/admin/platform-costs/mrr': [
    { label: '成本与经营' },
    { label: 'MRR 与保本' }
  ],
  '/admin/system/config': [
    { label: '系统管理' },
    { label: '系统配置', to: '/admin/system/config' }
  ],
  '/admin/system/patrol': [
    { label: '系统管理' },
    { label: '系统配置', to: '/admin/system/config' },
    { label: '巡检与备份' }
  ],
  '/admin/system/ai': [
    { label: '系统管理' },
    { label: '系统配置', to: '/admin/system/config' },
    { label: 'AI 模块' }
  ],
  '/merchant/ai': [
    { label: '活动与效果报告' },
    { label: 'AI 经营分析', to: '/merchant/ai' }
  ],
  '/merchant/ops-dashboard': [
    { label: '活动与效果报告' },
    { label: '经营看板', to: '/merchant/ops-dashboard' }
  ],
  '/merchant/share/overview': [
    { label: '活动与效果报告' },
    { label: '裂变效果报告', to: '/merchant/share/overview' },
    { label: '看数' }
  ],
  '/merchant/share/review': [
    { label: '活动与效果报告' },
    { label: '裂变效果报告', to: '/merchant/share/overview' },
    { label: '复盘' }
  ],
  '/merchant/share/settings': [
    { label: '活动与效果报告' },
    { label: '裂变效果报告', to: '/merchant/share/overview' },
    { label: '设置' }
  ]
}

const props = defineProps({
  // 标题默认取路由映射的末级标签；只有动态标题才传（如商家详情传商家名）。
  title: { type: String, default: '' },
  description: { type: String, default: '' }
})

const route = useRoute()

const crumbs = computed(() => {
  const path = route.path
  if (ROUTE_CRUMBS[path]) return ROUTE_CRUMBS[path]
  // 商家详情：/admin/merchants/:id，末级是商家名（动态标题）。
  if (path.startsWith('/admin/merchants/')) {
    return [
      { label: '商家管理' },
      { label: '商家运营', to: '/admin/merchants' },
      { label: props.title || '商家详情' }
    ]
  }
  // 商家订单详情：/merchant/orders/:id，末级固定“订单详情”。
  if (path.startsWith('/merchant/orders/')) {
    return [
      { label: '订单' },
      { label: '订单管理', to: '/merchant/orders' },
      { label: '订单详情' }
    ]
  }
  return props.title ? [{ label: props.title }] : []
})

// 路由 meta.title 优先（后续迁移路径），其次是传入的标题，最后是映射末级。
const title = computed(() => props.title || route.meta?.title || crumbs.value[crumbs.value.length - 1]?.label || '')
</script>
