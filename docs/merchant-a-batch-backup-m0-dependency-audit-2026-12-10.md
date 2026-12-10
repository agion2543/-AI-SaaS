# A 批备份恢复机制路线 C：M0 只读依赖审计

日期：2026-12-10。基线：`dev/mainline` HEAD `3308f3de5d11bf376b8e6745fbd0513260c56ff2`。依据：`docs/merchant-a-batch-backup-migration-taskbook-2026-12-10.md`（最终修订版）、`docs/merchant-a-batch-restore-architecture-decision-2026-12-10.md`、第七轮审查 `facb7e9`。

## 0. 范围与结论摘要

审计范围：仓库代码、测试、配置、文档的只读检查（grep 全仓取证 + 逐文件核对）。未涉及：连接试用服务器、age identity/密钥/.env、真实备份/解密/恢复、数据库全表扫描、任何代码或 unit 修改。

结论：依赖边界可完整划定，**无阻止 M1 的依赖问题**。删除边界：failsafe 整文件、backup 主脚本的武装/wrapper/state/写暂停段、common.py 6 个 state 子命令、install/healthcheck/Go 的 failsafe 消费。保留边界：common.py 其余 14 个子命令（manifest、uploads 清单、snapshot、记录、期望值、规范化、grants、原子发布、fsync）及 `_fsync_dir/_atomic_write/parse_kv_file` 共用基础。三项语义复核均确认现存缺口（见 §6），分别归 M1–M5 实现，不阻断 M1 启动，但 M1 必须先定版其语义。

路径缩写：`B=scripts/shangqing-backup.sh`、`F=scripts/shangqing-backup-failsafe.sh`、`C=scripts/shangqing-backup-common.py`、`D=scripts/shangqing-restore-drill.sh`、`O=internal/observability/status.go`、`H=scripts/shangqing-healthcheck.sh`。

## 1. failsafe 全量引用清单

### 1.1 搜索关键词与交叉核对

全仓搜索（排除 `.git`、`node_modules`、`web/dist`、`__pycache__`），命中行数/文件数：`failsafe|FAILSAFE` 452/29；`shangqing-backup-failsafe` 171/20；`watchdog` 167/17；`preclaim` 101/13；`successor` 150/11；`FAILSAFE_TAKEOVER|RECOVERY_FAILED|failsafe_takeover|recovery_failed` 93/20；`backup-failsafe-status|backup-failsafe-alert` 23/7；`systemd-run|transient` 49/18（含 1 处无关 Go 测试）；`OnUnitActiveSec` 14/11（healthcheck timer 自身周期保留）；`state-(create|read|transition|update|increment|guard-recovery)` 46/10；`super_read_only` 83/19；`write_paused` 19/9；`BACKUP_PAUSE_*` 6/2；`shangqing-backup-common` 41/20；`manual-review|manual_review` 235/54（大量订阅/订单人工审核误报，备份相关仅 common 2、failsafe 34、backup 8、healthcheck 2、test-restore-drill 19、observability 7、runbook 5 及历史文档，**不得按此词全仓删除**）；`nonce` 125/21（含 crypto/SMS 误报）。

交叉核对：生产代码中 failsafe 只存在于 backup 主脚本、failsafe helper、common 的 state 段、install、healthcheck、Go config/controller/observability；`D`、`scripts/backup-mysql.sh` 及其余 shell/PowerShell 脚本对 `failsafe|watchdog|preclaim|successor|FAILSAFE_TAKEOVER` 零命中。仓库无静态 failsafe `.service/.timer`，也无 uninstall 脚本（`uninstall|systemctl disable` 在 scripts/deploy/runbook 零命中）。

### 1.2 failsafe 本体 `F`（734 行，整文件删除）

