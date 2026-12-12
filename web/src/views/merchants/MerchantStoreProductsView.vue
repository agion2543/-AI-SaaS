<template>
  <div class="products-page">
    <PageHeader :description="canWrite ? `${storeLabel}商品 · 分类、图片、价格、上下架与排序同步顾客扫码页` : `订阅到期，仅查看${storeLabel}已有商品`">
      <template #actions>
        <el-button plain @click="router.push('/merchant/stores')">返回门店</el-button>
        <el-button plain @click="openCustomerPreview">预览顾客端</el-button>
        <el-button v-if="canWrite" plain @click="openProductAI">{{ isBasicFree ? '商品体检 · 增长版' : '商品体检' }}</el-button>
        <el-button v-if="canWrite" plain @click="openProductImport">批量导入</el-button>
        <el-button v-if="canWrite" type="primary" @click="openCreate">新增商品</el-button>
      </template>
    </PageHeader>

    <section class="products-strip" aria-label="商品汇总">
      <div class="strip-main">
        <span>当前筛选结果</span>
        <strong>{{ loadFailed ? '—' : total }}<small> 件</small></strong>
        <small>{{ loadFailed ? '加载失败，结果不可用' : '服务端筛选结果总数' }}</small>
      </div>
      <div class="strip-metrics">
        <div><span>本页上架</span><strong>{{ activeCount }}<small> 件</small></strong><small>仅当前页已加载商品</small></div>
        <div><span>本页商品</span><strong>{{ products.length }}<small> 件</small></strong><small>当前页实际加载数量</small></div>
        <div><span>商品分类</span><strong>{{ categoryOptions.length }}</strong><small>全部门店分类</small></div>
        <div><span>本页平均价格</span><strong>{{ formatMoney(avgPrice) }}</strong><small>仅当前页商品平均售价</small></div>
        <div><span>本页开卖完成度</span><strong>{{ launchScore }}%</strong><small>图片、描述、分类、上架与排序</small></div>
      </div>
    </section>

    <el-collapse class="quality-more">
      <el-collapse-item title="展开查看本页质量指标与开卖检查" name="quality">
    <p class="quality-scope-note">{{ PRODUCT_QUALITY_SCOPE_NOTE }}</p>

    <section class="ops-focus">
      <button
        v-for="item in primaryOpsCards"
        :key="item.key"
        type="button"
        :class="['ops-card', item.tone]"
        @click="item.action"
      >
        <span>{{ item.label }}</span>
        <strong>{{ item.value }}</strong>
        <small>{{ item.hint }}</small>
      </button>
      <el-collapse class="ops-more">
        <el-collapse-item title="展开查看其他菜单问题" name="ops">
          <div class="ops-grid compact">
            <button
              v-for="item in secondaryOpsCards"
              :key="item.key"
              type="button"
              :class="['ops-card', item.tone]"
              @click="item.action"
            >
              <span>{{ item.label }}</span>
              <strong>{{ item.value }}</strong>
              <small>{{ item.hint }}</small>
            </button>
          </div>
        </el-collapse-item>
      </el-collapse>
    </section>

    <section class="launch-board" :class="launchTone">
      <div class="launch-summary">
        <span>开卖检查</span>
        <strong>{{ launchBrief.title }}</strong>
        <p>{{ launchBrief.text }}</p>
      </div>
      <div class="launch-checks">
        <div v-for="item in launchChecks" :key="item.label" :class="{ done: item.done }">
          <span>{{ item.done ? '已完成' : '待优化' }}</span>
          <strong>{{ item.label }}</strong>
          <small>{{ item.hint }}</small>
        </div>
      </div>
    </section>

      </el-collapse-item>
    </el-collapse>

    <section class="category-strip">
      <button
        type="button"
        :class="{ active: !filters.category }"
        @click="setCategoryFilter('')"
      >
        <span>全部分类</span>
        <strong>{{ products.length }}</strong>
        <small>本页商品</small>
      </button>
      <button
        v-for="item in categoryStats"
        :key="item.name"
        type="button"
        :class="{ active: filters.category === item.name }"
        @click="setCategoryFilter(item.name)"
      >
        <span>{{ item.name }}</span>
        <strong>{{ item.total }}</strong>
        <small>本页 {{ item.total }} 件 · {{ item.active }} 个上架</small>
      </button>
    </section>

    <DataPanel
      eyebrow="商品"
      title="商品列表"
      description="按名称、描述、分类、状态和排序筛选；排序值越小，顾客端越靠前。"
    >
      <template #actions>
        <el-button v-if="canWrite" text type="primary" :disabled="!selectedProducts.length" @click="batchEnable">批量上架</el-button>
        <el-button v-if="canWrite" text type="primary" :disabled="!selectedProducts.length" @click="batchDisable">批量下架</el-button>
        <el-button v-if="canWrite" text type="primary" :disabled="!selectedProducts.length" @click="openBatchCategory">批量改分类</el-button>
        <el-button v-if="canWrite" text type="primary" :disabled="!selectedProducts.length" @click="batchMoveFront">选中排前</el-button>
        <el-button v-if="canWrite" text type="primary" :disabled="visibleProducts.length < 2" :loading="saving" @click="reorderVisibleProducts">当前筛选重排</el-button>
      </template>
      <div class="filter-card primary">
        <el-input v-model="filters.keyword" clearable placeholder="搜索商品名称、描述" />
        <el-select v-model="filters.category" clearable placeholder="全部分类">
          <el-option v-for="item in categoryOptions" :key="item" :label="item" :value="item" />
        </el-select>
      </div>

      <el-collapse class="filter-more">
        <el-collapse-item title="更多筛选：状态、排序与运营问题" name="more">
          <div class="filter-card advanced">
            <el-select v-model="filters.status" clearable placeholder="全部状态">
              <el-option label="已上架" value="active" />
              <el-option label="已下架" value="inactive" />
            </el-select>
            <el-select v-model="filters.sort" placeholder="排序方式">
              <el-option label="排序值从小到大" value="sort_asc" />
              <el-option label="价格从低到高" value="price_asc" />
              <el-option label="价格从高到低" value="price_desc" />
              <el-option label="最新创建优先" value="newest" />
            </el-select>
            <el-select v-model="filters.quality" clearable placeholder="运营问题">
              <el-option label="缺少图片" value="missing_image" />
              <el-option label="缺少描述" value="missing_description" />
              <el-option label="排序靠后" value="sort_late" />
            </el-select>
          </div>
        </el-collapse-item>
      </el-collapse>

      <div v-if="canWrite" class="batch-strip">
        <div>
          <span>已选 {{ selectedProducts.length }} 个商品</span>
          <strong>{{ batchHint }}</strong>
        </div>
        <el-button plain @click="resetQualityFilter">清空筛选</el-button>
      </div>

      <div class="products-table-wrap">
      <el-table
        v-loading="loading"
        :data="visibleProducts"
        row-key="id"
        @selection-change="handleSelectionChange"
      >
        <template #empty>
          <el-empty :description="emptyDescription">
            <el-button v-if="loadFailed" type="primary" @click="load">重新加载</el-button>
            <el-button v-else-if="canWrite && !filters.quality && !hasActiveServerFilter" type="primary" @click="openCreate">新增商品</el-button>
          </el-empty>
        </template>
        <el-table-column v-if="canWrite" type="selection" width="44" />
        <el-table-column label="商品" min-width="230">
          <template #default="{ row }">
            <div class="product-cell">
              <div class="thumb">
                <img v-if="row.image_url" :src="row.image_url" :alt="row.name" />
                <span v-else>{{ shortName(row.name) }}</span>
              </div>
              <div>
                <strong>{{ row.name }}</strong>
                <p>{{ row.description || '暂无商品描述' }}</p>
                <div class="quality-tags">
                  <el-tag
                    v-for="tag in productQualityTags(row)"
                    :key="tag.label"
                    size="small"
                    :type="tag.type"
                    effect="light"
                  >
                    {{ tag.label }}
                  </el-tag>
                </div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="category" label="分类" width="105">
          <template #default="{ row }">
            <el-tag effect="plain" type="info">{{ row.category || defaultCategory }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="价格 / 批量档位" min-width="155" sortable>
          <template #default="{ row }">
            <strong>{{ formatMoney(row.price) }}<span v-if="row.sales_unit"> / {{ row.sales_unit }}</span></strong>
            <small v-if="row.minimum_order_quantity > 1" class="tier-summary">最低 {{ row.minimum_order_quantity }} 起订</small>
            <small v-if="row.price_tiers?.length" class="tier-summary">{{ displayTierSummary(row.price_tiers, row.sales_unit) }}</small>
          </template>
        </el-table-column>
        <el-table-column prop="sort" label="排序" width="65" sortable />
        <el-table-column label="顾客端展示" min-width="120">
          <template #default="{ row }">
            <div class="display-cell">
              <strong>{{ displayRank(row) }}</strong>
              <small>{{ displayHint(row) }}</small>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'info'" effect="plain">
              {{ row.status === 'active' ? '已上架' : '已下架' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <div v-if="canWrite" class="action-row">
              <el-button size="small" @click="openEdit(row)">编辑</el-button>
              <el-button size="small" @click="moveSort(row, -10)">上移</el-button>
              <el-button size="small" @click="moveSort(row, 10)">下移</el-button>
              <el-popconfirm
                v-if="row.status === 'active'"
                :title="`下架「${storeLabel}」的该商品后顾客端不再展示，可随时重新上架。`"
                confirm-button-text="下架"
                cancel-button-text="取消"
                @confirm="disableProduct(row)"
              >
                <template #reference>
                  <el-button size="small" type="danger" plain>下架</el-button>
                </template>
              </el-popconfirm>
              <el-button v-else size="small" type="success" plain @click="enableProduct(row)">上架</el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>
      </div>

      <div class="products-pagination">
        <el-pagination
          background
          layout="total, prev, pager, next"
          :total="total"
          :page-size="pageSize"
          :current-page="page"
          @current-change="changePage"
        />
      </div>
    </DataPanel>

    <el-dialog v-model="dialogVisible" :title="dialogMode === 'create' ? `新增商品 · ${storeLabel}` : `编辑商品 · ${storeLabel}`" width="min(720px, calc(100vw - 32px))">
      <el-form :model="form" label-position="top">
        <div class="form-grid">
          <el-form-item label="商品名称">
            <el-input v-model="form.name" placeholder="例如：招牌羊肉串、双人套餐、基础服务" maxlength="120" />
          </el-form-item>
          <el-form-item label="商品分类">
            <el-input v-model="form.category" placeholder="例如：热销、烧烤、饮品、套餐" maxlength="80" />
          </el-form-item>
        </div>
        <div class="form-grid">
          <el-form-item label="价格（元）">
            <el-input-number v-model="form.price_yuan" :min="0" :precision="2" :step="1" class="wide-input" />
          </el-form-item>
          <el-form-item label="排序（越小越靠前）">
            <el-input-number v-model="form.sort" :min="1" :step="1" class="wide-input" />
          </el-form-item>
        </div>
        <div class="form-grid">
          <el-form-item label="销售单位（可选）">
            <el-input v-model="form.sales_unit" placeholder="件、袋、斤、箱" maxlength="30" />
          </el-form-item>
          <el-form-item label="规格说明（可选）">
            <el-input v-model="form.specification" placeholder="例如：500g/袋、12 瓶/箱" maxlength="80" />
          </el-form-item>
        </div>
        <el-form-item label="商品状态">
          <el-radio-group v-model="form.status">
            <el-radio-button label="active">上架展示</el-radio-button>
            <el-radio-button label="inactive">暂时下架</el-radio-button>
          </el-radio-group>
          <small class="field-tip">下架商品不会出现在顾客扫码点单页，但会保留历史订单快照。</small>
        </el-form-item>
        <el-form-item label="商品描述">
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="3"
            placeholder="简单说明商品口味、服务内容、适用场景或推荐理由"
            maxlength="500"
            show-word-limit
          />
        </el-form-item>
        <el-form-item label="商品图片">
          <div class="image-row">
            <div class="preview">
              <img v-if="form.image_url" :src="form.image_url" alt="商品图片" />
              <span v-else>暂无图片</span>
            </div>
            <div class="image-tools">
              <el-upload
                :show-file-list="false"
                accept="image/jpeg,image/png,image/webp"
                :before-upload="beforeImageUpload"
                :http-request="uploadImage"
              >
                <el-button :loading="uploading">上传图片</el-button>
              </el-upload>
              <el-input v-model="form.image_url" placeholder="也可以直接填写图片 URL" maxlength="500" />
              <small :class="{ danger: form.image_url && !isValidImageUrl(form.image_url) }">
                支持 jpg、png、webp，单张不超过 3MB。图片 URL 需以 http:// 或 https:// 开头。
              </small>
            </div>
          </div>
        </el-form-item>
        <div class="advanced-settings">
          <button
            type="button"
            class="advanced-settings-toggle"
            :aria-expanded="advancedSettingsExpanded"
            aria-controls="merchant-product-advanced-fields"
            @click="advancedSettingsExpanded = !advancedSettingsExpanded"
          >
            <span class="advanced-settings-title">起订量和阶梯价（高级设置）</span>
            <small class="advanced-settings-summary">{{ advancedSettingsSummary }}</small>
            <span class="advanced-settings-action">{{ advancedSettingsExpanded ? '收起' : '展开' }}</span>
          </button>
          <div id="merchant-product-advanced-fields" v-show="advancedSettingsExpanded" class="advanced-settings-content">
            <div class="form-grid">
              <el-form-item label="最低购买量">
                <el-input-number v-model="form.minimum_order_quantity" :min="1" :max="1000000000" :step="1" class="wide-input" />
                <small class="field-tip">普通零售保持 1；批量商品可设置更高起订量。</small>
              </el-form-item>
              <el-form-item label="数量档位价（可选）">
                <div class="tier-editor">
                  <div v-for="(tier, index) in form.price_tiers" :key="index" class="tier-row">
                    <span>满</span>
                    <el-input-number v-model="tier.min_quantity" :min="2" :max="1000000000" :step="1" />
                    <span>{{ form.sales_unit || '件' }}，单价</span>
                    <el-input-number v-model="tier.price_yuan" :min="0" :precision="2" :step="0.1" />
                    <span>元</span>
                    <el-button text type="danger" @click="removePriceTier(index)">移除</el-button>
                  </div>
                  <el-button plain size="small" @click="addPriceTier">添加一档</el-button>
                  <small class="field-tip">由商家自行设置起购数量与单价；数量越大，单价不能高于上一档或基础价。</small>
                </div>
              </el-form-item>
            </div>
          </div>
        </div>
        <div v-if="aiDraftNote" class="ai-draft-note">
          <strong>AI 商品优化提示</strong>
          <p>{{ aiDraftNote }}</p>
        </div>
        <div class="publish-checks">
          <div class="check-head">
            <span>上架前检查</span>
            <strong>{{ productPublishChecks.blockers.length ? '建议补齐后上架' : '基础检查通过' }}</strong>
          </div>
          <div class="check-list">
            <div
              v-for="item in productPublishChecks.items"
              :key="item.text"
              class="check-item"
              :class="item.ok ? 'ok' : 'risk'"
            >
              <span>{{ item.ok ? '通过' : '注意' }}</span>
              <p>{{ item.text }}</p>
            </div>
          </div>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submit">
          {{ dialogMode === 'create' ? '创建商品' : '保存修改' }}
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="importVisible" :title="`批量导入商品 · ${storeLabel}`" width="min(860px, calc(100vw - 32px))">
      <div class="product-import">
        <p>支持 .xlsx、.csv、.tsv，单次最多 500 行、2MB。必填列：商品名称、价格（元）；可选：分类、描述、状态、排序、销售单位、规格、最低购买量、图片URL。先预览校验，有错误时整批不导入。</p>
        <div class="import-actions">
          <el-button plain @click="downloadImportTemplate">下载 CSV 模板</el-button>
          <el-upload :auto-upload="false" :show-file-list="false" accept=".xlsx,.csv,.tsv" :on-change="chooseImportFile">
            <el-button plain>选择文件</el-button>
          </el-upload>
          <span>{{ importFile?.name || '未选择文件' }}</span>
          <el-button type="primary" plain :disabled="!importFile" :loading="importing" @click="previewProductImport">预览校验</el-button>
        </div>
        <el-alert
          v-if="importResult"
          :type="importResult.error_rows ? 'warning' : 'success'"
          :closable="false"
          :title="`共 ${importResult.total_rows} 行，可导入 ${importResult.valid_rows} 行，错误 ${importResult.error_rows} 行${importResult.imported ? `，已导入 ${importResult.imported_count} 行` : ''}`"
        />
        <el-table v-if="importResult?.rows?.length" :data="importResult.rows" max-height="360" class="import-preview-table">
          <el-table-column prop="row_number" label="行" width="56" />
          <el-table-column prop="name" label="商品名称" min-width="140" />
          <el-table-column prop="category" label="分类" width="100" />
          <el-table-column label="价格" width="90"><template #default="{ row }">¥{{ row.price_yuan || '-' }}</template></el-table-column>
          <el-table-column label="状态" width="80"><template #default="{ row }">{{ row.status === 'active' ? '上架' : '下架' }}</template></el-table-column>
          <el-table-column label="校验结果" min-width="220">
            <template #default="{ row }">
              <span v-if="!row.errors?.length" class="import-ok">可导入</span>
              <span v-else class="import-error">{{ row.errors.join('；') }}</span>
            </template>
          </el-table-column>
        </el-table>
      </div>
      <template #footer>
        <el-button @click="importVisible = false">关闭</el-button>
        <el-button type="primary" :disabled="!importResult || importResult.error_rows > 0 || importResult.imported" :loading="importing" @click="confirmProductImport">确认导入</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="batchCategoryVisible" :title="`批量修改商品分类 · ${storeLabel}`" width="min(520px, calc(100vw - 32px))">
      <div class="batch-category-dialog">
        <p>已选择 {{ selectedProducts.length }} 个商品，修改后会同步影响顾客扫码页的分类展示。</p>
        <el-form label-position="top">
          <el-form-item label="目标分类">
            <el-select
              v-model="batchCategoryForm.category"
              filterable
              allow-create
              default-first-option
              placeholder="选择已有分类或输入新分类"
              class="wide-input"
            >
              <el-option v-for="item in categoryOptions" :key="item" :label="item" :value="item" />
            </el-select>
            <small class="field-tip">建议分类名称简短清晰，例如热销、套餐、饮品、服务、零售。</small>
          </el-form-item>
        </el-form>
      </div>
      <template #footer>
        <el-button @click="batchCategoryVisible = false">取消</el-button>
        <el-button type="primary" :disabled="!selectedProducts.length" :loading="saving" @click="submitBatchCategory">
          确认修改分类
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness, merchantSubscriptionAccessState } from '../../utils/merchantSubscriptionState'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  createMerchantStoreProduct,
  deleteMerchantStoreProduct,
  fetchMerchantStoreProducts,
  fetchMerchantStores,
  importMerchantStoreProducts,
  updateMerchantStoreProduct,
  uploadMerchantProductImage
} from '../../api/modules'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { productImportTemplateCsv, validateProductImportFile } from '../../utils/productImport'
import { buildMerchantProductListParams, createMerchantProductListLoader, filterMerchantProductsByQuality, merchantProductEmptyDescription, merchantProductPageMetrics, merchantProductServerFilterChange, PRODUCT_QUALITY_SCOPE_NOTE } from '../../utils/merchantPcCountScope'

const route = useRoute()
const router = useRouter()
const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const isBasicFree = computed(() => merchantSubscriptionAccessState(authStore.merchant || {}) === 'free')
const storeId = Number(route.params.storeId)
// Store context (batch 1-1 C): name comes from the real stores API and
// is only accepted when its id matches the route storeId; until then
// (or on failure) the label falls back to the store ID, never a stale
// or guessed name.
const storeName = ref('')
const storeLabel = computed(() => storeName.value || `门店 ID ${storeId}`)
let storeNameRequestSeq = 0
const loadStoreName = async () => {
  const seq = ++storeNameRequestSeq
  storeName.value = ''
  try {
    const res = await fetchMerchantStores({ page: 1, page_size: 100 })
    if (seq !== storeNameRequestSeq) return
    const list = Array.isArray(res.data?.list) ? res.data.list : (Array.isArray(res.data) ? res.data : [])
    const match = list.find((item) => Number(item.id) === storeId)
    storeName.value = match?.name ? String(match.name) : ''
  } catch {
    if (seq === storeNameRequestSeq) storeName.value = ''
  }
}
const defaultCategory = '默认分类'
const products = ref([])
const serverCategories = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const loading = ref(false)
const loadFailed = ref(false)
const loadErrorMessage = ref('')
const saving = ref(false)
const uploading = ref(false)
const dialogVisible = ref(false)
const advancedSettingsExpanded = ref(false)
const batchCategoryVisible = ref(false)
const importVisible = ref(false)
const importFile = ref(null)
const importResult = ref(null)
const importing = ref(false)
const dialogMode = ref('create')
const editingId = ref(null)
const selectedProducts = ref([])
const aiDraftNote = ref('')

const filters = reactive({
  keyword: '',
  category: '',
  status: '',
  sort: 'sort_asc',
  quality: ''
})

const form = reactive({
  name: '',
  category: defaultCategory,
  price_yuan: 0,
  sales_unit: '',
  specification: '',
  minimum_order_quantity: 1,
  price_tiers: [],
  description: '',
  image_url: '',
  sort: 100,
  status: 'active'
})

const advancedSettingsSummary = computed(() => {
  const minimum = Number(form.minimum_order_quantity || 1)
  const tierCount = Array.isArray(form.price_tiers) ? form.price_tiers.length : 0
  return `起订量 ${minimum} · ${tierCount ? `阶梯价 ${tierCount} 档` : '未设置阶梯价'}`
})

const batchCategoryForm = reactive({
  category: defaultCategory
})

const pageMetrics = computed(() => merchantProductPageMetrics(products.value))
const activeCount = computed(() => pageMetrics.value.active)
const inactiveCount = computed(() => pageMetrics.value.inactive)
const missingImageCount = computed(() => pageMetrics.value.missingImage)
const missingDescriptionCount = computed(() => pageMetrics.value.missingDescription)
const lateSortCount = computed(() => pageMetrics.value.lateSort)
const menuHealthScore = computed(() => {
  if (!products.value.length) return 0
  const issueCount = missingImageCount.value + missingDescriptionCount.value + inactiveCount.value
  return Math.max(0, Math.round((1 - issueCount / Math.max(products.value.length * 3, 1)) * 100))
})
const launchScore = computed(() => {
  if (!products.value.length) return 0
  const checks = launchChecks.value.filter((item) => item.done).length
  return Math.round((checks / Math.max(launchChecks.value.length, 1)) * 100)
})
const launchTone = computed(() => {
  if (launchScore.value >= 80) return 'good'
  if (launchScore.value >= 50) return 'warning'
  return 'danger'
})
const launchBrief = computed(() => {
  if (loadFailed.value) return { title: '商品加载失败', text: '当前筛选结果不可用，旧数据已清除，请重新加载后再判断菜单状态。' }
  if (!canWrite.value) return { title: '商品仅供只读查看', text: '订阅到期后不能新增、编辑、上下架或调整排序；续费后恢复商品维护。' }
  if (!products.value.length) {
    return { title: '还没有商品，先建立可扫码下单的基础菜单', text: '建议先录入 8-15 个常卖商品，至少覆盖热销、套餐、饮品或服务项目。' }
  }
  if (launchScore.value >= 80) {
    return { title: '菜单可以进入扫码页验证', text: '基础信息比较完整，下一步重点看顾客点击和下单转化，再优化热销排序。' }
  }
  if (missingImageCount.value > 0) {
    return { title: '先补图片，顾客端转化会更稳', text: `本页还有 ${missingImageCount.value} 个商品缺图。真实扫码下单时，图片比长描述更影响点击。` }
  }
  if (inactiveCount.value > 0) {
    return { title: '检查下架商品是否需要恢复', text: `本页有 ${inactiveCount.value} 个商品下架，确认是否缺货、停售或需要重新上架。` }
  }
  return { title: '继续优化描述和展示顺序', text: '把招牌商品、套餐和高毛利商品排到顾客端前面，有助于提高客单价。' }
})
const launchChecks = computed(() => [
  { label: '本页至少 8 个商品', done: products.value.length >= 8, hint: `本页 ${products.value.length} 个商品，菜单太少会影响选择。` },
  { label: '上架商品充足', done: activeCount.value >= Math.min(6, products.value.length || 6), hint: `本页 ${activeCount.value} 个上架，顾客只能看到上架商品。` },
  { label: '图片基本完整', done: missingImageCount.value === 0, hint: `本页 ${missingImageCount.value} 个缺图，建议优先补齐热销商品。` },
  { label: '描述基本完整', done: missingDescriptionCount.value <= Math.max(1, Math.floor(products.value.length * 0.2)), hint: `本页 ${missingDescriptionCount.value} 个缺描述，补口味/规格/推荐理由。` },
  { label: '前排排序清晰', done: lateSortCount.value < products.value.length, hint: '排序值越小越靠前，招牌和套餐建议排前。' }
])
const batchHint = computed(() => {
  if (!selectedProducts.value.length) return '可勾选多个商品后批量上架、下架或排到前面'
  const active = selectedProducts.value.filter((item) => item.status === 'active').length
  const categoryCount = new Set(selectedProducts.value.map((item) => normalizeCategory(item.category))).size
  return `已选 ${selectedProducts.value.length} 个，其中 ${active} 个上架、${selectedProducts.value.length - active} 个下架、来自 ${categoryCount} 个分类`
})
const menuHealthTip = computed(() => {
  if (!products.value.length) return '先新增商品形成菜单'
  if (menuHealthScore.value >= 85) return '菜单基础完整，适合继续做套餐和营销'
  if (missingImageCount.value > 0) return '优先补齐商品图片'
  if (missingDescriptionCount.value > 0) return '优先补齐商品描述'
  return '检查下架商品和排序'
})
const opsCards = computed(() => [
  {
    key: 'missing_image',
    label: '本页缺图商品',
    value: missingImageCount.value,
    hint: '图片会直接影响顾客扫码页点击率',
    tone: missingImageCount.value ? 'warning' : 'good',
    action: () => setQualityFilter('missing_image')
  },
  {
    key: 'health',
    label: '本页菜单健康度',
    value: `${menuHealthScore.value}%`,
    hint: menuHealthTip.value,
    tone: menuHealthScore.value >= 85 ? 'good' : 'warning',
    action: resetQualityFilter
  },
  {
    key: 'missing_description',
    label: '本页缺描述商品',
    value: missingDescriptionCount.value,
    hint: '补充口味、规格、适用场景更容易成交',
    tone: missingDescriptionCount.value ? '' : 'good',
    action: () => setQualityFilter('missing_description')
  },
  {
    key: 'inactive',
    label: '本页已下架商品',
    value: inactiveCount.value,
    hint: '下架商品不会出现在顾客扫码页',
    tone: 'muted',
    action: () => setStatusFilter('inactive')
  },
])
const primaryOpsCards = computed(() => opsCards.value.slice(0, 3))
const secondaryOpsCards = computed(() => opsCards.value.slice(3))
const avgPrice = computed(() => {
  if (!products.value.length) return 0
  return Math.round(products.value.reduce((sum, item) => sum + Number(item.price || 0), 0) / products.value.length)
})
const categoryOptions = computed(() => {
  if (serverCategories.value.length) return serverCategories.value
  const set = new Set(products.value.map((item) => normalizeCategory(item.category)))
  return Array.from(set)
})
const hasActiveServerFilter = computed(() => Boolean(filters.keyword.trim() || filters.category || filters.status))
const emptyDescription = computed(() => merchantProductEmptyDescription({
  loadFailed: loadFailed.value,
  quality: filters.quality,
  pageCount: products.value.length,
  hasServerFilter: hasActiveServerFilter.value,
  canWrite: canWrite.value
}))
const categoryStats = computed(() => categoryOptions.value.map((name) => {
  const rows = products.value.filter((item) => normalizeCategory(item.category) === name)
  return {
    name,
    total: rows.length,
    active: rows.filter((item) => item.status === 'active').length
  }
}))
const productPublishChecks = computed(() => buildProductPublishChecks())
const visibleProducts = computed(() => {
  // keyword/category/status are server-side filters; quality stays page-local.
  const rows = filterMerchantProductsByQuality(products.value, filters.quality)
  return [...rows].sort((a, b) => {
    if (filters.sort === 'price_asc') return Number(a.price || 0) - Number(b.price || 0)
    if (filters.sort === 'price_desc') return Number(b.price || 0) - Number(a.price || 0)
    if (filters.sort === 'newest') return Number(b.id || 0) - Number(a.id || 0)
    return Number(a.sort || 100) - Number(b.sort || 100)
  })
})

const normalizeCategory = (value) => value || defaultCategory
const productQualityTags = (item) => {
  const tags = []
  if (!String(item.image_url || '').trim()) tags.push({ label: '缺图', type: 'warning' })
  if (!String(item.description || '').trim()) tags.push({ label: '缺描述', type: 'info' })
  if (item.status !== 'active') tags.push({ label: '未展示', type: 'info' })
  if (Number(item.sort || 100) >= 100) tags.push({ label: '排序靠后', type: 'warning' })
  if (!tags.length) tags.push({ label: '展示完整', type: 'success' })
  return tags
}
const displayRank = (row) => {
  if (row.status !== 'active') return '顾客不可见'
  return `本页第 ${visibleActiveProducts.value.findIndex((item) => item.id === row.id) + 1 || '-'} 位`
}
const visibleActiveProducts = computed(() => products.value
  .filter((item) => item.status === 'active')
  .sort((a, b) => Number(a.sort || 100) - Number(b.sort || 100)))
const displayHint = (row) => {
  if (row.status !== 'active') return '下架商品不会出现在扫码页'
  if (!String(row.image_url || '').trim()) return '缺图会影响点击'
  if (Number(row.sort || 100) >= 100) return '排序靠后，建议调整'
  return '扫码页正常展示'
}
const handleSelectionChange = (rows) => {
  selectedProducts.value = rows
}
let preserveQualityOnStatusClear = false
const setQualityFilter = (quality) => {
  selectedProducts.value = []
  filters.quality = quality
  // Clearing status below triggers the server-filter watcher; that one
  // change must not drop the quality filter just chosen here.
  preserveQualityOnStatusClear = Boolean(filters.status)
  filters.status = ''
}
const setStatusFilter = (status) => {
  filters.status = status
  filters.quality = ''
}
const setCategoryFilter = (category) => {
  filters.category = category
}
const resetQualityFilter = () => {
  selectedProducts.value = []
  filters.keyword = ''
  filters.category = ''
  filters.status = ''
  filters.quality = ''
  filters.sort = 'sort_asc'
}
const openProductAI = () => {
  router.push(isBasicFree.value ? '/merchant/subscription' : '/merchant/ops-dashboard?tab=product')
}
const centsToYuan = (value) => (Number(value || 0) / 100).toFixed(2)
const yuanToCents = (value) => Math.round(Number(value || 0) * 100)
const formatMoney = (value) => `¥${centsToYuan(value)}`
const shortName = (value = '') => value.slice(0, 2) || '商品'
const isValidImageUrl = (value) => {
  const url = String(value || '').trim()
  if (!url) return true
  try {
    const parsed = new URL(url)
    return ['http:', 'https:'].includes(parsed.protocol)
  } catch {
    return false
  }
}

const productLoader = createMerchantProductListLoader(
  (params) => fetchMerchantStoreProducts(storeId, params)
)
const load = async () => {
  loading.value = true
  const result = await productLoader.load(buildMerchantProductListParams(filters, page.value, pageSize))
  // Stale response: a newer request owns the state, do not touch it.
  if (!result.committed) return
  products.value = productLoader.state.products
  total.value = productLoader.state.total
  serverCategories.value = productLoader.state.categories
  loadFailed.value = productLoader.state.loadFailed
  loadErrorMessage.value = productLoader.state.errorMessage
  selectedProducts.value = []
  loading.value = false
  if (result.ok) {
    applyAIProductDraft()
  } else {
    ElMessage.error(loadErrorMessage.value || '商品加载失败，请稍后重试')
  }
}

// Server-filter changes reset to page 1, clear stale selection, refetch.
// Keyword is debounced so fast typing does not fire a request per keystroke.
const applyServerFilterChange = (preserveQuality = false) => {
  const next = merchantProductServerFilterChange({ preserveQuality, quality: filters.quality })
  page.value = next.page
  selectedProducts.value = next.selected
  filters.quality = next.quality
}
let keywordTimer = null
watch(() => filters.keyword, () => {
  // Drop the old page-local quality filter as soon as the server
  // keyword changes, not after the debounce fires.
  applyServerFilterChange()
  clearTimeout(keywordTimer)
  keywordTimer = setTimeout(() => {
    load()
  }, 300)
})
watch(() => [filters.category, filters.status], () => {
  const preserveQuality = preserveQualityOnStatusClear
  preserveQualityOnStatusClear = false
  applyServerFilterChange(preserveQuality)
  load()
})
watch(() => filters.quality, () => {
  selectedProducts.value = []
})

const resetForm = () => {
  Object.assign(form, {
    name: '',
    category: defaultCategory,
    price_yuan: 0,
    sales_unit: '',
    specification: '',
    minimum_order_quantity: 1,
    price_tiers: [],
    description: '',
    image_url: '',
    sort: 100,
    status: 'active'
  })
  advancedSettingsExpanded.value = false
  editingId.value = null
  aiDraftNote.value = ''
}

const openProductImport = () => {
  importFile.value = null
  importResult.value = null
  importVisible.value = true
}
const downloadImportTemplate = () => {
  const blob = new Blob(['\ufeff' + productImportTemplateCsv()], { type: 'text/csv;charset=utf-8' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = '商擎商品导入模板.csv'
  link.click()
  URL.revokeObjectURL(link.href)
}
const chooseImportFile = (uploadFile) => {
  const file = uploadFile.raw
  const message = validateProductImportFile(file)
  if (message) {
    ElMessage.warning(message)
    importFile.value = null
    return
  }
  importFile.value = file
  importResult.value = null
}
const previewProductImport = async () => {
  if (!importFile.value) return
  importing.value = true
  try {
    const res = await importMerchantStoreProducts(storeId, importFile.value, true)
    importResult.value = res.data
    if (res.data.error_rows) ElMessage.warning('预览发现错误，修正后重新选择文件')
    else ElMessage.success('预览校验通过，可确认导入')
  } catch (err) {
    importResult.value = err.response?.data?.data || null
    ElMessage.error(err.response?.data?.message || '导入预览失败')
  } finally {
    importing.value = false
  }
}
const confirmProductImport = async () => {
  if (!importFile.value || !importResult.value || importResult.value.error_rows) return
  importing.value = true
  try {
    const res = await importMerchantStoreProducts(storeId, importFile.value, false)
    importResult.value = res.data
    ElMessage.success(`已导入 ${res.data.imported_count} 个商品`)
    await load()
  } catch (err) {
    importResult.value = err.response?.data?.data || importResult.value
    ElMessage.error(err.response?.data?.message || '商品导入失败，未导入任何商品')
  } finally {
    importing.value = false
  }
}

const openCreate = () => {
  dialogMode.value = 'create'
  resetForm()
  dialogVisible.value = true
}

const applyAIProductDraft = () => {
  if (route.query.ai_prefill !== '1' || dialogVisible.value) return
  const raw = sessionStorage.getItem('merchant_ai_product_draft')
  if (!raw) return
  try {
    const draft = JSON.parse(raw)
    dialogMode.value = 'create'
    resetForm()
    form.name = String(draft.name || '').slice(0, 80) || 'AI 商品草稿'
    form.category = normalizeCategory(draft.category || defaultCategory)
    form.description = String(draft.description || draft.main_reason || '').slice(0, 500)
    form.price_yuan = Number(draft.price_yuan || 0)
    form.sort = Number(draft.sort || 20)
    form.status = 'active'
    aiDraftNote.value = [
      draft.sort_hint ? `排序建议：${draft.sort_hint}` : '',
      draft.bundle_hint ? `组合建议：${draft.bundle_hint}` : '',
      draft.ai_note ? `补充说明：${draft.ai_note}` : ''
    ].filter(Boolean).join('\n')
    dialogVisible.value = true
    sessionStorage.removeItem('merchant_ai_product_draft')
    router.replace(`/merchant/stores/${storeId}/products`)
    ElMessage.success('已填入 AI 商品草稿，请补充价格和图片后保存')
  } catch {
    sessionStorage.removeItem('merchant_ai_product_draft')
    ElMessage.warning('AI 商品草稿读取失败，请重新生成')
  }
}

const openCustomerPreview = () => {
  window.open(`${window.location.origin}/customer/store/${storeId}`, '_blank')
}

const openEdit = (row) => {
  dialogMode.value = 'edit'
  editingId.value = row.id
  advancedSettingsExpanded.value = false
  aiDraftNote.value = ''
  Object.assign(form, {
    name: row.name || '',
    category: normalizeCategory(row.category),
    price_yuan: Number(row.price || 0) / 100,
    sales_unit: row.sales_unit || '',
    specification: row.specification || '',
    minimum_order_quantity: Number(row.minimum_order_quantity || 1),
    price_tiers: Array.isArray(row.price_tiers) ? row.price_tiers.map((tier) => ({ min_quantity: Number(tier.min_quantity), price_yuan: Number(tier.price || 0) / 100 })) : [],
    description: row.description || '',
    image_url: row.image_url || '',
    sort: row.sort || 100,
    status: row.status || 'active'
  })
  dialogVisible.value = true
}

const buildPayload = () => ({
  store_id: storeId,
  name: form.name.trim(),
  category: form.category.trim() || defaultCategory,
  price: yuanToCents(form.price_yuan),
  sales_unit: form.sales_unit.trim(),
  specification: form.specification.trim(),
  minimum_order_quantity: Number(form.minimum_order_quantity || 1),
  price_tiers: form.price_tiers.map((tier) => ({ min_quantity: Number(tier.min_quantity), price: yuanToCents(tier.price_yuan) })),
  description: form.description.trim(),
  image_url: form.image_url.trim(),
  sort: Number(form.sort || 100),
  status: form.status || 'active'
})

const displayTierSummary = (tiers, unit = '') => (Array.isArray(tiers) ? tiers : [])
  .map((tier) => `${tier.min_quantity}+ ${formatMoney(tier.price)}${unit ? `/${unit}` : ''}`)
  .join(' · ')

const addPriceTier = () => {
  const last = form.price_tiers[form.price_tiers.length - 1]
  form.price_tiers.push({ min_quantity: last ? Number(last.min_quantity) + 1 : 2, price_yuan: Number(form.price_yuan || 0) })
}
const removePriceTier = (index) => form.price_tiers.splice(index, 1)

const buildRowPayload = (row, extra = {}) => ({
  store_id: storeId,
  name: row.name,
  category: normalizeCategory(row.category),
  price: row.price,
  sales_unit: row.sales_unit || '',
  specification: row.specification || '',
  minimum_order_quantity: Number(row.minimum_order_quantity || 1),
  price_tiers: Array.isArray(row.price_tiers) ? row.price_tiers : [],
  description: row.description || '',
  image_url: row.image_url || '',
  sort: row.sort || 100,
  status: row.status || 'active',
  ...extra
})

const validateForm = () => {
  if (!form.name.trim()) {
    ElMessage.warning('请输入商品名称')
    return false
  }
  if (Number(form.price_yuan) < 0) {
    ElMessage.warning('价格不能为负数')
    return false
  }
  const tiers = [...form.price_tiers].sort((a, b) => Number(a.min_quantity) - Number(b.min_quantity))
  const seen = new Set()
  let previousPrice = Number(form.price_yuan)
  for (const tier of tiers) {
    const minimum = Number(tier.min_quantity)
    const price = Number(tier.price_yuan)
    if (!Number.isInteger(minimum) || minimum < 2 || seen.has(minimum)) {
      ElMessage.warning('档位数量必须是互不重复的 2 件以上整数')
      return false
    }
    if (!Number.isFinite(price) || price < 0 || price > Number(form.price_yuan) || price > previousPrice) {
      ElMessage.warning('档位单价不能高于基础单价或前一档')
      return false
    }
    seen.add(minimum)
    previousPrice = price
  }
  if (!Number.isInteger(Number(form.minimum_order_quantity)) || Number(form.minimum_order_quantity) < 1) {
    ElMessage.warning('最低购买量必须是正整数')
    return false
  }
  if (!isValidImageUrl(form.image_url)) {
    ElMessage.warning('商品图片 URL 需以 http:// 或 https:// 开头')
    return false
  }
  return true
}

const buildProductPublishChecks = () => {
  const nameOk = String(form.name || '').trim().length >= 2
  const priceOk = Number(form.price_yuan || 0) > 0
  const categoryOk = String(form.category || '').trim().length >= 2
  const descriptionOk = String(form.description || '').trim().length >= 8
  const imageOk = Boolean(String(form.image_url || '').trim()) && isValidImageUrl(form.image_url)
  const sortOk = Number(form.sort || 0) > 0 && Number(form.sort || 0) <= 100
  const items = [
    { ok: nameOk, text: nameOk ? '商品名称清晰。' : '商品名称过短，顾客扫码页不容易判断。' },
    { ok: priceOk, text: priceOk ? '商品价格已填写。' : '上架商品建议填写有效价格，避免顾客误下单。' },
    { ok: categoryOk, text: categoryOk ? '商品分类可用于顾客筛选。' : '建议补充商品分类，例如热销、套餐、饮品或服务。' },
    { ok: descriptionOk, text: descriptionOk ? '商品描述较完整。' : 'AI 草稿落地后建议补充口味、规格、服务内容或推荐理由。' },
    { ok: imageOk, text: imageOk ? '商品图片已配置。' : '缺少图片会影响顾客点击，建议上传图片后再重点上架。' },
    { ok: sortOk, text: sortOk ? '排序适合在扫码页展示。' : '排序值建议控制在 1-100，重点商品排得更靠前。' }
  ]
  return { items, blockers: items.filter((item) => !item.ok) }
}

const confirmProductPublishChecks = async () => {
  if (form.status !== 'active' || !productPublishChecks.value.blockers.length) return true
  const tips = productPublishChecks.value.blockers.map((item) => `• ${item.text}`).join('\n')
  await ElMessageBox.confirm(
    `当前商品上架前仍有以下风险：\n\n${tips}\n\n建议先补齐后再展示给顾客。是否继续保存为暂时下架？`,
    '商品上架前检查',
    {
      confirmButtonText: '保存为下架',
      cancelButtonText: '继续编辑',
      type: 'warning'
    }
  )
  form.status = 'inactive'
  return true
}

const submit = async () => {
  if (!validateForm()) return
  saving.value = true
  try {
    await confirmProductPublishChecks()
    if (dialogMode.value === 'create') {
      await createMerchantStoreProduct(buildPayload())
      ElMessage.success('商品已创建')
    } else {
      await updateMerchantStoreProduct(editingId.value, buildPayload())
      ElMessage.success('商品已更新')
    }
    dialogVisible.value = false
    await load()
  } catch (err) {
    if (err === 'cancel' || err === 'close') return
    ElMessage.error(err.response?.data?.message || '操作失败')
  } finally {
    saving.value = false
  }
}

const beforeImageUpload = (file) => {
  const allowedTypes = ['image/jpeg', 'image/png', 'image/webp']
  if (!allowedTypes.includes(file.type)) {
    ElMessage.warning('仅支持 jpg、png、webp 图片')
    return false
  }
  if (file.size > 3 * 1024 * 1024) {
    ElMessage.warning('图片不能超过 3MB')
    return false
  }
  return true
}

const uploadImage = async ({ file }) => {
  uploading.value = true
  try {
    const data = new FormData()
    data.append('file', file)
    const res = await uploadMerchantProductImage(data)
    form.image_url = res.data.url
    ElMessage.success('图片已上传')
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '图片上传失败')
  } finally {
    uploading.value = false
  }
}

const updateRow = async (row, extra) => {
  await updateMerchantStoreProduct(row.id, buildRowPayload(row, extra))
  await load()
}

const moveSort = async (row, delta) => {
  await updateRow(row, { sort: Math.max(1, Number(row.sort || 100) + delta) })
  ElMessage.success('排序已更新')
}


const disableProduct = async (row) => {
  try {
    await deleteMerchantStoreProduct(row.id)
    ElMessage.success('商品已下架')
    await load()
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '商品下架失败')
  }
}

const enableProduct = async (row) => {
  await updateRow(row, { status: 'active' })
  ElMessage.success('商品已上架')
}

const batchUpdate = async (extraFactory, successText) => {
  if (!selectedProducts.value.length) return
  saving.value = true
  try {
    await Promise.all(selectedProducts.value.map((row, index) => updateMerchantStoreProduct(row.id, buildRowPayload(row, extraFactory(row, index)))))
    ElMessage.success(successText)
    selectedProducts.value = []
    await load()
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '批量操作失败')
  } finally {
    saving.value = false
  }
}

