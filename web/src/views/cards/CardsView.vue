<template>
  <div class="cards-stack">
    <PageHeader
      title="卡密中心"
      description="卡密适合线下销售、渠道赠送、客服补偿和活动兑换。用户在个人中心输入卡密后，可激活对应套餐和额度。列表中的卡密已脱敏展示。"
    >
      <template #actions>
        <el-button type="primary" @click="dialogVisible = true">批量生成卡密</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="cardsError" :type="cardsLoaded ? 'warning' : 'error'" :closable="false" show-icon :title="cardsLoaded ? '卡密列表刷新失败，以下为上次成功加载的数据' : '卡密列表加载失败'" description="未取得真实接口数据，不以 0 或“暂无卡密”代替。">
      <template #default><el-button size="small" plain :loading="cardsLoading" @click="loadCards">重试卡密列表</el-button></template>
    </el-alert>
    <el-alert v-if="packagesError" :type="packagesLoaded ? 'warning' : 'error'" :closable="false" show-icon :title="packagesLoaded ? '套餐列表刷新失败，生成卡密时仍为上次成功加载的套餐' : '套餐列表加载失败，暂不能生成卡密'" description="套餐列表与卡密列表分别加载，互不影响已成功取得的数据。">
      <template #default><el-button size="small" plain :loading="packagesLoading" @click="loadPackages">重试套餐列表</el-button></template>
    </el-alert>
    <el-skeleton v-if="cardsLoading && !cardsLoaded" :rows="6" animated />
    <template v-if="cardsLoaded">
    <section class="summary-strip">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">卡密总数</div>
        <strong class="summary-strip__value">{{ cards.length }}</strong>
        <p class="summary-strip__hint">当前列表加载的卡密</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">未兑换</div>
        <strong class="summary-strip__value">{{ statusCount.unused }}</strong>
        <p class="summary-strip__hint">可发放给用户兑换</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">已兑换</div>
        <strong class="summary-strip__value">{{ statusCount.used }}</strong>
        <p class="summary-strip__hint">套餐权益已激活</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">已失效</div>
        <strong class="summary-strip__value">{{ statusCount.expired }}</strong>
        <p class="summary-strip__hint">不可再兑换</p>
      </div>
    </section>

    <section class="page-card table-card">
      <p class="muted usage-note">使用说明：先选择一个会员套餐批量生成卡密，再把卡密发给用户。用户兑换后会获得套餐权益，卡密状态变为已兑换。</p>
      <div class="table-scroll">
        <el-table :data="cards" empty-text="暂无卡密">
          <el-table-column prop="batch_no" label="批次号" min-width="150" />
          <el-table-column prop="code" label="卡密（脱敏）" min-width="240" />
          <el-table-column label="套餐" min-width="140">
            <template #default="{ row }">{{ row.package?.name || '-' }}</template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="statusType(row.status)">{{ statusLabel(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="quota" label="额度" width="100" />
          <el-table-column label="兑换用户" width="120">
            <template #default="{ row }">{{ row.redeemed_by || '-' }}</template>
          </el-table-column>
          <el-table-column label="兑换时间" min-width="170">
            <template #default="{ row }">{{ formatTime(row.redeemed_at) }}</template>
          </el-table-column>
        </el-table>
      </div>
    </section>
    </template>

    <el-dialog v-model="dialogVisible" title="批量生成卡密" width="min(520px,calc(100vw-32px))">
      <el-form label-position="top">
        <el-form-item label="选择套餐">
          <el-select v-model="form.package_id" :disabled="!packagesLoaded" :placeholder="packagesLoading ? '套餐加载中' : packagesError ? '套餐加载失败，请先重试' : '请选择套餐'">
            <el-option v-for="pkg in packages" :key="pkg.id" :label="packageLabel(pkg)" :value="pkg.id" />
          </el-select>
        </el-form-item>
        <el-row :gutter="14">
          <el-col :xs="24" :sm="12">
            <el-form-item label="生成数量">
              <el-input-number v-model="form.count" :min="1" :max="500" class="full-input" />
            </el-form-item>
          </el-col>
          <el-col :xs="24" :sm="12">
            <el-form-item label="附加额度">
              <el-input-number v-model="form.quota" :min="0" :max="999999" class="full-input" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :disabled="!packagesLoaded" @click="generate">生成</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import { batchCards, fetchCards, fetchPackages } from '../../api/modules'

const cards = ref([])
const packages = ref([])
const cardsLoading = ref(false)
const packagesLoading = ref(false)
const cardsError = ref(false)
const packagesError = ref(false)
const cardsLoaded = ref(false)
const packagesLoaded = ref(false)
const dialogVisible = ref(false)
const form = reactive({
  package_id: null,
  count: 10,
  quota: 0
})

const loadCards = async () => {
  cardsLoading.value = true
  try {
    const res = await fetchCards()
    cards.value = res.data || []
    cardsLoaded.value = true
    cardsError.value = false
  } catch {
    cardsError.value = true
  } finally {
    cardsLoading.value = false
  }
}
const loadPackages = async () => {
  packagesLoading.value = true
  try {
    const res = await fetchPackages()
    packages.value = res.data || []
    packagesLoaded.value = true
    packagesError.value = false
    if (!form.package_id && packages.value.length) {
      form.package_id = packages.value[0].id
    }
  } catch {
    packagesError.value = true
  } finally {
    packagesLoading.value = false
  }
}
// 两区块独立成败：一边失败不清空另一边已成功取得的数据。
const load = async () => { await Promise.allSettled([loadCards(), loadPackages()]) }

const statusCount = computed(() => cards.value.reduce((acc, item) => {
  acc[item.status] = (acc[item.status] || 0) + 1
  return acc
}, { unused: 0, used: 0, expired: 0 }))

const packageLabel = (pkg) => `${pkg.name} / ¥${(Number(pkg.price || 0) / 100).toFixed(2)}`
const statusLabel = (status) => ({ unused: '未兑换', used: '已兑换', expired: '已失效' }[status] || '其他状态')
const statusType = (status) => ({ unused: 'success', used: 'info', expired: 'danger' }[status] || 'info')
const formatTime = (value) => value ? String(value).replace('T', ' ').slice(0, 19) : '-'

const generate = async () => {
  if (!form.package_id) {
    ElMessage.warning('请先选择套餐')
    return
  }
  await batchCards({ package_id: form.package_id, count: form.count, quota: form.quota })
  ElMessage.success(`已生成 ${form.count} 张卡密`)
  dialogVisible.value = false
  load()
}

onMounted(load)
</script>

<style scoped>
.cards-stack {
  display: grid;
  gap: 16px;
  min-width: 0;
}

.cards-stack > * {
  min-width: 0;
}

.summary-strip,
.page-card {
  border-radius: 12px;
  box-shadow: none;
}

.summary-strip__value {
  overflow-wrap: anywhere;
}

.muted {
  margin: 0;
  color: #64748b;
  line-height: 1.6;
}

.usage-note {
  margin-bottom: 12px;
}

.table-scroll {
  overflow-x: auto;
}

.full-input {
  width: 100%;
}
</style>
