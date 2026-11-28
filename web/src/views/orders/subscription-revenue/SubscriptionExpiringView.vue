<template>
  <div class="subscription-revenue-page">
    <PageHero
      eyebrow="SUBSCRIPTION REVENUE"
      title="到期与续费"
      description="7 天内到期的订阅商家，适合提前提醒续费，避免商家端功能中断。"
      compact
    >
      <template #actions>
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHero>

    <section class="metric-grid">
      <MetricCard label="7 天内到期" :value="expiringMerchants.length" hint="建议提前跟进续费。" tone="orange" />
      <MetricCard label="订阅中商家" :value="activeMerchantCount" hint="当前仍在有效期内的商家。" tone="success" />
    </section>

<DataPanel title="即将到期商家" description="7 天内到期的订阅商家，适合提前提醒续费。">
        <el-table :data="expiringMerchants" empty-text="暂无即将到期商家">
          <el-table-column prop="name" label="商家" min-width="150" />
          <el-table-column label="套餐" width="120">
            <template #default="{ row }">{{ row.subscription_plan || row.merchant_plan?.name || '-' }}</template>
          </el-table-column>
          <el-table-column label="到期时间" min-width="160">
            <template #default="{ row }">{{ formatTime(row.subscription_expire_at || row.subscription_expired_at) }}</template>
          </el-table-column>
          <el-table-column label="建议" min-width="150">
            <template #default>提前联系续费，避免商家端功能中断。</template>
          </el-table-column>
        </el-table>
      </DataPanel>
  </div>
</template>

<script setup>
import { onMounted } from 'vue'
import { useSubscriptionRevenue } from './useSubscriptionRevenue.js'
import DataPanel from '../../../components/design/DataPanel.vue'
import MetricCard from '../../../components/design/MetricCard.vue'
import PageHero from '../../../components/design/PageHero.vue'

const {
  loading, activeMerchantCount, expiringMerchants, load, formatTime
} = useSubscriptionRevenue()

onMounted(() => {
  load()
})
</script>

<style scoped src="./subscription-revenue.css"></style>