const confirmBatchStatus = async (actionLabel) => {
  await ElMessageBox.confirm(
    `确认将「${storeLabel.value}」已选 ${selectedProducts.value.length} 个商品${actionLabel}？`,
    `批量${actionLabel} · ${storeLabel.value}`,
    { confirmButtonText: `确认${actionLabel}`, cancelButtonText: '取消', type: 'warning' }
  )
}
const batchEnable = async () => {
  try { await confirmBatchStatus('上架') } catch { return }
  await batchUpdate(() => ({ status: 'active' }), '已批量上架')
}
const batchDisable = async () => {
  try { await confirmBatchStatus('下架') } catch { return }
  await batchUpdate(() => ({ status: 'inactive' }), '已批量下架')
}
const batchMoveFront = () => batchUpdate((row, index) => ({ sort: 10 + index * 10, status: 'active' }), '已将选中商品排到前面')

const openBatchCategory = () => {
  if (!selectedProducts.value.length) return
  batchCategoryForm.category = filters.category || normalizeCategory(selectedProducts.value[0]?.category)
  batchCategoryVisible.value = true
}

const submitBatchCategory = async () => {
  const category = normalizeCategory(batchCategoryForm.category).trim()
  if (!category) {
    ElMessage.warning('请填写目标分类')
    return
  }
  await batchUpdate(() => ({ category }), `已将选中商品移动到「${category}」`)
  batchCategoryVisible.value = false
  filters.category = category
}

