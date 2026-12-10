# A 批备份恢复机制路线 C：M1.1/M1.2 修订记录

日期：2026-12-10。基线：M0 `aafe88141ed2dc46fe6f97b24e556f483b2e573c`，M1 设计 `docs/merchant-a-batch-backup-m1-final-design-2026-12-10.md`。本次只读复核并修订 M1 设计文档，未修改生产代码、测试、systemd unit、安装脚本，未连接服务器，未接触 age identity/密钥/`.env`，未执行真实备份、解密或恢复，未合并 main、未部署。本次不授权 M2。

## 1. orphan_total 语义统一

- 原设计：第 2.2 节要求 `orphan_total` 必须为 0、非 0 不得发布；第 3.3 节又将其改为报告项；第 9.1 节称完整性依赖 orphan 隔离库精确为 0。三处冲突。
- 发现的问题：同一字段同时是生产发布门禁、报告项与隔离恢复门禁，实现者无法判定；且 orphan 采集于导出前、与导出快照不同事务，窗口内正常写入即可变化，作精确门禁会误杀忠实备份；源数据存在历史 orphan 时备份将永远无法发布。
- 修订后的最终规则：13 类 orphan 定义沿用现 `expectation_sql`（`scripts/shangqing-backup-common.py` 的 `ORPHAN_KEYS` 与 LEFT JOIN 计数）；生产侧采集时点为 uploads 快照后、mysqldump 前，`orphan_total` 为 13 类之和写入 manifest，可非 0；演练侧隔离库导入后重采 13 类明细。门禁归属：生产发布门禁不含 orphan，隔离恢复门禁不含 orphan，纯报告项。v2 旧批次维持 orphan 为零旧语义。
- 尚未解决：orphan 数据质量问题本身的治理不在备份机制范围；health/detail 呈现方式由 M2/M3 实现时定版，不得把提示写成备份失败。
- 责任：M2 按新语义实现 manifest 写入与演练 detail；M4 补 orphan 非零照常发布与演练不降级测试；M7 无专项实测（合成覆盖即可）。

## 2. v3 passed 判定清单

- 原设计：判定规则散布在 2.2、3.3、3.5、9.1，`rows_*`/`cross_*`/`orphan_total` 地位互相矛盾。
- 发现的问题：无单一判据表，M2 实现与 M6 审查无统一验收口径。
- 修订后的最终规则：新增 M1 第 2.5 节为唯一判据，分必须精确相等、必须为零、覆盖率/完整性、纯报告项、incomplete 条件、failed 条件六类，优先级 failed > incomplete > passed；`rows_*`、`cross_*`、`orphan_total` 全部纯报告项；新增 dump 静态核对（CREATE TABLE 计数等于 `table_count`、完整结束标记存在）为精确相等硬门槛，补足行数降级后的完整性证明。
- 尚未解决：dump 静态核对的解析实现须防字符串字面量误判，M2 实现时以合成夹具覆盖。
- 责任：M2 按 2.5 实现判定；M4 逐类补判定测试；M6 复核报告项未被写成判据。

## 3. mysqldump 权限

