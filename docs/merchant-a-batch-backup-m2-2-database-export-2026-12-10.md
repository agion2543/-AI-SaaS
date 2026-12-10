# M2-2 数据库单事务导出与非 InnoDB 门禁（2026-12-10）

基线：M1 定版 `316b4d21a54a7c685f9d23a6c524dbfd78e6ce1e`；M2-1 `533708d72d58278a53d690103bf404f0fb8c7fa0`（仍在当前分支历史中，执行前 HEAD 即该提交、工作区干净、分支 `dev/mainline`）。本子任务只实施数据库导出主体，未连服务器、未接触 age identity/密钥/`.env`、未执行真实备份/解密/导入/恢复、未合并 main、未部署，未进入 M2-3。本报告与代码同一独立提交，完整 SHA 以交付汇报为准（提交不能自引用自身 SHA）。

## 执行前检查结论

- M1 数据库导出要求（3.2/3.3/5 节）：uploads 快照后、mysqldump 前非 InnoDB 前置门禁；固定参数 `--single-transaction --quick --no-tablespaces --triggers --set-gtid-purged=OFF`，删除 `--routines`、不加 `--events`；视图/例程/事件导出前后计数非零整批作废，dump 静态扫描无 `CREATE PROCEDURE/FUNCTION/VIEW`；`database_dump_started_at` 为快照时点下界；备份账号目标库 `SELECT`+`TRIGGER`，不授予全局 `SELECT`/`PROCESS`/`RELOAD`/`SHOW VIEW`/`SHOW_ROUTINE`，对象计数可见性与最小权限 M7 实测。
- 现状冲突：`scripts/backup-mysql.sh` 原含 `--routines`、缺 `--quick`/`--no-tablespaces`、`DB_USER` 默认 `root`、无引擎门禁、无 dump 完整性校验（仅非空）。`scripts/shangqing-backup.sh` 仍为 v2 写暂停生产者，借应用 DSN 调用 `backup-mysql.sh`；其整体改造（删写暂停/failsafe、v3 manifest、pending/完成记录、专用凭据读取）属 M2 后续子任务，本子任务不提前实施、不恢复或新增任何自动接管逻辑。
- 未发现需要修订 M1 的问题。

## 实际变更

- `scripts/backup-mysql.sh`（主体）：见下各节。成功时除原有 `Encrypted backup created:` 行外，输出 `dump_parameters_sha256=`、`database_table_count=`、`database_dump_started_at=` 三行 KV，供后续子任务组装 v3 manifest；本脚本不写 manifest/pending/完成记录/latest。
- `scripts/test-backup-mysql.sh`：新增 mock `mysql`，24 个 mock 场景（下表）。
- `scripts/test-restore-drill.sh`：fake mysqldump 输出改为反引号 `CREATE TABLE` 加完成标记，fake mysql 应答 M2-2 门禁查询（2 张 InnoDB 表、对象计数 0）；断言未删未放宽。
- `scripts/test-backup-restore-age.sh`：合成夹具补完成标记与反引号表名，新增合成 `mysql` mock 应答门禁查询；该测试需本地 age/MySQL，未在本环境执行（见未验证）。
- 本报告。未修改：`shangqing-backup.sh`、common.py、演练脚本、systemd unit、安装脚本、Go/前端代码、Windows `backup-mysql.ps1`（不在 M1 路线 C 范围，其参数与门禁未同步，另行评估）。

## 非 InnoDB 门禁实现

导出前以备份账号只读查询：

```sql
SELECT TABLE_NAME, IFNULL(ENGINE,'') FROM information_schema.TABLES
WHERE TABLE_SCHEMA=DATABASE() AND TABLE_TYPE='BASE TABLE' ORDER BY TABLE_NAME
```

- 业务表识别：目标 schema（位置参数数据库的 `DATABASE()`）内全部 `BASE TABLE`，不只关键表；视图为 `TABLE_TYPE='VIEW'` 被排除并单独计数；系统 schema 因 `TABLE_SCHEMA=DATABASE()` 不入清单。
- 判定：清单为空、行格式异常、表名重复、查询失败、任一引擎为空或不等于 `InnoDB`（含 MyISAM/MEMORY 等），整批失败：不执行 mysqldump、不生成密文、不写 manifest、不切 latest（后两者本脚本本就不做）。非 InnoDB 表名只写 stderr（journal），不入告警正文。
- 对象门禁：导出前与导出后各查一次 `information_schema.VIEWS/ROUTINES/EVENTS` 计数，三者任一非零、查询失败或结果格式异常，整批作废不发布。

## mysqldump 参数与摘要

实际 argv 固定为：`mysqldump -h <host> -P <port> -u <backup_user> --default-character-set=utf8mb4 --single-transaction --quick --no-tablespaces --triggers --set-gtid-purged=OFF <db_name>`。无 `--routines`/`--events`/`--lock-tables`/`--flush-logs`/`--master-data`/`--hex-blob`/`--column-statistics`；不停止应用、不设置 `super_read_only`。

`dump_parameters_sha256` 由实际 argv 计算：域串 `shangqing-dump-parameters-v1` 加逐 token NUL 分隔的 SHA-256；其中 host/port/user/database 四个连接身份值替换为 `<host>`/`<port>`/`<backup_user>`/`<db_name>` 占位符，程序名规范化为 `mysqldump`，其余参数逐字入摘要。任一参数增删改都会改变摘要；摘要不编码环境身份。测试以独立重算核对。

