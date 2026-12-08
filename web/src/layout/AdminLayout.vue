<template>
  <div class="layout-shell" :class="{ 'layout-shell--collapsed': collapsed, 'layout-shell--mobile-menu-open': mobileMenuOpen }">
    <button v-if="mobileMenuOpen" type="button" class="mobile-menu-backdrop" aria-label="关闭菜单" @click="mobileMenuOpen = false"></button>
    <aside class="layout-sidebar">
      <div class="brand-block">
        <div class="brand">SaaS Admin</div>
        <div class="brand-subtitle">平台运营后台</div>
      </div>
      <div class="brand-mark" aria-hidden="true">S</div>

      <el-menu
        router
        :collapse="collapsed && !isNarrow"
        :default-active="$route.path"
        class="menu"
        @select="mobileMenuOpen = false"
        popper-class="layout-menu-popper"
        background-color="transparent"
        text-color="#c7d2e5"
        active-text-color="#ffffff"
      >
        <template v-for="section in visibleSections" :key="section.title">
          <el-sub-menu v-if="section.submenu" :index="'admin-submenu-' + section.title">
            <template #title>
              <el-icon class="menu-icon"><component :is="icons[section.icon]" /></el-icon>
              <span class="menu-item">
                <strong>{{ section.title }}</strong>
                <span>{{ section.description }}</span>
              </span>
            </template>
            <el-menu-item v-for="item in section.items" :key="item.path" :index="item.path">
              <div class="menu-item">
                <strong>{{ item.title }}</strong>
                <span>{{ item.description }}</span>
              </div>
            </el-menu-item>
          </el-sub-menu>
          <template v-else>
            <div class="menu-section">{{ section.title }}</div>
            <template v-for="item in section.items" :key="item.path">
              <el-sub-menu v-if="item.children" :index="'admin-item-submenu-' + item.path">
                <template #title>
                  <el-icon class="menu-icon"><component :is="iconFor(item.path)" /></el-icon>
                  <span class="menu-item">
                    <strong>{{ item.title }}</strong>
                    <span>{{ item.description }}</span>
                  </span>
                </template>
                <el-menu-item v-for="child in item.children" :key="child.path" :index="child.path">
                  <div class="menu-item">
                    <strong>{{ child.title }}</strong>
                    <span>{{ child.description }}</span>
                  </div>
                </el-menu-item>
              </el-sub-menu>
              <el-menu-item v-else :index="item.path">
                <el-icon class="menu-icon"><component :is="iconFor(item.path)" /></el-icon>
                <span class="menu-item">
                  <strong>{{ item.title }}</strong>
                  <span>{{ item.description }}</span>
                </span>
              </el-menu-item>
            </template>
          </template>
        </template>
      </el-menu>
      <div v-if="!visibleSections.length" class="empty-permissions">
        <strong>当前账号尚未分配后台权限</strong>
        <span>请联系超管为该账号分配最小必需权限，或退出后换一个有权限的账号登录。</span>
        <el-button type="primary" plain size="small" @click="logout">退出登录</el-button>
      </div>
    </aside>

    <main class="layout-main">
      <header class="layout-header">
        <button
          type="button"
          class="shell-collapse-btn"
           :aria-label="isNarrow ? (mobileMenuOpen ? '关闭菜单' : '打开菜单') : (collapsed ? '展开侧边栏' : '收起侧边栏')"
          :title="isNarrow ? '菜单' : (collapsed ? '展开侧边栏' : '收起侧边栏')"
          @click="toggleSidebar"
        >
          <el-icon><component :is="isNarrow ? Menu : (collapsed ? Expand : Fold)" /></el-icon>
        </button>
        <div class="header-text">
          <div class="header-title">本地生活商家 AI 运营 SaaS</div>
          <div class="header-subtitle">
            {{ authStore.admin?.display_name || authStore.admin?.username || '管理员' }} · {{ roleName }}
          </div>
        </div>
        <el-button type="primary" plain @click="logout">退出登录</el-button>
      </header>

      <section class="layout-content">
        <router-view />
      </section>
    </main>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  Bell,
  Box,
  ChatDotRound,
  Checked,
  CreditCard,
  DataBoard,
  Document,
  Expand,
  Files,
  Fold,
  Link,
  List,
  Lock,
  Memo,
  Menu,
  Notebook,
  Notification,
  Odometer,
  Setting,
  Shop,
  User,
  Wallet
} from '@element-plus/icons-vue'
import { useAuthStore } from '../stores/auth'

