# 动态支付基础设施骨架验收（2026-12-07）

范围：提前铺设，不接真实资金。静态收款码人工确认保留兜底，平台不碰资金归集与二次清算。

## 已建

- schema v25：`merchant_payment_channels`（商家/平台自有商户号渠道配置，密钥 AES-GCM 加密存储、API 只回脱敏与存在标志、授权状态 pending/authorized/revoked）与 `payment_intents`（独立支付单/尝试，幂等键唯一、金额冻结、过期、回调/查单计数）。
- 状态机：created → processing → succeeded/failed/closed/expired，processing → unknown → succeeded/failed/closed；succeeded 不可从 created 直达；终态不可再迁移；同状态重复投递幂等；金额不一致拒绝。
- 顾客订单走商家自有渠道、订阅订单走平台渠道，共用同一支付单模型。
- 接口（legacy 与 v1）：商家/平台渠道配置 GET/PUT、创建支付单、主动查单、退款、对账汇总、动态渠道回调入口。

## 禁用边界（绝不假装到账）

- 无真实商户号、证书、HTTPS 回调域名与渠道适配器时，渠道 ready 恒为 false；创建支付单、回调、查单、退款均返回 503 明确报错，不写成功流水、不改订单已付状态。
- 对账汇总仅本地支付单系统记录，未接入渠道账单，不含手续费与结算到账信息。

## 后续启用条件

主体与营业执照、商家/平台自有商户号、AppID 绑定与授权、证书密钥、备案 HTTPS 回调域名、单渠道适配器（下单/验签解密/查单/退款/账单）与一家真实试点商家验收。
