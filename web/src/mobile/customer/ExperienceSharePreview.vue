<template>
  <main class="preview">
    <aside>
      <h1>种草卡 · 交互预览</h1>
      <p>仅开发环境演示，数据保留在本页。不会发布内容或发放优惠。</p>
      <label>入口来源
        <select v-model="source" @change="restart">
          <option value="shangqing">商擎订单</option>
          <option value="external">外部收银订单</option>
          <option value="self_selected">独立桌牌</option>
        </select>
      </label>
      <fieldset>
        <legend>展示平台</legend>
        <label v-for="platform in availablePlatforms" :key="platform.key">
          <input v-model="enabled" type="checkbox" :value="platform.key" /> {{ platform.label }}
        </label>
      </fieldset>
      <button @click="restart">重新开始</button>
      <h2>本次操作记录</h2>
      <p v-if="!events.length">暂无记录</p>
      <ul><li v-for="(event, index) in events" :key="index">{{ event }}</li></ul>
    </aside>
    <CustomerExperienceShare
      :key="revision"
      store-name="青禾小馆"
      :source="source"
      :items="demoItems"
      :platforms="availablePlatforms.filter(p => enabled.includes(p.key))"
      @event="recordEvent"
      @open-platform="previewPlatform"
      @close="restart"
    />
  </main>
</template>

<script setup>
import { computed, ref } from 'vue'
import CustomerExperienceShare from '@/components/CustomerExperienceShare.vue'
const source = ref('shangqing')
const revision = ref(0)
const availablePlatforms = [
  { key: 'douyin', label: '抖音' },
  { key: 'meituan', label: '美团' },
  { key: 'red', label: '小红书' },
]
const enabled = ref(['douyin', 'meituan'])
const events = ref([])
const demoItems = computed(() => [
  { name: '番茄牛腩面', quantity: 1 },
  { name: '酸梅汤', quantity: 2 },
  ...(source.value === 'self_selected' ? [{ name: '凉拌小菜', quantity: 1 }] : []),
])
function restart() { revision.value++; events.value = [] }
function recordEvent(event) { events.value.push(event.type + (event.platformKey ? ' · ' + event.platformKey : '')) }
function previewPlatform(platform) { events.value.push(platform.label + ' 模拟跳转，未验证发布') }
</script>

<style scoped>
.preview{display:grid;grid-template-columns:minmax(230px,330px) minmax(0,520px);gap: 16px;justify-content:center;background:#e7eef9;min-height:100vh;padding: 16px;box-sizing:border-box;color:#172b4d}
aside{align-self:start;background:white;border-radius: 16px;padding: 16px;display:grid;gap: 12px}
h1,h2,p,ul{margin: 0}p,li,label{font-size: 14px;line-height:1.6}fieldset{display:grid;gap: 8px;border:1px solid #d6e0ef;border-radius: 10px}select,button{font:inherit;padding: 8px;border:1px solid #cbd5e1;border-radius: 8px;background:white}select{display:block;width:100%}
@media(max-width:700px){.preview{grid-template-columns:1fr;padding: 8px}}
</style>
