<template>
  <div class="system-page">
    <PageHeader description="AI 已接入试用；用量与估算成本在成本中心查看，商家端只看生成内容与可执行动作。">
      <template #actions>
        <el-tag :type="status.ready ? 'success' : 'warning'" effect="light">{{ status.ready ? '已接入试用' : '未启用或配置不完整' }}</el-tag>
        <el-button type="primary" plain @click="router.push('/admin/platform-costs/ai-usage')">查看用量与成本</el-button>
      </template>
    </PageHeader>
    <section class="summary-strip" aria-label="AI 模块汇总">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">接入状态</div>
        <strong class="summary-strip__value">{{ loading ? '读取中' : (status.ready ? '已接入试用' : '未启用') }}</strong>
        <p class="summary-strip__hint">{{ status.summary || '正在读取服务器配置状态' }}</p>
      </div>
      <div class="summary-strip__item"><div class="summary-strip__label">用量与成本</div><strong class="summary-strip__value">成本中心</strong><p class="summary-strip__hint">按商家、门店、功能查看记录与估算成本</p></div>
      <div class="summary-strip__item"><div class="summary-strip__label">商家端展示</div><strong class="summary-strip__value">只看效果</strong><p class="summary-strip__hint">不展示模型、Token 或成本</p></div>
      <div class="summary-strip__item"><div class="summary-strip__label">正式商用</div><strong class="summary-strip__value">待落地</strong><p class="summary-strip__hint">免费额度仅测试演示，待付费额度与经营主体</p></div>
    </section>
    <DataPanel title="AI 经营模块" description="真实调用、预算硬闸与用量记录已接通；生成内容只形成建议或草稿，不自动改价、发券或发布活动。">
      <template #actions><el-tag :type="status.ready ? 'success' : 'warning'" effect="light">{{ status.ready ? '试用中' : '待配置' }}</el-tag></template>
      <el-alert class="ai-scaffold-alert" type="warning" show-icon :closable="false" title="免费额度仅供测试演示" :description="status.suggestion || '正式商用前需切换付费额度，并完成经营主体、备案与合规告知。'" />
      <section class="ai-scaffold-grid">
        <article><span>01 · 真实调用</span><strong>服务器环境配置</strong><p>启用状态由服务器环境决定，页面不录入或展示密钥，密钥不在后台保存；配置不完整时不发起真实调用。</p></article>
        <article><span>02 · 商家体验</span><strong>看本店数据给动作</strong><p>商家看到经营建议、活动草稿和文案入口，不看到模型、Token、供应商或成本信息。</p></article>
        <article><span>03 · 平台观测</span><strong>成本中心统一查看</strong><p>调用成功与失败、Token、估算成本和商家排名在成本中心核对，估算与供应商实际账单分开。</p></article>
        <article><span>04 · 人工确认</span><strong>草稿待确认发布</strong><p>改价、发券、创建或发布活动等动作必须由商家确认，AI 不承诺获客或销量结果。</p></article>
      </section>
      <div class="ai-scaffold-footer"><strong>正式商用前</strong><p>切换付费额度 → 经营主体与备案落地 → 合规告知更新 → 成本与失败率持续观测。</p></div>
    </DataPanel>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchAdminAIConfigStatus } from '../../../api/modules'
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHeader from '../../../components/design/PageHeader.vue'

const router = useRouter()
const loading = ref(true)
const status = ref({ ready: false, summary: '', suggestion: '' })
onMounted(async () => {
  try {
    const res = await fetchAdminAIConfigStatus()
    status.value = res.data || status.value
  } catch {
    status.value = { ready: false, summary: 'AI 状态读取失败，请稍后刷新。', suggestion: '可先到成本中心查看已有用量记录。' }
  } finally { loading.value = false }
})
</script>

<style scoped src="./system-config.css"></style>
