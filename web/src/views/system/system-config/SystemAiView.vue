<template>
  <div class="system-page">
    <PageHeader description="AI 经营模块管理位置；当前未接入，默认禁用，不连接模型、不收集凭据。">
      <template #actions>
        <el-tag type="warning" effect="light">未接入 · 默认禁用</el-tag>
      </template>
    </PageHeader>

    <section class="summary-strip" aria-label="AI 模块汇总">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">接入状态</div>
        <strong class="summary-strip__value">未接入</strong>
        <p class="summary-strip__hint">当前不连接模型</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">默认策略</div>
        <strong class="summary-strip__value">禁用</strong>
        <p class="summary-strip__hint">后台不提供启用开关</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">凭据收集</div>
        <strong class="summary-strip__value">不收集</strong>
        <p class="summary-strip__hint">页面不录入或展示密钥</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">执行边界</div>
        <strong class="summary-strip__value">人工确认</strong>
        <p class="summary-strip__hint">建议或草稿不自动执行</p>
      </div>
    </section>

    <DataPanel title="AI 经营模块管理（框架预留）" description="管理端预留供应商接入、功能/权限策略、调用审计与成本观察位置；目前默认禁用，不连接模型、不收集凭据，也不展示模拟调用统计。">
      <template #actions>
        <el-tag type="warning" effect="light">未接入 · 默认禁用</el-tag>
      </template>
      <el-alert
        class="ai-scaffold-alert"
        type="warning"
        show-icon
        :closable="false"
        title="当前不能启用 AI provider"
        description="即使部署环境存在相关开关或接口凭据，应用仍使用默认禁用实现；后台不提供启用开关或密钥录入。"
      />
      <section class="ai-scaffold-grid">
        <article>
          <span>01 · 供应商适配</span>
          <strong>供应商隔离配置（预留）</strong>
          <p>未来按统一接口适配供应商协议、模型、超时和失败降级；真实凭据只通过密钥管理，不在页面或数据库明文保存。</p>
        </article>
        <article>
          <span>02 · 功能与权限</span>
          <strong>功能开关与商家权限（预留）</strong>
          <p>按套餐/商家控制分析、问答和活动建议入口，并校验商家隔离、授权范围与可用额度。</p>
        </article>
        <article>
          <span>03 · 审计与观测</span>
          <strong>数据来源、版本与成本审计（预留）</strong>
          <p>后续记录授权数据上下文、统计口径、供应商/模型版本、结果、失败、耗时、token 与成本。</p>
        </article>
        <article>
          <span>04 · 人工复核</span>
          <strong>人工复核与执行边界（预留）</strong>
          <p>AI 只生成可追溯建议或草稿；改价、发券、创建/发布活动和资金相关动作必须由商家确认。</p>
        </article>
      </section>
      <div class="ai-scaffold-footer">
        <strong>开放前置顺序</strong>
        <p>合成数据单测 → 授权数据与字段映射 → 供应商隔离适配 → 日志/成本/隐私检查 → 小范围真实商家验证 → 人工审核后逐步开放。</p>
      </div>
    </DataPanel>
  </div>
</template>

<script setup>
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHeader from '../../../components/design/PageHeader.vue'
</script>

<style scoped src="./system-config.css"></style>
