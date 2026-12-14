# Go 时间相关测试失败最小修复报告（2026-12-14）

基线：远端 `dev/mainline` HEAD `a28adf7596c32958ac803eb77758e5f123eb21e4`，工作区干净。修复提交 `a2cacb945a6d77958258aab12b1ef8da40092cf7`。

## 修改（仅授权测试文件）

`internal/service/customer_store_filter_ai_weekly_test.go` 一处：`TestAIQuotaWeeklyPercent` 种子时间 `time.Now()` 改为 `time.Now().In(beijingTimeZone)`（复用既有变量）并加注释说明窗口。未改生产代码、断言期望、AI 周额度规则、Schema、CI 时区。

## 存储表示实证（临时 scratch 测试，验证后已删除，未提交）

同一时刻（北京周一 01:00 = UTC 周日 17:00，失败窗口内）两种种子写入 SQLite 后的实际存储：北京种子 `2026-12-14 01:00:00+08:00`，UTC 种子 `2026-12-13 17:00:00+00:00`；周窗口起点为 `2026-12-14 00:00 +08:00`。按生产查询同口径（`used_at >= start AND used_at < start+7d`）字符串比较，窗口内命中 1 行——仅北京种子，UTC 种子被误排除，与原失败机理一致。修复后种子与窗口同为 +08:00 表示，比较口径一致，北京周一 00:00–08:00 窗口不再误报。上周种子 `weekStart.Add(-time.Hour)` 本就带北京时区，未动。

## 测试结果

- UTC 定向：`TZ=UTC go test ./internal/service -run 'TestAIQuotaWeeklyPercent|TestAIWeekWindowMonday' -count=1` 两例 PASS。
- 北京时间定向：`TZ=Asia/Shanghai` 同命令两例 PASS。
- UTC 全量：`TZ=UTC go test ./...` 全过（service 包实跑 10.247s，其余缓存）。
- 北京时间全量：`TZ=Asia/Shanghai go test ./...` 全过。

## 其他时区风险（登记，未改）

`internal/service` 下 54 个测试文件含 `time.Now()`，多数为相对时间（过期、锁定期等）或与被测窗口同口径，未发现与本例相同的“北京时间自然周/日窗口 + SQLite 字符串比较”组合证据；本次全量双时区均通过。CI 未设 TZ 的现状保留（本批禁止调整），修复后本用例在 UTC runner 亦稳定。生产 MySQL DSN 示例已固定 `loc=Asia/Shanghai`，无生产同类证据。

未合并 main、未部署、未启动 B2-2/1-2G-C/A-3。回滚：revert 修复提交即可，仅测试文件。