## 导出完整性验证

依次校验：mysqldump 退出码（非零原样退出、不发布）；输出文件存在且非空；最后一行匹配 `-- Dump completed on ...` 完成标记；`^CREATE TABLE \`` 计数与门禁清单业务表数精确相等；无 `CREATE PROCEDURE/FUNCTION/VIEW`（含 DEFINER/ALGORITHM 形态）；导出后对象计数复采仍为零。任一失败不加密、不发布，临时明文按清理规则删除。`database_dump_started_at` 取 mysqldump 启动前 UTC 时刻，是真实快照时点下界，不称精确快照时间。

## 明文清理与残留风险

临时明文 SQL、临时密文、子进程 stderr 临时文件均以 `mktemp` 建于备份目录（umask 077）；成功路径在发布密文前删除明文；失败与可捕获 INT/TERM 经 EXIT trap 删除三类临时文件。SIGKILL、断电、主机崩溃无法执行清理，明文可能残留：本子任务不宣称已解决，残留由调用方 staging 门禁阻断下一批并人工处置（M1 6.4），后续子任务定版分类清理。子进程（mysql/mysqldump）stderr 被丢弃，失败只报告阶段与退出码，避免破损客户端把凭据或连接信息写入 journal；代价是客户端诊断细节不入日志。

## 账号与权限边界

`DB_USER` 无默认值，缺失或为 `root`（大小写不敏感）在任何 DB 客户端运行前失败关闭；不以 root 替代备份账号，不为通过导出扩大权限。密码只经 `MYSQL_PWD` 进入 mysql/mysqldump 子进程环境，不作参数、不入日志，age 进程环境中移除 `MYSQL_PWD`/`DB_PASSWORD`。目标权限仍为 M1 定版的目标库 `SELECT`+`TRIGGER`；当前调用方仍借应用 DSN、专用凭据文件读取属后续子任务，真实 grants、对象计数可见性、mysqldump 客户端/服务端版本与 GTID 形态均待 M7 实测，本阶段不宣称最小权限或对象检测可靠。

## 测试（性质与结果）

全部为 mock/模拟测试（合成 `mysql`/`mysqldump`/`age`），不是真实 MySQL 测试；本阶段未执行真实 MySQL 导出。每个失败场景均断言：非零退出、不发布密文、临时文件清零、合成密码不出现在 stdout/stderr/参数中；门禁类另断言 mysqldump 未被调用。

| 类别 | 场景 | 结果 |
|---|---|---|
| 成功 | 1 张/2 张 InnoDB 表；exact argv；摘要独立重算；密文 0600；密码仅经 `MYSQL_PWD`；age 环境无密码变量 | 通过 |
| 引擎门禁 | MyISAM、MEMORY、引擎为空、空结果、格式异常、重复表、查询失败（子进程 stderr 含密码被丢弃） | 7 场景失败关闭，mysqldump 未运行 |
| 对象门禁 | 导出前非零、导出后非零、查询失败、格式异常 | 失败关闭 |
| 账号 | `root`/`ROOT`/缺失 | 失败关闭，无 DB 客户端运行 |
| 完整性 | 空 dump、缺完成标记、CREATE TABLE 计数不符、含 CREATE VIEW、dump 非零退出（码 42 保留） | 失败关闭 |
| 加密/发布 | age 非零退出（码 43 保留）、age 空输出、目标已存在不覆盖 | 失败关闭/原文件不变 |

`bash scripts/test-backup-mysql.sh`：24 个 mock 场景全部通过，失败 0。
回归：`python3 scripts/test-backup-common.py` 74 项 OK（M2-1 无回归）；`bash scripts/test-restore-drill.sh` 合成集成 284 通过、0 失败；`test-backup-integrity.sh`、`test-backup-retention.sh`、`test-backup-mysql-reflection.py` 均 PASS。ShellCheck 未安装，未运行。`test-backup-restore-age.sh` 需本地 age 与 MySQL，本环境未执行，仅 `bash -n` 通过。

## 未验证事项与剩余风险

- 真实 MySQL 引擎清单、对象计数可见性、最小权限导出、触发器导出、GTID/客户端版本回归：全部待 M7。
- `CREATE TABLE` 计数依赖 mysqldump 反引号表名格式；真实格式待 M7 核对。数据行内以 `CREATE TABLE \`` 开头的字符串理论上可误计，由完成标记、对象复采与后续演练导入共同兜底，不单独作完整性证明。
- 调用方仍为 v2 写暂停生产者且借应用 DSN；中间状态不宣称路线 C 可用，须后续子任务完成整体改造与独立审查。
- SIGKILL/断电明文残留、真实 fsync 语义、真实 age 全链路：未验证。
- 已知 P0/P1：无（本子任务范围内）。与 M1/M2-1 一致性：参数清单、门禁时点、对象作废政策、时间戳下界语义、权限边界均按定版；未发现需修订 M1 的问题。

下一步动作：暂停等待独立审阅与明确授权，未授权不开始 M2-3、不进入真实环境验证、不部署。
