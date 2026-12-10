# CI 基线问题独立诊断与修复方案（2026-12-10）

只读诊断，未改代码/配置/测试/workflow，未连服务器、未接触密钥、未真实备份恢复，main 未合并、未部署，未开始 M2-3。基线：`51e76055f41ae2e079f474b91e512605cb34a5b9`、验收报告 `91b635b78a31e345c75d3502600c96f89e65d05f`，分支 `dev/mainline`。

## 最新 CI（91b635b）

| workflow | run | 最终状态 |
|---|---|---|
| Offline regression | 48574757773 | completed/failure（唯一 job Offline regression baseline failure） |
| Local offline regression | 48574757867 | completed/failure（Offline regression baseline、Windows PowerShell synthetic backup、Isolated Compose config validation success；Isolated MySQL 8 schema lifecycle failure） |

与 51e7605 的 run 48572870888 / 48572870995 同型失败，非文档提交引入。注意 Local 的 baseline job success 与 Offline 的同名 job failure 并存，说明两 workflow 的 baseline 步骤并不等价（govulncheck 只在 offline-regression.yml:34-35），不得互相替代。

## 问题 A：govulncheck

证据：`go.mod:3` 为 `go 1.26.0` 且无 toolchain 行；三处 setup-go 均 `go-version-file: go.mod`，即 CI 精确装 go1.26.0；`Dockerfile:1` 为浮动 `golang:1.26-alpine`（随上游补丁漂移，与 CI 不一致）；README 写 Go 1.26。

日志 Symbol Results 共 31 项，全部为标准库、全部有可达调用路径（net/http、crypto/tls、crypto/x509、net/url、net、net/textproto、encoding/xml、encoding/asn1、html/template），修复版分布 go1.26.1–**go1.26.11**（最高 GO-2026-6859 需 1.26.11，次高 GO-2026-6809 需 1.26.10）。验收报告写的“1.26.1–1.26.6”与日志不符，以日志为准。另 14 项导入包漏洞 + 3 项模块漏洞日志明示“code doesn't appear to call these vulnerabilities”，属不可达，不构成本次退出失败原因；其具体 ID 未在默认输出展开，须修复阶段以 `-show verbose` 盘点，不得臆测。

结论：纯工具链补丁滞后，无需改业务代码、无需先升第三方依赖即可消除 31 项可达漏洞。禁止关扫描/忽略/降级。

独立实施计划 A（单独提交）：1）`go.mod` 改 `go 1.26.11`（或更高已发布补丁，实施时核实 setup-go 对补丁号的解析与官方可用性）；2）`Dockerfile` 钉 `golang:1.26.11-alpine`（核实镜像 tag 存在），README 同步；3）govulncheck 由 `@latest` 改钉版本以可复现，并约定定期升级；4）verbose 盘点 14+3 不可达项，有低风险修复版再单独升依赖，不与工具链混提交。风险：补丁版升级兼容风险低，但构建/部署机 Go 版本须同步，否则 CI 与生产二进制不一致。验收：govulncheck 退出 0、build/vet/backend test 全过、此前被跳过的 Node/前端三步实际执行并通过、Docker 构建通过。

## 问题 B：MySQL schema 生命周期

根因：迁移实现已到 v27（`apply_latest.go:16` LatestVersion=v27，steps 含 v25/v26/v27），但共享断言 `assertLatestInventory`（`apply_latest_integration_test.go:437`，27 处调用）冻结在 v24 清单。CI 实测与期望逐项比对仅两处不一致：tables 60 vs 56、suggestion_execution_columns 23 vs 14；triggers=10、v1–v24 ledger 各 1、query_indexes=10 及其余 31 项列数全部吻合。差额来源可逐项溯源：v25 新增 merchant_payment_channels、payment_intents 两表，v26 新增 platform_matrix_entries、content_schedule_items 两表（56+4=60）；v27 给 ai_suggestion_executions 加 9 列（14+9=23，见 v27_suggestion_action.go:36）。属测试断言过时，未见迁移实现缺陷证据。

失败面：20 个顶层测试（ManualReviewV2、V7–V24 各迁移测试、ManualReviewBackupRestoreLifecycle），绝大多数仅因共享 helper 两处过期值连带失败。两处状态预期同源：`v24_query_indexes_test.go:50` 与 `apply_latest_integration_test.go:313-315` 在只升到 v24 后调用 ApplyLatest 并期待 already-managed，但现 Latest=v27，ApplyLatest 继续应用 v25–v27 返回 applied 为正确行为，测试前提过期。`internal/router/mysql_lifecycle_integration_test.go:407` 另一份旧清单 tables 56、ledger 只查 v1–v18，实测 60 且列数全吻合。另发现覆盖缺口：v25/v26/v27 只有 definition 单元测试，无 MySQL exact-upgrade 集成测试。

独立实施计划 B（单独提交，只改测试）：1）assertLatestInventory 升至 v27 清单：tables=60、suggestion 列=23、新增 v25/v26/v27 ledger 各 1 及四张新表列数（按 DDL 逐列核数后写入，禁止照抄本报告推算）；2）v24 与 apply_latest 两处改为期待 applied、再跑一次期待 already-managed 并断言 v27 清单（加强而非放宽）；3）router 生命周期清单 tables=60 并把 ledger 扩展到 v27；4）补 v25/v26/v27 exact 旧版升级、重复执行、漂移拒绝的 MySQL 集成测试。保留全部严格校验，禁止只改 56→60 了事。验收：Isolated MySQL 8 schema lifecycle 全过（含全新安装、逐版升级、重复执行、漂移拒绝既有场景），且无断言删除/弱化。

## 顺序、风险与未验证

A、B 互不依赖，建议先 A（改动小、解锁被跳过的前端步骤）后 B，各自独立提交、独立 CI 验证，不混大改。两项均不影响 M2-2 主流程凭据隔离结论（脚本逻辑与合成测试已通过）；但 A 的标准库漏洞影响所构建服务二进制本身，属真实安全基线问题。未验证：go1.26.11 镜像/setup-go 实际可用性、14+3 不可达漏洞明细、v25–v27 真实 MySQL 升级（CI 隔离环境将在 B 中覆盖）、生产部署环境 Go 版本。真实环境验证仍待 M7，本诊断不构成 M2-3 授权。