| 行号 | 函数/命令 | 用途 | 处置 |
|---|---|---|---|
| 1-44 | 文件头、参数与 `FAILSAFE_*` 环境、summary/marker 路径 | helper 全部配置面 | 删，环境变量一并退役 |
| 49-80 | `norm_uint/log/alert/sysctl/pycommon` | 数值规范化、alert 日志轮转、关锁 fd 调用 | 删；失败可见性改 unit failed+OnFailure+healthcheck |
| 82-150 | 链身份、preclaim 文件、`write_summary/write_manual_marker/clear_manual_marker`、停 timer 三函数 | summary/marker 供 healthcheck/Go 消费 | 删，替代为 latest 年龄、演练三态、告警状态 |
| 155-251 | `preclaim_fail`、配置/root/python3/flock 校验 | claim 前有界计数停链 | 删 |
| 253-306 | `state_get/backup_alive/guard_recovery/timer_active/stop_successors/mark_arm_failed` | state 读取、存活判定、guard、停后继 | 删 |
| 307-389 | `arm_envs`、内嵌 `EXEC_WRAPPER`、successor transient timer 创建（`systemd-run --on-active --timer-property=OnUnitActiveSec`） | 重复触发 watchdog | 删；路线 C 无 transient unit 创建代码 |
| 390-499 | `record_ensure_failure/ensure_successor/defer_to_other_batch/terminal_already` | successor 预算与所有权 | 删 |
| 501-570 | 原子 claim `→FAILSAFE_TAKEOVER`、recovery lock、非持有者补建 | 接管认领核心 | 删 |
| 572-638 | guard 复查、解除 `super_read_only`、启动应用、健康检查 | 自动恢复生产状态 | 删；备份不再改生产状态 |
| 640-734 | 终态化、`→RECOVERY_FAILED`、retry 计数 | 接管终态与重试链 | 删 |

### 1.3 backup 主脚本 `B`（365 行，修改）

删除：配置面（11、18、20、26-28、30）、暂停期限（23-25、37、50-58 中暂停校验）、依赖检查中的 `systemd-run`（37）、failsafe 可执行检查与目录创建（59-60）、非终态旧批次 gate（84-94；staging gate 64-70 保留）、停机/只读原始状态核对（96-103，DSN 实例核对按任务书保留为常规配置核对）、state/timer/deadline 标志（104-108）、`state_transition/state_update/state_phase` 封装（109-111）、`recover_service`（112-136）、`on_exit` 终态化分支（137-161，改为顺序失败清理）、`state-create`（162-172）、`run_env`（173-183）、内嵌 `EXEC_WRAPPER`（185-222）、transient timer 武装（223-232）、停应用+`SET GLOBAL super_read_only=ON`（233-251）、`check_paused` 及四处调用（252-257、271、274、281、288）、发布前认领（311-314）、停 timer 确认 gate（315-330）、`COMPLETING→PUBLISHED`（342）、保留清理读旧 `.state`（350-354，保留引用集清理并保护已发布未切换批次）。

保留：staging gate（64-70）、期望值/uploads tar/age/manifest 自校验/fsync/publish-link/replace-link/latest 失败非零（258-310、331-341、363-365，期望值语义按新一致性调整）；`norm_uint`（42-49）若保留数值配置可留。manifest 字段（297-298）新批次改 v3 语义，v2 解析保留兼容。

### 1.4 systemd、install/uninstall、healthcheck

| 文件:行号 | 内容 | 处置 |
|---|---|---|
| `deploy/trial/shangqing-backup.service:1-8` | oneshot，无超时/OnFailure/Restart | 修改：加 `TimeoutStartSec/KillMode=control-group/Restart=no/OnFailure=`（M3） |
| `deploy/trial/shangqing-backup.timer:5-7` | 每日 03:17、`Persistent=true` | 保留 |
| `deploy/trial/shangqing-restore-drill.service:8-23` | `SuccessExitStatus=3`、超时、KillMode、MemoryMax | 保留并加 `Restart=no/OnFailure=` |
| `deploy/trial/shangqing-restore-drill.timer:5-7` | 每周日 04:17 | 保留 |
| healthcheck service/timer | oneshot + `OnUnitActiveSec=5m` | 保留（与 failsafe 无关） |
| （无静态文件） | failsafe transient unit 由 `B:223-228`、`F:379-386` 运行时创建 | 删创建代码；部署切换时人工确认无残留 transient timer（另行授权） |
| `scripts/install-trial-ops.sh:21-27` | chmod 含 failsafe、创建 failsafe 目录 | 删该两项 |
| `scripts/install-trial-ops.sh:33-55` | 安装 enable 三组静态 unit、首次 backup→drill→healthcheck | 保留；M3 增加告警 unit |
| uninstall | 无脚本、无 `systemctl disable` | M3/M5 runbook 补最小卸载说明；存量 `backup-failsafe-status`/`.manual-review`/`.state` 须处置，否则旧 summary 持续报 manual_review |
| `H:44-46` | 读 `backup-failsafe-status` 判 manual_review | 删除，替换为 latest manifest 年龄、演练结果、告警发送失败巡检 |

