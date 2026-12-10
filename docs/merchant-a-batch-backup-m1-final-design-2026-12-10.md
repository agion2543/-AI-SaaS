# A 批备份恢复机制路线 C：M1 最终技术方案

日期：2026-12-10。基线：M0 审计 `aafe88141ed2dc46fe6f97b24e556f483b2e573c`；依据架构决策与迁移任务书最终修订版。本文件只定版设计，未修改代码、unit、安装脚本，未连接服务器，未接触 age identity/密钥/`.env`，未执行真实备份、解密或恢复，未合并 main、未部署。M1 通过不等于 M2 获得授权；M2–M7 仍逐阶段单独授权。

修订记录：M1.1（2026-12-10）定向修订 orphan 语义、v3 passed 清单、mysqldump 权限、latest pending 意图记录、时间戳语义、硬链接快照约束；逐项记录见 `docs/merchant-a-batch-backup-m1-review-record-2026-12-10.md`。M1.1 仍只修订设计文档，不授权 M2。M1.2（2026-12-10）定向收口 pending 提前、非 InnoDB 前置门禁、对象可见性阻断项、3.3 同事务表述、机外锚判定、snapshot_window 能力边界；逐项记录见同一修订记录。M1.2 仍只修订设计文档，不授权 M2。M1.3（2026-12-10）定向修复第 4.2 节扫描兜底同秒批次误判：引入逐批次完成记录作为已完成判据，`created_at` 不再参与未处置判定；逐项记录见同一修订记录。M1.3 仍只修订设计文档，不授权 M2。M1.4（2026-12-10）定向复核完成记录前序链校验闭环：`previous_latest_*` 定位为审计信息、不承担顺序证明或完成判据；逐项记录见同一修订记录。M1.4 仍只修订设计文档，不授权 M2。M1.4 补充复核（2026-12-10）最小范围收口 previous 自引用：pending 与完成记录共用 previous 结构规则、禁止 `previous_latest_batch == batch_id`、崩溃恢复两判据互斥；逐项记录见同一修订记录。仍只修订设计文档，不授权 M2。

## 0. 定版结论

1. 新批次使用 manifest v3；解析器独立接受 v1、v2、v3，未知版本失败关闭。v1 最高 `incomplete`，v2 按写暂停旧语义，v3 按单事务快照加 uploads 硬链接快照语义演练。不得把 v3 伪装成 v2，不得改写旧 manifest 或旧机外锚。
2. 一致性顺序固定为：**先对 uploads 做硬链接快照，再做数据库单事务导出，最后从硬链接快照生成 tar**。硬链接快照冻结的是目录项集合；其后 live uploads 的删除、改名、替换（rename 覆盖）不影响快照 inode。数据库在快照之后引用新上传文件时，该文件不在本批 uploads 中，属可检测的时间差缺失，由演练全量引用比对判 `failed`，不得记 passed；备份侧另以引用预检（见 3.4）尽量在发布前发现。不得宣称 DB 与 uploads 同一时间点一致。
3. manifest 原子发布是批次提交点；latest 切换是其后的独立成功点。**manifest 发布之前**先持久化 pending 意图记录（含预期 manifest SHA-256）并 fsync，pending 成功才允许发布 manifest，manifest 发布成功才允许切换 latest，切换与目录 fsync 成功后先持久化逐批次完成记录（4.2），完成记录持久化成功后才清除 pending；任一中间异常保留 pending。正常完成批次以完成记录证明已完成，后续扫描不得凭 `created_at` 与 latest 相同或更晚将其误判为未处置。已发布未切换、以及 pending 已写但 manifest 未发布的批次均有 pending、持久状态、清理保护与重跑门禁，不自动删除、不被新批次掩盖。
4. 备份账号、演练管理账号、应用账号三者分离定版；仓库现状（备份借用应用 DSN、管理默认 root）不是目标状态，最小权限须 M7 实测后才可宣称。
5. `SuccessExitStatus=3` 保留，incomplete 不走 OnFailure，改由 healthcheck 巡检演练结果文件走独立告警签名；告警五层分别记录、分别宣称。
6. staging 四类互斥清理；明文与未知残留永不自动删除；`.sha256` sidecar 与 manifest 同属发布集，逐文件 fsync 加目录 fsync。

## 1. 最终架构

```text
backup.timer(每日03:17,Persistent) -> backup.service(oneshot,Restart=no,
  TimeoutStartSec=30min,TimeoutStopSec=2min,KillMode=control-group,
  OnFailure=shangqing-ops-alert@backup.service)
  顺序执行，任一步失败非零退出、不发布、不切 latest：
  1 互斥锁(与演练共用,flock -n,打开失败失败关闭)
  2 门禁: staging明文残留 / uploads快照残留 / latest未处置状态
  3 磁盘预检(见6.4)与配置/依赖/DSN实例核对(server_uuid记录比对)
  4 uploads硬链接快照 -> APP_DIR/.uploads-backup-snapshot-<batch>
  5 期望值采集(只读,对象清单+账本+关键表行数,见3.3) + 非InnoDB前置门禁(非零整批失败,不导出)
  6 mysqldump --single-transaction 等固定参数 -> staging明文 -> age密文
  7 从硬链接快照生成 uploads tar -> 清单哈希 -> age密文
  8 sidecar、manifest v3 自校验、逐文件fsync+staging目录fsync
  9 写 pending 意图记录(batch/预期manifest sha256/previous latest batch+sha256/记录时间)并fsync;失败则不发布
 10 publish-link 密文与sidecar,最后 publish-link manifest(提交点);任一失败保留pending人工待处置
 11 replace-link 切 latest -> 目录fsync -> 持久化完成记录并fsync目录 -> 清除pending并fsync目录;任一异常保留pending并专类告警
 12 分类清理 staging 与硬链接快照;保留清理(保护未切换批次)
drill.timer(每周日04:17,Persistent) -> restore-drill.service(保留超时/
  MemoryMax=512M/SuccessExitStatus=3,加Restart=no/OnFailure)
healthcheck.timer(5min) -> latest年龄/未切换批次/演练三态/告警送达巡检
人工: 看告警与健康状态 -> 查journal -> 按runbook处置 -> 手动重跑
```

不变量：备份不停止应用、不设置 `super_read_only`、不创建 transient unit、无 helper、无重试链；成功只由“退出码 0 且 manifest 已发布且 latest 已切换且完成记录已持久化且 pending 已清除”定义；批次已发布但 latest 未切换、pending 已写但 manifest 未发布、或 pending 残留均是独立的未处置状态，不是成功也不是普通失败。

## 2. manifest v3 字段规范

### 2.1 通用语法（v1/v2/v3 共用）

沿用现有严格 KV 解析（`shangqing-backup-common.py:66-101`）：纯 ASCII、LF 结尾、无 BOM/CR/NUL、无空行、无首尾空白、键唯一、值非空、文件上限 64KiB、单行上限 512 字节。数值字段为规范十进制无前导零（`0` 本身除外）、上限 10^15；SHA-256 为 64 位小写 hex；时间戳为 UTC RFC3339 秒级 `YYYY-MM-DDTHH:MM:SSZ`。未知键：v1/v2 维持现状（字符集校验后丢弃，未知 `rows_*` 拒绝）；**v3 未知键一律拒绝**（新格式从严，避免字段语义漂移被静默吞掉）。`format` 不是三个已知值之一时解析退出码 2，演练在解密前失败关闭。

### 2.2 v3 字段表

`format=shangqing-backup-manifest-v3`。下表“必填”指生产者必须写入且解析器必须校验；缺失或非法一律解析失败，不降级。