const router = useRouter()
const authStore = useAuthStore()
const roleName = computed(() => authStore.admin?.role?.name || '未分配角色')

/* 外壳收起：组件内状态，不持久化；窄屏（≤960px）下侧栏变顶栏，收起不生效。 */
const collapsed = ref(false)
const mobileMenuOpen = ref(false)
const isNarrow = ref(false)
const updateLayoutMode = () => {
  isNarrow.value = window.matchMedia('(max-width: 960px)').matches
  if (isNarrow.value) collapsed.value = false
  else mobileMenuOpen.value = false
}
const toggleSidebar = () => {
  if (isNarrow.value) mobileMenuOpen.value = !mobileMenuOpen.value
  else collapsed.value = !collapsed.value
}
onMounted(() => {
  updateLayoutMode()
  window.addEventListener('resize', updateLayoutMode, { passive: true })
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', updateLayoutMode)
})

/* 菜单图标：只改外壳表现——路由、标题、描述、顺序、权限逻辑一字不动。
   收起态 64px 只留图标，图标只放顶级菜单项与二级菜单标题；子项在收起态
   进弹出层显示全文、展开态沿用原缩进排版，故不加图标，缺省用 Document。 */
const icons = {
  Bell,
  Box,
  ChatDotRound,
  Checked,
  CreditCard,
  DataBoard,
  Document,
  Files,
  Link,
  List,
  Lock,
  Memo,
  Menu,
  Notebook,
  Notification,
  Odometer,
  Setting,
  Shop,
  User,
  Wallet
}
const menuIconByPath = {
  '/admin/dashboard': 'Odometer',
  '/admin/todos': 'List',
  '/admin/merchants': 'Shop',
  '/admin/group-buy-links': 'Link',
  '/admin/users': 'User',
  '/admin/packages': 'Box',
  '/admin/subscriptions': 'Wallet',
  '/admin/orders': 'Memo',
  '/admin/refund-reconciliations': 'Files',
  '/admin/refund-reviews': 'Checked',
  '/admin/cards': 'CreditCard',
  '/admin/audit-logs': 'Notebook',
  '/admin/system': 'Setting',
  '/admin/announcements': 'Notification',
  '/admin/maintenance-plans': 'Bell',
  '/admin/access': 'Lock'
}
const iconFor = path => icons[menuIconByPath[path]] || Document