- 原设计：固定参数含 `--routines`，备份账号只授予目标库 `SELECT`、`TRIGGER`，未核对 `--routines` 实际权限要求。
- 发现的问题：`--routines` 在 MySQL 8.0 要求全局 `SELECT`（8.0 前为 `mysql.proc` 的 `SELECT`）；`SHOW_ROUTINE`（8.0.20 起）只保证例程定义可见，不是 mysqldump `--routines` 的充分权限依据。原设计参数与权限矩阵自相矛盾：要么导出失败，要么被迫授予全局权限。另原参数无 `--no-tablespaces`，8.0.21 起可能需要 `PROCESS`。且备份账号无例程相关权限时 `information_schema.routines` 计数可能假报 0，对象非零检测不可靠。
- 修订后的最终规则：删除 `--routines`（例程非零即作废政策下无收益），新增 `--no-tablespaces`；竞态由导出前后对象计数复采与 dump 静态扫描无 `CREATE PROCEDURE/FUNCTION/VIEW` 兜底。备份账号保留目标库 `SELECT`（表数据）与 `TRIGGER`（`--triggers` 必需）；不授予全局 `SELECT`、`SHOW_ROUTINE`、`SHOW VIEW`、`PROCESS`、`RELOAD`、`FLUSH_TABLES`。`--single-transaction` 不需 `LOCK TABLES`；8.0.32 起仅 `gtid_mode=ON` 且 `--set-gtid-purged=ON|AUTO` 时需 `RELOAD`/`FLUSH_TABLES`，本设计固定 `OFF` 不授予；mysqldump 客户端 8.0.32 无条件 FTWRL 回归（8.0.33 修复）命中时升级客户端或人工维护窗口，不常态授予 `RELOAD`。
- 尚未解决：对象计数可见性（routines/views/events）须 M7 植入测试实测；不可见时在“仅为检测授予 `SHOW_ROUTINE` 等”与“检测改由演练管理账号执行”之间二选一并修订 M1 第 5 节后，才可宣称最小权限与检测可靠。
- 责任：M2 改参数清单与断言测试、实现导出后复采与静态扫描；M7 核对客户端/服务端版本、`gtid_mode`、三账号 SHOW GRANTS 与对象计数可见性。

## 4. latest 切换意图记录

- 原设计：manifest 发布后直接 replace-link 切 latest，失败后写未处置状态文件；状态文件写入失败靠 healthcheck 扫描兜底。
- 发现的问题：rename 已发生但目录 fsync 失败、切换中进程被杀、状态文件写入失败时，latest 可能已切换而系统无持久证据，只能靠扫描推断，无法区分“已切换”与“未切换”，人工处置缺少判定依据。
- 修订后的最终规则：切换前在 backup 目录持久化 `backup-latest-pending.txt` 意图记录（batch、manifest sha256、previous batch/sha、时间），临时文件写全、fsync、rename、fsync 目录；pending 持久化失败禁止切换。replace-link 后 fsync 目录成功才删除 pending 并再 fsync；任一中间异常保留 pending。pending 存在（无论可否解析）即未处置，healthcheck 与重跑门禁必须检出，清理保护 pending 与 previous 两批次。恢复顺序：先 pending，再 latest 实际指向与 sha256，最后状态文件；与 pending 一致为已切换、与 previous 一致为未切换、皆不一致为不确定并升级人工。状态文件降为次级摘要，写入失败不影响 pending 证据；扫描兜底保留为第三层。
- 尚未解决：pending 与状态文件双写的一致性细节由 M2 实现并以故障注入覆盖；真实 fsync 语义待 M7。
- 责任：M2 实现 pending 全流程与门禁；M3 healthcheck 检出；M4 覆盖 pending 写入失败、rename 后 fsync 失败、切换中 SIGKILL、pending 删除失败；M7 未切换批次人工处置演练（含 pending 残留两种形态）。

## 5. 时间戳语义

- 原设计：`database_snapshot_at` 取 mysqldump 启动时刻，称快照建立的“近似上界”；`snapshot_skew_seconds` 为两时间戳差的绝对值。
- 发现的问题：真实一致性快照在 mysqldump 启动之后建立，启动时刻是快照时点的下界而非上界，误差方向写反；字段名暗示精确快照时间，实际不可得；绝对值掩盖生产顺序。
- 修订后的最终规则：v3 字段改名为 `uploads_snapshot_completed_at`、`database_dump_started_at`、`snapshot_window_seconds`（旧名未实现，出现即未知键拒绝）；window 为 dump 启动减 uploads 快照完成，非负、解析器复算、上限 3600；window 是真实时间差的下界，风险窗口只会更大，判读按此方向。manifest 与 runbook 不得称 dump 启动时刻为精确快照时间。
- 尚未解决：无。真实快照建立延迟不可测属固有边界，已如实定版。
- 责任：M2 按新字段名实现并补逆序/旧字段名拒绝测试。

## 6. 硬链接快照实现约束