| 字段 | 类型/取值 | 必填 | 语义与校验 |
|---|---|---|---|
| `format` | 字面量 v3 | 是 | 版本分流唯一依据 |
| `batch_id` | `[A-Za-z0-9][A-Za-z0-9-]{7,63}` | 是 | 派生两密文文件名，规则同 v2 |
| `created_at` | UTC 时间戳 | 是 | manifest 生成时刻；latest 年龄以此为准 |
| `consistency` | 字面量 `single_transaction_hardlink_snapshot` | 是 | 与 v2 `write_paused` 严格区分，异值拒绝 |
| `uploads_snapshot_completed_at` | UTC 时间戳 | 是 | 硬链接快照全部目录项链接完成时刻（M1.1 改名，旧名未实现不得使用） |
| `database_dump_started_at` | UTC 时间戳 | 是 | mysqldump 进程启动前时刻；真实一致性快照在此之后建立，准确时刻不可得，不得称精确快照时间（见 3.2） |
| `uploads_archived_at` | UTC 时间戳 | 是 | tar 生成完成时刻 |
| `snapshot_window_seconds` | 规范整数 | 是 | `database_dump_started_at - uploads_snapshot_completed_at` 的秒数（非绝对值，生产顺序保证非负），生产者计算、解析器复算校验相等；上限 3600，记录的下界超限拒绝发布。它是真实 DB 快照与 uploads 快照时间差的**下界**，不是实际 skew；下界 ≤3600 不能证明真实时间差 ≤3600，该阈值不是实际 skew 的硬上限（见 3.2/3.6） |
| `database_backup` / `uploads_backup` | 派生文件名 | 是 | 同 v2 派生规则 |
| `database_backup_bytes` / `uploads_backup_bytes` | 规范整数 >0 | 是 | v3 拒绝 0（v2 现状 0 可过校验靠演练兜底，v3 收紧） |
| `database_backup_sha256` / `uploads_backup_sha256` | sha256 hex | 是 | 密文哈希；sidecar 必须与之一致 |
| `dump_parameters_sha256` | sha256 hex | 是 | 固定 mysqldump 参数清单（3.2）的规范化摘要，参数变更即摘要变化，演练只记录不比对预期值 |
| `schema_ledger_count` / `schema_applied_count` / `schema_non_applied_count` | 规范整数 | 是 | 同 v2：non_applied=0、ledger=applied、applied>0 |
| `schema_ledger_digest` | sha256 hex | 是 | 域串 `shangqing-schema-ledger-v1` 不变 |
| `schema_table_inventory_sha256` / `table_count` | sha256 hex / 整数>0 | 是 | 域串不变；表清单含引擎与排序规则 |
| `schema_trigger_inventory_sha256` | sha256 hex | 是 | 域串不变 |
| `key_tables_version` | 规范整数，首版 `1` | 是 | 关键表集版本（见 2.4）；未知版本解析拒绝 |
| `rows_<表>` ×12 | 规范整数 | 是 | 表集同现 `KEY_TABLES`；未知 `rows_*` 拒绝。语义为导出前期望值采集值，纯报告项（见 2.5/3.3） |
| `cross_*` ×3 | 规范整数 | 是 | 同 v2 字段；未知 `cross_*` 在 v3 拒绝（v2 现状静默丢弃，v3 收紧）。纯报告项（见 2.5/3.3） |
| `orphan_total` | 规范整数（可非 0） | 是 | 导出前采集的 13 类 orphan 合计（定义见 3.3）；纯报告项，不阻断生产发布、不决定演练 passed（见 2.5） |
| `uploads_file_count` / `uploads_entry_count` / `uploads_total_bytes` / `uploads_inventory_sha256` | 整数/sha256 | 是 | 同 v2；清单域串 `shangqing-uploads-inventory-v1` 不变 |
| `retention_days` | 规范整数 | 是 | 记录本批生产时配置；清理仍用当次配置，语义同 v2 |
| `off_machine_custody` / `age_identity` | 固定提示文本 | 是 | 同 v2；仅提示，不得当机外复制证据 |

v3 删除字段：`pause_started_at`、`pause_ended_at`（出现即未知键拒绝）。`created_at` 必须不早于其余三个时间戳，解析器校验顺序；`uploads_snapshot_completed_at <= database_dump_started_at <= uploads_archived_at` 为生产顺序，解析器校验该顺序，逆序拒绝。旧字段名 `uploads_snapshot_at`、`database_snapshot_at`、`snapshot_skew_seconds` 在 v3 中属未知键，出现即拒绝。

### 2.3 版本分流与演练流程

解析器 `parse-manifest` 输出合成键 `manifest_version=1|2|3`。演练必须按版本显式分流，禁止以 `==2` 的 else 落入 v1 路径（M0 已指出此风险）：

- v1：现行流程，最高 `incomplete`；无 uploads 清单字段，用默认限额；不做引用全量比对（无清单可比），detail 标注 `references=not_checked_v1`。
- v2：现行流程（期望值精确相等、uploads 三方比对）；新增引用全量比对（3.5）同样适用，缺失判 failed。
- v3：按 2.5 passed 清单判定；uploads 三方比对；引用全量比对；`snapshot_window_seconds` 写入演练 detail。
- 未知版本：解析退出码 2，演练 `failed`、不解密、不建隔离库。

机外锚判定（M1.2 定版，三种情况不得混淆）：锚是 manifest 文件本身的 SHA-256，与版本无关。无机外锚：`incomplete`（不因此 failed）；有机外锚且匹配：继续其余检查；有机外锚但不匹配：`failed` 且不解密。旧批次锚对旧 manifest 有效，前提是不改写旧文件；新批次须重新记录锚。latest 可指向任一版本；healthcheck 与 observability 按 `created_at` 判年龄，不依赖版本，但必须校验 format 为已知三值之一，否则报 unavailable/告警，不得只读 `created_at` 就报 available（修正 M0 指出的现行掩盖面）。

### 2.4 schema 账本、关键表与清单语义

账本/表/触发器清单的采集 SQL 与摘要域串沿用现实现（common `expectation_sql`/`summarize_expectations`），保证 v2/v3 摘要可比。关键表集版本化：`key_tables_version=1` 对应现 12 表；增删关键表必须升版本并同步解析器与演练，旧版本 manifest 仍按其版本表集校验。uploads 清单四字段语义与域串不变，v3 清单来自硬链接快照而非 live 目录，manifest 不另加字段区分，靠 `consistency` 值区分。

### 2.5 v3 passed 判定清单（M1.1 定版，唯一判据）

本节是 v3 演练结果的唯一判定标准；2.2、3.3、3.5、9.1 与本节冲突时以本节为准。判定优先级：任一 failed 条件成立即 `failed`；否则任一 incomplete 条件成立即 `incomplete`；否则全部硬门槛满足才 `passed`。报告项不升级、不降级结果。

| 类别 | 检查项 | 判定 |
|---|---|---|
| 必须精确相等（硬门槛） | manifest 字段/版本/未知键校验；两密文 bytes、sha256 与 manifest、sidecar 三方一致；有机外锚时其值与 manifest 文件 sha256 一致（无锚不属本行，见 incomplete 条件）；schema 账本 count/applied/digest、表清单摘要、`table_count`、触发器清单摘要（隔离库重采 vs manifest）；uploads 清单四字段三方比对（manifest、tar 清单、解压树）；dump 静态核对：`CREATE TABLE` 计数与 `table_count` 相等、dump 完整结束标记存在 | 任一不等即 failed；本行所列文件/字段缺失即 failed，唯机外锚缺失例外（incomplete，见下） |
| 必须为零（硬门槛） | `schema_non_applied_count`（manifest 与隔离库）；隔离库 `object_views/object_routines/object_events`；引用缺失数、无效引用数、tar 异常条目数；演练残留资源数（清理失败） | 任一非零即 failed |
| 覆盖率/完整性（硬门槛） | 引用扫描覆盖率 100%（清单内列全扫、清单外字符/文本/JSON 列兜底命中为 0）；引用集合 ⊆ 文件集合；隔离库导入成功且关键表全部存在 | 覆盖 <100% 最高 incomplete；无机外锚最高 incomplete（不 failed）；有机外锚但不匹配 failed；导入失败、关键表缺失、引用缺失为 failed |
| 纯报告项 | `rows_*`、`cross_*`、`orphan_total` 及隔离库重采的对应值与差值、13 类 orphan 明细；外部 URL 计数、孤儿文件计数、查询串剥离计数；`snapshot_window_seconds`；`dump_parameters_sha256` | 只写入 detail 供人工判读；数值大小与差值不影响 passed/incomplete/failed |
| incomplete 条件 | v1 批次；无机外锚；引用扫描失败/超时/截断/列不存在/清单外命中（覆盖不全） | 最高 incomplete，detail 报告覆盖率与未检查范围 |
| failed 条件 | 未知 manifest 版本或字段非法；锚不一致；哈希/清单/对象清单不等；导入失败；引用缺失/无效；异常条目；对象非零；清理失败；解密失败 | failed，不解密或不继续的情形按各节规定 |

特别定版：`rows_*`、`cross_*`、`orphan_total` 在 v3 中全部是纯报告项。理由：三者采集于导出之前、与导出快照不同事务，窗口内正常写入即可造成差值；orphan 是源数据质量问题，忠实恢复含 orphan 的数据仍是成功备份。完整性证明由对象清单精确相等、dump 静态核对、导入成功、引用全量比对与哈希/锚承担（见 9.1）。v2 旧批次维持旧语义（行数/cross 精确相等、orphan 必须为 0），不因本节放宽。

## 3. 数据库与 uploads 一致性设计

### 3.1 uploads 硬链接快照

- 快照根：`$APP_DIR/.uploads-backup-snapshot-<batch_id>`，与 `$APP_DIR/uploads` 同文件系统（创建前 `stat` 比对 device id，不同则整批失败并告警，不降级为普通复制）。不在 uploads 目录内，静态服务不可达。
- 创建：逐目录建目录（0700）、逐文件 `link(2)`；拒绝软链接、特殊文件、非 UTF-8 路径（沿用 `inventory_dir` 校验）；任一失败整批失败。快照全部链接完成时刻记 `uploads_snapshot_completed_at`。
- 语义边界（如实定版）：硬链接冻结目录项与 inode。快照后 live 侧删除、改名、rename 替换不影响快照；**原地覆写同一 inode 会影响快照内容**。仓库现有上传路径均为新随机文件名创建（产品图）或临时文件 rename 落位（商家/平台收款码），无原地覆写已引用文件的代码路径；但外部进程或人工原地改写不在保证内，runbook 明示禁止。快照期间正在写入的新文件可能以部分内容被链接；该文件在 DB 快照时尚未被引用（引用写入发生在上传完成之后），tar 中出现部分内容只产生孤儿文件，不产生引用缺失。
- 实现约束（M1.1 定版，理论硬链接语义不等于实现安全）：遍历必须以目录 fd 为基准逐级 `openat`，目录以 `O_DIRECTORY|O_NOFOLLOW` 打开并 `fstat` 确认类型与 device；条目以 `fstatat(..., AT_SYMLINK_NOFOLLOW)` 检查，软链接、FIFO、socket、设备等特殊文件一律拒绝整批失败，禁止跟随软链接、禁止以路径字符串递归遍历后另行打开（TOCTOU）。普通文件链接前记录 `(st_dev, st_ino, st_size)` 且要求 `st_nlink==1`（预先多链接文件与 uploads 外 inode 共享，原地覆写风险不可控，拒绝）；以 `linkat(src_dir_fd, name, dst_dir_fd, name, 0)` 链接后对快照条目 `fstatat` 复核 `(st_dev, st_ino)` 与检查对象一致且 `st_nlink==2`，不一致即整批失败并按明文残留类保留快照待人工确认，不得静默跳过或重试掩盖。目录遍历期间条目消失、类型变化、目录 inode 变化均整批失败；遍历后新出现的文件不入快照（由引用预检/演练比对兜底，见 3.4/3.5）。快照目录 0700、属主为备份运行账号；tar 生成前对快照树复跑清单校验（无软链接/特殊文件、与清单一致），不一致整批失败。文件名非 UTF-8、含控制字符或超长沿用清单校验拒绝。
- 清理：批次结束（成功或失败）按 6.2 分类清理；进程被杀残留的快照目录由下一批门禁阻断并告警，人工确认无备份进程后删除（内容为公开图片的硬链接，删除不影响 live 文件，但仍须人工确认批次归属，禁止自动删除未知快照目录）。

