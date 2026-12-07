<template>
  <div class="system-page">
    <PageHeader description="每天查看交易、退款、结算、商家运营、部署配置和 AI 接入状态；这里只做摘要和处理入口，不重复商家运营和订单列表。">
      <template #actions>
        <el-tag size="large" :type="overallType">{{ overallLabel }}</el-tag>
        <el-button type="primary" :loading="checking" @click="loadSecurityCheck">重新检查</el-button>
      </template>
    </PageHeader>

    <section class="summary-strip" aria-label="巡检汇总">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">当前系统状态</div>
        <strong class="summary-strip__value">{{ overallLabel }}</strong>
        <p class="summary-strip__hint">{{ overallDescription }}</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">风险板块</div>
        <strong class="summary-strip__value">{{ healthSections.length }}</strong>
        <p class="summary-strip__hint">覆盖交易、结算、商家、商品和部署</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">需优先处理</div>
        <strong class="summary-strip__value">{{ dangerSectionCount }}</strong>
        <p class="summary-strip__hint">存在危险状态的运行风险板块</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">配置检查</div>
        <strong class="summary-strip__value">{{ checks.length }}</strong>
        <p class="summary-strip__hint">保留上线与生产配置检查</p>
      </div>
    </section>

    <section class="patrol-lanes">
      <article v-for="lane in patrolLanes" :key="lane.key" :class="lane.status">
        <div>
          <span>{{ lane.label }}</span>
          <strong>{{ lane.title }}</strong>
          <p>{{ lane.summary }}</p>
        </div>
        <el-button size="small" text type="primary" @click="goAction(lane.actionPath)">
          {{ lane.actionText }}
        </el-button>
      </article>
    </section>

<DataPanel
      title="今日优先处理"
      description="把运行风险和配置风险合并成一张待处理清单，平台每天打开先看这里。"
    >
      <div class="priority-list" v-if="priorityItems.length">
        <article v-for="item in priorityItems" :key="`${item.source}-${item.key}`" :class="item.status">
          <div>
            <el-tag :type="statusType(item.status)">{{ item.group }}</el-tag>
            <strong>{{ item.title }}</strong>
            <span>{{ item.summary }}</span>
          </div>
          <el-button size="small" type="primary" plain @click="handlePriority(item)">{{ item.actionText }}</el-button>
        </article>
      </div>
      <el-empty v-else description="当前没有需要优先处理的风险项">
        <el-button type="primary" :loading="checking" @click="loadSecurityCheck">重新检查</el-button>
      </el-empty>
    </DataPanel>

<DataPanel
      title="运行风险巡检"
      description="只展示摘要、严重程度和跳转入口；具体商家、订单、结算仍回到对应业务页面处理。"
    >
      <div class="health-grid">
        <article v-for="section in healthSections" :key="section.key" class="health-card" :class="section.status">
          <div class="check-head">
            <strong>{{ section.title }}</strong>
            <el-tag :type="statusType(section.status)">{{ statusLabel(section.status) }}</el-tag>
          </div>
          <p>{{ section.summary }}</p>
          <span>{{ section.suggestion }}</span>
          <div class="health-metrics">
            <div v-for="metric in section.metrics || []" :key="`${section.key}-${metric.label}`" :class="metric.status">
              <small>{{ metric.label }}</small>
              <strong>{{ metric.value }}</strong>
              <em>{{ metric.hint }}</em>
            </div>
          </div>
          <el-button v-if="section.action_path" text type="primary" @click="goAction(section.action_path)">
            {{ section.action_text || '去处理' }}
          </el-button>
        </article>
      </div>
    </DataPanel>

<DataPanel
      title="上线与系统配置检查"
      description="这部分保留为生产配置、密钥、支付、备份、限流、跨域和日志审计检查。"
    >
      <div class="check-grid">
      <article v-for="item in checks" :key="item.key" class="check-card" :class="item.status">
        <div class="check-head">
          <strong>{{ item.title }}</strong>
          <el-tag :type="statusType(item.status)">{{ statusLabel(item.status) }}</el-tag>
        </div>
        <p>{{ item.description }}</p>
        <span>{{ item.suggestion }}</span>
        <el-button text type="primary" @click="openGuide(item)">查看处理步骤</el-button>
      </article>
      </div>
    </DataPanel>

