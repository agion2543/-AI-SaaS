# A 批备份与恢复机制：路线 C 正式迁移实施任务书

日期：2026-12-10。依据架构评估 `docs/merchant-a-batch-restore-architecture-decision-2026-12-10.md`（提交 `2b4f689a1b291f3465863a8aa469a64f6c6b4320`）与第七轮审查 `facb7e9b1278d82754df241722b25cd7b4b672b1`。本任务书只读制定，未修改代码、未连接试用服务器、未接触 age identity/密钥/`.env`/真实备份，未执行真实备份、解密或恢复，未合并 main、未部署。试用机 2027-01-04 释放期限不构成降低安全标准的理由。

## 0. 决策与授权边界

采用路线 C 加强版：**常规 systemd service/timer + 人工恢复 + 取消自动备份写暂停**。删除自动接管状态机；备份失败不影响生产应用；失败明确显示、告警、可人工处理；上一份有效备份不因新批次失败被破坏；保留独立隔离恢复演练；形成单人可执行的人工恢复手册。

本任务书本身不授权实施。M0–M7 每阶段单独授权、单独提交、单独测试、单独验收；不得一次性大范围重写；不得自动开始 M1；真实环境验证（M7）与部署均另行决策。

## 1. 正式推荐架构

```
systemd timer(每日) ──> backup.service(oneshot, Restart=no, 超时杀组)
                            │  单实例互斥锁(flock, 与演练共用)
                            │  staging gate(明文残留阻断)
                            ├─ mysqldump --single-transaction(只读一致性导出)
                            ├─ uploads tar + 清单/哈希
                            ├─ age 加密 ──> staging 密文 + sha256
                            ├─ manifest 自校验 + fsync
                            └─ 原子发布 manifest(提交点) ──> 原子切 latest
                         任一步失败: 非零退出, 不发布, 不切 latest,
                                     unit failed, OnFailure 告警
systemd timer(每周) ──> restore-drill.service(隔离导入, 三态结果)
healthcheck timer(5min) ──> 最近成功批次年龄/演练结果/告警送达检查
人工: 看告警 → 查 journal → 处置 staging/根因 → 手动重跑一次完整备份
```

核心不变量（迁移后必须逐条可断言）：

1. 备份进程不停止应用、不设置 `super_read_only`、不改变任何生产状态；其被杀/超时/失败的最坏结果只是本批失败。
2. 成功只由“退出码 0 且 manifest 已原子发布”定义；失败不发布 manifest、不切换 latest、不删除上一批文件。
3. 无重试链、无后继 timer、无 helper：service `Restart=no`，timer 仅按日历触发新批次；确定性失败最多每日失败一次并告警。
4. 备份与演练共用同一把互斥锁，后到者明确非零退出，不排队、不重试。
5. 演练结果三态 `passed/incomplete/failed` 不变；无机外锚最高 `incomplete`；清理失败强制 `failed`；不得误报 passed。
6. 明文 staging 残留阻断下一批并告警，永不自动删除，人工按清单处置。

## 2. 实施前技术评估（仓库可证事实与待核对项）

### 2.1 数据库一致性

仓库可证：

- `internal/schema` 全部 DDL 为 `ENGINE=InnoDB`（34 处，无其他引擎）；迁移器账本表亦 InnoDB。仓库代码中无视图、存储过程、函数、事件定义；迁移器与应用启动校验均要求视图/例程/事件为 0、触发器与受管清单精确一致（`internal/schema/migrate.go`、`apply_latest.go`），现有备份期望值校验同样拒绝三者非零。
- 触发器存在且必须导出：受管触发器随版本累积（生命周期集成测试预期 10 个）。现有 `scripts/backup-mysql.sh` 已使用 `--single-transaction --routines --triggers --set-gtid-purged=OFF --default-character-set=utf8mb4`；即导出参数主体无需新发明，迁移主要是去掉其外围的写暂停与期望值双采语义。
- 目标 MySQL 为 8.0（`docker-compose.prod.yml` `mysql:8.0`、新装 `8.0.46`、CI 隔离 MySQL 8 生命周期测试）。`--single-transaction` 在 InnoDB 上以 REPEATABLE READ 快照导出，不锁表；对非 InnoDB 表不提供一致性且可能长时间持元数据锁。
- DDL 风险：备份窗口内执行 DDL（迁移、手工改表）会使 mysqldump 报错或导出不一致。现有迁移为人工/部署期动作、非定时任务；迁移后须在 runbook 明示“备份窗口内禁止 DDL 与 schema 迁移”，并以导出失败即整批失败兜底，不得降级发布。
- `--quick`：mysqldump 对 InnoDB 默认逐行流式读取（`--quick` 为默认行为的一部分，显式加 `--quick` 无害且防大表内存缓冲）；M1 决定是否显式写入并固定参数清单，参数变更须有测试断言，不得靠默认值漂移。
- 完整性验证：保留期望值机制但改语义——导出前只读采集对象清单（表/触发器计数与清单哈希、schema 账本 applied 计数与摘要、关键表行数），导出后在演练隔离库导入并比对同一清单；不再要求“暂停窗口内两次采集相等”（无写暂停时行数必然变化，强行相等只会误报）。行数类期望改为演练侧“导入行数与导出清单自洽”校验，对象清单类期望保持精确。

