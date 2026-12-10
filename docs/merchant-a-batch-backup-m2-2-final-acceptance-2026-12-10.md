# M2-2 最终验收报告（2026-12-10）

## 结论

**不满足 M2-2 最终验收条件，存在阻止进入 M2-3 的 CI 阻断。** 本次主流程凭据隔离复核通过、本地回归通过且断言未削弱，但提交 `51e76055f41ae2e079f474b91e512605cb34a5b9` 的两个 GitHub Actions workflow 均以 `failure` 结束。按任务书“CI 全部必要任务完成并通过”才可建议验收通过的标准，本报告不建议 M2-2 最终验收通过，也不授权 M2-3。两处 CI 失败均与本次凭据隔离改动无直接代码关系（见下），但不得因此把失败记为通过；须由用户决定先修 CI 基线还是调整验收门槛，本任务未重跑、未改代码。

## 基线

- M1.4：`316b4d21a54a7c685f9d23a6c524dbfd78e6ce1e`
- M2-1：`533708d72d58278a53d690103bf404f0fb8c7fa0`
- M2-2 原始实现：`a7cacfe6e3dfb91eda41d703f6d587141dfb62e4`
- M2-2 凭据隔离修复：`21510cbe1648e4659121f902733c8cbcc74245e9`
- 调用方补充修复（验收对象）：`51e76055f41ae2e079f474b91e512605cb34a5b9`，分支 `dev/mainline`，验收开始时 HEAD 即该提交、工作区干净。

## GitHub Actions 最终状态（提交 51e7605，push 触发）

仓库只有两个 workflow 文件；任务书所列五项中后三项是 `Local offline regression` 内的 job。已等待全部任务结束，无 pending/cancelled 被记为通过。

| 项目 | 类型 | 最终状态 | 结论 |
|---|---|---|---|
| Offline regression（run 48572870888） | workflow | completed | **failure** |
| Local offline regression（run 48572870995） | workflow | completed | **failure** |
| Isolated MySQL 8 schema lifecycle | Local 内 job | completed | **failure** |
| Isolated Compose config validation | Local 内 job | completed | success |
| Windows PowerShell synthetic backup | Local 内 job | completed | success |
| Offline regression baseline | Local 内 job | completed | success |

失败原因（已读日志，未重跑）：

1. `Offline regression` 唯一 job 在 `Vulnerability scan (govulncheck)` 步失败：Go 1.26 标准库 31 个已知漏洞（修复版为 go1.26.1–1.26.6 不等），另有导入包漏洞；其后 Node/前端三步 skipped（不记通过）。Build/Vet/Test backend 三步均 success。此为工具链/依赖基线问题，与本次脚本改动无关，但属真实安全扫描失败，不得忽略。
2. `Isolated MySQL 8 schema lifecycle` 在 socket-only 合成 schema 生命周期失败：多项迁移测试期望旧清单（56 表、旧列数、v1–v24），实际为 60 表及更新列数，另 `TestMySQLQueryIndexesV24Migration` 期望与实际 applied 状态不一致。此为 schema 演进后测试清单未同步的既有基线问题，与本次凭据隔离改动无关；其余三 job success。

建议（仅建议，未执行）：单独授权修 CI 基线——升级 Go 工具链至修复版并复核 govulncheck 剩余项、同步 MySQL 生命周期测试清单至当前 schema——后以新提交重新验收；或由用户明确调整 M2-2 验收的 CI 门槛。不得靠重跑或跳过步骤制造通过。

## 本地测试（与 CI 分开记录，均为合成/mock，非真实 MySQL）

- 调用方凭据隔离四项（有密码、无密码、泄露检查、完整调用链回归）：随合成集成全量通过，含 `with-password mysql sees expected MYSQL_PWD, DB_PASSWORD unset` 等实际 mock 子进程环境断言。
- `scripts/test-backup-mysql.sh`：26/26 mock 场景通过，失败 0。
- `scripts/test-backup-common.py`：`Ran 74 tests`，OK。
- `scripts/test-restore-drill.sh`：`passed=312 failed=0`。
- 断言未削弱：`21510cb..51e7605` 差异仅 3 文件（`scripts/shangqing-backup.sh` +20/-1、`scripts/test-restore-drill.sh` +76/-0、本次修复报告 +75/-0）；测试文件零删除行，原有断言未删除、弱化或绕过。