- 原设计：逐目录建目录、逐文件 `link(2)`，拒绝软链接与特殊文件；未规定遍历方式与竞态防护。
- 发现的问题：路径字符串遍历存在 TOCTOU，检查对象与链接对象可能不一致；目录遍历期间条目消失/替换、预先多链接文件共享 uploads 外 inode 等情形未定版，理论硬链接语义不等于实现安全。
- 修订后的最终规则：以目录 fd 逐级 `openat`，目录 `O_DIRECTORY|O_NOFOLLOW` 打开并 fstat；条目 `fstatat(AT_SYMLINK_NOFOLLOW)` 检查，软链接与特殊文件拒绝整批失败、禁止跟随；普通文件要求链接前 `st_nlink==1` 并记录 `(st_dev, st_ino, st_size)`，`linkat` 后复核快照条目 inode 一致且 `st_nlink==2`，不一致整批失败；遍历期间消失、类型或目录 inode 变化整批失败；遍历后新文件不入快照，由引用预检/演练比对兜底；tar 前对快照树复跑清单校验。
- 尚未解决：真实目录布局、device 一致性、`fs.protected_hardlinks` 等环境条件待 M7 核对；不满足时走人工维护窗口，不降级复制。
- 责任：M2 按约束实现；M4 覆盖软链接、特殊文件、预先多链接、遍历中消失/替换、inode 复核不一致；M7 核对真实目录布局。

## 结论

六项均已在 M1 设计中定版，无互相矛盾的字段含义残留（已全文 grep 复核旧字段名与 orphan 判据）。未解决事项：对象计数可见性与最小权限实测（M7）、pending 双写细节（M2 实现、M4 注入）、dump 静态核对解析（M2/M4）、硬链接真实环境条件（M7）。下一步动作：暂停等待用户审阅；未授权不开始 M2、不进入真实环境验证、不部署。

## M1.2 定向修订（2026-12-10）

基线 M1.1 `754f72acbe74d1f4067ec1ec72228f87adfedd78`。只修订 M1 设计文档与本记录，未改代码、未连服务器、未接触密钥、未演练、未合并 main、未部署，不授权 M2。

### M1.2-1 latest pending 意图记录提前（M1 第 0、1、4.1、4.2、4.3、6.4、7、8 节）

- 原设计：manifest 发布后、latest 切换前写 pending；扫描兜底只认 `created_at` 严格晚于 latest。
- 问题：manifest 发布与 pending 持久化之间崩溃时，已发布未切换批次无 pending 证据；同秒 `created_at` 会漏检。
- 最终规则：staging manifest 定版并算预期 SHA-256 后、任何 publish-link 前持久化 pending（batch_id、预期 manifest SHA-256、previous latest batch 与 SHA-256、recorded_at）并 fsync；pending 成功才发布 manifest，manifest 成功才切 latest，切换与目录 fsync 成功才清 pending。pending 写失败禁止发布；pending 已写但 manifest 未发布保留 pending 人工待处置、不自动删除、不得人工补发，只能弃用记录后完整重跑。逐崩溃窗口（pending rename 前/后目录 fsync 前、manifest 发布后、latest rename 后被 SIGKILL 及各 fsync/rename 失败）已在 4.2 定版。扫描兜底改 `created_at` 晚于或等于 latest 且 batch 不同、无处置记录即候选，同秒不漏检、误报失败关闭人工排除；pending 与扫描冲突失败关闭。
- 未解决/M7：真实 fsync 语义与人工处置演练（含 pending 已写未发布形态）待 M7；M2 实现、M4 故障注入覆盖各窗口。

### M1.2-2 非 InnoDB 生产前置门禁（M1 第 1、3.2、8 节）

- 原设计：非 InnoDB 靠期望值校验整批作废，未定版导出前门禁时点。
- 最终规则：mysqldump 前查询目标库全部业务表引擎（`information_schema.TABLES`，`TABLE_TYPE='BASE TABLE'`），非 InnoDB 或引擎为空计数非零、或查询失败，整批失败：不导出、不发布 manifest、不切 latest，记录失败事件。已入测试矩阵。
- 未解决/M7：真实引擎分组只读核对仍为 M7 前置，但不再是唯一发现手段。

### M1.2-3 对象可见性生产切换阻断项（M1 第 5、10 节）