### 3.2 数据库导出

固定参数清单（M2 写入 `backup-mysql.sh` 并加断言测试，变更须修订本节）：

```text
mysqldump -h <host> -P <port> -u <backup_user>
  --default-character-set=utf8mb4
  --single-transaction --quick --no-tablespaces
  --triggers
  --set-gtid-purged=OFF
  <db_name>
```

相对现状：新增 `--quick`、`--no-tablespaces`，**删除 `--routines`**（M1.1 定版，理由见第 5 节：例程非零即整批作废的政策下，`--routines` 在 MySQL 8.0 要求全局 `SELECT`，与最小权限冲突且无收益）。不加 `--events`（与期望值拒绝事件非零一致）、`--lock-tables`、`--flush-logs`、`--master-data`、`--hex-blob`、`--column-statistics`。删除 `--routines` 后例程竞态由双重核对兜底：导出前期望值 `object_routines=0` 且导出后复采对象计数仍为 0、dump 静态扫描无 `CREATE PROCEDURE/FUNCTION`，任一不满足整批作废不发布；视图同理（`object_views` 前后为 0、dump 无 `CREATE VIEW`），事件同理。`database_dump_started_at` 取 mysqldump 进程启动前时刻；真实一致性快照在导出开始后的某时刻建立，准确时刻不可得，该时间戳只是快照时点的**下界**，manifest 与 runbook 不得称其为精确快照时间。`snapshot_window_seconds` 因此是 uploads 快照与 DB 快照真实时间差的下界，不是精确差值：窗口内新引用缺失的风险窗口只会比该值大，判读时按此方向理解。3600 秒限制只能保证记录的下界不超过阈值，不能证明真实时间差一定不超过 3600 秒；manifest、detail、runbook 禁止将其描述为实际 skew 的硬上限或已证明的时间差上限。导出期间 DDL 会使导出失败或不一致：整批失败不发布，runbook 明示备份窗口禁止 DDL 与 schema 迁移。**非 InnoDB 生产前置门禁（M1.2 定版）**：mysqldump 之前必须查询目标库全部业务表存储引擎（`information_schema.TABLES`，`TABLE_TYPE='BASE TABLE'`，统计 `ENGINE` 非 `InnoDB` 或为空的表数）；非 InnoDB 数量非零即整批失败，不执行导出、不发布 manifest、不切 latest，并记录失败事件（表名清单只入 journal/detail，不入告警正文）。查询本身失败同样整批失败。不得只依赖 M7 人工检查或演练发现。视图/例程/事件非零由期望值校验整批作废（3.3），不降级发布；若 M7 核对发现此类对象常态存在，路线 C 定时备份不成立，改人工维护窗口备份，不恢复自动接管。

### 3.3 期望值新语义

采集时点：硬链接快照后、mysqldump 前，单连接只读采集一次（取消双采相等）。字段去向：

- 对象清单类（账本计数/摘要、表清单、触发器清单、table_count）：写入 manifest，演练隔离库重采后**精确相等**才可 passed。无写暂停时备份窗口内 DDL/迁移会使清单与导出不一致，演练判 failed 属预期保护。
- 关键表行数与 cross 计数：写入 manifest，纯报告项（2.5）。理由：行数来自导出前采集，导出快照在其后，窗口内正常写入会使两者不等，不得作精确判据。
- **最终语义（M1.2 定版，删除旧同事务表述）**：`rows_*`、`cross_*`、`orphan_total` 是导出前采集的报告值，不代表 mysqldump 实际事务快照的精确行数，不参与 v3 passed 判定；隔离库重采结果与差值仅写入 detail。期望值采集与导出不要求、也不宣称共享同一一致性快照。完整性判定由对象清单精确相等、dump 静态核对、隔离导入成功、引用全量比对与哈希/机外锚承担（2.5）。此语义只适用于 v3；v2 旧批次仍按精确相等与 orphan 为零演练。M6 审查须复核实现未把报告项写成 passed 判据。
- orphan 统一定义（M1.1）：13 类为 `orphan_stores_merchant`、`orphan_products_store`、`orphan_orders_merchant`、`orphan_orders_store`、`orphan_orders_user`、`orphan_items_order`、`orphan_items_product`、`orphan_payments_order`、`orphan_refunds_order`、`orphan_refunds_merchant`、`orphan_refunds_store`、`orphan_customers_merchant`、`orphan_users_merchant`，定义沿用现 `expectation_sql` 的 LEFT JOIN 计数（子表外键非空但父行不存在）。采集时点：生产侧为 uploads 快照后、mysqldump 前的期望值采集（与导出快照不同事务）；演练侧为隔离库导入后重采。`orphan_total` 为生产侧 13 类之和写入 manifest。门禁归属：生产发布门禁不含 orphan（非零照常发布，detail/health 可见数据质量提示）；隔离恢复门禁不含 orphan（重采非零或与 manifest 不等均不判 failed/incomplete）；纯报告项。
- `object_views/routines/events` 非零：生产者导出前与导出后复采任一非零均整批作废不发布；演练侧隔离库非零判 failed。对象计数可见性受账号权限影响，见第 5 节未决项。`schema_non_applied_count` 非零、`schema_applied_count=0`：同整批作废。

### 3.4 引用预检（备份侧，发布前）

目的：在发布前发现“DB 已引用但不在快照中”的文件，避免发布注定演练 failed 的批次。方法：导出完成后、加密前，从明文 dump 中提取 `/uploads/` 引用集合（提取规则同 3.5，作用于 dump 文本中的字符串字面量，须处理 MySQL 转义；提取不完整时预检结果记 `unknown` 并整批失败，不发布）。与快照清单集合比对：缺失数为 0 才继续；缺失 >0 整批失败、告警 `backup_reference_missing`、不发布，人工处置后重跑。预检是发布门禁不是完整性证明：dump 文本提取可能漏掉编码形态，演练侧隔离库全量比对（3.5）仍是最终判据。预检提取逻辑与演练提取逻辑共用同一规范化函数与测试夹具。

### 3.5 引用全量比对（演练侧）

- 扫描列清单（定版，M2 硬编码并以 information_schema 兜底核对）：已确认列 `store_products.image_url`、`merchant_payment_configs.alipay_qr_code`、`merchant_payment_configs.wechat_qr_code`、`system_configs.config_value`（整列扫描，不按 key 过滤）、`orders.items`（JSON 内 `image_url` 快照，解析 JSON 后取该键，JSON 解析失败的行计入无效引用）。可能列一并纳入扫描：`merchant_group_buy_links.destination_url` 及其审计 `before_state/after_state`、`merchant_payment_channels.notify_url`、两张订阅人工审核表 `evidence_reference`。兜底：以 `information_schema.COLUMNS` 列出隔离库全部字符/文本/JSON 列，清单外列逐列查 `LIKE '%/uploads/%'` 命中计数；任一清单外命中即覆盖不全，最高 `incomplete` 并登记列名，待修订清单后重演练。长文本类（announcements.body、support_tickets、AI 快照、campaign_postmortems、orders.customer_review/operation_logs、payment/refund raw_payload、audit_logs.detail）不预先硬编码，靠兜底命中机制发现。
- 提取：清单内每列全表扫描取含 `/uploads/` 的值；`orders.items` 逐行 JSON 解析取 `image_url`。扫描失败、超时、结果截断、列不存在（schema 漂移）均记覆盖不全，最高 `incomplete`，报告已扫描列数/清单列数与未检查范围。禁止 LIMIT 抽样；代码中不得存在截断提取路径。
- 分类与规范化：值分三类——本机相对路径（`/uploads/...`）、本机绝对 URL（`http(s)://<任意host>/uploads/...`，含 localhost/旧域名/旧 IP，剥 scheme/host 后取路径）、外部 URL（路径不含 `/uploads/` 段，或 host 为已知外部且路径非本机形态；外部计数单列，不记缺失）。含 `/uploads/` 但无法归入前两类的计入无效引用。规范化：percent-decode 一次；拒绝含 `..` 段、NUL、反斜杠、控制字符、解码后仍含 `%2e/%2f/%5c`（二次编码）的值，计无效引用；大小写敏感不折叠；查询串与 fragment 剥离后比对并计数报告。重复引用去重比对，报告引用总行数与唯一路径数。
- 文件侧集合：解压树清单相对路径加 `/uploads/` 前缀；软链接与特殊条目计异常条目且不跟随（沿用现有 tar 清单语义）。
- 判定：引用集合 ⊆ 文件集合、无效引用=0、异常条目=0、覆盖率 100%，才可 passed。缺失阈值 0：任一缺失或无效引用判 `failed`，detail 含计数与缺失路径的 SHA-256 前 12 位清单（不输出完整业务路径到告警）。历史无效路径同判 failed；白名单只能经修订本文件新增，运行时不得临时放行。孤儿文件只报告计数。v3 批次另报告 `snapshot_window_seconds`（真实时间差下界）与缺失是否可能落在时间差窗口内，供人工判读，但不改变判定。

