<template>
  <details class="diagnosis-disclaimer">
    <summary>
      <span class="disclaimer-text">基于本店系统数据的经营参考，不承诺流量、销量或税务结果；本平台交易不等于门店全部营收。</span>
      <span class="disclaimer-toggle">详情</span>
    </summary>
    <ul class="disclaimer-detail">
      <li>诊断、建议与生成内容只依据本店在本系统的订单、商品、顾客与活动等记录，未接入或未登记的数据不在内。</li>
      <li>本平台交易额仅为本系统记录的交易，不等于门店全部营收，也不替代财务与税务核算。</li>
      <li>流量、销量等结果受门店经营与外部因素影响，平台不作承诺；执行前请结合门店实际核对。</li>
    </ul>
  </details>
</template>

<style scoped>
.diagnosis-disclaimer {
  box-sizing: border-box;
  max-width: 100%;
  border: 1px solid var(--border, #dce8f5);
  border-radius: 12px;
  background: #f8fafc;
  color: #475569;
}

.diagnosis-disclaimer summary {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  cursor: pointer;
  list-style: none;
}

.diagnosis-disclaimer summary::-webkit-details-marker {
  display: none;
}

.disclaimer-text {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  line-height: 1.5;
  overflow-wrap: break-word;
}

.disclaimer-toggle {
  flex: 0 0 auto;
  color: var(--brand, #2563eb);
  font-size: 13px;
  white-space: nowrap;
}

.disclaimer-toggle::after {
  content: '';
  display: inline-block;
  width: 6px;
  height: 6px;
  margin-left: 6px;
  border-right: 1.5px solid currentColor;
  border-bottom: 1.5px solid currentColor;
  transform: translateY(-2px) rotate(45deg);
  transition: transform 150ms var(--motion-ease, ease-out);
}

.diagnosis-disclaimer[open] .disclaimer-toggle::after {
  transform: translateY(1px) rotate(225deg);
}

.disclaimer-detail {
  display: grid;
  gap: 6px;
  margin: 0;
  padding: 0 12px 12px 28px;
  font-size: 12px;
  line-height: 1.6;
  overflow-wrap: break-word;
}

@media (prefers-reduced-motion: reduce) {
  .disclaimer-toggle::after {
    transition: none;
  }
}
</style>
