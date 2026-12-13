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
        ref="menuRef"
        router
        :collapse="collapsed && !isNarrow"
        :default-active="activePath"
        :default-openeds="openeds"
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
              </span>
            </template>
            <el-menu-item v-for="item in section.items" :key="item.path" :index="item.path">
              <div class="menu-item">
                <strong>{{ item.title }}</strong>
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
                </span>
                </template>
                <el-menu-item v-for="child in item.children" :key="child.path" :index="child.path">
                  <div class="menu-item">
                    <strong>{{ child.title }}</strong>
                  </div>
                </el-menu-item>
              </el-sub-menu>
              <el-menu-item v-else :index="item.path">
                <el-icon class="menu-icon"><component :is="iconFor(item.path)" /></el-icon>
                <span class="menu-item">
                  <strong>{{ item.title }}</strong>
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
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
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
import { adminVisibleSections } from '../utils/adminNavigation'

const route = useRoute()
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
  openCurrentDomain()
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', updateLayoutMode)
})

/* 菜单图标：只改外壳表现——路由、标题、顺序、权限逻辑一字不动。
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

/* 1-2A: menu sections derive from the shared admin navigation registry;
   item visibility uses the same path->permission definition as the router
   guard, so visible-but-unreachable entries cannot drift back in. */
const visibleSections = computed(() => adminVisibleSections({
  isSuperAdmin: authStore.isSuperAdmin,
  permissions: authStore.permissions
}))

/* 1-2G-A 导航定位：由可见菜单叶子反推当前域展开与高亮，不改注册表权限。
   详情/子路径按最长叶子前缀归位（如 /admin/merchants/:id 高亮商家运营、
   /admin/orders/anomalies 高亮异常中心而非订单与支付）；父项只作展开容器、
   不参与高亮，父子同名（订单与支付）因此只有叶子一项全高亮。 */
const menuRef = ref(null)
const navLocation = computed(() => {
  let best = null
  const consider = (path, openeds) => {
    if (route.path !== path && !route.path.startsWith(`${path}/`)) return
    if (!best || path.length > best.activePath.length) best = { activePath: path, openeds }
  }
  for (const section of visibleSections.value) {
    const sectionOpeneds = section.submenu ? [`admin-submenu-${section.title}`] : []
    for (const item of section.items) {
      if (item.children) {
        for (const child of item.children) {
          consider(child.path, [...sectionOpeneds, `admin-item-submenu-${item.path}`])
        }
      } else {
        consider(item.path, sectionOpeneds)
      }
    }
  }
  return best || { activePath: '', openeds: [] }
})
const activePath = computed(() => navLocation.value.activePath)
const openeds = computed(() => navLocation.value.openeds)
/* default-openeds 只在挂载时生效：深链/刷新靠它，站内跳转与收起再展开
   靠这里按当前域补开（Element Plus 收起时会清空已展开菜单）。
   只补开当前域、不关用户手动展开的其他域；手动收起当前域后，
   路由不变则不强行重开。 */
const openCurrentDomain = async () => {
  if (collapsed.value && !isNarrow.value) return
  await nextTick()
  for (const index of openeds.value) {
    try { menuRef.value?.open?.(index) } catch { /* 子菜单尚未注册时由 default-openeds 兜底 */ }
  }
}
watch([activePath, collapsed, isNarrow], openCurrentDomain)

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
.menu :deep(.el-menu-item),.menu :deep(.el-sub-menu__title){height:44px;margin:4px 0;border-radius:8px;gap:12px}
.menu :deep(.el-menu-item:hover){color:#fff!important;background:rgba(37,99,235,.18)}
.menu :deep(.el-menu-item.is-active){color:#fff!important;background:var(--brand)}
.menu :deep(.el-sub-menu__title:hover){color:#fff!important;background:rgba(37,99,235,.18)}
.menu :deep(.el-sub-menu.is-active>.el-sub-menu__title){color:#fff!important;background:rgba(37,99,235,.28)}
/* 收起态叶子不可见，父级图标是唯一位置标记，故收起时父级用全高亮。 */
.layout-shell--collapsed .menu :deep(.el-sub-menu.is-active>.el-sub-menu__title){background:var(--brand)}
.menu :deep(.menu-icon){flex:none;font-size:18px}
.layout-shell--collapsed .menu :deep(.el-menu-item),.layout-shell--collapsed .menu :deep(.el-sub-menu__title){justify-content:center;padding-left:0!important;padding-right:0!important}
.menu-item{display:grid;line-height:1.2;min-width:0}
.menu-item strong{font-size:15px;font-weight:600}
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