### 3.6 时间差风险定版

可接受范围：图片类静态文件，DB 快照晚于 uploads 快照的窗口内新引用文件可能缺失，预检（3.4）使此类批次不发布、人工重跑即可消除；已发布批次经演练全量比对证明引用齐全。不可接受并须走人工维护窗口的情形：需要 DB 与文件同一瞬间强一致、uploads 存在原地覆写流程、硬链接快照不可用（跨文件系统且无法调整目录布局）。恢复时 runbook 要求核对 `snapshot_window_seconds`（真实时间差下界，非硬上限）与演练 detail 后人工决定接受或换批次，不得以该值 ≤3600 宣称真实时间差已证明 ≤3600 秒。


## 4. latest 发布状态机

### 4.1 状态定义

| 状态 | 定义 | 退出码 | latest | 告警 |
|---|---|---|---|---|
| 批次未发布 | pending 持久化之前任一步失败（含 pending 写入/fsync 失败，此时禁止发布 manifest） | 非零 | 不变 | `backup_failed` |
| pending 已写、manifest 未发布 | pending 持久化成功后，密文/sidecar/manifest 发布任一步失败、fsync 失败或进程被杀 | 非零 | 不变 | `latest_switch_failed` 专类（人工待处置，不自动删 pending 与已发布密文） |
| 已切换、完成记录未持久化 | latest 已切换且目录 fsync 成功，但完成记录写入/fsync 失败或进程被杀 | 非零 | 指向本批 | `latest_switch_uncertain` 专类（pending 保留，人工核对后补记完成记录） |
| 批次已发布、任务完成 | manifest 发布、latest 切换、完成记录持久化、pending 清除均成功且清理无致命失败 | 0 | 指向本批 | 无；后续 latest 前进后本批凭完成记录仍判已完成，与 `created_at` 无关 |
| 已发布未切换（确定） | manifest 发布成功，replace-link 明确失败（rename 未发生） | 非零 | 保持旧值 | `latest_switch_failed` 专类 |
| 已发布未切换（不确定） | rename 已发生但目录 fsync 失败，或进程在切换中被杀，无法确认 latest 实际指向 | 非零 | 不确定，人工核对 | `latest_switch_uncertain` 专类 |
| 人工待处置 | 上两状态写入持久状态文件后，至人工处置完成前 | 后续批次被门禁阻断（非零） | 不自动前进 | healthcheck 持续报告 |

清理失败（staging 临时密文、快照目录）不改变已发布事实：latest 已切换且完成记录已持久化时退出码非零并告警 `backup_cleanup_failed`，批次仍为已发布有效备份；不得因清理失败回滚 latest、删除批次或删除完成记录。完成记录本身写入失败不属清理失败，按上表未处置状态处理，不得误报成功。

### 4.2 持久状态与门禁