待服务器只读核对（不得猜测，M7 前逐项留证据）：实际 MySQL 版本与 `@@version`、全部表引擎清单（`information_schema.TABLES` 按引擎分组）、视图/例程/事件实际计数、触发器实际清单、备份账号权限（SELECT/LOCK TABLES/PROCESS/RELOAD 等实际授权）、`gtid_mode` 与 `enforce_gtid_consistency`、binlog 状态、最大表行数/体积与导出耗时、磁盘余量。

判定规则：若核对发现非 InnoDB 业务表或视图/例程/事件非零，`--single-transaction` 路线不成立，**不恢复自动接管**，改为人工在场维护窗口备份（停应用→备份→恢复→健康检查，同一操作者顺序执行），定时任务只做不改变生产状态的部分或停用并告警。此判定在 M1 完成、M2 动工前作出。

### 2.2 uploads 与数据库一致性

仓库可证：uploads 为应用目录下普通文件（产品图、商家/平台收款码图），数据库存 `/uploads/...` 路径引用；文件在备份过程中可被上传/替换/删除，现有 tar 工具（`create-uploads-tar`）产出文件数、条目数、总字节与清单哈希，演练做 manifest/tar/解压树三方比对。

明确结论：**数据库快照成功不等于业务备份同一时间点一致。** 路线 C 下 DB 快照时点与 uploads 归档时点存在时间差（目标压缩到分钟级，顺序固定为先 DB 后 uploads 或反之，M1 定版并写入 manifest）。可能不一致形态：DB 引用了归档后才上传的文件（恢复后图片缺失）、归档含 DB 未引用的孤儿文件（无害）、文件内容被替换（路径同、内容新）。对当前业务（图片类静态文件）该风险可接受，前提是：

- manifest 分别记录 `database_snapshot_at`、`uploads_archived_at` 与两者时间差，`consistency` 字段如实标注新语义（见第 4 节），不得继续写 `write_paused`。
- 恢复演练增加组合校验：隔离库中 `/uploads/` 引用必须全量核对文件存在性（方法与判定见 10.1），缺失数写入演练结果；禁止以抽样代替全量并宣称完整性通过。
- 文件系统快照（LVM/btrfs/ZFS）当前环境无证据可用，不作为第一阶段方案；应用层短暂限制文件修改等于变相写暂停，同样不采用。需要强一致时走人工维护窗口。
- 恢复时按 runbook 核对时间差与缺失清单，人工决定接受或回退到更早批次。

### 2.3 失败告警

现状（代码事实）：healthcheck 每 5 分钟检查 `/health`、服务、磁盘与备份新鲜度（最新 `*.sql.age` 超 36h 告警），状态变化写本机 `ALERT` 文件与日志，可选 webhook（`/etc/shangqing-ops.env` 600 权限）按签名去重发送；webhook 未配置时只有本机日志，发送失败被忽略、不影响退出码。backup/drill unit 目前无 `OnFailure`。

目标方案（M3 实施）：

- 新增告警 unit（如 `shangqing-ops-alert@.service`），backup 与 drill service 配置 `OnFailure=` 指向它；告警脚本只做三件事：写本机告警文件/日志、尝试 webhook 发送（有界超时、单次尝试、不重试链）、记录发送结果。告警脚本自身失败不得影响备份结果判定，其 unit failed 状态由 healthcheck 巡检发现。
- 告警内容区分来源：`backup_failed`、`drill_failed`、`drill_incomplete`、`backup_stale`、`alert_send_failed`；含批次/unit 名与时间，不含密钥、路径以外的敏感信息。
- 最近成功备份监控以 latest manifest 的 `created_at` 为准（替代现按文件 mtime 的近似），阈值默认 36h（与现 healthcheck 一致），超阈值告警且在健康状态接口可见；演练最近结果与时间同样可见，`failed` 与超期未演练分别告警，`incomplete`（无锚）单独提示不与失败混同。
- webhook 送达必须真实实测（失败与恢复各一次）才算告警可用；fake systemctl 测试只证明调用发生。无 webhook 时的替代机制：healthcheck 本机 `ALERT` + 健康状态接口 + runbook 每日人工巡检清单，并明示“无外部告警”状态，不得宣称已告警。

### 2.4 systemd 机制

目标 unit 清单（M3 定版数值，原则先行）：