- 原设计：可见性为未决项，M7 植入测试后二选一。
- 最终规则：routines/views/events 计数可见性明确为生产切换阻断项；M7 植入测试逐项通过前不得宣称检测可靠，真实备份机制切换前必须完成验证；不可见时修订权限矩阵或改演练管理账号检测，不能默认为 0，不以全局 `SELECT` 为默认解法，保留不授予不必要全局权限原则。

### M1.2-4 清理 3.3 同事务表述矛盾（M1 第 3.3 节）

- 原设计：同事务要求与报告项定版并存，含已排除的二选一实现。
- 最终规则：删除同事务要求。`rows_*`、`cross_*`、`orphan_total` 为导出前采集报告值，不代表 mysqldump 事务快照精确行数，不参与 v3 passed；隔离库重采与差值仅入 detail。完整性由对象清单、dump 静态核对、隔离导入、引用全量比对、哈希/锚承担。

### M1.2-5 机外锚判定统一（M1 第 2.3、2.5 节）

- 最终规则：无机外锚 `incomplete`；有锚且匹配继续检查；有锚但不匹配 `failed` 且不解密。2.5 精确相等行与覆盖率行已拆分，缺失与不匹配不再被同一规则混淆。

### M1.2-6 snapshot_window_seconds 能力边界（M1 第 2.2、3.2、3.5、3.6、9 节）

- 最终规则：该值是实际时间差下界，不是精确差值；3600 秒只保证记录下界不超阈值，不能证明真实差 ≤3600 秒；文档与 runbook 禁止称其为实际 skew 硬上限。完整性靠预检与演练全量比对。

### M1.2 结论

六项已定版并全文复核 pending 顺序、锚判定、window 表述无新旧冲突。保留 M7 前置：对象可见性植入测试（生产切换阻断）、真实 fsync 与 pending 人工处置演练、引擎分组与三账号权限实测、identity 机外保存等第 10 节事项。下一步动作：暂停等待用户与独立审查；未授权不开始 M2、不进入真实环境验证、不部署。

## M1.3 定向修订（2026-12-10）

基线 M1.2 `830bb02f9f9cbeaa7c868fb465d7cd2c175412f2`。只修订 M1 设计文档与本记录，未改代码、测试、systemd unit、安装脚本或运行配置，未连服务器、未接触 age identity/密钥/`.env`，未执行真实备份、解密、恢复或部署，未合并 main，不授权 M2。本次交付不代表 M1 自动通过。

### 原问题

M1.2 第 4.2 节扫描兜底以 `created_at >= latest.created_at`、batch 不同于 latest、无处置记录判定未处置批次。同秒生成的正常批次 A、B 在 B 成功切换 latest 后，A 因时间戳相等被重新识别为未处置，后续备份被错误阻断；且该判据本质是以秒级时间戳推断完成状态，放宽或收紧比较都无法区分“同秒已完成”与“同秒未切换”。

### 修订前后状态判断逻辑

- 修订前：非 latest 批次是否未处置取决于 `created_at` 与 latest 的比较加处置记录；正常完成无持久证据，pending 清除后系统无法证明旧批次已完成。
- 修订后：`created_at` 不参与未处置判定。非 latest 批次凭有效逐批次完成记录（或 SHA 匹配的处置记录、或历史基线保留分类）判已处置；无有效完成记录者无论时间戳早于、等于或晚于 latest 均判未处置。同秒 A、B 正常完成时 A 有自身完成记录，下一次备份不阻断；同秒未切换批次无完成记录，仍被检出。不引入单调序号计数器：序号分配需持久化计数器并新增崩溃/复用窗口，且只能证明顺序不能证明完成，latest 人工回切后还会误判；批次先后由 pending 与完成记录的 `previous_latest_batch/previous_latest_sha256` 链判定。（M1.4 更正：previous 两字段仅为审计信息，不作顺序证明，见 M1.4 节。）

### 新增持久化记录与写入顺序