- pending 意图记录（M1.2 定版，主证据）：`$BACKUP_DIR/backup-latest-pending.txt`，与 latest 同目录。KV 格式（`batch_id`、`manifest_sha256` 为 staging 中已定版 manifest 的预期 SHA-256、`previous_latest_batch` 或 `none`、`previous_latest_sha256` 或 `none`、`recorded_at`），权限 600。**previous 结构规则（pending 与完成记录共用，M1.4 补充定版）**：`previous_latest_batch=none` 时 `previous_latest_sha256` 必须为 `none`；previous 为真实批次时，batch 须通过与 manifest `batch_id` 相同的格式校验、SHA 必须为 64 位小写十六进制，且 `previous_latest_batch` 必须不同于本记录 `batch_id`；禁止一项为 `none`、另一项为真实值。生成 pending 前须先校验本规则（即切换前 latest batch 若与新 `batch_id` 相同属 batch 碰撞，整批失败、不得写 pending、不得发布）；已存在的 pending 或完成记录违反本规则（自引用、配对错误、格式错误）一律判状态无效/未处置并失败关闭：保留 pending 与既有完成记录原样，门禁阻断、专类告警、人工处置，不得自动清除 pending、覆盖或删除完成记录、自动补写任何记录。顺序固定：staging 内 manifest 内容定版并算出预期 SHA-256 后、**任何 publish-link 之前**，以临时文件写全、fsync 文件、rename 到 pending 名、fsync backup 目录；pending 持久化成功才允许发布密文、sidecar 与 manifest，manifest 发布成功才允许 replace-link 切 latest，切换后 fsync backup 目录成功才允许写完成记录，完成记录持久化成功后才删除 pending 并再次 fsync 目录。pending 写入或 fsync 失败：禁止发布 manifest、禁止切换 latest，整批失败告警。pending 已写但密文/sidecar/manifest 发布失败、发布中 fsync 失败或进程被 SIGKILL：保留 pending，进入人工待处置，不自动删除 pending、已发布密文或 staging 证据，latest 不变，重跑被门禁阻断。manifest 已发布但 latest rename 明确失败、rename 后目录 fsync 失败、切换中被杀、完成记录写入/fsync 失败、pending 删除失败：任一情形 pending 保留，退出码非零，不得报成功。pending 存在（无论可否解析）即未处置，healthcheck 与备份门禁必须检出；不得以状态文件不存在为由忽略 pending。崩溃窗口逐项：pending rename 前被杀则 pending 不存在且 manifest 未发布（无未处置批次，staging 按明文类门禁处置）；pending rename 后、目录 fsync 前被杀则 pending 可能存在或不存在，但 manifest 尚未发布，不存在已发布未切换批次，pending 若存在按人工待处置；manifest publish-link 后被杀则 pending 必已持久化（顺序保证），未切换批次必可检出；latest rename 后、完成记录持久化前被杀则 pending 仍在且完成记录不存在或未确认持久化，按恢复顺序判定为已切换但完成未证明，人工待处置；完成记录持久化后、pending 删除前被杀则 pending 与完成记录并存，仍属未处置，人工核对三者一致后才可清除 pending，不得自动清除。
- 状态文件（次级摘要）：`$OPS_STATE_DIR/backup-latest-unresolved.txt`，KV 格式（`batch_id`、`manifest_sha256`、`state=switch_failed|switch_uncertain`、`recorded_at`、`previous_latest_batch`），原子写加 fsync，权限 600。写入失败时 pending 仍在（失败路径不清除 pending），退出码非零、journal 与本机 alert log 记录，不得静默。成功路径不依赖状态文件：完成记录持久化且 pending 清除成功才切换闭环。
- 完成记录（M1.3 定版，已完成判据）：`$BACKUP_DIR/backup-batch-completed-<batch_id>.txt`，与 manifest、pending、latest 同目录同文件系统，逐批次一份、不可变。严格 KV（沿用 2.1 语法，权限 600）：`format=shangqing-backup-batch-completed-v1`、`batch_id`、`manifest_sha256`、`previous_latest_batch` 或 `none`、`previous_latest_sha256` 或 `none`、`completed_at`（UTC RFC3339 秒级）。写入顺序固定：latest replace-link 成功且 backup 目录 fsync 成功之后，以同目录临时文件写全、fsync 文件、publish-link（硬链接不覆盖，目标已存在即失败）到完成记录名、fsync backup 目录；全部成功后才允许删除 pending 并 fsync 目录。完成记录内容取自 pending（batch、预期 manifest SHA-256、previous 两字段），写入前须按共用规则复核 pending 的 previous 结构（自引用/配对/格式错误禁止写完成记录、保留 pending 人工升级），并复核 latest 实际指向的 manifest batch 与实际 SHA-256 与 pending 一致，不一致禁止写完成记录、保留 pending 人工升级。完成记录写入、publish-link 或任一 fsync 失败：保留 pending、退出码非零、专类告警，不得误报成功、不得删除或覆盖已出现的完成记录文件（其持久化状态不确定，人工核对）。有效完成记录的判定（M1.4 定版）：文件可严格解析、文件名 batch 与字段 `batch_id` 一致、字段 `manifest_sha256` 与该批次已发布 manifest 文件实际 SHA-256 一致、previous 两字段结构合法（按上条共用规则：同为 `none`，或 batch 格式合法、SHA 为 64 位小写十六进制且 `previous_latest_batch != batch_id`；一为 `none` 一非 `none`、自引用或格式错误即结构无效）；任一不满足即无效，按未处置处理。普通日志、journal、`created_at`、文件存在本身均不是完成证据。**previous 两字段只是审计信息**：记录本批切换前 latest 的快照，供人工追溯与 pending 崩溃恢复时判定 latest 是否已切换（见恢复顺序），不承担批次顺序证明，previous 指向哪个批次、其 SHA 与现存前序 manifest 是否相符、链是否完整均不参与完成记录有效性与未处置判定；唯一例外是结构合法性本身（配对、格式、非自引用）作为记录可解析判定的组成部分——这是单条记录的自洽校验，不校验前序批次的存在、完成状态或链关系，不重新引入前序链校验。扫描不得遍历前序链：前序批次缺失、已被保留回收、前序完成记录缺失、previous SHA 与现存前序 manifest 不符、链断裂或不同批次间成环，均不使本批完成记录失效（本批 previous 指向自身不是链形态问题，而是结构无效，按上条判未处置）、不判未处置、不阻断备份；其中 previous SHA 与现存前序 manifest 不符仅作审计异常报告（healthcheck detail/journal，不触发 `backup:latest-unresolved`），供人工事后核查。理由：顺序证明需永久保留全部历史 manifest/完成记录才能验证，与保留回收冲突；人工回切 latest 后链必然分叉，以链判完成会否定已完成历史批次。不引入单调序号计数器（同理，且新增崩溃/复用窗口）。批次是否完成只由自身有效完成记录证明，先后关系不作任何门禁判据。例外仅限 pending 并存时：完成记录 previous 与 pending previous 不一致属三者不一致，仍按状态不确定失败关闭（校验对象是 pending 与完成记录的一致性，不是前序链本身）。`batch_id` 含时间戳与随机后缀，唯一性不依赖时间：同秒两批次 batch 不同，完成记录逐批独立；batch 碰撞时 manifest publish-link 不覆盖而整批失败、pending 保留，不会覆盖既有完成记录。
- 恢复顺序与判定：人工/ healthcheck 先看 pending，再看 latest 实际指向的 manifest 及其 sha256，最后看状态文件。先看 pending，再看 latest 实际指向及其 SHA-256，再看 pending 批次的完成记录，最后看状态文件。两判据必须互斥（M1.4 补充定版）：判据一 latest 实际指向的 batch 与实际 SHA-256 与 pending 的 `batch_id/manifest_sha256` 均一致，表示切换已发生；判据二 latest 实际指向的 batch 与实际 SHA-256 与 pending 的 `previous_latest_batch/previous_latest_sha256` 均一致（previous 为 `none/none` 时以 latest 不存在为一致），表示切换未发生。previous 结构规则保证两判据的 batch 不同（或 previous 为 none），正常情况下不可能同时成立；若两者同时匹配、均不匹配、pending previous 结构无效或 latest/pending 任一无法解析，一律判状态不确定、人工处置，不得采信任一判据、不得自动清 pending 或补写完成记录。判据一成立时：此时完成记录有效且与 pending 一致为“已完成、pending 待人工清除”，完成记录缺失为“已切换、完成未证明”，完成记录无效或与 pending 不一致为状态不确定；后两类均人工待处置，禁止自动补写完成记录或自动清 pending（人工核对后按 4.3 补记或处置）。判据二成立时表示切换未发生（此处 previous 是 pending 记录的切换前快照，用于崩溃恢复二分判定，不校验前序批次的完成记录或链完整性）（再核对 pending 批次 manifest 是否已发布：已发布为已发布未切换，未发布为 pending 已写未发布；此情形若该批次完成记录已存在，与顺序矛盾，判状态不确定）。已发布 manifest 的实际 SHA-256 与 pending 预期不一致同样表示状态不确定，停止自动处置、人工升级。无 pending 时，批次完成与否只看有效完成记录（或处置记录、历史基线记录，见下），不看 latest 指向与时间戳。清理与保留回收在 pending 存在期间保护 pending 指向批次与 previous 批次。
- 兜底检出（M1.3 修订，`created_at` 不参与判定）：healthcheck 与备份门禁扫描 backup 目录中全部 `backup-manifest-<batch>.txt` 并严格解析。latest 指向的 v3 批次本身无有效完成记录且无对应 pending 时同样判未处置（完成记录被删或人工切换未补记不得靠成为 latest 掩盖；v1/v2 latest 按历史基线判定）。候选未处置批次为：batch 不同于 latest，且无有效完成记录，且无有效人工处置记录（4.3），且不在历史基线记录内（见下）的批次——不比较 `created_at` 与 latest 的先后或相等关系。由此同秒生成的 A、B 两正常批次在 B 切换为 latest 后，A 凭自身有效完成记录判已完成，下一次备份不被阻断；反之无完成记录的批次无论 `created_at` 早于、等于或晚于 latest 均判未处置，不因时间戳较旧被放行。完成记录存在但无效（不可解析、batch 不符、SHA 与 manifest 不符）判未处置，不得以文件存在放行。解析失败的 manifest 文件本身即判未处置。处置记录排除须 batch 与 manifest SHA-256 均匹配，处置日志不可解析或 SHA 不符时不排除、判未处置。pending 与扫描结果冲突（扫描候选批次与 pending `batch_id` 不一致、pending 指向批次 manifest 缺失但扫描另有候选、pending 预期 SHA 与已发布 manifest 不一致、或 pending 批次已有完成记录但 latest 仍指向 previous）必须失败关闭：门禁阻断、专类告警、人工升级，不得自动清除 pending、删除完成记录或采信任一单方结果。此兜底不依赖 pending 与状态文件写入成功，三者任一检出即门禁。孤儿完成记录（对应 manifest 不存在、且非 latest/pending 指向批次）不单独构成未处置候选（保留回收删至该步崩溃的残留，见清理保护），healthcheck 报告清理残留；若 latest 或 pending 指向该 batch 则失败关闭。
- 历史兼容（M1.3 定版）：路线 C 切换前遗留的 v1/v2 批次无完成记录，不得凭 `created_at` 推断其已完成，也不得为其补造完成记录。首次路线 C 备份前须人工盘点存量 manifest（仅文件名、batch、版本、SHA-256），逐批分类为保留有效或未处置，在 `$OPS_STATE_DIR/backup-legacy-baseline.txt` 持久化基线记录（每行 batch、manifest SHA-256、分类、记录时间、操作者；临时文件写全、fsync、rename、fsync 目录，权限 600）后才允许首批路线 C 备份。扫描时 v1/v2 批次仅当 batch 与 SHA 均命中基线“保留有效”分类才排除；未命中、SHA 不符、基线不可解析或分类为未处置均判未处置。基线只覆盖盘点时存量批次，路线 C 后新批次（v3）一律以完成记录判定，基线不得用于排除 v3 批次。存量 pending、状态文件按 4.2/4.3 先行处置，基线盘点不得掩盖存量 pending；存量 failsafe summary/marker/state 的清理仍属部署动作（第 7 节 M5）。
- 重跑门禁：存在未处置状态（pending、状态文件、兜底检出或历史基线缺失/不可解析任一）时，新备份在锁内、任何写入前非零退出并告警，不产生新批次。演练不受此门禁阻断（演练 latest 旧批次仍可进行，detail 标注存在未切换批次）。
- 清理保护：保留清理的引用集与保护集必须包含未切换批次的 manifest、两密文、sidecar 与其完成记录（若存在）；该批次不参与过期回收，直至人工处置记录完成。已完成批次在保留期内其完成记录与 manifest 同等保护，禁止单独删除完成记录（删除后该批次将被扫描误判未处置）；过期回收顺序固定为先删两密文与 sidecar、再删 manifest、fsync 目录、最后删完成记录并 fsync 目录，任一步失败保留剩余文件并告警，不得先删完成记录。回收中崩溃留下的孤儿完成记录按上条报告残留、由后续保留回收在确认 manifest 不存在后删除，不阻断备份；latest、pending、previous 指向批次永不回收。

### 4.3 人工处置流程（runbook 细化，M5）

1. 查 journal 与状态文件，确认 batch_id 与失败类别。
2. 校验该批次 manifest 自校验、两密文 sha256 与 sidecar 一致。
3. 先按 4.2 恢复顺序判定 latest 实际指向与 pending 批次 manifest 是否已发布。manifest 未发布时二选一并记录：(a) 弃用本批——确认 latest 仍指向 previous、记录处置后才可删除 pending、已发布密文/sidecar 与 staging 残留；(b) 不得人工补发 manifest 或补切 latest（内容完整性未经发布流程验证），只能弃用后完整重跑。manifest 已发布时：二选一并记录：(a) 接受该批次——latest 未切换时人工以原子 replace-link 切换并 fsync 目录；latest 已切换时核对 latest 指向与 manifest_sha256 一致。两种情形均须在清除 pending 前按 4.2 顺序补记完成记录（已存在有效完成记录时核对一致即可，不得覆盖；存在无效完成记录时停止处置、人工升级，不得删除后重写掩盖证据），完成记录持久化后才删除 pending 与状态文件并 fsync 相关目录。(b) 弃用该批次——latest 仍指向 previous 时，在 `$OPS_STATE_DIR/backup-batch-disposition.log` 追加 `batch_id`、`manifest_sha256`、决定、时间、操作者并 fsync 日志文件与所在目录后，才可删除该批次文件、pending 与状态文件；latest 已指向该批次时不得直接弃用删除，须先人工切回 previous 并核对，再按弃用记录处置；弃用删除批次文件时完成记录（若存在）最后删除并 fsync 目录，处置记录保留。manifest 未发布却存在完成记录属顺序矛盾，停止处置人工升级，不得按弃用直接删除。弃用记录是兜底检出的排除依据，日志只追加不改写。
4. 处置后手动重跑一次完整备份或演练确认状态恢复；healthcheck 未处置报告消失才算闭环。
禁止：直接删 pending、状态文件或完成记录绕过处置、未校验就切 latest、补造历史批次完成记录、重跑新备份掩盖未处置批次。

### 4.4 healthcheck 与 observability 展示