| unit | 类型 | 关键配置 |
|---|---|---|
| `shangqing-backup.service` | oneshot | `Restart=no`、`TimeoutStartSec`（按导出实测留余量，初值 30min）、`TimeoutStopSec=2min`、`KillMode=control-group`、`OnFailure=` 告警 unit、`After/Requires=mysql.service` 保留 |
| `shangqing-backup.timer` | 每日 03:17 | `Persistent=true`、`RandomizedDelaySec=10m` 保留 |
| `shangqing-restore-drill.service` | oneshot | 保留 `TimeoutStartSec=30min`、`TimeoutStopSec=2min`、`KillMode=control-group`、`MemoryMax=512M`、`SuccessExitStatus=3`（incomplete 预期）；加 `Restart=no`、`OnFailure=` |
| `shangqing-restore-drill.timer` | 每周日 04:17 | `Persistent=true` 保留 |
| `shangqing-ops-alert@.service` | oneshot 模板 | 有界超时（如 60s）、`Restart=no` |
| healthcheck service/timer | 保留 | 增加 latest 年龄与告警 unit 状态检查 |

互斥：备份与演练共用同一 flock 文件，后到者立即非零退出并记录原因；锁文件打开失败失败关闭（非零退出），不得无锁继续。防自动重试：`Restart=no` + 无 transient unit 创建代码 + timer 仅日历触发；人工重跑为 `systemctl start shangqing-backup.service` 后看 journal 与 latest 是否前进，runbook 写明判读方法。超时杀组后锁随进程组终止释放，staging 残留由 gate 阻断下一批并告警。

## 3. 文件级迁移清单

| 文件 | 处置 | 说明 |
|---|---|---|
| `scripts/shangqing-backup.sh`（365 行） | 修改（M2 主体） | 删除停应用、`super_read_only`、failsafe 武装/wrapper 文本、state 转换、timer 取消确认、期望值双采相等；保留互斥锁、staging gate、导出、uploads tar、age、manifest 发布/latest 切换、保留清理；失败统一非零退出不发布 |
| `scripts/shangqing-backup-failsafe.sh`（734 行） | 删除（M2） | 自动接管整体删除；删除前确认无其他引用（安装脚本、healthcheck、observability、runbook 同步改） |
| `scripts/shangqing-restore-drill.sh`（351 行） | 修改（M2/M4 小改） | 保留隔离导入、受限 grants、规范化、三态、清理强制失败；适配新 manifest 语义与 uploads 引用组合校验；删除与接管相关的残留判读（如有） |
| `scripts/shangqing-backup-common.py`（1941 行） | 修改（M2） | 删除 state/preclaim/claim 相关子命令与逻辑；保留 manifest 解析、uploads 清单/tar、快照复制、原子发布/链接、fsync、规范化、grants 校验、期望值 SQL/汇总（按新语义调整） |
| `scripts/backup-mysql.sh` | 保留/微调（M1 定参数） | 已含 `--single-transaction` 等参数；M1 固定参数清单（是否显式 `--quick`、字符集、GTID）后只做对应微调 |
| `scripts/test-restore-drill.sh`（1282 行） | 重构（M4） | 删除接管场景；保留发布/失败不发布/staging gate/演练三态/规范化/grants；新增失败无新 unit、latest 不变、告警触发、锁竞争断言。数量下降是预期，以故障面覆盖验收 |
| `scripts/test-backup-common.py` 等既有测试 | 修改（M4） | 随 common 子命令增删同步；不得删除仍有效的完整性断言 |
| `scripts/install-trial-ops.sh` | 修改（M3） | 删除 failsafe 安装与状态目录创建；增加告警 unit 安装；保留首次备份+演练验证流程 |
| `scripts/shangqing-healthcheck.sh` | 修改（M3） | 删除 failsafe manual-review 检查；latest 年龄改读 manifest；增加告警 unit/演练结果检查 |
| `deploy/trial/shangqing-backup.service/.timer` | 修改（M3） | 按 2.4 表补超时/杀组/OnFailure/Restart=no |
| `deploy/trial/shangqing-restore-drill.service/.timer` | 修改（M3） | 保留超时/MemoryMax，加 OnFailure/Restart=no |
| `deploy/trial/shangqing-ops-alert@.service` | 新增（M3） | 告警模板 unit |
| `deploy/trial/shangqing-healthcheck.*` | 保留/微调 | 随 healthcheck 脚本 |
| `internal/observability/status.go` 及测试 | 修改（M3） | 删除 Failsafe 状态消费；备份状态以 latest manifest 年龄与演练结果为准；未知/读取失败不得误判 ok |
| `docs/production-runbook.md` | 重写相关章节（M5） | 删除接管人工终态化；新增失败处置、staging 处置、人工重跑、维护窗口备份、灾难恢复顺序、告警巡检 |
| 历史审查/实施报告（docs/merchant-a-batch-*） | 保留不动 | 作为决策证据，不回写 |
| 旧备份恢复工具（drill/common 解析路径） | 保留 | 见第 4 节兼容性，禁止为清理而删除 |