### 1.5 Go observability 与前端

删除：`internal/config/config.go:73,130`（`OpsFailsafeStatusPath`/`OPS_FAILSAFE_STATUS_PATH`；`.env.example` 等本就未列此变量）、`internal/controller/runtime_status_controller.go:30` 注入、`O:22` 路径字段、`O:68-75` `FailsafeStatus` 类型、`O:84` `RuntimeStatus.Failsafe`、`O:99` 调用、`O:267-311` `failsafeStatus()` 整函数、`internal/observability/observability_test.go:127-146` 用例。备份状态以 `BackupStatus`（latest 年龄）+`RestoreDrillStatus` 为准。前端 `SystemHealthView.vue:52-67`、`web/src/api/modules.js:146` 不读 `runtime.failsafe`，删 Go 字段不破坏页面。

### 1.6 common.py failsafe 段、测试与文档

common：删 `C:1589-1598` STATE_PHASES/KEYS、`C:1628-1686` state 校验/锁、`C:1687-1710` phase 集与扫描、`C:1712-1835` 六个 `cmd_state_*`、`C:1897-1920` 注册，改写 docstring（6-7）。**保留** `C:1601-1626` `_fsync_dir/_atomic_write`（被 snapshot-copy、commit-record、publish/replace-link 共用）与 `parse_kv_file`（66-102）。

测试：`scripts/test-restore-drill.sh` 删 fake failsafe/systemd-run/super_read_only（63-142）、暂停配置与 state 辅助（275-303）、接管相关段（542-1253 中接管/preclaim/watchdog/数值/holder 部分，逐段见审计记录：542-575、576-616、617-819、820-962、963-1126、1127-1253），保留完整性段（305-541）、P2-9 staging gate（1254-1261）、install 用例（1262-1282，清单删 failsafe）；`scripts/test-backup-common.py` 删 `StateTest`（271-301）与 `StateIncrementGateGuardTest`（733-810），保留其余完整性断言；`test-trial-ops.sh:66-70` 无 failsafe 引用保留。现状：本地回归与 CI 未串联这两份测试，M4 应明确运行入口。

文档：`docs/production-runbook.md` 相关章节重写（M5，保留 P2-9 staging 处置、server_uuid 核对）；`docs/acceptance/trial-backup-monitoring-2026-12-04.md` 更新或标注取代；架构决策、迁移任务书、16 份历史设计/审查报告为证据，保留不动不回写。

迁移顺序：先删 backup 武装/wrapper/state 调用与 failsafe 文件，再删 common state 子命令，最后删 install/healthcheck/Go 消费。存量服务器侧 summary/marker/state/transient timer 清理属部署动作，另行授权人工核对，不由新代码自动删除。验收 grep：迁移后生产代码（排除历史 docs）对 `failsafe|preclaim|successor|watchdog|state-(create|read|transition|update|increment|guard)` 零命中，`manual_review` 仅剩业务语义。


## 2. common.py 子命令使用矩阵（共 20 个）

定义为处理函数行号 + argparse 注册（`main()` 1877-1938）。

