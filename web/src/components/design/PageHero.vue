<template>
  <section class="ds-page-hero" :class="{ compact }">
    <div>
      <div v-if="eyebrow" class="ds-eyebrow">{{ eyebrow }}</div>
      <h1>{{ title }}</h1>
      <p v-if="description">{{ description }}</p>
    </div>
    <div v-if="$slots.actions" class="ds-hero-actions">
      <slot name="actions" />
    </div>
  </section>
</template>

<script setup>
defineProps({
  eyebrow: { type: String, default: '' },
  title: { type: String, required: true },
  description: { type: String, default: '' },
  compact: { type: Boolean, default: false }
})
</script>

<style scoped>
/* UI V1：未引用组件先收敛，复用时不再带回渐变大圆角阴影。 */
.ds-page-hero {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 20px;
  padding: 20px;
  border: 1px solid #dce8f5;
  border-radius: 12px;
  color: #0f172a;
  background: #fff;
  box-shadow: none;
}

.ds-page-hero.compact {
  padding: 16px 20px;
}

.ds-eyebrow {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

h1 {
  margin: 6px 0;
  font-size: 24px;
  font-weight: 600;
  line-height: 1.25;
}

p {
  max-width: 760px;
  margin: 0;
  color: #64748b;
  line-height: 1.65;
  font-size: 14px;
}

.ds-hero-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

@media (max-width: 760px) {
  .ds-page-hero {
    display: block;
  }

  .ds-hero-actions {
    margin-top: 16px;
  }
}
</style>