无卸载脚本现状：M3 评估是否补最小卸载说明（停 timer、删 unit、保留备份目录与 identity 不动），至少写入 runbook。

## 4. manifest 语义与旧备份兼容

- 现 v2 校验强制 `consistency=write_paused` 及 pause 起止字段。新批次语义变化必须可区分：推荐 **manifest v3**（`format=shangqing-backup-manifest-v3`，`consistency=single_transaction`，字段含 `database_snapshot_at`、`uploads_archived_at`、两者时间差、导出参数摘要、对象清单哈希），解析器同时接受 v1/v2/v3；v1 最高演练结果 `incomplete` 的既有规则不变，v2 旧批次按原语义演练，v3 按新语义。不得把新批次伪装成 v2 `write_paused`，不得改写旧 manifest。
- latest 可指向任一版本批次；健康状态与演练按 manifest 版本判读；保留清理按批次文件引用关系执行，与版本无关。
- 旧备份兼容验收：M4 用合成 v1/v2/v3 manifest 各一份跑解析与演练判定；M7 在真实环境对现存最新旧批次做一次隔离演练（只读、不覆盖生产）确认仍可恢复。
- age recipients/identity 不变；错钥、损坏、校验和不符的既有失败判定不变。

## 5. 分阶段实施与验收

每阶段：独立提交、独立测试、汇报修改文件与测试范围、区分已完成/已推送/已部署/已验证；未授权不进入下一阶段。

### M0 现有功能与文件依赖审计（只读）

产出：failsafe 引用全清单（脚本、unit、Go 消费、runbook、测试）、common 子命令使用矩阵、manifest 字段消费矩阵、现存备份批次清单（仅文件名/版本，不接触内容与密钥）。验收：清单与代码 grep 结果一致，无遗漏引用；不改代码。

### M1 一致性方案与 manifest 语义定版（文档+参数清单）

产出：导出参数固定清单、期望值新语义、uploads 顺序与时间差阈值、manifest v3 字段定义、非 InnoDB/DDL 判定规则、告警事件与阈值定版。验收：与第 2 节待核对项逐条对应；未决项明确标记待 M7 核对，不猜测。

### M2 备份主体改造（删接管、取消写暂停）

范围：第 3 节 backup/failsafe/common/drill 的代码处置。验收（合成测试）：成功批次发布 manifest 并切 latest；导出/加密/fsync/发布任一步失败非零退出、manifest 未发布、latest 不变、上一批文件未动；进程被杀后 staging 残留阻断下一批且不自动删除；全程无停应用/只读调用（fake systemctl/mysql 断言）；无 transient unit 创建；锁竞争后到者非零退出；旧 v1/v2 manifest 仍可解析演练。

### M3 systemd 与告警

范围：unit 文件、告警 unit、install 脚本、healthcheck、observability。验收：unit 静态检查（超时/杀组/Restart=no/OnFailure/Persistent 齐全）；fake systemctl 断言失败触发告警调用；healthcheck 对 stale/演练 failed/告警发送失败分别告警且去重；observability 读取失败不误判 ok。真实送达不在本阶段宣称。

### M4 测试重构与完整回归

范围：test-restore-drill 与 common/完整性/保留/MySQL 相关测试。验收：完整回归全跑并报告项数与耗时；失败注入覆盖第 6 节矩阵；不得删除或放宽仍有效的完整性断言；明确合成测试不证明真实 systemd/MySQL/age。

### M5 人工恢复 runbook

范围：production-runbook 相关章节。验收：单人按手册可完成失败判读、staging 处置、人工重跑、维护窗口备份、灾难恢复选批与隔离验证顺序；P2-9 清单保留，P2-10 只读解除部分删除、保留 server_uuid 实例核对；禁止事项明示（不删锁/标记绕过、不覆盖生产前未隔离验证）。

### M6 独立代码审查

只读审查 M2–M5 全部提交：失败路径穷举、完整性语义、manifest 兼容、告警判读。验收：无 P0/P1 才可申请 M7；仍有 P1 则暂停并重新评估，不默认开启新一轮修补。

### M7 受控真实环境验证（另行授权）

前置：M6 通过；age identity 机外保存完成（用户亲自，助理不接触）；服务器状态核实；告警 webhook 配置或明示无外部告警；第 2.1 节待核对项只读采集。验证：真实 systemd 超时杀组与锁释放、OnFailure 告警真实送达（失败+恢复）、timer Persistent 补跑、MySQL 导出一致性与对象清单比对、drill grants 兄弟库隔离、age 错钥失败、2GB 机器资源余量、旧批次隔离演练、人工重跑全流程。逐项人工核对记录，未完成不得记 passed；验证通过不自动授权部署 A 批。