| 子命令 | 定义 | 生产调用方 | 输入 → 输出 | 测试 | 自动接管 | 建议 |
|---|---|---|---|---|---|---|
| `parse-manifest` | 169；注册 1880；校验 104-167 | `B:309` 自校验、`D:177` | manifest 路径 → 白名单 k=v+`manifest_version`；未知格式 exit 2 | ManifestTest 60-110 | 否 | 修改保留：新增 v3，继续接受 v1/v2 |
| `inventory-tar` | 513；1881-1885 | `D:320,332` | tar+限额/可选解压 → 清单四键 | UploadsTest、InventoryLimitTest | 否 | 保留 |
| `inventory-dir` | 519；1886-1890 | `D:336` | 目录+限额 → 清单四键 | 同上 | 否 | 保留 |
| `create-uploads-tar` | 778；1894 | `B:282` | uploads 根+tar 路径 → tar+清单四键 | UploadsTest、集成恶意 uploads | 否 | 保留 |
| `snapshot-copy` | 525；1891 | `D:166,193,195` | src/dst/上限 → 600 私有副本 | SnapshotCopyTest 436-470 | 否 | 保留（TOCTOU 防护） |
| `commit-record` | 770；1892 | `D:65` | latest/log/line → 日志 fsync 后 latest 原子改名；回滚失败 exit 5+标记 | CommitRecordTest 302-435 | 否 | 保留 |
| `atomic-record` | 774；1893 | `D:62,68` | latest/line → 原子改名+目录 fsync | 经 commit 与集成 | 否 | 保留 |
| `expectation-sql` | 1579；1895 | `B:259`、`D:277` | 无参 → 期望值 SQL | 集成经 backup/drill | 否 | 修改保留（新语义） |
| `summarize-expectations` | 1584；1896 | `B:261`、`D:281` | stdin TSV → 摘要哈希+计数 | ExpectationsTest 242-270 | 否 | 修改保留 |
| `normalize-dump` | 1291；1924-1925 | `D:235` | dump src/dst+限额 → 规范化副本+剥离计数 | NormalizeDumpTest 485-644 | 否 | 保留 |
| `validate-drill-grants` | 1431；1926-1928 | `D:270-272` | SHOW GRANTS+db/user/权限 → `grants=exact` 或失败关闭 | DrillGrantsTest 645-732 | 否 | 保留 |
| `publish-link` | 1838；1921 | `B:332,335` | src/dst → 硬链接不覆盖+目录 fsync | 集成经 backup | 否 | 保留（原子发布） |
| `replace-link` | 1848；1922 | `B:340` | src/dst → 临时硬链接+rename+目录 fsync | 集成经 backup | 否 | 保留（latest 切换） |
| `fsync` | 1864；1923 | `B:310` | 路径列表 → 逐个 fsync | 经 commit 注入覆盖 | 否 | 保留；M2 复核 `.sha256` 纳入清单 |
| `state-create` | 1712；1897-1911 | `B:164` | state/lock/gate-dir/set → 锁内 gate+原子写；非终态旧批次 exit 6 | StateTest 等 | 是 | 删除 |
| `state-read` | 1789 | `B:111`、`F:254` | state/lock → 全部字段 | 集成 | 是 | 删除 |
| `state-transition` | 1797 | `B:109` 封装多处、`F:507,670,708`、runbook:53 | from/to/nonce/set → 原子转 phase；不符 exit 3/4 | StateTest 272-301 | 是 | 删除（含 runbook 人工命令） |
| `state-update` | 1817 | `B:110` 封装、`F:301,469,641,721` | from/nonce/set → 原子更新 | 集成故障注入 | 是 | 删除 |
| `state-increment` | 1733；1912-1917 | `F:456` | watchdog_count/max → 锁内递增；耗尽 exit 5 | StateIncrementGateGuardTest | 是 | 删除 |
| `state-guard-recovery` | 1767；1918-1920 | `F:277` | state-dir/nonce → `guard=ok`；他批活跃 exit 6 | 同上 | 是 | 删除 |

小结：14 个保留/修改保留，6 个 state 子命令随自动接管整体删除，无待定项。删 state 段须保留 `_fsync_dir/_atomic_write`（1601-1626）与 `parse_kv_file`（66-102）。

## 3. manifest 字段消费矩阵

HEAD 仅生产 v2（`B:297-306`，写后 `B:309` 自校验、密文先发布 `B:332-334`、manifest 最后发布为提交点 `B:335-336`、latest 切换 `B:340`）；v1 生产者已删除，历史 `a48c70b:B:78-96`。解析唯一入口 `C:66-101`（严格 KV）+`C:104-166` 校验+`C:169-205` 已知键输出，未知键丢弃（176-182）但未知 `rows_*` 拒绝（174-175）。`scripts/backup-integrity.py`、`scripts/backup-retention.py` 是另一套清单/保留逻辑，不消费 shangqing manifest，同名概念易混淆。

