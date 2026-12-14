# P1-7 平台 Dashboard 数据库查询错误处理报告（2026-12-14）

## 基线与范围

- 基线远端 `dev/mainline`：`d74afea3f09b6cea7c2bc0f3f661422b6f7a8ab5`（含 P1-8），工作区干净。
- `main`：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并、未部署。
- 仅改 Dashboard 查询错误处理、控制器错误响应、相关测试夹具与新增测试；未改 P1-8 权限判断/前端面板、数据库结构、金额公式与统计口径。

## 实施内容

`internal/service/dashboard_service.go` 的 `SummaryWithRange()` 全部 30 条查询逐条检查 `.Error`，首个失败立即返回 `nil` 与 `fmt.Errorf("dashboard <module>: %w", err)`，不继续后续查询、不返回部分成功、不把失败转零值/空数组：

- 基础统计 16 条：`user_count`、`merchant_count`、`order_count`、`payment_count`、`total_revenue`、`platform_subscription_revenue`、`customer_trade_revenue`、`total_refund_amount`、`range_refund_amount`、`pending_settlement_count`、`pending_settlement_amount`、`range_refund_count`、`range_user_count`、`range_order_count`、`range_revenue`、`today_user_count`。
- 趋势/结构/经营 9 条：`user_trend`、`revenue_trend`、`member_stats`、`package_revenue`、`merchant_ops`、`revenue_mix`、`merchant_revenue_trend`、`store_order_trend`、`risk_merchants`。
- 巡检 4 条：`product_patrol`、`order_patrol`、`settlement_patrol`、`refund_patrol`。
- 审计 1 条：`recent_audit_logs`，仅 `includeAudit=true` 时执行；`false` 时保持 P1-8 完全跳过查询、响应省略该键。

`internal/controller/admin_controller.go` 的 `Dashboard` 收到 Service 错误时以 `log.Printf("ERROR admin dashboard summary failed: %v", err)` 把模块名与驱动错误留在服务端日志，客户端返回 HTTP 500 通用文案“平台总览数据暂时无法加载，请稍后重试”，不再透传 `err.Error()` 原文（SQL/表名/驱动错误不外泄），也不再以 200 伪装零值成功。前端既有整页错误态与重试（1-2G-A）可直接承接。

## 测试

新增 `internal/service/dashboard_query_error_test.go`（全表迁移的合成 SQLite，逐表 DropTable 故障注入）：

- 健康空库仍成功，真实零值与完整键结构不变。
- 基础 Count 失败（drop `users`）：返回 `dashboard user_count` 包装错误、summary 为 nil、SQL 捕获证明只执行 1 条语句，后续查询未运行。
- 金额 Sum 失败（drop `refund_records`）：返回 `dashboard total_refund_amount`，且未执行结算/商品等后续查询。
- 巡检失败（drop `store_products`）：返回 `dashboard product_patrol`。
- 审计失败（drop `audit_logs`）：`includeAudit=true` 返回 `dashboard recent_audit_logs`；`false` 时不查询审计表、正常返回且省略该键（P1-8 不回归）。

控制器新增 `TestAdminDashboardQueryFailureReturnsGeneric500`：无表数据库真实触发查询失败，断言 HTTP 500、通用文案，且响应不含 `no such table`/`users`/`SELECT`/模块名等内部细节。

既有夹具补齐（此前靠吞错才通过）：`dashboard_audit_permission_test.go`、`admin_dashboard_audit_permission_test.go` 改为迁移全部 Dashboard 表；`trade_amount_test.go` 补 `StoreProduct`；`admin_subscription_manual_review_read_test.go` 补 `User/Store/StoreProduct/RefundRecord/MerchantSettlement/MembershipPackage`。

结果：`go vet ./...` 通过；`go test ./...` 全过；Node 全量 578/579，唯一失败为既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致、无新增失败；前端 `npm run build` 成功。

## 遗留

- 任一巡检/趋势表故障会使整页总览返回 500（前端整页错误态+重试承接）；部分成功契约（`partial + module_errors`）未做，留待有真实可用性需求时另行立项。
- `today_user_count` 日界仍用 `time.Now().Truncate`（路线图 P2-12），本批未动。

下一步动作：暂停等待 ChatGPT 独立审查与验收，未授权不启动 A1/A2/B1/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