新增完成记录 `$BACKUP_DIR/backup-batch-completed-<batch_id>.txt`（严格 KV、600、逐批一份不可变，含 format、batch_id、manifest_sha256、previous 两字段、completed_at）与历史基线记录 `$OPS_STATE_DIR/backup-legacy-baseline.txt`。固定顺序：pending 持久化 → 发布密文/sidecar/manifest → replace-link 切 latest → fsync backup 目录 → 复核 latest 与 pending 一致 → 完成记录临时文件写全、fsync、publish-link 不覆盖、fsync 目录 → 删除 pending、fsync 目录。完成记录有效须可严格解析、文件名 batch 与字段一致、manifest_sha256 与已发布 manifest 实际 SHA-256 一致；文件存在、日志、journal、时间戳均非完成证据。完成记录写入/fsync 失败保留 pending、非零退出、不误报成功、不覆盖已出现记录。保留回收时完成记录最后删除，禁止单独删除；回收崩溃的孤儿完成记录只报告残留（latest/pending 指向时失败关闭）。

### 状态表（pending / manifest / latest / 完成记录）

| pending | 本批 manifest | latest 指向 | 完成记录 | 判定 |
|---|---|---|---|---|
| 无 | 已发布 | 本批或更新批次 | 有效 | 已完成，不阻断（与 created_at 无关） |
| 无 | 已发布（v3） | 本批 | 缺失/无效 | 未处置（不得靠成为 latest 掩盖），门禁阻断 |
| 无 | 已发布 | 其他批次 | 缺失/无效，且无处置/基线排除 | 未处置，门禁阻断 |
| 有 | 未发布 | previous | 无 | pending 已写未发布，人工待处置 |
| 有 | 已发布 | previous | 无 | 已发布未切换，人工待处置 |
| 有 | 已发布 | previous | 有 | 顺序矛盾，状态不确定，失败关闭 |
| 有 | 已发布 | 本批 | 缺失 | 已切换完成未证明，人工核对后补记 |
| 有 | 已发布 | 本批 | 有效且与 pending 一致 | 已完成、pending 待人工清除，不自动清 |
| 有 | 已发布 | 本批 | 无效/不一致 | 状态不确定，失败关闭，不覆盖记录 |
| 有 | 任意 | 两者皆非/不可解析 | 任意 | 状态不确定，人工升级 |
| 无 | 不存在 | 其他批次 | 孤儿记录 | 清理残留报告，不单独阻断 |

### 兼容性影响

路线 C 前 v1/v2 批次无完成记录，不补造、不凭时间戳推断；首次路线 C 备份前人工盘点存量 manifest 并持久化历史基线（batch、SHA-256、分类、时间、操作者），仅基线“保留有效”且 SHA 命中的 v1/v2 批次被扫描排除，未命中、SHA 不符、基线缺失或不可解析均失败关闭。基线不得排除 v3 批次。存量 pending/状态文件先行按 4.3 处置，基线不得掩盖。处置记录排除新增 manifest SHA-256 匹配与 fsync 要求。M2 实现范围相应增加完成记录、基线门禁与扫描判据；M5 runbook 增加基线盘点与完成记录补记。

### 十项边界场景与测试覆盖（设计层，M2/M4 实现验证）

1. 同秒 A、B 正常、B 切 latest：A 凭完成记录判已完成，下一次备份正常启动。已入 M1 第 8 节矩阵。
2. A 完成、B 不同秒完成：同上。已入矩阵。
3. manifest 已发布、latest 未切换时 SIGKILL：pending 必在，判已发布未切换。已入矩阵（pending 已写后 SIGKILL 行）。
4. latest 已切换、pending 未删除时 SIGKILL：分完成记录未持久化（完成未证明）与已持久化（pending 待人工清除）两形态，均不自动清除。已入矩阵新增两行。
5. 完成记录写入/fsync 失败：保留 pending、非零、不误报成功。已入矩阵。
6. pending 存在但 manifest 不存在：判 pending 已写未发布，弃用记录后完整重跑。已入矩阵。
7. 首次备份 latest 为空：previous 两字段为 `none`。已入矩阵。
8. latest 与完成记录不一致：判未处置/不确定，不覆盖记录。已入矩阵。
9. 多批次并发/连续：flock 后到者退出 2；previous 链与完成记录逐批一致（M1.4 更正：previous 仅审计，不校验链）。已入矩阵。
10. 历史 pending/manifest/状态文件兼容：基线门禁与存量先行处置。已入矩阵。

