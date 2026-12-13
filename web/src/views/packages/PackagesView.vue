<template>
  <div class="plans-stack">
    <PageHeader
      title="平台套餐"
      description="配置平台卖给商家的 SaaS 订阅服务。套餐价格为系统配置，尚未经真实商家付费验证；尚未接入的模块不作为可用权益。"
    >
      <template #actions>
        <el-button type="primary" @click="openDialog()">新增平台套餐</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="loadError" :type="hasLoaded ? 'warning' : 'error'" :closable="false" show-icon :title="hasLoaded ? '平台套餐刷新失败，以下为上次成功加载的数据' : '平台套餐加载失败'" description="未取得真实接口数据，不以 0 或“暂无平台套餐”代替。">
      <template #default><el-button size="small" plain :loading="loading" @click="load">重试</el-button></template>
    </el-alert>
    <el-skeleton v-if="loading && !hasLoaded" :rows="6" animated />
    <template v-if="hasLoaded">
    <section class="summary-strip">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">套餐数量</div>
        <strong class="summary-strip__value">{{ plans.length }}</strong>
        <p class="summary-strip__hint">商家订阅页会按排序展示</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">推荐套餐</div>
        <strong class="summary-strip__value">{{ recommendedPlan ? displayPlanName(recommendedPlan) : '-' }}</strong>
        <p class="summary-strip__hint">{{ recommendedPlan ? `配置价格 ¥${formatYuan(recommendedPlan.price_cents)}，未经付费验证` : '建议配置一个年付服务版' }}</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">最低月成本</div>
        <strong class="summary-strip__value">{{ minMonthlyCost }}</strong>
        <p class="summary-strip__hint">按配置价格折算，未经付费验证</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">当前策略</div>
        <strong class="summary-strip__value">已上线功能</strong>
        <p class="summary-strip__hint">月付与年付开放相同的已上线功能</p>
      </div>
    </section>

    <section v-if="sortedPlans.length" class="plan-preview-grid">
      <article v-for="plan in sortedPlans" :key="plan.id" class="plan-preview-card" :class="{ recommended: isRecommended(plan) }">
        <div class="plan-preview-head">
          <div>
            <span>{{ planCategory(plan) }}</span>
            <strong>{{ displayPlanName(plan) }}</strong>
          </div>
          <el-tag :type="isRecommended(plan) ? 'success' : 'info'">{{ isRecommended(plan) ? '推荐' : serviceCycle(plan) }}</el-tag>
        </div>
        <div class="preview-price">¥{{ formatYuan(plan.price_cents) }}</div>
        <p>{{ planPitch(plan) }}</p>
        <div class="feature-list">
          <span v-for="feature in planFeatures(plan)" :key="feature">{{ feature }}</span>
        </div>
        <el-button plain type="primary" @click="openDialog(plan)">编辑套餐</el-button>
      </article>
    </section>

    <section v-else class="page-card empty-card">
      <el-empty description="暂无平台套餐" />
    </section>

    <section class="page-card module-note">
      <div><strong>现阶段策略</strong><span>月付和年付都开放相同的已上线功能；未接入模块不作为可用权益。</span></div>
      <div><strong>销售表达</strong><span>月付适合试用，年付适合稳定门店，技术支持版可用于人工部署、培训或定制服务。</span></div>
      <div><strong>后续权益版</strong><span>若要做基础版/高级版，需要补套餐权益表、菜单权限、接口权限和降级策略。</span></div>
    </section>

    <section class="page-card table-card">
      <div class="card-heading">
        <div>
          <h3>套餐配置表</h3>
          <p class="muted">这里仍是最终配置入口，修改价格和周期会影响商家订阅付款金额；价格为系统配置，尚未经真实商家付费验证。</p>
        </div>
      </div>
      <div class="table-scroll">
      <el-table :data="plans" empty-text="暂无平台套餐">
        <el-table-column label="套餐名称" min-width="180">
          <template #default="{ row }">
            <strong>{{ displayPlanName(row) }}</strong>
            <div class="table-sub">{{ row.name }}</div>
          </template>
        </el-table-column>
        <el-table-column label="定位" min-width="180">
          <template #default="{ row }">{{ planCategory(row) }}</template>
        </el-table-column>
        <el-table-column label="价格" width="140">
          <template #default="{ row }">¥{{ formatYuan(row.price_cents) }}</template>
        </el-table-column>
        <el-table-column label="服务周期" width="140">
          <template #default="{ row }">{{ serviceCycle(row) }}</template>
        </el-table-column>
        <el-table-column label="适用场景" min-width="240">
          <template #default="{ row }">{{ planPitch(row) }}</template>
        </el-table-column>
        <el-table-column prop="sort" label="排序" width="100" />
        <el-table-column label="创建时间" min-width="170">
          <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="120" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openDialog(row)">编辑</el-button>
          </template>
        </el-table-column>
      </el-table>
      </div>
    </section>
    </template>

    <el-dialog v-model="dialogVisible" :title="form.id ? '编辑平台套餐' : '新增平台套餐'" width="min(520px,calc(100vw-32px))">
      <el-form label-position="top">
        <el-form-item label="套餐名称">
          <el-input v-model="form.name" placeholder="例如：月付、年付、技术支持版" />
        </el-form-item>
        <el-row :gutter="14">
          <el-col :xs="24" :sm="12">
            <el-form-item label="价格（元）">
              <el-input-number v-model="form.price_yuan" :min="0" :precision="2" class="full-input" />
            </el-form-item>
          </el-col>
          <el-col :xs="24" :sm="12">
            <el-form-item label="服务周期（天）">
              <el-input-number v-model="form.duration_days" :min="1" :max="3650" class="full-input" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort" :min="0" :max="9999" class="full-input" />
        </el-form-item>
        <el-alert
          type="info"
          show-icon
          :closable="false"
          title="当前套餐只控制价格和服务周期"
          description="功能权益暂时默认完整可用；价格为系统配置，尚未经真实商家付费验证。后续如果要做基础版/高级版，需要再增加套餐权益字段和权限控制。"
        />
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { createMerchantPlan, fetchMerchantPlans, updateMerchantPlan } from '../../api/modules'
import PageHeader from '../../components/design/PageHeader.vue'

