# P0-A 只读核查清单

脚本：`scripts/p0a-evidence-audit.sql`（仅 SELECT）。订单、支付记录、退款分别聚合，禁止多表 JOIN 后 SUM，避免一单多支付/多退款重复累计。

- L2：有效交易且 `payment_channel='merchant_qr'`。
- L3：仅渠道验签/查单成功证据；仅有渠道字段不算。当前无真实渠道验证数据时为未接入，不展示 0 冒充实测。
- L0：L1 中其余（含空渠道、platform_qr、mock、admin_manual_verified、未知值），清单见脚本第二查询，不回填。
- R1-M：成功退款且 raw_payload mode=manual_record。
- R2：渠道成功回执确认；仅 status=success 不够。
- R1-U：R1 其余，清单见脚本第五查询，不改历史。
- P2 历史 AI 建议：本轮仅记录，迁移前须盘点已展示/已采纳/内部/待审核，禁止批量改可见范围。

试用机数据库本轮因 SSH 代理连接重置未能直连执行，清单数量待部署/网络恢复后在试用机只读运行补录；不得以本地演示数据冒充试用机清单。
