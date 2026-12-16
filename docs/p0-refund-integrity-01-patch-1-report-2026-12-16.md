# P0-REFUND-INTEGRITY-01-PATCH-1 报告（2026-12-16）

基线 `4858df6acf42c1cae03273754c8ec0b7dec7ed3e`，工作区实施前干净，远端一致。无数据库迁移，未合并 main，未部署。

## 缺口与补修

原门禁只要求成功退款累计与 `RefundedAmount` 均不小于订单总金额且彼此相等，两者同时超额（如各 1100、总金额 1000）仍放行；订单级 `RefundStatus` 仅在未付款分支粗查。补修在 `internal/service/order_service.go` 的 `assertOrderCloseMoneyGateTx()` 内：金额为整数分，负数拒绝；`RefundedAmount > TotalAmount` 拒绝；成功退款累计用上限校验累加（`r.Amount > TotalAmount-successSum` 即拒绝，不变量 `successSum<=TotalAmount` 同时防 int64 溢出）；任一退款记录负金额拒绝；成功累计必须等于 `RefundedAmount`；不四舍五入、不钳制。

## RefundStatus 枚举证据与一致性规则

真实枚举：`none/partial/full/processing`，`""` 为历史默认（`internal/model/order.go:48` default none；写入路径 `order_manual_refund.go`、`order_refund.go`、`order_refund_review.go`、`refund_reconciliation.go` 的 recompute 均为预占>0→processing、已退>=总额→full、已退>0→partial、否则 none）。退款记录状态另有 `success/failed/review_rejected/processing/unknown/pending_review`，预占与未知沿用原门禁拒绝。

| 订单 RefundStatus | 要求 | 否则 |
|---|---|---|
| `""`/`none` | 成功累计 = 0 | 拒绝 |
| `partial` | 0 < 成功累计 < 总金额 | 拒绝 |
| `full` | 成功累计 = 总金额 | 拒绝 |
| `processing`/未知 | 一律拒绝（预占记录亦拒绝） | 拒绝 |

其后原规则不变：未付款且无退款事实可关；已付款成功累计 < 总金额拒绝；全额一致可关且历史不改写；零总额已付款 0==0 可关。事务、行锁、商家归属、店员白名单、审计同事务未动。

拒单原因审计核查：原因完整进入订单操作日志；独立 AuditLog Detail 经 `sanitizeAuditDetail` 白名单故意丢弃自由文本（reason/remark 等，防 PII 入审计），仅记 actor/商家/订单/状态迁移/金额/result。把原因塞入审计详情会破坏该设计，故本批不扩大，仅在此说明。

## 测试矩阵（新增 12 例 + 并发全额关单）

成功累计超额、RefundedAmount 超额、两者同超且相等、none 有成功记录、full 金额不足、partial 金额已满、累计与 RefundedAmount 不一致、未知订单退款状态、processing 无预占记录、负 RefundedAmount、负成功记录、双 MaxInt64 成功记录溢出——全部拒绝关单、状态不变、无成功审计。既有：未付款拒单+原因日志、重复关单、已付款未退/部分退/processing/unknown/pending_review/payment_confirming 拒绝、查询失败 fail-closed、跨商家拒绝、并发关单仅一成功（新增已付款全额退款并发关单仅一成功；SQLite 锁 flaky 为基线既有，测试加锁重试稳定化）。

结果：定向 `go test ./internal/service/ -run TestCloseMerchantOrder` 连跑 5 次全过；`go vet ./...`、`go build ./...`、`go test ./...` 全包通过；Node utils 599/600，唯一既有 `mobileMerchantCoupons` 失败；前端 `npm run build` 成功。

## 修改文件

`internal/service/order_service.go`、`internal/service/order_close_money_gate_test.go`、本报告。CI 结果见交付汇报（推送后回读）。未解决：payment_confirming 驳回出口另批；真机/真实账号未验证。