const reorderVisibleProducts = async () => {
  const rows = visibleProducts.value
  if (rows.length < 2) return
  saving.value = true
  try {
    await Promise.all(rows.map((row, index) => updateMerchantStoreProduct(row.id, buildRowPayload(row, { sort: 10 + index * 10 }))))
    ElMessage.success('已按当前筛选顺序重排顾客端展示')
    await load()
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '重排商品失败')
  } finally {
    saving.value = false
  }
}

const changePage = async (nextPage) => {
  selectedProducts.value = []
  page.value = nextPage
  await load()
}

onMounted(() => { loadStoreName(); load() })
</script>

<style scoped>
.products-page {
  display: grid;
  gap: 16px;
}
.product-import { display: grid; gap: 14px; }
.product-import p { margin: 0; color: #64748b; line-height: 1.6; }
.import-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.import-actions span { color: #64748b; }
.import-preview-table { width: 100%; }
.import-ok { color: #15803d; }
.import-error { color: #dc2626; }

.metric-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 14px;
}

.ops-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.quality-scope-note { margin: 0; color: #64748b; font-size: 12px; }
.ops-focus {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}

.ops-more {
  grid-column: 1 / -1;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  overflow: hidden;
  background: #ffffff;
}

.ops-grid.compact {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.ops-card {
  min-height: 84px;
  padding: 15px;
  text-align: left;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: none;
  cursor: pointer;
  transition: 0.2s ease;
}

.ops-card:hover {
  transform: none;
  border-color: #93c5fd;
  box-shadow: none;
}

.ops-card.warning {
  border-color: #fed7aa;
  background: #ffffff;
}

.ops-card.danger {
  border-color: #fecaca;
  background: #ffffff;
}

.ops-card.muted {
  background: #ffffff;
}

.ops-card.good {
  border-color: #bbf7d0;
  background: #ffffff;
}

.ops-card span,
.ops-card strong,
.ops-card small {
  display: block;
}

.ops-card span {
  color: #64748b;
  font-size: 12px;
}

.ops-card strong {
  margin: 7px 0 5px;
  color: #0f2747;
  font-size: 21px;
}

.ops-card small {
  color: #64748b;
  line-height: 1.45;
}

.launch-board {
  display: grid;
  grid-template-columns: minmax(260px, 0.9fr) minmax(0, 1.6fr);
  gap: 14px;
  padding: 18px 20px;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: none;
}

.launch-board.good {
  border-color: #bbf7d0;
  background: #ffffff;
}

.launch-board.warning {
  border-color: #fed7aa;
  background: #ffffff;
}

.launch-board.danger {
  border-color: #fecaca;
  background: #ffffff;
}

.launch-summary,
.launch-checks div {
  padding: 14px;
  border: 1px solid rgba(203, 213, 225, 0.82);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.78);
}

.launch-summary span,
.launch-summary strong,
.launch-summary p,
.launch-checks span,
.launch-checks strong,
.launch-checks small {
  display: block;
}

.launch-summary span,
.launch-checks span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.launch-summary strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 22px;
  line-height: 1.25;
}

.launch-summary p {
  margin: 8px 0 0;
  color: #64748b;
  line-height: 1.65;
}

.launch-checks {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 10px;
}

.launch-checks div.done {
  border-color: #bbf7d0;
  background: #ecfdf5;
}

.launch-checks strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 16px;
  line-height: 1.3;
}

.launch-checks small {
  margin-top: 6px;
  color: #64748b;
  line-height: 1.45;
}

.category-strip {
  display: flex;
  gap: 10px;
  overflow-x: auto;
  padding: 2px 2px 8px;
}

.category-strip button {
  flex: none;
  white-space: nowrap;
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
  padding: 8px 12px;
  text-align: left;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #ffffff;
  cursor: pointer;
  transition: 0.2s ease;
}

.category-strip button:hover,
.category-strip button.active {
  border-color: #2563eb;
  background: #eff6ff;
  box-shadow: none;
}

.category-strip span,
.category-strip strong,
.category-strip small {
  display: inline;
}

.category-strip span {
  color: #64748b;
  font-size: 12px;
}

.category-strip strong {
  color: #0f172a;
  font-size: 15px;
  font-variant-numeric: tabular-nums;
}

.category-strip button.active span,
.category-strip button.active strong {
  color: #1d4ed8;
}

.category-strip small {
  color: #64748b;
  font-size: 12px;
}

.filter-card {
  display: grid;
  grid-template-columns: minmax(240px, 1fr) 160px 140px 170px 160px;
  gap: 12px;
  margin-bottom: 14px;
}

.filter-card.primary {
  grid-template-columns: minmax(240px, 1fr) 160px;
}

.filter-card.advanced {
  grid-template-columns: 140px 170px 160px;
  margin-bottom: 0;
}

.filter-more {
  margin-bottom: 14px;
}

.batch-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
  padding: 12px 14px;
  border: 1px solid #dbeafe;
  border-radius: 12px;
  background: #f8fbff;
}

.batch-strip span,
.batch-strip strong {
  display: block;
}

.batch-strip span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 800;
}