healthcheck 新增失败签名：`backup:latest-unresolved`（pending 存在、状态文件存在、兜底检出或历史基线异常任一触发；已完成批次凭有效完成记录不触发，与 `created_at` 无关）、`backup:stale-over-36h`（改读 latest manifest `created_at`，解析失败或 format 未知判 `backup:manifest-unreadable`，不再以密文 mtime 掩盖）、`drill:failed`、`drill:incomplete`、`drill:stale`（最近演练超过 8 天或无记录）、`alert:send-failed`。observability `BackupStatus` 增加未处置布尔与 latest manifest 版本字段（只暴露枚举与布尔，不暴露文件名/哈希）；读取失败报 unavailable，不报 available。删除 Failsafe 状态消费（M0 清单）。

## 5. 权限矩阵

仓库事实：无专用备份账号创建/授权代码；备份导出借用应用 DSN 账号，管理账号默认 root，演练一次性受限用户有精确 grants 校验。以下为目标定版，M7 实测前不得宣称已最小权限。

| 账号 | 用途 | 需要权限 | 禁止权限 | 隔离边界 |
|---|---|---|---|---|
| 备份账号（新建专用） | mysqldump 导出、期望值只读采集 | 目标库 `SELECT`、`TRIGGER`（`--triggers` 导出触发器定义必需）；`information_schema` 只读（随权限可见范围，见下未决项） | `INSERT/UPDATE/DELETE/DDL`、`LOCK TABLES`、`RELOAD`、`FLUSH_TABLES`、`SUPER`、`PROCESS`、`FILE`、`GRANT OPTION`、全局 `SELECT`、`SHOW_ROUTINE`、`SHOW VIEW`、其他库任何权限 | 仅本机连接；凭据独立文件 600，不进应用 `.env`；不与应用共用 |
| 演练管理账号 | 建删隔离库、建删一次性演练用户、残留扫描 | `CREATE/DROP` 限 `saas_restore_drill_%` 命名空间的库级权限（MySQL 无命名空间授权时以账号专用加脚本命名校验兜底，M7 记录实际授权形态）、`CREATE USER` 与对演练用户的 `GRANT`（限演练库权限集）、`SELECT` on `mysql.user` 与 `information_schema` | 对生产库的写权限、`SUPER`、`FILE`、对非演练库的 `GRANT` | 与备份账号、应用账号三方分离；默认 root 不是目标状态，M7 前记录实际形态与收窄计划 |
| 演练一次性用户（现有） | 隔离库导入与期望值重采 | 现 `DRILL_PRIVILEGES` 精确集、仅演练库（下划线转义） | 全局权限（USAGE 除外）、`FILE/SUPER/GRANT OPTION`、兄弟库 | 每演练新建、精确校验、结束删除并验证，沿用现实现 |
| 应用账号 | 业务运行 | 业务所需读写（不在本设计变更范围） | 不得被备份借用；其权限收窄另行评估 | 备份不再读应用 DSN 凭据（M2 改读备份专用凭据文件） |

mysqldump 权限依据（M1.1 复核）：`--routines` 在 MySQL 8.0 要求全局 `SELECT`（8.0 前为 `mysql.proc` 的 `SELECT`），`SHOW_ROUTINE`（8.0.20 起的动态权限）只保证例程定义可见，不作为 mysqldump `--routines` 的充分权限依据；例程非零即作废政策下删除 `--routines`，不授予全局 `SELECT` 或 `SHOW_ROUTINE`。`--no-tablespaces` 避免 8.0.21 起无此参数时所需的 `PROCESS`。`--single-transaction` 本身不需 `LOCK TABLES`；8.0.32 起仅当 `gtid_mode=ON` 且 `--set-gtid-purged=ON|AUTO` 时需 `RELOAD` 或 `FLUSH_TABLES`，本设计固定 `OFF` 故不授予；但 mysqldump 客户端 8.0.32 存在无条件 FTWRL 的已知回归（8.0.33 修复），M7 须核对客户端与服务端版本，命中受影响版本时升级客户端或人工维护窗口，不得为此常态授予 `RELOAD`。`--triggers` 需目标库 `TRIGGER`，表数据需目标库 `SELECT`，两者保留。
对象计数可见性是**生产切换阻断项**（M1.2 定版）：`information_schema.routines` 仅对 DEFINER、`SHOW_ROUTINE`、全局 `SELECT` 或具 `CREATE/ALTER ROUTINE`、`EXECUTE` 的账号可见，备份账号三者皆无时 `object_routines` 可能假报 0；视图与事件计数同理受 `SHOW VIEW`、`EVENT` 可见性影响。routines、views、events 三类计数可见性必须在 M7 以隔离测试库植入例程/视图/事件逐项通过植入测试；M7 未通过前不得宣称对象非零检测可靠，真实备份机制切换前必须完成可见性验证。不可见时必须修订权限矩阵或改由演练管理账号只读检测，不能默认为 0、不能以计数为 0 宣称对象不存在；二选一并修订本节后才可宣称最小权限：(a) 仅为检测授予 `SHOW_ROUTINE`（及经实测必需的 `SHOW VIEW`/`EVENT`，逐项记录理由），或 (b) 对象非零检测改由演练管理账号只读执行。保留不授予不必要全局权限原则：不得以全局 `SELECT` 作为默认解法。
M7 必须实测：三账号实际 `SHOW GRANTS`（脱敏记录）、备份账号最小权限下导出与期望值采集成功、对象计数可见性植入测试、mysqldump 客户端/服务端版本与 `gtid_mode`、演练管理账号收窄后建删流程、应用账号未被备份使用（journal/连接审计证据）。账号创建与切换属部署期动作，另行授权，不在 M2 代码范围自动执行；M2 代码只改读取的凭据来源并在缺失时失败关闭。

## 6. systemd、告警与文件生命周期

### 6.1 unit 定版

| unit | 定版配置 |
|---|---|
| `shangqing-backup.service` | oneshot；`Restart=no`；`TimeoutStartSec=30min`；`TimeoutStopSec=2min`；`KillMode=control-group`；`OnFailure=shangqing-ops-alert@backup.service`；`After/Requires=mysql.service` 保留 |
| `shangqing-backup.timer` | 每日 03:17；`Persistent=true`；`RandomizedDelaySec=10m` 保留 |
| `shangqing-restore-drill.service` | 保留 `SuccessExitStatus=3`、`TimeoutStartSec=30min`、`TimeoutStopSec=2min`、`KillMode=control-group`、`MemoryMax=512M`；加 `Restart=no`、`OnFailure=shangqing-ops-alert@drill.service` |
| `shangqing-restore-drill.timer` | 每周日 04:17；`Persistent=true`；`RandomizedDelaySec=15m` 保留 |
| `shangqing-ops-alert@.service` | 新增模板 oneshot；`Restart=no`；`TimeoutStartSec=60s`；参数为来源名（backup/drill），脚本写本机告警、单次尝试 webhook、记录五层状态 |
| healthcheck service/timer | 保留 5min 周期；脚本按 4.4/6.3 改造 |

超时数值依据现 drill 30min 与任务书初值；M7 以真实导出耗时复核，调整须留证据。人工重跑：`systemctl start shangqing-backup.service` 后看 journal 退出码与 latest 是否前进；失败不自动重试，timer 次日触发新批次。备份与演练共用互斥锁，后到者非零退出（退出码 2）并记录，不排队。

### 6.2 告警五层与事件

五层定义沿用任务书 10.4：L1 本机已记录、L2 webhook 已尝试、L3 已确认送达（2xx）、L4 发送失败、L5 healthcheck 已发现。记录文件 `$OPS_STATE_DIR/alert-state.txt`（KV：`event`、`layer`、`webhook_status=not_configured|attempted|sent|send_failed`、`recorded_at`、去重签名），原子写。事件枚举：`backup_failed`、`latest_switch_failed`、`latest_switch_uncertain`、`backup_reference_missing`、`backup_cleanup_failed`、`backup_stale`、`drill_failed`、`drill_incomplete`、`alert_send_failed`。规则：

- exit 3 incomplete 不触发 OnFailure，由 healthcheck 巡检 `restore-drill-latest.txt` 的 `result=incomplete` 以 `drill_incomplete` 签名告警；记录缺失、过期、commit-failed 标记存在分别以独立签名报告。
- webhook 未配置或 ops env 非 600：只报 L1+L5 与“无外部告警”，健康接口明示，不得声称外部告警有效。
- 去重只抑制重复发送，不抑制状态呈现；L4 持续存在时 healthcheck 每轮报告 `alert:send-failed`，直至一次发送成功或人工确认。
- 告警内容只含事件、unit/batch、时间；不含路径以外的敏感信息、不含 webhook URL、不含完整业务路径。
- 告警脚本自身失败：其 unit failed 由 healthcheck 巡检 `systemctl is-failed shangqing-ops-alert@*` 发现并计入签名；不得静默。

### 6.3 healthcheck 巡检清单（M3）

应用 `/health`、`/ready`、关键 unit、磁盘（现行保留）；latest manifest 可解析且年龄 ≤36h；无未处置未切换批次；演练最近结果非 failed、incomplete 已告警、年龄 ≤8 天、无 commit-failed 标记；告警状态无持续 L4；无 staging 明文残留与 uploads 快照残留（只报告不删除）。任一失败进入签名与 ALERT，恢复时发 RECOVERED（webhook 已配置时）。

### 6.4 文件发布、清理与磁盘

