# P0-REFUND-INTEGRITY-01-PATCH-2 payment_confirming 错误提示准确性修正报告

基线 `243ce824d6d08186c9ddaee11638347c576b7ff8`（PATCH-1）。本批仅修正提示与注释，不增加自动关闭逻辑、不增加付款驳回接口、不改支付/退款/数据库/权限逻辑。未合并 main、未部署。

## 问题

`assertOrderCloseMoneyGateTx()` 对 `payment_confirming` 的错误提示含「或等待订单超时」，`CloseMerchantOrder()` 注释称顾客侧 expiry 会处理该状态。但现有自动超时关闭逻辑不覆盖 `payment_confirming`，提示制造了系统能自动处理的错误预期。

## 修改（3 文件含本报告）

- `internal/service/order_service.go`：错误提示改为「顾客已标记付款，商家尚未确认到账，当前不能直接关闭订单；请先核实实际到账情况」；`CloseMerchantOrder()` 资金门禁注释同步修正，明确无自动 expiry 关闭该状态、不得暗示等待超时。关单拒绝行为本身不变。
- `internal/service/order_close_money_gate_test.go`：新增 `TestClosePaymentConfirmingMessageAccuracy`，断言提示包含已标记付款/尚未确认到账/不能直接关闭/核实实际到账，且不含「超时」「自动」，订单状态不变。

## 测试

- 定向关单测试（MoneyGate、MessageAccuracy、RefundQueryFailure）通过。
- `go vet ./...`、`go build ./...`、`go test ./...` 全包通过。
- diff 仅上述代码、测试与本报告。

## 状态

待 ChatGPT 独立验收；main 未合并；服务器未部署。payment_confirming 商家驳回付款标记出口仍另立批次，未混入本批。