| 字段 | 版本 | 生产者 | 消费者 | 必需 | 缺失/非法 | v3 风险 |
|---|---|---|---|---|---|---|
| `format` | v1/v2 | `B:297` | `C:105-107` 判版；`D:177-185` 经合成键分流；O/H/清理不读 | 是 | 未知→Fail code2，D exit2 不解密 | 最高：新解析器只加 v3 不改 D，`D:185,214,285,309,324` 的 `==2` 分支使 v3 落入 v1 路径，有锚可误报 passed |
| `batch_id` | v2 | `B:102,297` | `C:138-144` 格式且派生密文名；`D:184,227` 记录 | v2 是 | 缺失/非法→解析失败 | 命名派生三处写死，改名须同步 |
| `created_at` | v1/v2 | `B:297` UTC Z；v1 本地偏移 | `C:147-150` 仅 v2 验格式；O `156-170` 算年龄 >36h stale | 是 | C 缺失失败；O 缺失/非法 unavailable，未来时间钳 0 | O 不验 format；v3 须保持 RFC3339 与生成时刻语义 |
| `consistency` | v2 | `B:297` 写死 `write_paused` | 仅 `C:145-146` 字面校验 | v2 是 | 异值→解析失败 | v3 新语义绝不能沿用 v2 format；新解析器按版本分支校验 |
| `pause_started_at` | v2 | `B:233,298` | 仅格式校验，无时长/顺序判断 | v2 是 | 缺失/非 Z→失败 | v3 应删或改名；现无顺序校验 |
| `pause_ended_at` | v2 | `B:298` 写 manifest 时取时 | 仅格式校验 | v2 是 | 同上 | 现语义已不准：早于服务实际恢复（`B:311-313`） |
| `database_snapshot_at` | v2 | `B:273,298` | 仅格式校验 | v2 是 | 同上 | 近似值；v3 时间差语义须重定义取时点 |
| `uploads_archived_at` | v2 | `B:282-283,298` | 仅格式校验 | v2 是 | 同上 | 加密完成时刻不在 manifest |
| `database_backup` | v1/v2 | `B:299` | `C:119-121,141-142`；`D:187,223` 定位；清理引用集 `B:344,359` | 是 | 缺失解析失败；文件缺失 D exit1 | 清理按文件名派生删除不兼容改名 |
| `database_backup_bytes` | v1/v2 | `B:299` | `C:115,151-153`；`D:209-212,223-225`；`O:169` 展示 | 是 | O 非法→0 省略 | 0 可过校验靠 D 兜底 |
| `database_backup_sha256` | v1/v2 | `B:299` | `C:117,154-157`；`D:225` 三方比对；O 不外泄 | 是 | 大写/非 hex 失败 | sidecar 是 D 硬要求但 manifest 未声明 |
| `uploads_backup/_bytes/_sha256` | v1/v2 | `B:300` | 对称 db：`C:116,118,143-144`、`D:187,209,224,226`、`O:170` | 是 | 同 db | 同 db |
| `schema_ledger_count/applied/non_applied` | v2 | `C:1553-1555`、`B:301` | `C:158-163`；`D:286-290` 重采相等 | v2 是 | 不一致 D exit1 | v3 无暂停账本可变，须改语义 |
| `schema_ledger_digest` | v2 | `C:1556` 域串 v1 | `C:154-157`；`D:287-290` | v2 是 | 同上 | 域串/编码不可变 |
| `schema_table_inventory_sha256/table_count` | v2 | `C:1562-1564` | `C:164-165`；`D:287-290` | v2 是 | 同上 | 同上 |
| `schema_trigger_inventory_sha256` | v2 | `C:1568-1569` | `D:288-290` | v2 是 | 同上 | 同上 |
| `rows_<表>`×12 | v2 | `C:1446`、`B:302`；表集 `C:22-26` | `C:134,152`；`D:292-295` | v2 全必需 | 缺一失败；未知 rows 拒绝 | KEY_TABLES 增删即破坏兼容；v3 应版本化关键表集 |
| `cross_*`×3 | v2 | `C:1448-1456`、`B:302` | `C:134,152`；`D:292-295` 相等（不要求 0） | v2 是 | 缺失失败 | 未知 cross 静默丢弃，靠 format 门控 |
| `uploads_file/entry/total/inventory_sha256` | v2 | `C:233-255`、`B:282,303` | `C:132-133,151-157`；`D:214,310-312,324-329,340-341` | v2 是 | 不一致 D exit1；v1 无此四字段封顶 incomplete | 只证归档自洽不证 DB 引用齐全；域串不可变 |
| `retention_days` | v1/v2 生产 | `B:304` | `C:133` 仅 v2 必需；无消费者用其值，清理用当次环境值 | v2 是/v1 否 | v2 缺失失败 | 记录非策略；v3 per-batch 语义须新定义 |
| `off_machine_custody`/`age_identity` | v1/v2 生产 | `B:305-306` | 仅已知键，无人读 | 否 | 无影响 | 提示文本，不得当机外复制证据 |
| 机外锚 `manifest_sha256`（非字段） | — | `B:337-338,365` 打印人工记录 | `D:31,37-39,169-175` | 否（决定上限） | 无锚最高 incomplete exit3；不一致 exit1 | v3 字段变化须重记锚；旧锚对旧批次有效前提是不改写旧 manifest |