## 6. 测试与验收矩阵（每阶段适用部分）

| 场景 | 退出码 | manifest | latest | staging | 锁 | 告警 |
|---|---|---|---|---|---|---|
| 正常备份 | 0 | 发布 | 前进 | 清理 | 释放 | 无 |
| 导出失败/DDL 冲突 | 非零 | 不发布 | 不变 | 残留待处置或按规则清理并记录 | 释放 | backup_failed |
| age 加密失败/错 recipients | 非零 | 不发布 | 不变 | 同上 | 释放 | backup_failed |
| 磁盘满/fsync 失败 | 非零 | 不发布 | 不变 | 同上 | 释放 | backup_failed |
| 进程 SIGKILL/超时杀组 | 非零（unit failed） | 不发布 | 不变 | 残留阻断下一批 | 释放 | backup_failed |
| 锁竞争（备份/演练并发） | 后到者非零 | 不发布 | 不变 | 无新增 | 持有者不变 | 记录原因 |
| 锁文件打开失败 | 非零 | 不发布 | 不变 | 无 | — | backup_failed |
| latest 切换失败 | 非零 | 已发布批次保留、不得自动删除、状态可识别（10.3） | 不变 | 仅清 staging 临时文件 | 释放 | backup_failed（专类事件） |
| 演练导入/grants/校验失败 | 非零 | — | 不变 | 演练临时资源按规则报告 | 释放 | drill_failed |
| 演练无机外锚 | 3（incomplete） | — | 不变 | — | 释放 | drill_incomplete 提示 |
| 备份过期（>36h 无成功） | healthcheck 非零/告警态 | — | 不变 | — | — | backup_stale |
| webhook 发送失败 | 告警 unit 记录 send_failed | — | — | — | — | 本机 ALERT 保留，巡检可见 |

特别验证：备份失败不能停止生产应用、不能留下只读状态、不能破坏上一份有效备份；演练失败必须明确标记，不得记录为 passed。

## 7. 失败回退方案

- 迁移以独立提交推进，旧代码在 Git 历史可查；任一阶段验收不过，停在该阶段，不带病进入下一阶段。
- 若新方案 M6/M7 不通过，回退目标是“无定时备份 + 人工备份 + 告警巡检”，**不回退到未通过审查的自动接管**。
- 迁移期间现存备份与 latest 不动；新旧批次靠 manifest 版本区分；回退不删除任何已发布批次。
- 服务器侧 unit 变更只在 M7/部署授权后发生；在此之前仓库 unit 文件变化不影响试用机现状。

## 8. 工作量与主要风险

工作量估计（单人、含测试与审查，不含等待授权）：M0 半天内，M1 半天，M2 为主体约 1–2 天，M3 约半天至 1 天，M4 约 1 天，M5 半天，M6 半天至 1 天，M7 需服务器窗口另计。删除代码量大于新增，风险主要在删错引用与语义判读，而非新逻辑复杂度。

主要风险：

1. 真实表引擎/对象与仓库不一致，使 `--single-transaction` 不成立——M1 判定规则与维护窗口回退已预置，M7 前只读核对。
2. uploads 与 DB 时间差导致恢复后图片缺失——manifest 明示、演练组合校验、恢复人工核对；不宣称同一时间点一致。
3. 告警 webhook 未配置或送达失败使“失败可见”落空——M3/M7 实测门槛与无外部告警明示。
4. age identity 未机外保存、SSH/服务器状态未核实、最新备份未隔离演练——既有阻断，与迁移无关但阻断 M7 与部署。
5. 删除接管时遗漏引用（healthcheck/observability/runbook/install）造成误判——M0 引用清单与 M4 回归覆盖。
6. 备份窗口内 DDL/迁移与导出冲突——runbook 禁令 + 失败整批作废不降级。

## 9. 仍需真实环境确认事项（汇总）

MySQL 实际版本、表引擎清单、视图/例程/事件计数、触发器清单、备份账号权限、GTID/binlog 状态、导出耗时与磁盘余量；systemd 超时杀组、OnFailure 送达、Persistent 补跑；age identity/recipients 一致与错钥失败；fsync/原子链接在目标文件系统语义；2GB 机器上导出+加密+演练资源余量；旧批次隔离恢复；人工重跑与 staging 处置全流程。以上未完成前，不得宣称真实环境安全、不得解除部署阻断。

## 10. 最终修订审查（2026-12-10，五项判定）

本节为任务书最终修订，优先级高于前文不一致表述；路线 C、M0–M7、授权边界与失败回退原则不变。审查只读核对了现有代码（引用见 10.6），未改代码、未连服务器、未接触密钥。

### 10.1 DB 与 uploads 全量引用一致性