const plans = ref([])
const loading = ref(false)
const loadError = ref(false)
const hasLoaded = ref(false)
const dialogVisible = ref(false)
const form = reactive({
  id: 0,
  name: '',
  price_yuan: 0,
  duration_days: 30,
  sort: 0
})

const load = async () => {
  loading.value = true
  try {
    const res = await fetchMerchantPlans()
    plans.value = res.data || []
    hasLoaded.value = true
    loadError.value = false
  } catch {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

const sortedPlans = computed(() => [...plans.value].sort((a, b) => Number(a.sort || 0) - Number(b.sort || 0) || Number(a.price_cents || 0) - Number(b.price_cents || 0)))
const recommendedPlan = computed(() => sortedPlans.value.find((item) => Number(item.duration_days || 0) >= 365) || sortedPlans.value[0])
const minMonthlyCost = computed(() => {
  if (!plans.value.length) return '-'
  const costs = plans.value
    .filter((item) => Number(item.duration_days || 0) > 0)
    .map((item) => Number(item.price_cents || 0) / Number(item.duration_days || 1) * 30)
  if (!costs.length) return '-'
  return `¥${formatYuan(Math.min(...costs))}`
})
const formatYuan = (value) => (Number(value || 0) / 100).toFixed(2)
const formatDate = (value) => {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return String(value)
  return date.toLocaleString('zh-CN', { hour12: false })
}
const yuanToFen = (value) => Math.round(Number(value || 0) * 100)
const isRecommended = (plan) => recommendedPlan.value?.id === plan.id
const displayPlanName = (plan) => {
  const name = String(plan?.name || '')
  if (name.includes('技术') || Number(plan?.duration_days || 0) === 0) return '技术支持版'
  if (Number(plan?.duration_days || 0) >= 365 || name.includes('年')) return '年付服务版'
  if (Number(plan?.duration_days || 0) >= 30 || name.includes('月')) return '月付服务版'
  return name || '订阅服务版'
}
const serviceCycle = (plan) => Number(plan?.duration_days || 0) > 0 ? `${plan.duration_days} 天` : '人工服务'
const planCategory = (plan) => {
  const name = displayPlanName(plan)
  if (name.includes('年')) return '稳定经营门店'
  if (name.includes('技术')) return '部署培训/定制协助'
  return '试用起步门店'
}
const planPitch = (plan) => {
  const name = displayPlanName(plan)
  if (name.includes('年')) return '适合已经稳定使用的商家，按年续费更省心，减少频繁付款。'
  if (name.includes('技术')) return '适合需要平台协助部署、培训、数据迁移或定制配置的商家。'
  return '适合新商家先低成本试用，跑通扫码点单、订单管理和财务对账。'
}
const planFeatures = (plan) => {
  const name = displayPlanName(plan)
  if (name.includes('技术')) return ['部署协助', '配置指导', '使用培训', '上线检查']
  return ['扫码点单', '订单管理', '商品管理', '财务对账', '优惠活动']
}

const openDialog = (row) => {
  Object.assign(form, {
    id: row?.id || 0,
    name: row?.name || '',
    price_yuan: Number(row?.price_cents || 0) / 100,
    duration_days: row?.duration_days || 30,
    sort: row?.sort || 0
  })
  dialogVisible.value = true
}

const submit = async () => {
  const payload = {
    name: form.name.trim(),
    price_cents: yuanToFen(form.price_yuan),
    duration_days: form.duration_days,
    sort: form.sort
  }
  if (form.id) {
    await updateMerchantPlan(form.id, payload)
  } else {
    await createMerchantPlan(payload)
  }
  ElMessage.success('平台套餐已保存')
  dialogVisible.value = false
  load()
}

onMounted(load)
</script>

<style scoped>
.plans-stack {
  display: grid;
  gap: 16px;
  min-width: 0;
}

.plans-stack > * {
  min-width: 0;
}

.summary-strip,
.page-card,
.plan-preview-card {
  border-radius: 12px;
  box-shadow: none;
}

.summary-strip__value {
  overflow-wrap: anywhere;
}

.muted {
  color: #64748b;
  margin: 0;
  line-height: 1.6;
}

.plan-preview-grid,
.module-note {
  display: grid;
  gap: 12px;
}

.plan-preview-grid {
  grid-template-columns: repeat(auto-fit, minmax(min(260px, 100%), 1fr));
}

.plan-preview-card {
  display: grid;
  gap: 12px;
  min-height: 320px;
  padding: 16px;
  border: 1px solid var(--border);
  background: #ffffff;
}

.plan-preview-card.recommended {
  border-color: #93c5fd;
  background: #f8fbff;
}

.plan-preview-head {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: flex-start;
}

.plan-preview-head span,
.plan-preview-head strong {
  display: block;
  overflow-wrap: anywhere;
}

.plan-preview-head span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.plan-preview-head strong {
  margin-top: 6px;
  color: #0f172a;
  font-size: 20px;
}

.preview-price {
  color: #2563eb;
  font-size: 32px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.plan-preview-card p {
  margin: 0;
  color: #64748b;
  line-height: 1.6;
}

.feature-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-content: flex-start;
  min-height: 72px;
}

.feature-list span {
  padding: 6px 10px;
  color: #334155;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: #ffffff;
  font-size: 12px;
}

.module-note {
  grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
  padding: 16px;
}

.module-note div {
  padding: 12px;
  border-radius: 12px;
  background: #f8fbff;
  border: 1px solid var(--border);
}

.module-note strong,
.module-note span {
  display: block;
  overflow-wrap: anywhere;
}

.module-note span {
  margin-top: 6px;
  color: var(--muted);
  font-size: 13px;
  line-height: 1.6;
}

.table-card,
.empty-card {
  padding: 16px;
}

.card-heading {
  margin-bottom: 12px;
}

.card-heading h3 {
  margin: 0 0 4px;
}

.table-scroll {
  max-width: 100%;
  overflow-x: auto;
}

.table-scroll :deep(.el-table) {
  min-width: 1080px;
  border-radius: 12px;
  box-shadow: none;
}

.table-sub {
  margin-top: 4px;
  color: #64748b;
  font-size: 12px;
  overflow-wrap: anywhere;
}

.full-input {
  width: 100%;
}

@media (max-width: 720px) {
  .plan-preview-card {
    min-height: 0;
  }

  .feature-list {
    min-height: 0;
  }
}
</style>
