<template>
  <div class="share-page">
    <PageHeader description="裂变活动开关、海报文案与奖励券规则；保存后顾客端立即按新海报展示。AI 海报草稿填入后只在这里提示。" />
    <ShareSubNav active="settings" />

    <section v-if="aiPrefillNote" class="ai-prefill-note">
      <div>
        <h2>AI 海报草稿已填入</h2>
        <p>{{ aiPrefillNote }}</p>
      </div>
      <el-button plain @click="aiPrefillNote = ''">收起</el-button>
    </section>
    <section class="content-grid">
      <el-card class="panel-card" shadow="never">
        <template #header>
          <div class="panel-title">
            <div>
              <h2>裂变活动设置</h2>
            </div>
            <el-switch v-model="form.enabled" active-text="开启" inactive-text="关闭" />
          </div>
        </template>

        <el-form label-position="top" class="share-form">
          <el-form-item label="海报标题">
            <el-input v-model="form.poster_title" maxlength="120" show-word-limit placeholder="例如：好友扫码领券" />
          </el-form-item>
          <el-form-item label="海报文案">
            <el-input
              v-model="form.poster_copy"
              type="textarea"
              :rows="3"
              maxlength="500"
              show-word-limit
              placeholder="告诉顾客为什么要分享给好友"
            />
          </el-form-item>

          <div class="form-row">
            <el-form-item label="好友券金额（元）">
              <el-input-number v-model="form.friend_coupon_amount_yuan" :min="0" :precision="2" :step="1" controls-position="right" />
            </el-form-item>
            <el-form-item label="好友券使用门槛（元）">
              <el-input-number v-model="form.friend_coupon_threshold_yuan" :min="0" :precision="2" :step="5" controls-position="right" />
            </el-form-item>
          </div>

          <div class="form-row">
            <el-form-item label="分享人奖励券（元）">
              <el-input-number v-model="form.referrer_coupon_amount_yuan" :min="0" :precision="2" :step="1" controls-position="right" />
            </el-form-item>
            <el-form-item label="奖励券使用门槛（元）">
              <el-input-number v-model="form.referrer_coupon_threshold_yuan" :min="0" :precision="2" :step="5" controls-position="right" />
            </el-form-item>
          </div>

          <el-form-item label="券有效期（天）">
            <el-input-number v-model="form.valid_days" :min="1" :max="365" :step="1" controls-position="right" />
          </el-form-item>

          <div class="publish-checks">
            <div class="check-head">
              <span>保存前检查</span>
              <strong>{{ sharePublishChecks.blockers.length ? '建议修正后开启' : '基础检查通过' }}</strong>
            </div>
            <div class="check-list">
              <div
                v-for="item in sharePublishChecks.items"
                :key="item.text"
                class="check-item"
                :class="item.ok ? 'ok' : 'risk'"
              >
                <span>{{ item.ok ? '通过' : '注意' }}</span>
                <p>{{ item.text }}</p>
              </div>
            </div>
          </div>

          <div class="form-actions">
            <el-button type="primary" :loading="saving" @click="save">保存活动设置</el-button>
            <el-button @click="router.push('/merchant/coupons')">券包/核销管理</el-button>
          </div>
        </el-form>
      </el-card>

      <el-card class="panel-card preview-card" shadow="never">
        <template #header>
          <div>
            <h2>顾客端海报预览</h2>
          </div>
        </template>
        <div class="poster-preview" :class="{ disabled: !form.enabled }">
          <div class="poster-badge">{{ form.enabled ? '好友专享' : '活动未开启' }}</div>
          <h3>{{ form.poster_title || '好友扫码领券' }}</h3>
          <p>{{ form.poster_copy || defaultCopy }}</p>
          <div class="coupon-ticket">
            <span>好友券</span>
            <strong>{{ yuan(yuanToFen(form.friend_coupon_amount_yuan)) }}</strong>
            <small>满 {{ yuan(yuanToFen(form.friend_coupon_threshold_yuan)) }} 可用</small>
          </div>
          <div class="reward-line">
            分享人奖励：{{ yuan(yuanToFen(form.referrer_coupon_amount_yuan)) }} 复购券
          </div>
          <div class="qr-box">门店码</div>
        </div>
      </el-card>
    </section>
  </div>
</template>

<script setup>
import { useMerchantShare } from './useMerchantShare.js'
import ShareSubNav from './ShareSubNav.vue'
import PageHeader from '../../../components/design/PageHeader.vue'

const {
  aiPrefillNote, form, save, saving, sharePublishChecks, router, yuan, yuanToFen, defaultCopy
} = useMerchantShare()
</script>

<style scoped src="./share.css"></style>
<style scoped>
/* UI V1 收尾覆盖：面板 12px 无阴影、窄屏表单控件占满（share.css 不在本批编辑范围） */
.share-page :deep(.panel-card),.share-page .poster-preview,.share-page .coupon-ticket,.share-page .qr-box{border-radius:12px;box-shadow:none}
.share-page :deep(.el-input-number){width:100%}
.share-page .ai-prefill-note{flex-wrap:wrap}
</style>