判定：演练组合校验必须全量集合比对，抽样结果不得记 passed、不得宣称完整性通过。

- 引用提取（隔离库内执行）：M0 先盘点全部可能存路径的字符/文本列——仓库已证至少 `store_products.image_url`（`internal/model/store.go:30`）、`merchants.alipay_qr_code`、`merchants.wechat_qr_code`（`internal/model/merchant.go:68-69`）及平台收款码配置列（以 M0 对 model/schema 的全量清单为准，不得凭本节举例硬编码）。提取方式为对清单内每列全表扫描，取包含 `/uploads/` 的值；同时以 `information_schema.COLUMNS` 核对清单外字符列是否存在含 `/uploads/` 的值，发现清单外引用即判定覆盖不全。提取在隔离库完成，不回连生产库。
- 规范化：值可为相对路径 `/uploads/...` 或绝对 URL（`http(s)://host/uploads/...`，仓库测试已证此形态）；统一剥离 scheme/host 后取 `/uploads/` 起的路径段，做 percent-decode 一次、拒绝含 `..`、NUL、反斜杠或解码后仍含 `%2e/%2f` 的值并计入“无效引用”；路径大小写敏感，不做大小写折叠。重复引用去重后比对，但报告同时给出引用总行数与去重后唯一路径数。
- 文件侧集合：以演练解压树的清单（现有 `inventory-tar`/`inventory-dir` 三方比对产出）为准，相对路径加 `/uploads/` 前缀构成集合；软链接条目一律计入“异常条目”且不跟随（现有 tar 清单已拒绝/标记的语义保持），不得把软链接目标当作文件存在。
- 比对与判定：引用集合 ⊆ 文件集合且无效引用为 0、异常条目为 0，才可 passed。缺失文件阈值为 **0**：任一缺失记 `failed`（detail 含缺失数与前若干路径的哈希/脱敏清单，不输出完整业务路径到告警）。历史无效路径（规范化失败、指向 uploads 外）同样记 `failed`，除非 M1 预先登记白名单及理由——白名单只能在 M1 文档阶段新增，演练运行时不得临时放行。孤儿文件（文件无引用）只报告计数，不影响判定。
- 覆盖率：报告必须含已扫描列数/清单列数、引用行数、唯一路径数、缺失数、无效数。任一列扫描失败、清单与 `information_schema` 不一致、或提取被截断，覆盖率 <100%，结果最高 `incomplete` 并写明未检查范围；不得以“已查部分无缺失”记 passed。

验收（M4 合成）：构造含重复引用、绝对 URL、percent 编码、特殊字符、软链接、缺失文件、历史无效路径、清单外引用列的合成隔离库与 uploads 树，断言判定与计数逐项正确；抽样路径不存在于代码中（grep 断言无 sample/limit 截断提取）。

### 10.2 MySQL 导出参数与账号权限

仓库已有证据：`scripts/backup-mysql.sh:53-62` 实际参数为 `-h/-P/-u`、`--default-character-set=utf8mb4`、`--single-transaction`、`--routines`、`--triggers`、`--set-gtid-purged=OFF`，无 `--quick`、无 `--events`、无 `--lock-tables`、无 `--flush-privileges`；导出失败整批失败、空导出拒绝加密（同文件 68-76 行）。`scripts/shangqing-backup.sh` 期望值校验拒绝视图/例程/事件非零（268 行），与“无 `--events`”一致：事件若出现即整批作废而非静默漏备。

逐项判定（官方语义与迁移决定）：

| 参数 | 判定 |
|---|---|
| `--single-transaction` | 保留。InnoDB REPEATABLE READ 快照、不锁表；非 InnoDB 表不保证一致，M7 核对引擎清单后才成立（2.1 判定规则不变） |
| `--quick` | M1 显式加入。逐行流式读取防大表内存缓冲；与 `--single-transaction` 兼容。加入后须有参数清单断言测试，防默认值漂移 |
| `--routines` | 保留。仓库无例程且期望值拒绝非零，保留为防御：若真实库出现例程，导出含之但期望值校验仍作废整批，逼人工处置，不静默漏备 |
| `--triggers` | 保留。受管触发器必须随备份恢复（2.1） |
| `--events` | 不加入。与期望值拒绝事件非零的既有语义一致；M1 若改判须同步改期望值语义与恢复要求，不得只加参数 |
| `--set-gtid-purged=OFF` | 保留。避免导入需 SUPER、与受限演练账号冲突（脚本注释已述） |
| `--default-character-set=utf8mb4` | 保留，与库表字符集一致；M7 核对实际库/表字符集与排序规则 |
| 其他 | 不加 `--lock-tables`/`--flush-logs`/`--master-data`（与单事务快照或无 binlog 恢复目标冲突或无必要）；`--hex-blob`、`--column-statistics` 等 M1 逐项记录“不用及理由”，参数清单固定后任何增删走 M1 修订+测试断言 |

