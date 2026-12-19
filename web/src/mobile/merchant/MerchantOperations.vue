<template>
  <main class="operations-page">
    <h1>经营</h1>
    <section v-for="group in groups" :key="group.title" class="operations-group">
      <h2>{{ group.title }}</h2>
      <div class="operations-grid">
        <button v-for="item in group.items" :key="item.to" type="button" @click="router.push(item.to)">
          <van-icon :name="item.icon" size="24" />
          <span>{{ item.title }}</span>
        </button>
      </div>
    </section>
  </main>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { isMerchantStaffByToken } from '@/utils/merchantStaff'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const isBasicFree = computed(() => !isStaff && mobileSubscriptionState.value === 'free')
const groups = computed(() => isStaff ? [
  { title: '日常工作', items: [
    { title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { title: '优惠券核销', icon: 'coupon-o', to: '/m/merchant/coupons' }
  ] }
] : [
  { title: '日常经营', items: [
    { title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { title: '商品', icon: 'shop-o', to: '/m/merchant/products' },
    { title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { title: '顾客', icon: 'friends-o', to: '/m/merchant/customers' }
  ] },
  { title: '营销与分析', items: [
    { title: '优惠券', icon: 'coupon-o', to: '/m/merchant/coupons' },
    { title: '团购营销', icon: 'gift-o', to: '/m/merchant/group-buy' },
    { title: 'AI营销助手', icon: 'chat-o', to: '/m/merchant/ai' },
    { title: '财务', icon: 'balance-o', to: '/m/merchant/finance' }
  ] }
].map(g => ({ ...g, items: g.items.filter(i => !isBasicFree.value || ['/m/merchant/orders','/m/merchant/products','/m/merchant/table-board'].includes(i.to)) })).filter(g => g.items.length))
</script>

<style scoped>
.operations-page { padding: 16px; }
.operations-page h1 { font-size: 20px; margin: 0 0 16px; }
.operations-group { margin-bottom: 20px; }
.operations-group h2 { font-size: 14px; color: #666; margin: 0 0 10px; }
.operations-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 10px; }
.operations-grid button { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 14px 4px; border: 1px solid #eee; border-radius: 12px; background: #fff; font-size: 13px; }
</style>
