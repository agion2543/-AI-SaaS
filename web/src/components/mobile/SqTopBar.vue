<template>
  <header class="sq-topbar">
    <button v-if="showBack" type="button" class="sq-topbar-back" aria-label="返回" @click="goBack">
      <van-icon name="arrow-left" size="20" />
    </button>
    <span v-else class="sq-topbar-side" aria-hidden="true" />
    <h1 class="sq-topbar-title">{{ title }}</h1>
    <div class="sq-topbar-right"><slot name="right" /></div>
  </header>
</template>
<script setup>
import { useRoute, useRouter } from 'vue-router'
import { mobileSubscriptionMerchant } from '../../utils/mobileMerchantSubscription'
import { isZhongcaokaOnly, zhongcaokaAllowedPaths } from '../../utils/productLine'
// 统一子页顶栏（设计标准 v1）：标题居中 17/600、返回触控 44、栏高 44；safe-area 由顶栏自身白底承接（--sq-safe-top），body 不垫白带。
// backTo 指定时返回固定页，否则按 route meta.parent 回一级菜单。
const props = defineProps({
  title: { type: String, required: true },
  showBack: { type: Boolean, default: true },
  backTo: { type: String, default: '' }
})
const emit = defineEmits(['back'])
const router = useRouter()
const route = useRoute()
function goBack() {
  emit('back')
  // 二级页固定回一级菜单（route meta.parent），不依赖浏览器历史，
  // 避免从经营进营销工具、返回却跳到助手。独立版 parent 不在白名单时回我的。
  let target = props.backTo || route.meta.parent || ''
  if (target && isZhongcaokaOnly(mobileSubscriptionMerchant.value) && !zhongcaokaAllowedPaths.includes(target)) target = '/m/merchant/mine'
  if (target && target !== route.path) router.push(target)
  else router.back()
}
</script>
<style scoped>
.sq-topbar { position: sticky; top: 0; z-index: 30; display: flex; align-items: center; min-height: var(--sq-topbar-total); padding: var(--sq-safe-top) var(--sq-space-2) 0; background: var(--sq-card-bg); border-bottom: 1px solid var(--sq-border); color: var(--sq-text); font-family: var(--sq-font-family); box-sizing: border-box; }
.sq-topbar-back { flex: none; display: grid; place-items: center; width: var(--sq-touch-min); height: var(--sq-touch-min); border: 0; border-radius: var(--sq-radius-control); background: none; color: var(--sq-text); }
.sq-topbar-back:active { background: var(--sq-soft-blue-bg); }
.sq-topbar-side { flex: none; width: var(--sq-touch-min); }
.sq-topbar-title { flex: 1; min-width: 0; margin: 0; overflow: hidden; font-size: var(--sq-font-section); line-height: var(--sq-leading-section); font-weight: var(--sq-weight-medium); text-align: center; text-overflow: ellipsis; white-space: nowrap; }
.sq-topbar-right { flex: none; display: flex; align-items: center; justify-content: flex-end; gap: var(--sq-space-2); min-width: var(--sq-touch-min); min-height: var(--sq-touch-min); }
.sq-topbar-right :deep(button) { min-height: var(--sq-touch-min); }
</style>