发布顺序定版：staging 内生成两密文与 sidecar、manifest 并定版预期 manifest SHA-256；逐文件 fsync；staging 目录 fsync；先持久化 pending 意图记录并 fsync backup 目录（失败禁止发布）；`publish-link` 两密文与两 sidecar（硬链接不覆盖，目标已存在即失败）；`publish-link` manifest（提交点）；backup 目录 fsync（publish-link 内含）；`replace-link` 切 latest；目录 fsync 成功后持久化完成记录（临时文件 fsync、publish-link 不覆盖、目录 fsync）；完成记录持久化成功后清除 pending 并再 fsync 目录。pending 已写后的任一失败均保留 pending 人工待处置（4.2），完成记录失败不得误报成功。sidecar 内容为 `<sha256>  <文件名>\n`，与 manifest 哈希必须一致，演练三方比对（manifest、sidecar、实际密文）沿用现行。

清理四类（互斥，沿用任务书 10.5 并细化）：

| 类别 | 识别 | 规则 |
|---|---|---|
| 临时密文 | staging 内 `.tmp-*.age`、已发布批次的 staging 密文副本 | 本批流程内自动清理；失败告警 `backup_cleanup_failed`，不影响已发布批次 |
| 明文残留 | staging 内 `.sql`/`.tar`/期望值临时文件、未知性质 `.staging-*`、uploads 快照残留目录 | 永不自动删除；门禁阻断下一批；人工按 runbook 确认无进程后处置 |
| 已发布有效备份 | manifest 已发布且（latest 指向或有有效完成记录或命中历史基线保留分类）且在保留期内 | 仅保留策略按 4.2 顺序回收（完成记录最后删）；失败告警不连带删其他批次；禁止单独删完成记录 |
| 已发布未切换批次 | 4.1 未处置状态（含无有效完成记录的非 latest 批次） | 清理与保留回收均保护；人工处置记录后才可删 |

staging 目录禁止整体 `rm -rf`：逐项按类别清理，删除前断言无明文类文件，断言失败保留并告警。未知性质残留按明文高风险处理。磁盘预检：备份前要求 backup 目录所在文件系统可用空间 ≥ 上一批两密文总字节 ×2 + uploads 总字节 + 1GiB（无上一批时以 uploads 总字节 ×3 + 1GiB 估算），不足整批失败告警，不以删除有效备份腾空间；演练磁盘预检沿用现行（密文 ×4 + uploads 展开）。

## 7. M2–M5 实施清单

每阶段独立提交、独立测试、单独验收；未授权不进入下一阶段。删除顺序遵循 M0：先删 backup 武装/wrapper/state 调用与 failsafe 文件，再删 common state 子命令，最后删 install/healthcheck/Go 消费；但 M2 内须保证任一中间提交不留下引用断裂的半成品对外宣称可用。

### M2 备份主体改造

- 修改：`scripts/shangqing-backup.sh`（删停应用/super_read_only/state/wrapper/武装/双采相等；加硬链接快照、非 InnoDB 前置门禁、引用预检、v3 manifest、pending 提前持久化、逐批次完成记录与同秒扫描判据、历史基线门禁、未处置状态与门禁、分类清理、备份专用凭据读取）；删除 `scripts/shangqing-backup-failsafe.sh`；`scripts/shangqing-backup-common.py`（删 6 个 state 子命令，保留 14 个；parse-manifest 加 v3；新增引用提取/规范化与快照子命令或等价实现；保留 `_fsync_dir/_atomic_write/parse_kv_file`）；`scripts/shangqing-restore-drill.sh`（版本显式分流、引用全量比对、v3 语义）；`scripts/backup-mysql.sh`（加 `--quick`）。
- 前置：M1 本文件审阅通过并单独授权 M2。
- 验收：见第 8 节矩阵 M2 行；grep 生产代码对 `failsafe|preclaim|successor|watchdog|state-(create|read|transition|update|increment|guard)` 零命中（历史 docs 除外）；`manual_review` 仅业务语义。
- 回退： revert M2 提交回到 M1 文档状态；不回退到自动接管部署；现存备份与 latest 不动。

### M3 systemd 与告警

- 修改：`deploy/trial/shangqing-backup.service`、`shangqing-restore-drill.service`、新增 `shangqing-ops-alert@.service` 与告警脚本、`scripts/install-trial-ops.sh`（删 failsafe 安装与目录、加告警 unit）、`scripts/shangqing-healthcheck.sh`（4.4/6.3）、`internal/observability/status.go` 及 config/controller（删 Failsafe 消费、加未处置与版本字段）。
- 前置：M2 验收通过并单独授权。
- 验收：unit 静态断言齐全；fake systemctl/webhook 五层状态逐项；healthcheck 签名逐项；observability 读取失败不误判。真实送达不在本阶段宣称。
- 回退：revert M3 提交；unit 文件变化未部署前不影响试用机。

### M4 测试重构与完整回归

- 修改：`scripts/test-restore-drill.sh`（删接管段、保留完整性段、新增第 8 节场景）、`scripts/test-backup-common.py`（删 state 测试、加 v3/引用/规范化测试）、相关 Go 测试；明确本地与 CI 运行入口（M0 指出现未串联）。
- 前置：随 M2/M3 同步补测试，M4 做完整回归收口；不得删除或放宽仍有效完整性断言，删除断言须逐项说明对应机制已删除。
- 验收：完整回归全跑报告项数与耗时；失败注入覆盖第 8 节；合成边界明示。
- 回退：测试提交可独立 revert，不影响生产代码结论时须重新评估 M6 准入。

### M5 人工恢复 runbook

- 修改：`docs/production-runbook.md` 相关章节重写；最小卸载说明（停 timer、删 unit、保留备份目录与 identity、处置存量 failsafe summary/marker/state 与 transient timer 的人工核对步骤）。
- 内容：失败判读、未切换批次处置与完成记录补记（4.3）、历史基线盘点、staging/快照残留处置、人工重跑、维护窗口备份、灾难恢复选批与隔离验证顺序、告警巡检与无 webhook 替代、禁止事项（不删锁/状态文件绕过、未隔离验证不覆盖生产、备份窗口禁 DDL 与原地覆写 uploads）。
- 验收：单人按手册可完成全流程判读；与 M2/M3 实际命令、退出码、状态文件逐项对齐。
- 回退：文档 revert，不影响代码。

M6 独立审查与 M7 受控真实验证按任务书执行，本文件不授权。

## 8. 测试矩阵

