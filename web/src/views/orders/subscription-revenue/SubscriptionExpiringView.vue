<template>
  <div class="subscription-revenue-page">
    <PageHeader description="7 天内到期的订阅商家，适合提前提醒续费，避免商家端功能中断。">
      <template #actions>
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-skeleton v-if="loading && !expiringMerchants.length" :rows="5" animated class="page-skeleton" />
    <template v-else>
    <section class="summary-strip">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">7 天内到期</div>
        <strong class="summary-strip__value">{{ expiringMerchants.length }}</strong>
        <p class="summary-strip__hint">建议提前跟进续费。</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">订阅中商家</div>
        <strong class="summary-strip__value">{{ activeMerchantCount }}</strong>
        <p class="summary-strip__hint">当前仍在有效期内的商家。</p>
      </div>
    </section>

<DataPanel title="即将到期商家" description="7 天内到期的订阅商家，适合提前提醒续费。">
        <div class="table-scroll">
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
      </div>
      </DataPanel>
    </template>
  </div>
</template>

<script setup>
import { onMounted } from 'vue'
import { useSubscriptionRevenue } from './useSubscriptionRevenue.js'
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHeader from '../../../components/design/PageHeader.vue'

const {
  loading, activeMerchantCount, expiringMerchants, load, formatTime
} = useSubscriptionRevenue()

onMounted(() => {
  load()
})
</script>

<style scoped src="./subscription-revenue.css"></style>