以上为设计与测试矩阵覆盖，尚未经代码实现或真实环境验证；真实 fsync 语义、历史基线盘点、完成记录两形态人工处置演练保留为 M7 前置。

### M1.3 结论

同秒误判在设计层彻底解决：完成判据由时间戳推断改为逐批次持久化完成记录，且未放宽其他完整性门禁（无记录者一律失败关闭）。未引入新的 P0/P1 设计风险；新增持久状态的崩溃窗口均已定版为保留 pending 人工处置。M1 已具备独立审查条件，但不代表自动通过。下一步动作：暂停等待独立审查与用户确认；未授权不开始 M2、不进入真实环境验证、不部署。

## M1.4 定向复核（2026-12-10）

基线 M1.3 `64771465e8e276f55c52dd5e785afa6d407cc32c`。只修订 M1 设计文档与本记录，未改代码、测试、systemd unit、安装脚本或运行配置，未连服务器、未接触密钥，未执行真实备份/恢复/部署，未合并 main，不授权 M2。

### 问题与结论

M1.3 声称批次先后由 previous 链判定，但有效完成记录判据只校验 batch 与 manifest SHA，前序链从未被校验，表述与判据不一致。复核结论：**previous 两字段不承担顺序证明责任，定位为审计信息**。若作顺序证明，验证需永久保留全部历史 manifest 与完成记录，与保留回收直接冲突；latest 人工回切后链必然分叉，以链判完成会否定已完成历史批次；链遍历还引入成环/断裂处理复杂度。故删除顺序证明表述（M1 第 4.2 节完成记录条目、恢复顺序条目、第 8 节并发连续行；本记录 M1.3 两处已标注更正），不新增计数器或自动恢复机制。

### 修订后规则

完成记录有效性只看自身：严格解析、文件名 batch 与字段一致、manifest_sha256 与已发布 manifest 实际 SHA 一致、previous 两字段结构合法（同为 none，或 batch 格式合法加 64 位小写十六进制 SHA；一 none 一非 none 为结构无效判未处置）。扫描不遍历前序链：前序缺失、已回收、前序完成记录缺失、previous SHA 与现存前序 manifest 不符、链断裂或成环，均不使本批失效、不阻断；SHA 不符仅审计异常报告，不触发 latest-unresolved。首次备份 none/none 合法。历史 v1/v2 为前序时不要求其有完成记录，首个 v3 凭自身记录判完成，前序凭基线单独判定。人工回切 latest 不否定任何已完成批次，下一批 previous 记录回切后的实际 latest，链分叉不判异常。唯一保留的 previous 一致性校验在 pending 并存时：完成记录 previous 与 pending previous 不一致判状态不确定失败关闭——校验的是 pending 与完成记录一致性，不是前序链。pending 的 previous 在崩溃恢复中仍用于判定 latest 是否已切换（与 latest 实际指向比对），不校验前序完成状态。完成记录有效性、pending 崩溃恢复、未处置扫描规则均未放宽。

### 十项测试（已入 M1 第 8 节矩阵，含预期状态）

正常 A→B→C、同秒 A/B、A 回收后 B/C、latest C 回切 B、previous SHA 不符、前序记录缺失/链断裂成环、首次 none、v1/v2 基线前序、完成记录存在但前序异常且 pending 并存不一致、后续切换后旧记录仍有效（含结构无效判未处置）。设计层覆盖，M2/M4 实现验证；真实环境仍属 M7 前置。

### 结论

前序链校验闭环：审计定位与判据一致，保留回收与人工回切不误判，未引入新 P0/P1。下一步动作：暂停等待用户审阅；未授权不开始 M2、不进入真实环境验证、不部署。

## M1.4 补充复核：previous 自引用（2026-12-10）

基线 M1.4 `bdbf52dc0855146c5ee83296d47671e5a292d636`。只修订 M1 设计文档第 4.2 节与第 8 节测试矩阵及本记录，未改代码、测试、systemd unit、安装脚本或运行配置，未连服务器，未接触 age identity/密钥/`.env`，未执行真实备份/解密/恢复/部署，未合并 main，不授权 M2。