## 凭据隔离逐项复核（只读）

主流程（`scripts/shangqing-backup.sh` → `scripts/backup-mysql.sh`）：

- 有密码：`capture_expectations` 经 `run_capture_mysql()` 以 `env -u DB_PASSWORD MYSQL_PWD=...` 调用 mysql；`backup-mysql.sh` 的 `run_db_client()` 同样隔离，mysql/mysqldump 只经明确 `MYSQL_PWD` 收密码、不继承 `DB_PASSWORD`。通过。
- 无密码：两处均 `env -u DB_PASSWORD -u MYSQL_PWD`，不继承父进程残留。通过。
- 父进程遗留 `MYSQL_PWD`：调用方入口 `unset MYSQL_PWD` 并 `export -n DB_PASSWORD`，admin mysql、age、curl、systemctl 子进程不继承两变量。通过。
- age：`backup-mysql.sh` 加密前 `env -u MYSQL_PWD -u DB_PASSWORD`；调用方 uploads age 亦因入口 unset/export -n 不继承。通过。
- 泄露面：密码不进命令行参数；`backup-mysql.sh` 子进程 stderr 丢弃、失败只报阶段与退出码；合成密码泄露检查在 mock/集成测试中通过。通过。
- 实际子进程测试保留：mock mysql/mysqldump/age 读取自身环境分类断言，非仅源码 grep。通过。

其他调用路径遗留风险（只记录，未修改，不记为已通过）：

- `scripts/shangqing-backup-failsafe.sh:600` `mysql_admin()` 无显式隔离。正常路径由 `systemd-run --setenv` 白名单启动，不含两变量；但若人工以导出 `DB_PASSWORD`/`MYSQL_PWD` 的环境直接运行，mysql/curl/systemctl 子进程会继承。属旧自动接管机制，路线 C 后续删除；不影响 M2-2 当前主流程，但删除前仍是残余面。
- `scripts/shangqing-restore-drill.sh:59` `mysql_admin()`、`:273-274` `mysql_drill()`/导入 mysql 无 `env -u DB_PASSWORD`；父环境导出 `DB_PASSWORD` 时 drill mysql 会同时持有它与 `MYSQL_PWD`（演练临时密码），age 解密子进程（:230、:240）亦可继承父环境两变量。属恢复演练路径，非 M2-2 备份主流程；应在演练机制后续改造时一并隔离。
- `scripts/backup-mysql.sh:16` `DB_PASSWORD` 赋值保留继承的导出属性，脚本内普通工具子进程（date/sha256sum/grep/mv 等）可继承该变量；mysql/mysqldump/age 已显式移除，故不构成数据库客户端或 age 泄露，但与调用方 `export -n` 的严格程度不一致，建议后续小修统一。

## 未验证事项

- 无真实 MySQL 验证（本地均为 mock/合成；CI 的 MySQL 生命周期为隔离合成 schema 且本次失败）。
- 未连接服务器、未读 `.env`、未接触 age identity/密钥/真实凭据、未真实备份或恢复、未合并 main、未部署、未真实环境验证。
- ShellCheck 未安装未运行（沿用此前记录）；真实权限矩阵仍待 M7。

## 验收判定

- CI 全部必要任务通过：**否**（两 workflow failure，原因见上）。
- 本次主流程凭据隔离审查通过：是。
- 原有回归未被削弱：是（本地 26/74/312 全过，测试零删除）。
- 无未解决 M2-2 主流程阻断：主流程本身无阻断；但 CI 基线失败构成进入 M2-3 前的验收阻断。

下一步动作：暂停等待用户审阅并决定 CI 基线处置；未授权不开始 M2-3、不进入真实环境验证、不部署。