横切：H 消费零 manifest 字段（只看 `*.sql.age` mtime 与 failsafe marker），manifest/latest 损坏可被新密文 mtime 掩盖；O 只消费 latest 的 created_at+两 bytes 且不验 format/batch/consistency；保留清理只 grep 两密文字段名、其余靠文件名+mtime，第一循环对 v1 命名推导错误（延迟回收）。夹具：v2 全字段、v1 最小集、未知 format、重复/CR/BOM、文件名派生、前导零均有覆盖；无 v3 夹具、无 latest 切换失败夹具。

## 4. uploads 引用字段全量盘点

方法：全仓 grep `/uploads/`、上传入口、全部 model string/text/json 字段、schema/迁移/DTO/写入路径/测试。上传生产者仅三处（产品图、商家收款码、平台收款码），静态服务 `internal/router/router.go:79`。model/schema 无 avatar/logo/cover/banner/photo/attachment/file_path 类字段。

已确认：`store_products.image_url`（`internal/model/store.go:30`，绝对URL含 localhost 回落、相对路径、外部图三形态并存，服务层无校验）；`merchant_payment_configs.alipay_qr_code/wechat_qr_code`（`internal/model/merchant.go:68-69`，绝对URL为主、直填任意字符串可能；纠正任务书表名非 `merchants`）；`system_configs.config_value` 平台码两键（`internal/model/system.go:5-6`，绝对URL、直填可能，建议整列扫描不按 key 过滤）；`orders.items` JSON 内嵌 image_url 快照（`internal/model/order.go:53`，历史重复引用必须纳入，`order_items` 无图片列不扫）。

可能：`merchant_group_buy_links.destination_url` 及审计 before/after_state（现行域名白名单，提取须按 host 排除）；`merchant_payment_channels.notify_url`（无格式校验）；订阅人工审核两表 `evidence_reference`（自由填写）；`system_configs` 其他键自由文本。待核实：`audit_logs.detail`（现行白名单脱敏，历史行待核实）及长文本/JSON 类（announcements.body、support_tickets、AI 快照、campaign_postmortems、orders.customer_review/operation_logs、payment/refund raw_payload），靠 information_schema 清单外全字符列核对兜底，命中即判覆盖不全并登记，不预先硬编码。

形态小结：绝对URL 为主形态（规范化须剥 scheme/host，含 localhost/旧域名/旧IP）；相对路径仅产品图导入明确允许；外部URL 须与本机引用分开计数，不得记缺失。

## 5. 现存备份批次元数据清单

仓库内无现存备份：`git ls-files` 与工作树检索 `backup-manifest*.txt`/`*.sql.age`/`uploads-*.tar.age` 均为空，`.gitignore:37-41` 排除 backups 等。仅可确认命名规则：v2 三件套 `database-<batch>.sql.age`+`uploads-<batch>.tar.age`+`backup-manifest-<batch>.txt`（各带 `.sha256` sidecar）与 `backup-manifest-latest.txt` 硬链接；v1 为 `backup-manifest-<db基名>.txt`。服务器/机外实际批次数量、版本分布、latest 指向无法从仓库确认，不得推测，须另行授权只读列目录（仅文件名/版本）补齐。