<DataPanel
      title="后续优化方向"
      description="围绕真实商用继续推进：支付收款边界、部署迁移、顾客下单链路和商品管理补齐。"
    >
      <div class="ai-grid">
        <ActionCard
          label="支付收款"
          title="先明确 MVP 收款边界"
          description="建议平台收 SaaS 订阅费，顾客点单款优先走商家自有收款，平台做记录、对账和运营工具。"
          tone="blue"
        />
        <ActionCard
          label="部署迁移"
          title="整理生产升级路径"
          description="按 docs/production-runbook.md 执行首次部署、升级迁移、备份恢复和回滚流程，避免临时上线。"
          tone="green"
        />
        <ActionCard
          label="商用补齐"
          title="复核顾客链路和商品管理"
          description="继续从真实顾客扫码下单、支付状态、商品排序、上下架状态和图片稳定性补齐商用细节。"
          tone="slate"
        />
      </div>
    </DataPanel>

<DataPanel
      title="生产配置修复向导"
      description="按优先级处理危险项：先改默认密码和密钥，再处理生产域名、支付回调、AI 配置、备份与日志。"
    >
      <el-collapse accordion>
        <el-collapse-item v-for="item in checks" :key="`guide-${item.key}`" :name="item.key">
          <template #title>
            <div class="guide-title">
              <el-tag size="small" :type="statusType(item.status)">{{ statusLabel(item.status) }}</el-tag>
              <strong>{{ item.title }}</strong>
              <span>{{ guideFor(item.key).summary }}</span>
            </div>
          </template>
          <ol class="guide-steps">
            <li v-for="step in guideFor(item.key).steps" :key="step">{{ step }}</li>
          </ol>
          <div v-if="guideFor(item.key).commands?.length" class="command-list table-scroll">
            <code v-for="command in guideFor(item.key).commands" :key="command">{{ command }}</code>
          </div>
        </el-collapse-item>
      </el-collapse>
    </DataPanel>

    <DataPanel title="数据库备份脚本入口" description="当前系统没有采集计划任务、备份成功、文件校验或恢复演练记录；这里展示脚本文件不代表已配置、已执行或可恢复。请在实际部署环境独立核实。">
      <div class="script-grid">
        <ActionCard
          label="上线手册"
          title="生产上线手册"
          description="把首次部署、升级发布、数据库迁移、回滚和每日巡检放在同一份手册里，适合个人开发低成本执行。"
          tone="slate"
        >
          <template #actions><code>docs/production-runbook.md</code></template>
        </ActionCard>
        <ActionCard
          label="视窗脚本"
          title="PowerShell 备份"
          description="仓库中的 PowerShell 脚本文件。系统不会检查计划任务是否已配置，也不会记录脚本是否成功执行。"
          tone="blue"
        >
          <template #actions><code>scripts/backup-mysql.ps1</code></template>
        </ActionCard>
        <ActionCard
          label="服务器脚本"
          title="Shell 备份"
          description="仓库中的 Shell 脚本文件。系统不会检查 cron 是否已配置，也不会记录备份产物、保留策略或恢复结果。"
          tone="green"
        >
          <template #actions><code>scripts/backup-mysql.sh</code></template>
        </ActionCard>
      </div>
    </DataPanel>

    <el-dialog v-model="guideDialogVisible" :title="activeGuide?.title || '处理步骤'" width="min(680px,calc(100vw-32px))">
      <p class="dialog-desc">{{ activeGuide?.description }}</p>
      <ol class="guide-steps">
        <li v-for="step in activeGuide?.steps || []" :key="step">{{ step }}</li>
      </ol>
      <div v-if="activeGuide?.commands?.length" class="command-list table-scroll">
        <code v-for="command in activeGuide.commands" :key="command">{{ command }}</code>
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted } from 'vue'
import { useSystemConfig } from './useSystemConfig.js'
import ActionCard from '../../../components/design/ActionCard.vue'
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHeader from '../../../components/design/PageHeader.vue'

const {
  checking, report, overallType, overallLabel, overallDescription, healthSections,
  dangerSectionCount, checks, patrolLanes, priorityItems, statusType,
  statusLabel, goAction, handlePriority, openGuide, guideFor,
  guideDialogVisible, activeGuide, loadSecurityCheck
} = useSystemConfig()

onMounted(() => {
  loadSecurityCheck()
})
</script>

<style scoped src="./system-config.css"></style>
