<template>
  <div class="share-page">
    <ShareSubNav active="review" />
    <section class="share-subhead">
      <h1>裂变效果 · 复盘</h1>
      <p>AI 活动效果复盘与一键可用营销动作；数字口径以看数页为准，不在这里另算一份。</p>
    </section>

    <section class="review-grid">
      <el-card class="panel-card review-card" shadow="never">
        <template #header>
          <div class="panel-title">
            <div>
              <p class="eyebrow">AI REVIEW</p>
              <h2>AI 活动效果复盘</h2>
            </div>
            <div class="ai-copy-actions">
              <small>AI 服务尚未接入</small>
              <el-button type="primary" disabled>
                AI 复盘未开放
              </el-button>
            </div>
          </div>
        </template>

        <div v-if="shareReview" class="review-body">
          <div class="review-decision">
            <el-tag :type="reviewTagType(shareReview.level)" size="large">{{ shareReview.decision }}</el-tag>
            <strong>关联收款订单/扫码请求 {{ percentText(shareReview.scan_conversion_rate) }}</strong>
            <strong>券核销率 {{ percentText(shareReview.coupon_use_rate) }}</strong>
            <strong>关联收款订单均额 {{ yuan(shareReview.avg_conversion_amount || 0) }}</strong>
          </div>
          <small class="review-caveat">扫码请求不去重；该比例不是独立顾客转化率。关联订单金额不扣后续退款，不能代表增量收入或利润。</small>

          <div class="review-panels">
            <article>
              <span>关联收款订单数最多的活动</span>
              <h3>{{ shareReview.best_campaign?.title || '暂无活动数据' }}</h3>
              <p>{{ shareReview.best_campaign?.suggestion || '先开启活动并积累扫码请求、奖励券和关联收款记录。' }}</p>
            </article>
            <article>
              <span>优惠券判断</span>
              <h3>核销表现</h3>
              <p>{{ shareReview.coupon_advice }}</p>
            </article>
            <article>
              <span>建议人工复核的活动</span>
              <h3>{{ shareReview.stop_campaign?.title || '暂无待复核活动' }}</h3>
              <p>{{ shareReview.stop_campaign?.suggestion || '对比活动的扫码请求与关联收款记录；计数差异本身不能证明活动低效。' }}</p>
            </article>
          </div>

          <div class="review-actions">
            <article v-for="item in shareReview.actions || []" :key="item.title">
              <strong>{{ item.title }}</strong>
              <span>{{ item.detail }}</span>
            </article>
          </div>

          <div class="review-execute">
            <el-button type="success" :loading="executingAction === 'amplify'" @click="executeReviewAction('amplify')">
              一键加大优惠
            </el-button>
            <el-button type="primary" :loading="executingAction === 'optimize'" @click="executeReviewAction('optimize')">
              一键优化海报
            </el-button>
            <el-button type="danger" plain :loading="executingAction === 'disable'" @click="executeReviewAction('disable')">
              停用低效海报
            </el-button>
          </div>
        </div>
        <el-empty v-else description="AI 服务接入前，自动复盘与建议不可用；可继续查看和管理已有活动数据。" />
      </el-card>
    </section>
    <section class="action-grid">
      <el-card class="panel-card" shadow="never">
        <template #header>
          <div class="panel-title">
            <div>
              <p class="eyebrow">ACTION PLAYBOOK</p>
              <h2>一键可用营销动作</h2>
            </div>
            <div class="ai-copy-actions">
              <small>AI 服务尚未接入</small>
              <el-button type="primary" disabled>
                AI 文案生成未开放
              </el-button>
            </div>
          </div>
        </template>
        <div class="action-list">
          <article v-for="action in displayActionCards" :key="action.title" class="action-card">
            <span>{{ action.type }}</span>
            <h3>{{ action.title }}</h3>
            <p>{{ action.text }}</p>
            <div class="action-buttons">
              <el-button type="primary" plain @click="copyText(action.copy)">复制内容</el-button>
              <el-button type="success" plain :loading="saving" @click="applyToPoster(action)">应用到海报</el-button>
              <el-button type="warning" plain :loading="creatingPromotion" @click="createPromotionFromAction(action)">转为优惠活动</el-button>
            </div>
          </article>
        </div>
        <div v-if="aiVariants.length" class="material-pack">
          <div>
            <p class="eyebrow">MATERIAL PACK</p>
            <strong>朋友圈素材包</strong>
            <span>把三版文案合并成一份，方便发给店员、代运营或直接保存到社群素材库。</span>
          </div>
          <el-button type="primary" @click="copyMaterialPack">复制整包素材</el-button>
        </div>
      </el-card>
    </section>
  </div>
</template>

<script setup>
import { useMerchantShare } from './useMerchantShare.js'
import ShareSubNav from './ShareSubNav.vue'

const {
  shareReview, reviewTagType, percentText, yuan, executingAction,
  executeReviewAction, displayActionCards, copyText, applyToPoster, saving,
  createPromotionFromAction, creatingPromotion, aiVariants, copyMaterialPack
} = useMerchantShare()
</script>

<style scoped src="./share.css"></style>
