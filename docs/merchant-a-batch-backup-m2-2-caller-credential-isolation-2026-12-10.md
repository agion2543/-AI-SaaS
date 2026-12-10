# M2-2 调用方凭据隔离补充修复（2026-12-10）

## 基线与范围

- M1.4：`316b4d21a54a7c685f9d23a6c524dbfd78e6ce1e`
- M2-1：`533708d72d58278a53d690103bf404f0fb8c7fa0`
- M2-2：`a7cacfe6e3dfb91eda41d703f6d587141dfb62e4`
- M2-2 凭据隔离修复：`21510cbe1648e4659121f902733c8cbcc74245e9`（实施前 HEAD，分支 `dev/mainline`，工作区干净，已确认在当前历史中）
- 本次提交：见文末（以独立提交汇报 SHA 为准）
- 范围：仅修复调用方 `scripts/shangqing-backup.sh` 中 `capture_expectations()` 的 mysql 子进程凭据环境隔离并补测试。未改 M1 设计、manifest 解析、mysqldump 参数、InnoDB 门禁、权限矩阵、uploads/manifest/pending/latest、systemd unit、安装脚本、failsafe/watchdog、恢复演练逻辑；未连服务器、未读 `.env`（仅合成测试夹具）、未接触 age identity/密钥/真实凭据、未真实备份/恢复、main 未合并、未部署、未开始 M2-3。

## 问题与原始调用位置

`scripts/shangqing-backup.sh` 的 `capture_expectations()` 原直接调用：

```bash
MYSQL_PWD="$DB_PASSWORD" "$MYSQL_BIN" -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" \
  --batch --skip-column-names --binary-mode --local-infile=0 "$DB_NAME" 9>&- < ... > ...
```

父进程若导出了 `DB_PASSWORD`，bash 中 `read_dsn()` 对 `DB_PASSWORD` 的赋值保留其导出属性，该 mysql 子进程会同时继承 `DB_PASSWORD` 与 `MYSQL_PWD`；父进程残留的 `MYSQL_PWD` 也会被其他子进程继承。

## 修复

1. 新增 `run_capture_mysql()`，`capture_expectations()` 改经它调用 mysql：
   - 有密码：`env -u DB_PASSWORD MYSQL_PWD="$DB_PASSWORD" "$MYSQL_BIN" ...`，子进程仅经 `MYSQL_PWD` 收到预期密码，`DB_PASSWORD` 未设置。
   - 无密码：`env -u DB_PASSWORD -u MYSQL_PWD "$MYSQL_BIN" ...`，两变量均不继承。
   - 连接参数、命令参数、fd 9 关闭、退出码与失败关闭行为不变；密码不进命令行参数。
2. 调用方入口防御：`read_dsn` 前 `unset MYSQL_PWD`（调用方从不消费继承的 `MYSQL_PWD`，采集子进程逐个显式设置），`read_dsn` 后 `export -n DB_PASSWORD`（去除父进程导出属性的残留，子进程需要时显式传递）。由此同脚本的 `mysql_admin()`、uploads age 等子进程也不再继承两变量；向 `backup-mysql.sh` 显式传递 `DB_PASSWORD` 的既有接口不变，其内部 `run_db_client()` 已隔离（本次未重复修改）。

## 其他数据库客户端入口盘点

- `scripts/shangqing-backup.sh` `mysql_admin()`：同调用链，已由上述入口防御覆盖（全链路测试断言 admin 子进程 `DB_PASSWORD` 未设置、`MYSQL_PWD` 未设置），未改其调用形式。
- `scripts/shangqing-backup.sh` 向 `backup-mysql.sh` 显式传 `DB_PASSWORD`：既有接口，子脚本内部已隔离，未改。
- `scripts/shangqing-backup-failsafe.sh` `mysql_admin()`、`scripts/shangqing-restore-drill.sh` `mysql_admin()`/`mysql_drill()`：同类直接调用形态，但不在本次允许范围（禁止修改 failsafe 与恢复演练逻辑），本次未改，列为后续阶段核对项。failsafe 由 systemd-run 以显式 `--setenv` 清单启动，不含两凭据变量。

## 修改文件

| 文件 | 修改原因 |
|---|---|
| `scripts/shangqing-backup.sh` | 新增 `run_capture_mysql()` 隔离采集子进程；入口 `unset MYSQL_PWD` + `export -n DB_PASSWORD` |
| `scripts/test-restore-drill.sh` | fake mysql 记录子进程凭据环境分类（不记密码值）；新增调用方隔离全链路与无密码/有密码 helper 子进程测试 |
| `docs/merchant-a-batch-backup-m2-2-caller-credential-isolation-2026-12-10.md` | 本报告 |

## 测试（合成 mock，非真实 MySQL）

测试实际启动 mock 子进程并由其检查自身环境，不以源码字符串存在为据；日志只记 set/unset/expected 分类，不打印合成密码明文。

- A 有密码：父进程导出合成 `DB_PASSWORD` 与残留 `MYSQL_PWD`，DSN 密码为唯一合成值。全链路备份成功；全部 mysql 子进程 `DB_PASSWORD` 未设置、无一看到残留 `MYSQL_PWD`，app 用户子进程（期望值采集与导出门禁）`MYSQL_PWD` 为预期值，admin 子进程两变量均未设置。helper 级子进程同样实测 `MYSQL_PWD` 等于预期、`DB_PASSWORD` 未设置。通过。
- B 无密码：DSN 解析要求密码，故提取 `run_capture_mysql` 直接对真实 mock 子进程执行；父环境导出合成 `DB_PASSWORD` 与 `MYSQL_PWD`、配置密码为空时，mock 实测两变量均未设置。通过。
- C 泄露检查：父合成密码、残留合成密码、DSN 合成密码均不出现在备份 stdout/stderr、mysql 参数记录、调用记录、环境分类记录及 helper 场景 stdout/stderr/参数记录中。通过。
- D 完整调用链回归：M2-2 五项隔离测试保留在 `test-backup-mysql.sh` 并通过；合成集成含新增 28 项断言。

回归结果：

- `scripts/test-restore-drill.sh` 合成集成：312/312 通过（passed=312 failed=0，原 284 + 新增 28）。
- `scripts/test-backup-mysql.sh`：26 个 mock 场景全部通过，失败 0。
- `scripts/test-backup-common.py`：74 项 OK。
- `scripts/test-backup-integrity.sh`、`test-backup-retention.sh`、`test-backup-mysql-reflection.py`：均 PASS（退出码 0）。
- `bash -n` 两脚本通过；ShellCheck 未安装，未运行。
- `test-backup-restore-age.sh` 需本地 age/MySQL，本次未执行（与 M2-2 相同）。

以上均为合成/mock 测试，不构成真实 MySQL 或真实环境验证；没有服务器操作、真实备份恢复、main 合并或部署。

## 未覆盖与后续

- 真实 MySQL 客户端行为、真实账号权限与对象可见性仍为 M7 验证项，本次未宣称通过。
- failsafe 与恢复演练脚本的同类直接调用未在本次范围修改，待后续阶段按各自授权核对。
- 无密码 DSN 仍被现有解析拒绝（既有行为，本次未改）；无密码隔离在 helper 子进程层验证。
- 本定向范围无已知未解决 P0/P1；不自行宣布 M2-2 整体验收通过，等待独立审阅。

## 提交

- 提交信息：`fix(backup): isolate caller database credentials`
- 完整 SHA：以本次独立提交汇报为准（本文件随该提交一同推送 `dev/mainline`）。
