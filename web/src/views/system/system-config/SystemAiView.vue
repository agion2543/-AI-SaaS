<template>
  <div class="system-page">
    <PageHero
      eyebrow="AI MODULES"
      title="AI 模块"
      description="AI 经营模块管理位置；当前未接入，默认禁用，不连接模型、不收集凭据。"
      compact
    >
      <template #actions>
        <el-tag type="warning" effect="light">未接入 · 默认禁用</el-tag>
      </template>
    </PageHero>

<DataPanel title="AI 经营模块管理（框架预留）" description="管理端预留 provider 接入、功能/权限策略、调用审计与成本观察位置；目前默认禁用，不连接模型、不收集凭据，也不展示模拟调用统计。" eyebrow="AI OPERATIONS · NOT CONNECTED">
      <template #actions>
        <el-tag type="warning" effect="light">未接入 · 默认禁用</el-tag>
      </template>
      <el-alert
        class="ai-scaffold-alert"
        type="warning"
        show-icon
        :closable="false"
        title="当前不能启用 AI provider"
        description="即使部署环境存在 AI_ENABLED 或 API 凭据，应用默认服务仍使用 DisabledAIProvider；后台不提供启用开关或密钥录入。"
      />
      <section class="ai-scaffold-grid">
        <article>
          <span>01 · Provider Adapter</span>
          <strong>供应商隔离配置（预留）</strong>
          <p>未来按统一接口适配供应商协议、模型、超时和失败降级；真实凭据只通过密钥管理，不在页面或数据库明文保存。</p>
        </article>
        <article>
          <span>02 · Feature & Access</span>
          <strong>功能开关与商家权限（预留）</strong>
          <p>按套餐/商家控制分析、问答和活动建议入口，并校验商家隔离、授权范围与可用额度。</p>
        </article>
        <article>
          <span>03 · Audit & Observability</span>
          <strong>数据来源、版本与成本审计（预留）</strong>
          <p>后续记录授权数据上下文、统计口径、provider/模型版本、结果、失败、耗时、token 与成本。</p>
        </article>
        <article>
          <span>04 · Human Approval</span>
          <strong>人工复核与执行边界（预留）</strong>
          <p>AI 只生成可追溯建议或草稿；改价、发券、创建/发布活动和资金相关动作必须由商家确认。</p>
        </article>
      </section>
      <div class="ai-scaffold-footer">
        <strong>开放前置顺序</strong>
        <p>合成数据单测 → 授权数据与字段映射 → provider 隔离适配 → 日志/成本/隐私检查 → 小范围真实商家验证 → 人工审核后逐步开放。</p>
      </div>
    </DataPanel>
  </div>
</template>

<script setup>
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHero from '../../../components/design/PageHero.vue'
</script>

<style scoped src="./system-config.css"></style>