账号权限：备份账号实际需要且仅需要目标库 `SELECT`（含 `information_schema` 期望值查询的只读访问）与导出触发器所需的 `TRIGGER`（MySQL 8 导出触发器定义所需）；`--routines` 在无例程时不额外要求，但若 M7 发现例程存在，按上表整批作废处置，不为此预先扩权。明确不需要：`LOCK TABLES`（单事务快照不锁表）、`RELOAD`/`FLUSH`、`SUPER`、`PROCESS`（除非 M7 实测导出报错并留证据再议）。仓库现状默认 `DB_USER=root`（`backup-mysql.sh:6`）是既有事实、非推荐：M1 定版最小权限账号方案，M7 只读核对实际授权（`SHOW GRANTS` 脱敏记录），不得无依据扩大权限；账号切换本身属部署期动作，不在本任务书授权内。

M7 只读核实清单（本项）：`@@version`、表引擎分组、视图/例程/事件计数、触发器清单、备份账号 `SHOW GRANTS`、`gtid_mode`、库表字符集、最大表体积与导出耗时。以上未核实前，参数表结论为“仓库证据+官方语义”，不宣称真实服务器已满足。

验收（M4 合成）：fake mysqldump 断言参数清单逐项精确匹配 M1 定版；导出失败/空导出整批失败不发布。

### 10.3 manifest 发布与 latest 切换状态

判定：四个成功点严格分离，任一后点失败不得回滚或掩盖前点已成功事实。

1. 导出成功：密文在 staging 内生成且非空、sha256 已算。未发布。
2. 加密成功：db 与 uploads 密文均完成。未发布。
3. manifest 原子发布成功：密文文件先以 `publish-link`（硬链接不覆盖+目录 fsync，`shangqing-backup-common.py:1838`）发布，manifest 最后发布为提交点（现 `shangqing-backup.sh:332-336` 顺序保留）。此点后批次为“已发布批次”。
4. latest 原子切换成功：`replace-link` 临时硬链接+rename+目录 fsync（common 1848 行）完成且退出码 0。

manifest 已发布但 latest 切换失败（现代码 340、363 行已非零退出并告警，迁移须保留并强化）：新批次文件与 manifest **不得自动删除**（含保留清理不得回收，见 10.5）；latest 保持旧值、不得错误前进；状态必须可识别——告警事件专类（如 `latest_switch_failed`，含 batch_id）、healthcheck/健康接口能区分“latest 过期”与“有已发布未切换批次”；退出码非零。人工处置：查 journal 确认失败原因（磁盘/权限/文件系统）→ 校验新批次 manifest 与密文 sha256 → 人工将 latest 原子切到该批次或决定弃用该批次（弃用须人工记录后才可删）→ 重跑前置条件为 latest 状态已人工确认、staging 无明文残留。不得简单重跑备份掩盖该状态：重跑产生新批次前，healthcheck 仍须报告未处置的已发布未切换批次。latest 切换“成功但目录 fsync 失败”按切换失败处理（状态不确定，人工核对 latest 实际指向后处置），不得记成功。

验收（M4 合成）：注入 replace-link 失败与 fsync 失败，断言退出码非零、latest 不变、新批次文件与 manifest 保留、告警事件专类、保留清理不回收该批次、healthcheck 可识别。

### 10.4 告警状态分层

判定：告警状态分五层分别记录、分别宣称，禁止跨层冒充。

| 层 | 含义 | 现状证据 |
|---|---|---|
| L1 本机已记录 | ALERT 文件/alert.log/journal 写入成功 | healthcheck 写 `ALERT`+`alert.log`（`shangqing-healthcheck.sh:85-96`）；backup `alert()` 写本机日志。写入失败本身须在 journal 留痕 |
| L2 webhook 已尝试 | 已发起发送请求 | 现 healthcheck 仅在签名变化时尝试（103-106 行去重） |
| L3 webhook 已确认送达 | 收到 2xx 响应 | 现 `webhook_status=sent`（79-80 行）仅表示 curl 成功；迁移后记录状态码类别，不记录 URL |
| L4 webhook 发送失败 | 超时/非 2xx/连接失败 | 现 `send_failed`（82 行）只写日志、不影响退出码；迁移后 healthcheck 巡检必须把 L4 作为独立失败项持续报告，不得因签名去重而消失 |
| L5 healthcheck 已发现 | healthcheck 巡检检出失败条件并进入告警态 | 现签名机制；迁移后覆盖 backup_failed/stale、drill failed/incomplete、latest 未切换、L4 |

