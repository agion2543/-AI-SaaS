# P2 历史 AI 建议盘点（2026-12-09，只读）

试用机 `ai_suggestion_executions` 只读核查（脚本 `scripts/p2-suggestion-inventory.sql`，仅 SELECT）：

- 共 2 条，均为演示商家（merchant_id=1）、source=system，2026-12-04 生成。
- 状态分布：pending 1 条（滞销商品建议）、executed 1 条（沉睡顾客唤醒演示，带 effect_note）。
- 2 条 content_snapshot 均含“依据”证据文本；无 adopted/ignored 存量。
- 旧结构无可见范围、内部备注、证据周期字段；旧商家接口对该商家返回全部行，即这 2 条历史上已对商家展示，无可识别的平台内部记录，也无待审核记录。

迁移原则（禁止批量改可见性）：

- 存量行默认 `visibility=merchant_visible`，保持原展示，不消失、不改状态。
- 新建的平台/人工诊断默认 `internal_pending_review`，经超管人工审核发布后才对商家可见；内部备注永不下发商家接口。
- 商家自己触发的系统规则建议（商品体检/沉睡/复盘）生成即商家可见，带证据与时间范围；数据不足时明示，不编造。
- 状态扩展为 pending/adopted/in_progress/completed/rejected，legacy executed/ignored 保留可读并映射展示，不回填改写。
