# P0-REFUND-INTEGRITY-01 最小修复报告（2026-12-15）

基线 `5a9a48d0473802f37e7732b71822b0a2d313e805`。未合并 main、未部署、无数据库迁移。

## 修复

- H5 订单列表/详情删除「拒绝退款」选项与关单映射，改为明确「拒绝退款暂不可用」提示，不改订单/支付/退款状态、不伪造成功；同意退款与线下登记路径不变。
- 后端关单 Service 层资金门禁（行锁事务内，所有关单入口共用，无绕过路径）：`payment_confirming` 拒绝；已付款未全额退款拒绝；部分退款拒绝；退款 processing/unknown/pending_review 或未知退款状态拒绝；退款记录查询失败拒绝（fail closed）；支付/退款金额不一致拒绝；未付款无退款事实、或已付款且成功退款记录累计与 `RefundedAmount` 一致地全额退款（分）才可关闭，支付与退款历史不改写。
- 拒单与普通关单分离：`PUT /merchant/orders/:id/close` 可选 body `{action:"reject", reason}`，原因必填 ≤255 字，写入订单操作日志 `merchant_rejected`（含原因与时间）；审计行同事务记录操作人、商家、订单、状态转换、金额、`result=rejected/closed`（审计 detail 白名单按设计不存自由文本，原因在订单日志）。失败不写成功审计。H5 首页/列表/详情三处拒单均发送原因。`action=reject_refund` 等未知动作后端拒绝。
- 店员关单仍由既有白名单 403（既有 router 测试覆盖），跨商家由 merchant_id 归属校验拒绝。

## 测试

- 新增 `order_close_money_gate_test.go`：未付款拒单+审计、重复关单、已付款/部分退款/处理中/unknown/待复核/payment_confirming/金额不一致/未付款有退款事实全部拒绝且状态不变无成功审计、全额退款（两笔累计）可关且历史保留、跨商家、无原因拒单、reject_refund 动作拒绝、并发关单仅一次成功、退款表查询失败 fail closed。
- 既有测试适配新规则：顾客档案已付款关单改为先全额退款；桌台轮次改为确认收款→线下全额退款登记→关单，并断言 payment_confirming 直关被拒。
- 前端新增 `refundRejectIntegrity.test.js` 2 项（接线断言，非组件挂载）。
- 本地：`go vet ./...`、`go build ./...`、`go test ./...` 全包通过（一次全量运行出现 service FAIL、复跑全绿，未定位到失败用例，疑似 flaky）；Node 全量 613/614，唯一失败为既有 `mobileMerchantCoupons`；Vite 构建成功。

## 遗留

- 真正的商家拒绝顾客退款业务仍不存在，入口已下线；如需该能力须另批设计退款申请模型。
- 历史已付款被关订单不自动改写，需只读盘点后逐笔核对。
- 未真机/真实账号验证；CI 结果见提交后回读。