webhook 未配置（或 ops env 非 600，现 59 行语义保留）时，系统只能报告 L1+L5 与“无外部告警、靠人工巡检”，健康接口与 runbook 必须明示，**不得声称外部告警有效**。告警脚本/unit 自身失败由 healthcheck 巡检发现（L5），不得静默。去重只抑制重复发送，不抑制状态呈现：同一签名持续存在时 L1/L5 状态保持可见。

验收（M3/M4 合成 + M7 真实）：fake webhook 分别模拟 2xx、超时、500、未配置，断言五层状态记录与呈现逐项正确；真实送达只在 M7 以失败+恢复各一次实测后宣称。

### 10.5 staging 与文件清理边界

判定：四类对象清理规则互斥，清理失败不得误删有效备份，明文残留永不自动删除。

| 类别 | 识别 | 清理规则 |
|---|---|---|
| 临时密文 | staging 内 `.tmp-*.age`、已加密批次的 staging 副本等确认无明文的临时文件 | 本批流程内可自动清理；清理失败只告警+非零，不影响已发布批次 |
| 明文残留 | staging 内 `.sql`/`.tar`/期望值临时文件，或无法确认内容性质的 `.staging-*` 残留（现 gate：`shangqing-backup.sh:64-69`） | **永不自动删除**；阻断下一批、告警、人工按 P2-9 清单确认后处置 |
| 已发布有效备份 | manifest 已发布且 latest 指向或保留期内批次的密文+manifest | 仅保留策略按引用关系回收（现 344-355 行语义保留并加 10.3 约束）；清理失败告警，不连带删除其他批次 |
| 已发布未切换批次 | manifest 已发布、latest 未指向（10.3） | 不得被保留清理或重跑自动删除；人工处置后才可弃用删除并记录 |

补充：staging 目录整体 `rm -rf`（现 343 行）迁移后须改为按类别逐项清理，删除前断言目录内无明文类文件；断言失败即保留并告警。保留清理的引用集必须包含已发布未切换批次的 manifest 引用。磁盘满时优先告警与人工处置，不得以删除有效备份腾空间。

验收（M4 合成）：四类对象各构造一份，注入清理失败，断言有效备份与未切换批次完好、明文残留保留并阻断、临时密文可清、退出码与告警正确。

### 10.6 文件与函数引用核对结果

| 任务书引用 | 核对结果 |
|---|---|
| `scripts/shangqing-backup.sh` 365 行、staging gate 64-69、期望值校验 268、发布顺序 332-336、latest 340/363 | 与现代码一致 |
| `scripts/backup-mysql.sh` 参数 53-62、默认 root 第 6 行 | 一致；无 `--quick`/`--events` 已确认 |
| `scripts/shangqing-backup-common.py` `publish-link` 1838、`replace-link` 1848、`inventory-tar/dir`、state 子命令 | 一致；函数名与行号为审查时点值，M0 以 grep 复核为准 |
| `scripts/shangqing-restore-drill.sh` 三态、uploads 三方比对、无锚 incomplete | 一致；现无 DB 引用全量比对，属 M2/M4 新增 |
| `scripts/shangqing-healthcheck.sh` ALERT/webhook/36h/去重 | 一致（行号见 10.4）；现按 `*.sql.age` mtime 判 stale，迁移改读 manifest 为 M3 范围 |
| `deploy/trial/shangqing-backup.service` 无超时/OnFailure；drill service 有超时/MemoryMax/SuccessExitStatus=3 | 一致 |
| uploads 引用列（10.1） | 部分已证（store_products/stores/merchants 列与绝对 URL 形态）；平台收款码配置列与全量清单待 M0 盘点，不得硬编码举例 |
| `internal/observability/status.go` Failsafe 消费 | 任务书第 3 节处置方向成立，M0 列全引用 |

未发现任务书引用不存在的文件或函数；行数/行号为审查时点快照，实施阶段以实际代码为准。

### 10.7 未决事项与阶段归属、M0 阻断判定

| 未决事项 | 解决阶段 |
|---|---|
| uploads 引用列全量清单、平台收款码配置列确认 | M0 |
| `--quick` 显式加入、参数清单定版、最小权限账号方案、引用白名单（如有） | M1 |
| 全量引用比对实现、latest 未切换状态呈现、staging 分类清理 | M2 |
| 告警五层记录与 healthcheck 巡检 L4/未切换批次 | M3 |
| 五项验收合成测试 | M4（随 M2/M3 同步补，不留到最后） |
| 真实引擎/权限/GTID/字符集、webhook 真实送达、systemd 语义 | M7 只读核对与实测 |

**M0 阻断判定：无阻止 M0 开始的条件。** 五项问题均已给出判定与阶段归属；M0 为只读审计，不依赖未决事项先行解决。M0 仍须用户明确授权后开始，本修订不构成授权。

下一步动作：暂停等待用户审阅本任务书并明确授权；未授权不开始 M0/M1 代码实施、不进入真实环境验证、不部署。
