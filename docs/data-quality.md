# 数据质量检查（只读）

超管接口：`GET /api/v1/admin/data-quality`（旧前缀 `/api/admin/data-quality` 同步），权限 `system_admin`。

只读报告，异常只报告不自动改数据；每项返回异常计数与最多 20 个样本 id，不返回顾客手机号等个人信息。历史数据可能因早期未接线被报告，需人工判断后再决定是否修复。

检查范围（21 项）：

- 订单金额与明细：明细合计 vs 订单 amount、明细行 quantity×unit_price、应付 total_amount vs amount−discount_amount。
- 退款与原订单：孤儿退款、商家不一致、成功退款合计超订单金额、refunded_amount 与成功退款合计不一致。
- 订单状态与支付记录：孤儿支付、支付成功但订单未标记已付、已付订单无成功支付记录、成功支付合计与订单金额不一致。人工确认不等于渠道到账，此项只核对系统内一致性。
- 优惠券与使用订单：已核销无订单/时间、券与订单双向关联、锁定券占用关联、订单券不存在或商家不一致。
- 顾客去重：同商家同手机号档案重复、档案聚合与有效订单（paid_at 非空且金额大于 0）不一致、手机号格式异常。
- 渠道来源完整性：订单 channel 合法集（store_qr/table/share）、分享渠道带 share_code、券 channel_source 合法集（table_code/poster/targeted/manual）。

AI 结论卡字段一致性由自动化测试固定：复购结论卡 title/summary/actions(≤3)/source，异常项 title/evidence/next_action/source/analysis_source，活动方案 goal/checklist/source/analysis_source/explanation；证据等级标注不得为空。

演示种子口径：已付演示订单（山风 15 单 + 河岸 3 单）由种子同步写入成功支付记录（交易号为订单的 DEMO 交易号，payload 标注 `demo_seed`），重跑种子按交易号幂等补齐、重锚同步移动支付记录时间。因此试用机上“已付订单无成功支付记录”不应再被演示数据占满；商家人工确认收款本身也会写成功支付记录（`merchant_qr`），该项再出现计数即为需人工判断的真实不一致或历史数据。