const item = (path, title, description, children) => ({ path, title, description, children })
const visibleSections = computed(() => {
  const sections = []
  const isSuperAdmin = authStore.isSuperAdmin
  const has = code => isSuperAdmin || authStore.hasPermission(code)

  if (has('read_only') && !has('operations')) {
    sections.push({
      title: '只读查询',
      items: [
        item('/admin/dashboard', '运营总览', '经营概览与平台指标'),
        item('/admin/merchants', '商家资料', '查看商家与门店运营资料'),
        item('/admin/group-buy-links', '团购入口', '查看团购入口与审核记录'),
        item('/admin/users', '顾客数据', '查看顾客资料与消费沉淀')
      ]
    })
  }
  if (has('operations')) {
    const items = []
    if (has('read_only')) items.push(item('/admin/dashboard', '运营总览', '经营概览与平台指标'))
    items.push(item('/admin/todos', '待办中心', '风险、退款、结算、复查入口'))
    sections.push({ title: '平台总览', items })
  }
  if (has('operations')) {
    sections.push({
      title: '商家管理',
      items: [
        item('/admin/merchants', '商家运营', '商家、门店与线索管理'),
        item('/admin/store-ops', '门店运营总览', '每店健康、订单、顾客、活动与 AI 用量'),
        item('/admin/platform-matrix', '平台矩阵与内容排期', '手工录入各平台数据、内容排期与预警'),
        item('/admin/platform-report', '平台运营日报/月报', '注册、订阅、活跃、钩子、AI 成本与异常'),
        item('/admin/group-buy-links', '团购入口审核', '审核入口、暂停与恢复'),
        item('/admin/users', '顾客运营', '维护顾客状态与资料')
      ]
    })
  }
  if (has('finance')) {
    const items = [
      item('/admin/packages', '平台套餐', '商家月付与年付方案'),
      item('/admin/subscriptions', '订阅营收', '待确认、收入与到期续费', [
        item('/admin/subscriptions/pending', '待确认收款', '订阅到账确认与人工核验'),
        item('/admin/subscriptions/income', '收入记录', '已确认订阅收入与订单明细'),
        item('/admin/subscriptions/expiring', '到期与续费', '7 天内到期商家与续费跟进')
      ]),
      item('/admin/orders', '订单与支付', '订阅收入、顾客交易与退款', [
        item('/admin/orders', '订单与支付', '订阅收款、订单、支付与退款记录'),
        item('/admin/orders/anomalies', '异常中心', '高风险与待核对订单处理')
      ]),
      item('/admin/refund-reconciliations', '退款异常核对', '逾期预留、凭证与核验')
    ]
    if (isSuperAdmin) items.push(item('/admin/refund-reviews', '退款复核', '超阈值退款通过 / 拒绝与阈值'))
    items.push(item('/admin/cards', '卡密工具', '生成和查看兑换卡密'))
    sections.push({ title: '财务', items })
  }
  if (isSuperAdmin) {
    sections.push({
      title: '成本与经营',
      submenu: true,
      icon: 'DataBoard',
      description: '平台支出、AI 用量与经营指标',
      items: [
        item('/admin/platform-costs/expenses', '平台支出', '费用录入、费用表、冲正与月度汇总'),
        item('/admin/platform-costs/ai-usage', 'AI 用量与账单', '用量统计、模型价格与供应商账单'),
        item('/admin/platform-costs/ai-budget', 'AI 预算与风控', '商家预算、预算预警与紧急关闭'),
        item('/admin/platform-costs/time-logs', '时间成本', '时间投入记录与成本核算'),
        item('/admin/platform-costs/income', '收入台账', '平台真实收入记录与状态流转'),
        item('/admin/platform-costs/mrr', 'MRR 与保本', '月经常性收入与保本测算')
      ]
    })
    sections.push({
      title: '审核与服务',
      submenu: true,
      icon: 'ChatDotRound',
      description: '历史待处理、风险处置与商家服务工单',
      items: [
        item('/admin/merchant-reviews', '历史待处理商家', '历史 pending / 风险处置'),
        item('/admin/support-tickets', '服务工单', '商家服务请求处理与回复')
      ]
    })
  }
  if (has('system_admin')) {
    const items = [
      item('/admin/audit-logs', '操作审计', '审核、退款与配置变更留痕'),
      item('/admin/system', '系统配置', '站点、策略、巡检与 AI 模块', [
        item('/admin/system/config', '系统配置', '站点名称、收款策略与公告设置'),
        item('/admin/system/patrol', '巡检与备份', '健康摘要、巡检、备份与上线检查'),
        item('/admin/system/ai', 'AI 模块', '已接入试用，用量成本在成本中心'),
        item('/admin/system/health', '系统健康', '数据质量与运行状态只读检查')
      ])
    ]
    if (isSuperAdmin) items.push(item('/admin/announcements', '平台公告', '发布系统更新、促销与价格变动'))
    if (isSuperAdmin) items.push(item('/admin/maintenance-plans', '维护计划', '排期维护窗口与在途订单安全'))
    if (isSuperAdmin) items.push(item('/admin/access', '账号与权限', '管理员账号、角色与权限组'))
    sections.push({ title: '系统管理', items })
  } else if (isSuperAdmin) {
    sections.push({ title: '系统管理', items: [item('/admin/access', '账号与权限', '管理员账号、角色与权限组')] })
  }
  return sections.filter(section => section.items.length)
})

const logout = () => {
  authStore.logout()
  router.push('/login')
}

</script>

<style scoped>
/* PC 视觉收敛批·外壳对齐：ProLayout side 模式转译——侧边栏 256px（收起 64px
   只留图标）、顶栏 48px、侧边栏满高、只滚动内容区、内容区 1440px 居中。
   去 AI 味：外壳渐变、发光、彩色阴影全部去掉，改纯色；选中项纯色高亮。 */
