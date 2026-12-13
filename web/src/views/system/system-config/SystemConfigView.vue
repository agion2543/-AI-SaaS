<template>
  <div class="system-page">
    <PageHeader description="站点名称、收款策略说明、备案信息、平台收款码和公告设置，以及商家维护公告。" />

    <section class="summary-strip" aria-label="系统配置汇总">
      <div class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">订阅收款</div>
        <strong class="summary-strip__value">{{ !isSuperAdmin ? '超管维护' : (configsLoaded ? (platformQrReady ? '已配置' : '待配置') : '—') }}</strong>
        <p class="summary-strip__hint">平台确认到账后开通或续期订阅</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">平台收款码</div>
        <strong class="summary-strip__value">{{ !isSuperAdmin ? '无权查看' : (configsLoaded ? `${[form.platform_alipay_qr_code, form.platform_wechat_qr_code].filter(Boolean).length} 个` : '—') }}</strong>
        <p class="summary-strip__hint">支付宝与微信，内容默认脱敏展示</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">维护公告</div>
        <strong class="summary-strip__value">{{ maintenanceNoticeLoaded ? (maintenanceNoticeForm.published ? '商家可见' : '未发布') : '—' }}</strong>
        <p class="summary-strip__hint">{{ maintenanceNoticeLoaded ? (maintenanceNoticeForm.title || '尚未填写公告标题') : '维护公告尚未成功加载' }}</p>
      </div>
      <div class="summary-strip__item">
        <div class="summary-strip__label">站点公告</div>
        <strong class="summary-strip__value">{{ configsLoaded ? (form.notice ? '已填写' : '未填写') : '—' }}</strong>
        <p class="summary-strip__hint">保存配置后按现有规则生效</p>
      </div>
    </section>

    <DataPanel title="系统配置" description="站点名称、收款策略说明、备案信息和公告设置。">
      <template #actions>
        <el-button type="primary" :loading="configsSaving" :disabled="!configsLoaded || configsSaving" @click="save">保存配置</el-button>
      </template>
      <el-alert
        v-if="configsLoadError"
        class="config-alert"
        type="error"
        show-icon
        :closable="false"
        :title="configsLoadError"
      >
        <el-button size="small" :loading="configsLoading" @click="loadConfigs">重新加载</el-button>
      </el-alert>
      <el-alert
        v-else-if="!configsLoaded"
        class="config-alert"
        type="info"
        show-icon
        :closable="false"
        title="系统配置加载中，加载成功前不能编辑或保存。"
      />
      <el-form :model="form" label-width="140px" class="config-form" :disabled="!configsLoaded">
        <el-form-item label="站点名称">
          <el-input v-model="form.site_name" />
        </el-form-item>
        <el-alert
          v-if="!isSuperAdmin"
          class="config-alert"
          type="info"
          show-icon
          :closable="false"
          title="收款策略与平台收款码仅超管可查看和维护；当前账号只能维护站点名称、备案信息与公告。"
        />
        <el-alert
          v-else
          class="config-alert"
          type="info"
          show-icon
          :closable="false"
          title="当前推荐：平台只收商家 SaaS 订阅费；顾客点单款优先进入商家自有收款账户，平台做订单记录、对账和巡检。"
        />
        <el-form-item v-if="isSuperAdmin" label="收款策略说明">
          <el-input
            v-model="form.payment_gateway"
            type="textarea"
            :rows="7"
            placeholder="建议记录：平台收 SaaS 订阅费，顾客点单款走商家自有收款账户，平台只做订单记录、对账和运营巡检。"
          />
        </el-form-item>
        <el-form-item label="备案信息">
          <el-input v-model="form.filing_info" />
        </el-form-item>
        <el-form-item v-if="isSuperAdmin" label="平台支付宝收款码">
          <div class="config-qr-line">
            <el-input v-model="form.platform_alipay_qr_code" type="password" show-password autocomplete="off" placeholder="用于商家订阅付费页展示，支持图片链接或支付链接" />
            <el-upload :show-file-list="false" :http-request="(options) => uploadPlatformQr(options, 'alipay')" accept="image/*">
              <el-button :loading="uploadingQr === 'alipay'" :disabled="!configsLoaded">上传收款码</el-button>
            </el-upload>
          </div>
          <el-text v-if="pendingPlatformQrUploads.alipay" type="warning" size="small">新二维码已安全暂存，点击“保存配置”后生效（30 分钟内有效）。</el-text>
        </el-form-item>
        <el-form-item v-if="isSuperAdmin" label="平台微信收款码">
          <div class="config-qr-line">
            <el-input v-model="form.platform_wechat_qr_code" type="password" show-password autocomplete="off" placeholder="用于商家订阅付费页展示，支持图片链接或支付链接" />
            <el-upload :show-file-list="false" :http-request="(options) => uploadPlatformQr(options, 'wechat')" accept="image/*">
              <el-button :loading="uploadingQr === 'wechat'" :disabled="!configsLoaded">上传收款码</el-button>
            </el-upload>
          </div>
          <el-text v-if="pendingPlatformQrUploads.wechat" type="warning" size="small">新二维码已安全暂存，点击“保存配置”后生效（30 分钟内有效）。</el-text>
        </el-form-item>
        <el-form-item v-if="isSuperAdmin" label="订阅收款状态">
          <div class="platform-qr-status" :class="{ ready: platformQrReady }">
            <el-tag :type="platformQrReady ? 'success' : 'warning'">{{ platformQrReady ? '已配置可收款' : '建议至少配置一个收款码' }}</el-tag>
            <span>商家订阅付费页会展示已配置的支付宝 / 微信收款码；平台确认到账后开通或续期订阅。</span>
          </div>
        </el-form-item>
        <el-form-item v-if="isSuperAdmin" label="订阅收款说明">
          <el-input
            v-model="form.platform_subscription_note"
            type="textarea"
            :rows="3"
            placeholder="例如：付款后请点击我已付款，平台确认到账后开通套餐。"
          />
        </el-form-item>
        <el-form-item label="公告设置">
          <el-input v-model="form.notice" type="textarea" :rows="4" />
        </el-form-item>
      </el-form>
    </DataPanel>

    <DataPanel title="商家维护公告" description="提前告知商家计划更新或维护窗口、可能影响和准备事项。">
      <template #actions>
        <el-button type="primary" :loading="maintenanceNoticeSaving" :disabled="!maintenanceNoticeLoaded" @click="saveMaintenanceNotice">保存公告</el-button>
      </template>
      <el-alert
        class="config-alert"
        type="warning"
        show-icon
        :closable="false"
        title="公告用于提前沟通，不代表系统具备零停机或不中断保证。当前部署发版仍可能出现短时不可用；请结合备份、低峰窗口与回滚准备安排更新。"
      />
      <el-alert
        v-if="maintenanceNoticeLoadError"
        class="config-alert"
        type="error"
        show-icon
        :closable="false"
        :title="maintenanceNoticeLoadError"
      >
        <el-button size="small" :loading="maintenanceNoticeLoading" @click="loadMaintenanceNotice">重新加载</el-button>
      </el-alert>
      <el-alert
        v-else-if="!maintenanceNoticeLoaded"
        class="config-alert"
        type="info"
        show-icon
        :closable="false"
        title="维护公告加载中，加载成功前不能编辑或保存。"
      />
      <el-form :model="maintenanceNoticeForm" label-width="160px" class="config-form" :disabled="!maintenanceNoticeLoaded">
        <el-form-item label="发布状态">
          <el-switch v-model="maintenanceNoticeForm.published" active-text="商家可见" inactive-text="草稿 / 已撤回" />
        </el-form-item>
        <el-form-item label="公告标题">
          <el-input v-model="maintenanceNoticeForm.title" maxlength="100" show-word-limit placeholder="例如：系统计划更新通知" />
        </el-form-item>
        <el-form-item label="维护开始（北京时间）">
          <el-date-picker v-model="maintenanceNoticeForm.window_start" type="datetime" format="YYYY-MM-DD HH:mm" value-format="YYYY-MM-DDTHH:mm" placeholder="选择开始时间" />
        </el-form-item>
        <el-form-item label="维护结束（北京时间）">
          <el-date-picker v-model="maintenanceNoticeForm.window_end" type="datetime" format="YYYY-MM-DD HH:mm" value-format="YYYY-MM-DDTHH:mm" placeholder="选择结束时间" />
        </el-form-item>
        <el-form-item label="预期影响">
          <el-input v-model="maintenanceNoticeForm.expected_impact" type="textarea" :rows="3" maxlength="1000" show-word-limit placeholder="说明可能受影响的功能、是否可能暂时无法登录/下单/处理订单；尚未确认的不要写成确定事实。" />
        </el-form-item>
        <el-form-item label="商家准备事项">
          <el-input v-model="maintenanceNoticeForm.preparation" type="textarea" :rows="3" maxlength="1000" show-word-limit placeholder="例如：维护前完成紧急订单处理，维护期间暂用门店备用流程；仅填写实际需要的准备。" />
        </el-form-item>
      </el-form>
    </DataPanel>
  </div>
</template>

<script setup>
import { onMounted } from 'vue'
import { useSystemConfig } from './useSystemConfig.js'
import DataPanel from '../../../components/design/DataPanel.vue'
import PageHeader from '../../../components/design/PageHeader.vue'

const {
  form, save, uploadingQr, pendingPlatformQrUploads, uploadPlatformQr,
  platformQrReady, maintenanceNoticeForm, maintenanceNoticeSaving,
  saveMaintenanceNotice, loadConfigs, loadMaintenanceNotice,
  isSuperAdmin, configsSaving, configsLoading, configsLoaded, configsLoadError,
  maintenanceNoticeLoading, maintenanceNoticeLoaded, maintenanceNoticeLoadError
} = useSystemConfig()

onMounted(() => {
  loadConfigs()
  loadMaintenanceNotice()
})
</script>

<style scoped src="./system-config.css"></style>
