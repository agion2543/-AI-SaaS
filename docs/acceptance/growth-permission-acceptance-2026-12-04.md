# 增长版与权限验收矩阵（2026-12-04，验收数据）

版本 `278f86f`，腾讯云试用机 HTTP + development 内部验收，不接真实收款/短信。截图为本地构建连接试用机验收数据接口渲染。

## 增长版商家（试用机真实 API，全部 200）

| 模块 | 结果 |
|---|---|
| 顾客名单 / 沉睡分层 / 唤醒草稿 | customers、dormant-customers、customer-ops-loop 200；沉睡口径统一 31 天起 |
| 优惠券与活动效果 | coupons、promotions/effects 200；移动券包按 `{stats,list,total}` 与 unused/used/expired/voided 重写，删除假创建/编辑 |
| 经营看板 / 每日总结 / 商品体检 | daily、product-health 200；活动复盘只统计可归因订单，口径文案同步 |
| 团购 | group-buy-links?store_id 200；到期/暂停/免费商家公开入口停止展示与跳转 |
| 深度财务 | finance/summary 200；退款只算 success，活动效果只算已支付且不重复计奖励券，时区 Asia/Shanghai，移动字段对齐 |
| 多门店 | stores 200 |
| AI 入口 | ai/quota 200；内容脚本走预算/紧急开关/配额，刷新不重复写用量 |
| 到期只读 / 暂停 / 恢复 | 暂停不可被卡密/续费付款绕过（回归测试）；到期券包只读且不触发全平台过期写库 |

## 超管与权限（临时账号接口级验证，测后禁用）

| 权限 | 能看 | 403 |
|---|---|---|
| super_admin | dashboard/merchants/orders/platform-cost/audit/customers/双导出/access/cards/configs 全 200 | — |
| read_only | dashboard、merchants、customers | orders、成本、审计、导出、access、cards、configs |
| operations | merchants、customers | dashboard、orders、成本、审计、导出、access、cards、configs；改用户手机号/状态已收回为仅超管 |
| finance | orders、cards（列表掩码） | dashboard、merchants、成本、审计、导出（需叠加 customer_order_export）、access、configs |
| platform_finance | 不可分配给普通角色（创建返回 400），成本中心仍仅超管 | — |
| system_admin | audit、configs（收款/加密键过滤） | 其余业务与导出；平台收款码上传仅超管 |
| customer_contact_view | 单独持有无业务入口（附加权限） | 全部代表路由 |
| customer_order_export | 单独持有无业务入口（附加权限） | 全部代表路由 |

审计：audit-logs 200，验收时 total=39；敏感读取/导出/结算导出写审计，审计自审禁止。

## 备份监控与日志

- age 加密数据库 + uploads 备份已生成（600 权限，SHA-256 sidecar），恢复演练通过：55 表、4 商家、25 订单，隔离库已删除。
- 三个 timer 已 enabled：每日备份、5 分钟健康检查、每周恢复演练；健康检查通过。未配 webhook 时仅本机日志告警。
- 部署后 journal 手机号匹配 0；仅 2 条参数化 SQL（`?` 占位，无绑定值）；Nginx 访问日志不记 URI/query。
- 边界：备份与 age identity 同机，不能防整机攻陷/实例释放；接真实商家前须机外离线保管 identity 与备份。

## 测试

Go 全测通过；JS 268/268；Vite build 通过（仅既有 chunk 体积警告）。health/ready/商家移动/顾客门店/超管入口均 200。