| 场景 | 阶段 | 预期 |
|---|---|---|
| 正常 v3 备份 | M2/M4 | 退出 0；manifest 发布；latest 前进；快照与 staging 分类清理；无停应用/只读/transient unit 调用（fake 断言） |
| 导出/DDL/加密/磁盘/fsync 失败 | M2/M4 | 非零；不发布；latest 不变；上一批完好；明文残留阻断下一批 |
| 硬链接快照跨文件系统/软链接/特殊文件/预先多链接/遍历中消失或替换/inode 复核不一致 | M2/M4 | 整批失败不发布；不跟随软链接；不降级复制；残留按明文类保留待人工确认 |
| 快照后删除/rename 替换 live 文件 | M2/M4 | tar 含快照内容；演练引用比对 passed（锚齐备时） |
| 快照后新引用文件缺失 | M2/M4 | 预检整批失败不发布；绕过预检的合成批次演练判 failed |
| 引用提取：重复/绝对URL/编码/特殊字符/无效/外部/清单外命中/扫描失败 | M2/M4 | 计数与判定逐项正确；覆盖 <100% 最高 incomplete；无抽样路径 |
| manifest v1/v2/v3/未知版本/未知键/字段缺失 | M2/M4 | v1 最高 incomplete；v2 旧语义；v3 新语义；未知版本退出 2 不解密；v3 未知键拒绝 |
| 非 InnoDB 表非零/引擎查询失败（导出前） | M2/M4 | 整批失败；不执行 mysqldump；不发布 manifest；latest 不变；失败事件记录 |
| latest pending 写入/fsync 失败 | M2/M4 | 禁止发布 manifest 与切换；latest 不变；整批失败告警 |
| pending 已写后密文/manifest 发布失败、fsync 失败、SIGKILL | M2/M4 | pending 保留；latest 不变；不自动删 pending/已发布密文；门禁阻断下一批；人工处置后恢复 |
| 同秒 A、B 两正常批次，B 切 latest 后下一次备份 | M2/M4 | A 凭有效完成记录判已完成；不误判未处置；下一次备份正常启动（`created_at` 相等不参与判定） |
| A 完成、B 不同秒完成并切 latest | M2/M4 | 同上，A 不误判；latest 指向 B |
| 完成记录缺失/无效/SHA 不符的非 latest 批次（created_at 早于/等于/晚于 latest 三种） | M2/M4 | 均判未处置并阻断；不以时间戳或文件存在放行 |
| pending 与扫描冲突 | M2/M4 | 失败关闭专类告警，不自动清 pending、不删完成记录 |
| latest 切换确定失败/rename 后 fsync 失败/切换中 SIGKILL/pending 删除失败 | M2/M4 | 非零；pending 保留且 healthcheck 检出；批次保留；清理不回收；下一批门禁阻断；人工按恢复顺序处置后恢复 |
| latest 已切换、完成记录写入/fsync/publish-link 失败或此前 SIGKILL | M2/M4 | 非零不误报成功；pending 保留；判已切换完成未证明；人工核对补记完成记录后才清 pending |
| 完成记录已持久化、pending 删除前 SIGKILL/删除失败 | M2/M4 | pending 与完成记录并存判未处置；不自动清 pending；人工核对三者一致后清除恢复 |
| pending 存在但对应 manifest 不存在 | M2/M4 | 判 pending 已写未发布；门禁阻断；不自动删 pending；弃用记录后完整重跑 |
| 首次备份 latest 为空（previous=none） | M2/M4 | pending/完成记录 previous 两字段为 none；切换与完成记录成功后退出 0；下一批不误判 |
| latest 指向批次与完成记录不一致（SHA/batch 不符、完成记录属另一批次） | M2/M4 | 判未处置/状态不确定；失败关闭；不覆盖或删除完成记录 |
| 多批次并发/连续执行 | M2/M4 | flock 后到者退出 2 不产生批次；连续批次完成记录逐批有效（previous 仅审计，不校验链）；同秒连续批次不误判 |
| 历史 v1/v2 批次与存量 pending/manifest/状态文件兼容 | M2/M4 | 无基线或基线不可解析阻断首批；基线保留分类且 SHA 命中才排除；未命中/SHA 不符判未处置；不补造完成记录；存量 pending 先行处置 |
| 保留回收删完成记录顺序/回收中崩溃 | M2/M4 | 完成记录最后删；孤儿完成记录只报告残留不阻断（latest/pending 指向时失败关闭）；保留期内单独删完成记录被断言禁止 |
| 前序链：正常 A→B→C 连续完成 | M2/M4 | 三批完成记录均有效；latest=C；A、B 非 latest 判已完成；下一次备份正常启动 |
| 前序链：A、B 同秒生成并正常完成 | M2/M4 | A 凭自身完成记录判已完成；不因同秒或 previous 关系误判；下一次备份正常 |
| 前序链：A 已按保留策略回收（密文/manifest/完成记录全删），B、C 仍在 | M2/M4 | B 的 previous 指向已回收 A 为悬空审计引用；B、C 仍判已完成；不阻断、不要求恢复 A |
| 前序链：latest 从 C 人工回切到 B | M2/M4 | B、C 完成记录均保持有效；C 非 latest 不判未处置；下一批 pending previous=B，链分叉不判异常阻断 |
| 前序链：完成记录 previous SHA 与现存前序 manifest 不符（无 pending） | M2/M4 | 本批仍判已完成、不阻断；仅审计异常报告，不触发 latest-unresolved |
| 前序链：前序完成记录缺失/前序 manifest 缺失/链断裂或成环（无 pending） | M2/M4 | 扫描不遍历链；本批凭自身有效完成记录判已完成；不阻断（前序批次自身若 manifest 仍在且无完成记录/基线，按其自身状态另行判定） |
| 前序链：首次备份 previous=none/none | M2/M4 | 结构合法；完成记录有效；下一批 previous 指向首批；不误判 |
| 前序链：历史 v1/v2 基线批次为前序 | M2/M4 | 首个 v3 批次 previous 指向 v1/v2 批次不要求其有完成记录；v3 凭自身记录判完成；前序 v1/v2 凭基线分类单独判定，未命中基线时仅前序自身判未处置 |
| 前序链：完成记录存在但前序链异常且 pending 并存、完成记录 previous 与 pending previous 不一致 | M2/M4 | 判状态不确定失败关闭；pending 保留；不自动清 pending、不覆盖完成记录（与无 pending 时审计异常不阻断相区分） |
| 前序链：正常完成记录在后续批次切换后 | M2/M4 | 后续批次成为 latest 后旧批完成记录仍有效、判已完成；previous 两字段一为 none 一非 none 的结构无效记录判未处置 |
| previous 自引用：pending 的 `previous_latest_batch == batch_id` | M2/M4 | pending 判状态无效/未处置；门禁阻断、专类告警；不自动清 pending、不发布/不切换、不补写完成记录；人工处置 |
| previous 自引用：完成记录的 `previous_latest_batch == batch_id`（无 pending） | M2/M4 | 完成记录结构无效、本批判未处置并阻断；不删除/覆盖该记录、不自动补写；人工处置（与前序链异常仅审计报告相区分） |
| previous 配对错误：pending 与完成记录各一例，一项 `none`、另一项真实值（及 SHA 非 64 位小写十六进制、batch 格式非法） | M2/M4 | 两类记录均判结构无效/未处置并失败关闭；pending 保留、完成记录不覆盖；不自动清除或补写 |
| previous 判据冲突：latest 同时匹配当前批次与 previous（合成构造） | M2/M4 | 判状态不确定、人工处置；不得按已切换或未切换任一方向自动处置；pending 保留、门禁阻断 |
| previous 正常首次备份 `none/none` 且 latest 原为空 | M2/M4 | 结构合法；切换前判据二（latest 不存在）与切换后判据一互斥成立；完成记录有效、退出 0、下一批不误判 |
| previous 正常 A→B→C 且 latest 人工回切 C→B | M2/M4 | 三批 previous 均非自引用、完成记录均有效；回切不否定 C；下一批 pending previous=B 且与新 batch 不同；不阻断 |
| orphan/rows/cross 非零或与隔离库不等（v3） | M2/M4 | 照常发布；演练不因此 failed/incomplete；detail 报告三方值与差值 |
| 例程/视图/事件导出前或导出后非零 | M2/M4 | 整批作废不发布；latest 不变；参数清单无 `--routines`、含 `--no-tablespaces` |
| 锁竞争/锁打开失败 | M2/M4 | 后到者退出 2；无锁不继续；无新 unit 创建 |
| SIGKILL/超时杀组（合成） | M4 | 不发布；latest 不变；残留阻断；锁释放 |
| OnFailure 触发、exit3 incomplete 独立告警 | M3/M4 | failed 走 OnFailure；incomplete 由 healthcheck 签名告警；去重不掩盖状态 |
| webhook 2xx/超时/500/未配置/ops env 非600 | M3/M4 | 五层状态逐项正确；未配置只报本机与无外部告警 |
| healthcheck stale/未切换/drill failed/incomplete/stale/L4 | M3/M4 | 签名逐项正确；恢复发 RECOVERED |
| staging 四类清理与清理失败注入 | M2/M4 | 有效与未切换批次完好；明文保留阻断；临时密文可清 |
| grants 精确集、规范化、清理强制 failed（保留） | M4 | 既有断言不放宽 |
| 备份参数清单断言 | M2/M4 | fake mysqldump 参数与 3.2 逐项精确匹配 |

## 9. 风险与未决事项

1. 期望值行数/cross/orphan 语义降为报告项（2.5/3.3）：完整性证明依赖对象清单精确相等、dump 静态核对、引用全量比对与导入成功，不依赖 orphan 为零；M6 须复核此组合不产生误报 passed。
2. 引用预检的 dump 文本提取可能漏检编码形态：预检只作发布门禁，最终判据是演练隔离库比对；漏检批次会在演练判 failed 并告警，不静默通过。
3. 硬链接快照依赖同文件系统与无原地覆写：M7 核对目录布局与 device；不满足时走人工维护窗口，不降级复制冒充快照。
4. 备份/演练管理账号收窄依赖部署期账号操作：代码先行、账号后行期间最小权限不成立，健康状态与 runbook 必须明示，不得提前宣称。
5. 告警真实送达、systemd 杀组/Persistent、MySQL 真实引擎与权限、age 全链路、fsync 语义、2GB 资源余量：全部待 M7，合成测试不证明。
6. age identity 机外保存、SSH/服务器状态、现存批次清单：既有阻断，M7 前逐项解除，助理不接触 identity。
7. `snapshot_window_seconds` 只是真实时间差下界，3600 阈值不证明真实差 ≤3600 秒；完整性靠预检与演练全量比对，不靠该值。
8. 完成记录与历史基线是新增持久状态：其写入顺序、无效判定与回收顺序由 4.2 定版，M4 故障注入覆盖各崩溃窗口，M7 人工处置演练含完成记录缺失/并存 pending 两形态；合成测试不证明真实 fsync 语义。历史基线依赖人工盘点分类，分类错误会把未处置旧批次误排除，盘点须双人或独立复核并留记录。
9. 删除接管遗漏引用：M0 清单加 M2 grep 验收加 M4 回归三重覆盖；存量服务器 summary/marker/state/transient timer 清理属部署动作另行授权。

## 10. M7 真实环境验证前置条件

M6 独立审查无 P0/P1；identity 机外保存完成（用户亲自）；服务器状态核实；现存批次仅文件名/版本清单采集；告警 webhook 配置或明示无外部告警；只读采集 MySQL 版本、引擎分组、视图/例程/事件计数、触发器清单、三账号 SHOW GRANTS（脱敏）、GTID、字符集、导出耗时、磁盘余量、uploads 与快照目录 device。验证项：真实 systemd 超时杀组与锁释放、OnFailure 与 incomplete 独立告警真实送达（失败加恢复）、Persistent 补跑、单事务导出一致性与对象清单比对、硬链接快照在真实目录布局可用、drill grants 兄弟库隔离、age 错钥失败、旧 v2 批次隔离演练、新 v3 批次全流程、未切换批次人工处置演练（含 pending 残留、latest 已切换完成记录缺失、完成记录与 pending 并存三种形态）、历史基线盘点与首批门禁、对象计数可见性植入测试（routines/views/events 逐项，生产切换阻断项，未通过不得切换真实备份机制）、人工重跑。逐项记录，未完成不得记 passed；M7 通过不自动授权部署 A 批。

下一步动作：暂停等待用户审阅本方案并明确授权；未授权不开始 M2、不进入真实环境验证、不部署。