.batch-strip strong {
  margin-top: 4px;
  color: #0f2747;
}

.product-cell {
  display: flex;
  align-items: center;
  gap: 12px;
}

.product-cell p {
  margin: 4px 0 0;
  color: #64748b;
  font-size: 13px;
  line-height: 1.55;
}

.quality-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 7px;
}


.display-cell {
  display: grid;
  gap: 3px;
}

.display-cell strong {
  color: #0f2747;
}

.display-cell small {
  color: #64748b;
  line-height: 1.4;
}

.thumb,
.preview {
  display: grid;
  place-items: center;
  overflow: hidden;
  background: #ffffff;
  color: #2563eb;
  font-weight: 800;
  border: 1px solid #dbeafe;
}

.thumb {
  width: 56px;
  height: 56px;
  border-radius: 12px;
  flex: 0 0 auto;
}

.thumb img,
.preview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.products-pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.action-row {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.advanced-settings {
  margin: 18px 0;
  overflow: hidden;
  border: 1px solid #dbe3ef;
  border-radius: 10px;
}

.advanced-settings-toggle {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 14px;
  padding: 12px 16px;
  border: 0;
  background: #f8fafc;
  color: #1e293b;
  cursor: pointer;
  text-align: left;
}

.advanced-settings-title {
  font-weight: 700;
  white-space: nowrap;
}

.advanced-settings-summary {
  flex: 1;
  color: #64748b;
  font-size: 12px;
}

.advanced-settings-action {
  color: #2563eb;
  font-size: 12px;
  white-space: nowrap;
}

.advanced-settings-content {
  padding: 14px 16px;
  border-top: 1px solid #e2e8f0;
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}

.wide-input {
  width: 100%;
}

.tier-summary {
  display: block;
  margin-top: 3px;
  color: #8a6b32;
  font-size: 12px;
}

.tier-editor {
  display: grid;
  gap: 8px;
  width: 100%;
}

.tier-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.ai-draft-note {
  display: grid;
  gap: 6px;
  margin: 12px 0;
  padding: 12px 14px;
  border: 1px solid #bfdbfe;
  border-radius: 12px;
  background: #eff6ff;
  color: #475569;
  white-space: pre-line;
}

.ai-draft-note strong {
  color: #1d4ed8;
}

.ai-draft-note p {
  margin: 0;
  line-height: 1.65;
}

.publish-checks {
  display: grid;
  gap: 12px;
  margin-top: 14px;
  padding: 14px;
  border: 1px solid rgba(148, 163, 184, 0.2);
  border-radius: 12px;
  background: #f8fbff;
}

.check-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.check-head span {
  color: #64748b;
}

.check-list {
  display: grid;
  gap: 8px;
}

.check-item {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  padding: 10px 12px;
  border-radius: 12px;
  border: 1px solid rgba(148, 163, 184, 0.16);
  background: #fff;
}

.check-item span {
  flex: 0 0 auto;
  font-size: 12px;
  font-weight: 800;
}

.check-item p {
  margin: 0;
  color: #475569;
  line-height: 1.6;
}

.check-item.ok span {
  color: #16a34a;
}

.check-item.risk {
  border-color: #fed7aa;
  background: #fff7ed;
}

.check-item.risk span {
  color: #ea580c;
}

.image-row {
  display: grid;
  grid-template-columns: 150px 1fr;
  gap: 14px;
  width: 100%;
}

.preview {
  width: 150px;
  height: 120px;
  border-radius: 12px;
}

.image-tools {
  display: grid;
  gap: 10px;
  align-content: start;
}

.image-tools small {
  color: #64748b;
  line-height: 1.55;
}

.field-tip {
  display: block;
  margin-top: 8px;
  color: #64748b;
  line-height: 1.55;
}

.batch-category-dialog p {
  margin: 0 0 16px;
  color: #64748b;
  line-height: 1.65;
}

.image-tools small.danger {
  color: #dc2626;
  font-weight: 700;
}

@media (max-width: 1180px) {
  .metric-grid,
  .ops-focus,
  .ops-grid,
  .launch-checks {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .launch-board {
    grid-template-columns: 1fr;
  }

  .filter-card {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .filter-card.advanced {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 760px) {
  .metric-grid,
  .ops-focus,
  .ops-grid,
  .launch-checks,
  .filter-card,
  .filter-card.advanced,
  .form-grid,
  .image-row {
    grid-template-columns: 1fr;
  }

  .advanced-settings-toggle {
    align-items: flex-start;
    flex-direction: column;
    gap: 6px;
  }

  .batch-strip {
    align-items: flex-start;
    flex-direction: column;
  }

  .preview {
    width: 100%;
  }
}

/* UI V1：与经营总览样板同一汇总带语言 */
.products-page { min-width: 0; font-variant-numeric: tabular-nums; }
.products-page > * { min-width: 0; }
.products-strip { display: grid; grid-template-columns: minmax(220px, .85fr) 2fr; background: #fff; border: 1px solid var(--border); border-radius: 12px; overflow: hidden; }
.strip-main { padding: 18px 22px; border-right: 1px solid var(--border); }
.strip-main span, .strip-metrics span { display: block; color: var(--muted); font-size: 13px; }
.strip-main strong { display: block; margin: 7px 0 5px; font-size: 30px; line-height: 1.1; color: #0f172a; }
.strip-main strong small { display: inline; font-size: 16px; color: var(--muted); }
.strip-main small, .strip-metrics small { display: block; color: var(--muted); font-size: 12px; line-height: 1.5; }
.strip-metrics { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); }
.strip-metrics > div { padding: 18px 20px; }
.strip-metrics > div + div { border-left: 1px solid #eef2f7; }
.strip-metrics strong { display: block; margin: 7px 0 5px; font-size: 20px; line-height: 1.15; color: #0f172a; white-space: nowrap; }
.products-table-wrap { max-width: 100%; overflow-x: auto; }
.products-table-wrap :deep(.el-table) { min-width: 1000px; border-radius: 8px; }
.products-table-wrap :deep(.el-table__cell) { padding: 10px 0; }
.products-table-wrap :deep(.el-empty) { padding: 36px 0; }
.product-cell p { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.action-row :deep(.el-button) { margin-left: 0; }
@media (max-width: 900px) {
  .products-strip { grid-template-columns: 1fr; }
  .strip-main { border-right: 0; border-bottom: 1px solid var(--border); }
  .strip-metrics { grid-template-columns: 1fr; }
  .strip-metrics > div + div { border-left: 0; border-top: 1px solid #eef2f7; }
}

/* A-7 首屏密度：汇总压缩，质量/开卖检查默认折叠，搜索列表优先 */
.products-page { gap: 10px; }
.strip-main { padding: 10px 16px; }
.strip-main strong { display: inline-block; margin: 2px 8px 0 0; font-size: 22px; }
.strip-main > small { display: inline; }
.strip-metrics > div { padding: 10px 14px; }
.strip-metrics strong { margin: 2px 0 0; font-size: 17px; }
.strip-metrics small { display: none; }
.quality-more { border: 1px solid #dbeafe; border-radius: 12px; overflow: hidden; background: #ffffff; }
.quality-more :deep(.el-collapse-item__header) { padding: 0 14px; height: 42px; line-height: 42px; }
.quality-more :deep(.el-collapse-item__content) { display: grid; gap: 12px; padding: 4px 14px 14px; }
.products-page :deep(.ds-data-panel) { padding: 12px 14px; }
.products-page :deep(.ds-panel-head) { margin-bottom: 8px; }
.products-page :deep(.ds-panel-head p) { display: none; }
</style>