## 6. 三项语义复核

### 6.1 manifest 已发布但 latest 切换失败

现状态：能记录、不能识别呈现、保护不完整。`B:340` 失败置 `latest_ok=0`，但先写 state PUBLISHED（342）、跑保留清理（344-362），最后才 alert 并 exit1（363）；告警仅落日志+journal，unit 无 OnFailure，无专类持久标记。state 与成功批次无区别；H 看新密文 mtime、O 看旧 latest 只知 stale、D 默认演练旧 latest 甚至可 passed，三方掩盖；replace-link rename 后 fsync 失败也报失败（`C:1853-1855`），无法区分未切换与已切换不确定。当轮新批次保留，但同轮清理可删过期旧 latest 密文使旧 latest 悬空；后续无未处置门禁，未切换批次最终被自动删除无人工记录。阶段归属：M1 定版语义，M2 实现持久标记/清理排除/重跑门禁/fsync 不确定判读，M3 巡检呈现，M4 注入验收，M5 runbook，M7 真实验证；不得推迟到 M3 后补保护。

### 6.2 SuccessExitStatus=3 与 OnFailure

漏报成立：`deploy/trial/shangqing-restore-drill.service:9-10` 设 `SuccessExitStatus=3`，incomplete exit3（`D:344-347`）被 systemd 视为成功，OnFailure 不触发。任务书同时要求保留 SuccessExitStatus=3、加 OnFailure、又把 drill_incomplete 列为告警来源，自相矛盾，M3 须补独立通道。现有记录已具备：`restore-drill-latest.txt` 三态（`D:18,64-69,137`）、observability 解析 incomplete（`O:206`，类型注释 55 未列，M3 补）；缺口在 healthcheck 不读演练结果。建议：保留 SuccessExitStatus=3，OnFailure 只承担 failed，incomplete 由 healthcheck 巡检结果文件以独立签名走 ALERT/webhook 去重通道，处理记录缺失/过期/commit-failed；验收含 exit3 后 OnFailure 未触发而 healthcheck 发出、去重、状态切换。

### 6.3 备份最小权限

代码事实：无专用备份账号创建/授权代码，全仓 CREATE USER/GRANT 仅演练一次性受限用户（`D:259-273` 精确校验）；导出账号来自应用 DSN（`B:71-77,275-277`），与应用共用，真实权限仓库不可见；管理账号默认 root（`B:21`、`D:15`），现行写暂停需 super_read_only 等高权限，演练需建删库/用户。M2 删除写暂停后备份侧 admin 需求消失，演练侧保留，须分开定版。任务书 SELECT+TRIGGER 为 M1 目标非现状。M7 须核实：真实 DSN/admin 账号与 SHOW GRANTS（脱敏）、专用备份账号存在性、应用账号是否超权、最小权限实测导出与期望值查询、演练 admin 收窄、切换失败路径。未核实前不得宣称已最小权限。

## 7. 未发现引用与无法确认事项

未发现：静态 failsafe unit、uninstall 脚本、前端 failsafe 消费、仓库现存备份、专用备份账号、healthcheck 演练结果消费、v3/latest 失败夹具。无法确认（须服务器只读或 M7）：实际批次清单与 latest 指向、真实账号权限、MySQL 版本与表引擎实际状态、告警 webhook 送达、systemd 真实语义、age 全链路。

## 8. 保留/修改/删除建议与 M1 阻断判定

保留：common 14 子命令、manifest v1/v2 解析、uploads 清单与安全解压、snapshot、原子发布/latest 切换、演练三态与 grants 校验、staging gate、静态 timer。修改：backup 主脚本（删武装/暂停/state）、parse-manifest 与期望值语义、backup/drill service（超时/OnFailure）、healthcheck 判读、install 清单、runbook。删除：failsafe 整文件、common 6 个 state 子命令、Go failsafe 消费、接管测试段、transient unit 创建。

**无阻止 M1 的依赖问题。** M1 须先定版：manifest v3 字段与 D 版本分流、已发布未切换状态语义、drill_incomplete 独立告警通道、备份账号最小权限目标、uploads 全量引用提取口径（含 orders.items 与整列 config_value）。删除边界可靠的前提是按 §1.6 顺序迁移并保留共用基础函数。