### 原问题与修改位置

M1.4 将 previous 两字段定位为审计信息，但 pending 的 previous 仍参与崩溃恢复二分判定（latest 指向当前批次＝已切换，指向 previous＝未切换），而结构校验未禁止 `previous_latest_batch == batch_id`：自引用时两判据的 batch 相同、可能重叠，无法可靠区分已切换与未切换。且原结构规则只写在完成记录有效性判定中，pending 无明文结构校验。修改位置：M1 文档修订记录行、第 4.2 节 pending 条目（新增共用结构规则）、完成记录条目（有效性判定与审计定位表述）、恢复顺序条目（两判据互斥）、第 8 节测试矩阵（新增 6 行）。

### 修订前后规则

- 修订前：完成记录 previous 结构合法指同为 none，或 batch 格式合法加 64 位小写十六进制 SHA，一 none 一非 none 无效；未禁止自引用；pending 无结构规则；恢复判定未明文要求两判据互斥、未定义两者同时匹配的处置；且「不参与完成记录有效性」与结构合法属有效性判定的一部分表述相冲突。
- 修订后：pending 与完成记录共用同一 previous 结构规则——none 必须配对 none；真实 previous 的 batch 须通过与 manifest `batch_id` 相同格式校验、SHA 为 64 位小写十六进制、且 `previous_latest_batch != batch_id`；禁止一 none 一真实。生成 pending 前先校验（切换前 latest 与新 batch 相同属 batch 碰撞，整批失败、不写 pending、不发布）；写完成记录前复核 pending previous 结构。存量记录自引用/配对错误/格式错误一律状态无效/未处置、失败关闭，保留 pending 与既有完成记录，不得自动清除、覆盖、删除或补写。恢复两判据明文互斥：latest 的 batch+实际 SHA 与 pending 当前批次均一致＝已切换，与 previous 均一致（none/none 时以 latest 不存在为一致）＝未切换；同时匹配、均不匹配、previous 结构无效或任一无法解析＝状态不确定、人工处置，不采信任一判据。

### 自引用风险如何关闭及与 M1.4 的关系

结构规则在记录生成端（pending 写入前、完成记录写入前）与消费端（扫描有效性、崩溃恢复）双侧执行，自引用记录无法由正常流程产生，存量或被篡改的自引用记录被判无效且不进入二分判定，两判据因 batch 必不同（或 previous 为 none）而互斥，同时匹配只可能来自结构已被破坏的合成/篡改状态并被判不确定。与 M1.4「previous 仅作审计信息、不承担前序链证明」不冲突：校验的只是单条记录内两字段配对、格式与非自引用，不校验前序批次存在、完成状态、SHA 与现存前序 manifest 相符或链完整性；前序缺失/回收/链断裂/不同批次间成环仍仅审计、不阻断。文档已将「不参与有效性」更正为指向与链关系不参与、结构合法性本身属记录自洽判定。附带核对：previous batch 不同但 SHA 与本批 manifest SHA 相同不构成判据重叠（判据为 batch+SHA 配对匹配），无需额外禁止；状态文件只含 previous batch 且为次级摘要、不参与恢复二分，无同类风险。

### 新增测试矩阵及预期结果（M1 第 8 节，M2/M4 实现验证）

pending 自引用判无效未处置、阻断告警、不自动清 pending 或补写；完成记录自引用判结构无效、本批未处置、不覆盖删除；pending 与完成记录各一例配对错误（含 SHA/batch 格式错误）均失败关闭；latest 同时匹配当前与 previous（合成）判状态不确定人工处置；正常首次 none/none 两判据互斥、完成有效退出 0；正常 A→B→C 加 latest 人工回切 C→B 三批记录均有效、回切不否定 C、下一批不阻断。

### 结论

自引用风险在设计层关闭，未重新引入前序链校验，未发现其他 P0/P1（本最小范围内核对）。下一步动作：暂停等待审阅，未授权不开始 M2、不进入真实环境验证、不部署。
