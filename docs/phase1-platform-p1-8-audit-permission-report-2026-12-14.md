# P1-8 平台审计日志权限隔离实施报告（2026-12-14）

## 基线

- 远端 `dev/mainline` 基线：`23966e4f0d232b300c67399798f378c4aa9b802b`，与预检一致，工作区干净。
- `main`：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并、未部署。未实施 P1-7。

## 问题与修复

Dashboard 接口此前无条件查询并下发最近 8 条完整审计日志（detail/IP/UA 等），仅持 `read_only` 的管理员可绕过 `audit-logs` 的 `system_admin` 门控读取。

- `internal/controller/admin_controller.go`：新增 `adminCanReadAuditLogs`，与审计日志路由门控一致——`super_admin` 按现有 `AdminAuthorization` 旁路规则，普通 `admin` 须经 `adminaccess.HasPermission` 持有 `system_admin`（`adminaccess.PermissionSystem`）；身份与权限只取 Auth 中间件从数据库填充的认证上下文（`role`/`admin_permissions`），不读请求参数、请求头或前端字段。结果以 `includeAudit` 传入 Service。
- `internal/service/dashboard_service.go`：`SummaryWithRange(start, end, includeAudit)`。无权限时完全跳过审计日志数据库查询，响应不含 `recent_audit_logs` 键（不是查后删除、不是空数组伪装）；有权限时保留原最近 8 条查询与返回。`Summary()` 无调用方上下文，默认不含审计（fail-closed）。其他统计查询与错误处理未改（P1-7 未动）。
- `web/src/views/dashboard/DashboardView.vue`：整个“最近操作审计”面板以现有 `canAudit`（导航注册表 `/admin/audit-logs`）`v-if` 隐藏，不再只隐藏“查看全部”按钮；其他模块不变。
- 既有调用方适配：`internal/router/admin_subscription_manual_review_read_test.go`、`internal/service/trade_amount_test.go` 补 `includeAudit=false`。

## 测试证据

- 新增 `internal/service/dashboard_audit_permission_test.go`：GORM SQL 捕获日志证明无权限时对 `audit_logs` 的查询次数为 0、响应无 `recent_audit_logs` 键、其他统计键齐全；有权限时查询 1 次并返回种子记录。
- 新增 `internal/controller/admin_dashboard_audit_permission_test.go`：8 例矩阵——super_admin ✓、admin+system_admin ✓、read_only/operations/finance/无权限 ✗（响应无该键且正文不含审计内容）、伪造 query 参数（role/permissions/include_audit）✗、非 admin 角色 ✗；各例其他统计正常返回。
- 前端 `adminUiV1Dashboard.test.js` 新增：面板整体 `v-if="canAudit"`、注册表下 super/system 可见而 read_only/operations 不可见、相邻巡检面板不受影响。
- `go vet`（service/controller）通过；`go test ./...` 全过。
- Node 全量（web/src 全部 *.test.js）：578/579，唯一失败为既有 `mobileMerchantCoupons.test.js:74` 的 `phone: phone.value` 断言，与基线一致，非本批回归。
- 前端 `npm run build` 成功（仅既有 chunk 体积警告）。

## 遗留

- Dashboard 折叠区副标题文案仍提及“最近操作审计”（仅文字、无数据），未在本批改动。
- P1-7（总览吞 DB 错误）未实施，待单独授权；`internal/service/merchant_overview*.go` 既有 gofmt 差异未触碰。

下一步动作：暂停等待 ChatGPT 独立审查与验收，未授权不实施 P1-7、不启动 A1/A2/B1/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