.layout-shell{display:flex;height:100vh;overflow:hidden;background:var(--bg)}
.layout-sidebar{flex:none;width:256px;height:100vh;overflow-x:hidden;overflow-y:auto;padding:24px 12px 16px;color:#fff;background:#0f2747;transition:width 150ms var(--motion-ease)}
.layout-shell--collapsed .layout-sidebar{width:64px;padding-left:0;padding-right:0}
.brand-block{padding:8px 12px 16px}
.brand{font-size:20px;font-weight:600;letter-spacing:-.02em}
.brand-subtitle{margin-top:8px;color:#9fb3d9;font-size:12px}
.brand-mark{display:none}
.layout-shell--collapsed .brand-block{display:none}
.layout-shell--collapsed .brand-mark{display:grid;place-items:center;width:32px;height:32px;margin:8px auto 16px;border-radius:8px;background:var(--brand);color:#fff;font-size:16px;font-weight:600}
.menu{border:none}
.menu-section{margin:16px 12px 8px;color:#8fb1d9;font-size:12px;font-weight:600;letter-spacing:.12em}
.layout-shell--collapsed .menu-section{display:none}
.menu :deep(.el-menu-item),.menu :deep(.el-sub-menu__title){height:56px;margin:4px 0;border-radius:8px;gap:12px}
.menu :deep(.el-menu-item:hover){color:#fff!important;background:rgba(37,99,235,.18)}
.menu :deep(.el-menu-item.is-active){color:#fff!important;background:var(--brand)}
.menu :deep(.el-sub-menu__title:hover){color:#fff!important;background:rgba(37,99,235,.18)}
.menu :deep(.el-sub-menu.is-active>.el-sub-menu__title){color:#fff!important;background:var(--brand)}
.menu :deep(.menu-icon){flex:none;font-size:18px}
.layout-shell--collapsed .menu :deep(.el-menu-item),.layout-shell--collapsed .menu :deep(.el-sub-menu__title){justify-content:center;padding-left:0!important;padding-right:0!important}
.menu-item{display:grid;gap:4px;line-height:1.2;min-width:0}
.menu-item strong{font-size:15px;font-weight:600}
.menu-item span{font-size:12px;opacity:.74}
.empty-permissions{display:grid;gap:8px;margin:16px 12px 0;padding:16px;border:1px solid rgba(148,163,184,.25);border-radius:12px;color:#dbeafe;font-size:13px;line-height:1.5}
.empty-permissions span{color:#a9bbd4;font-size:12px}
.layout-shell--collapsed .empty-permissions{display:none}
.layout-main{flex:1;min-width:0;height:100vh;display:flex;flex-direction:column}
.layout-header{flex:none;display:flex;align-items:center;gap:12px;height:48px;padding:0 16px;background:#fff;border-bottom:1px solid var(--border)}
.header-text{flex:1;min-width:0}
.header-title{font-size:16px;font-weight:600;line-height:1.25;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.header-subtitle{margin-top:4px;color:#64748b;font-size:12px;line-height:1.25;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.layout-content{flex:1;min-height:0;overflow-y:auto;display:grid;grid-template-columns:minmax(0,1fr);align-content:start;gap:20px;width:100%;max-width:1440px;margin:0 auto;padding:20px 24px 32px}
@media(max-width:960px){
  .layout-shell{display:block;height:auto;min-height:100dvh;overflow-x:hidden}
  .mobile-menu-backdrop{position:fixed;inset:0;z-index:1000;border:0;background:rgba(15,23,42,.45)}
  .layout-sidebar{position:fixed;inset:0 auto 0 0;z-index:1001;width:min(84vw,320px);height:100dvh;padding:20px 12px 16px;visibility:hidden;transform:translateX(-105%);transition:transform 180ms var(--motion-ease),visibility 180ms;box-shadow:16px 0 40px rgba(15,23,42,.24)}
  .layout-shell--mobile-menu-open .layout-sidebar{visibility:visible;transform:translateX(0)}
  .layout-main{display:block;height:auto;min-width:0}
  .layout-header{position:sticky;top:0;z-index:100;height:auto;min-height:52px;flex-wrap:nowrap;padding:8px 12px}
  .header-title{font-size:15px}
  .layout-content{overflow:visible;width:100%;padding:14px 12px 24px;gap:14px}
}
</style>
