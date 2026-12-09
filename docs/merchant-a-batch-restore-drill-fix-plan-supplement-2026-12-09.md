# A 批恢复演练脚本修复方案：实施前补充审查

日期：2026-12-09。依据：`816552f`、`422cec3`、`bafed1fd1af3f363c6a502e93f9c6c6422a074b8`、原修复方案 `aec30631f31ef61520ffc9243e48f388be779445`。核查范围：`scripts/shangqing-backup.sh`、`scripts/shangqing-restore-drill.sh`、`scripts/backup-mysql.sh`、`internal/model/`、`internal/schema/`、`internal/bootstrap/app.go`、`sql/baselines/schema-v1-candidate-20261113.sql`。

本轮严格只读：未改代码、脚本、配置或数据库，未执行备份、解密、导入或演练，未连接服务器，未接触 age identity，未读 `.env` 敏感内容，未合并 main、部署、重启、建标签或强推，未解除任何阻断。报告不含密钥、密码、连接串、手机号或内部账号编号。

## 结论先行

1. 原方案骨架可保留：显式 manifest 入口、强制 SHA 校验、关键表期望行数、uploads 验证、清理复查、`failed`/`incomplete`/`passed` 三态、最后写记录。
2. 五项均有必须修改处，其中三处若不改会使新脚本继续误判：同批次标识不等于数据时间一致；期望行数与 uploads 清单若在 dump 之后另行采集会与备份内容竞态；`app_schema_migrations` 不能用字符串最大值读“最高版本”。
3. manifest 明确升 **v2**，不做 v1 追加字段。v1 最高 `incomplete`，v2 缺字段即 `failed`，杜绝兼容解析误判 `passed`。
4. 无全新类别阻断；原阻断三子项维持，且新增明确子项：跨数据库/uploads 的时间一致性未定义前，`passed` 只能声称“同批次文件可恢复”，不能声称“同一时点完整恢复”。
5. 真实演练前必须先解决：一致性策略定版、v2 字段与解析规则、期望值采集与备份同一快照/同一暂停窗口、uploads 文件级聚合校验、残留发现与旧 `passed` 防残留。

## 1. 数据库与 uploads 批次一致性

### 证据

- `shangqing-backup.sh` 顺序：先调用 `backup-mysql.sh` 完成 dump 与加密，再对数据库密文算 SHA-256，随后 `tar -C "$APP_DIR" -cf - uploads | age` 归档 uploads，最后生成 manifest。manifest 的 `created_at` 是全部完成后的时间，不是数据快照时点。
- `backup-mysql.sh` 使用 `mysqldump --single-transaction`，对 InnoDB 表给出 dump 开始时点的一致性快照；但该快照不覆盖文件系统，uploads 在其后数秒至数分钟才被读取（取决于数据量与加密耗时）。
- uploads 文件名由数据库备份文件名派生，批次时间戳只证明命名同源，不证明内容同一时点。

### 窗口内可发生的真实不一致

- 数据库快照后新上传的支付码/商品图进入 uploads 归档，但数据库无对应引用（多出无害文件）；
- 快照后删除或覆盖的文件：数据库仍引用旧文件，归档里已缺失或已变新版（恢复后引用失效，这是实质不一致）；
- tar 读取正在写入的文件可能读到半成品，或因文件变化报错使整批备份失败；
- 期望行数若按原方案在备份脚本里 dump 之后用独立查询采集，同样竞态：计数时点晚于快照，恢复行数与期望不符会误报 `failed`。uploads 文件数/字节/哈希若在 tar 之前或之后另行扫描，也与归档内容竞态。

### 必须修改：二选一定版，不得含糊

- **方案甲（推荐，试用期可实施）**：备份窗口内短暂暂停写入——停应用写入或维护模式覆盖 dump、期望值采集、uploads 清单与归档全程，manifest 记录 `consistency=write_paused` 与窗口起止时间。代价是每日一次短暂停写；收益是数据库、期望值、uploads 三者严格同点，断言可精确相等。
- **方案乙**：不暂停，但把结论降级——manifest 记录 `consistency=best_effort` 与数据库快照时点、uploads 归档起止时点，`passed` 措辞限定为“同批次密文可解密恢复”，明确不保证跨介质同一时点；期望行数改为与 dump 同一事务快照内采集（见下），uploads 期望值从归档清单本身导出而非另行扫描。
- 无论甲乙，期望行数采集必须与 dump 同快照：甲方案在暂停窗口内查询即可；乙方案须在同一 `REPEATABLE READ` 事务内完成计数并与 dump 时点对齐，无法对齐则不得用精确相等断言，只能降 `incomplete`。原方案“备份脚本只补 manifest 字段”的估计偏低，采集时机设计是本项核心工作量。

## 2. manifest 版本兼容：升 v2

### 决定

新 manifest 使用 `format=shangqing-backup-manifest-v2`。理由：v1 追加字段会让“字段缺失”同时表示旧批次与新批次损坏两种含义，解析侧无法区分，正是误判来源；v2 把完整性要求绑定到格式声明本身。

### 处理规则（恢复脚本）

| 情形 | 状态 | 退出码 |
|---|---|---|
| manifest 不存在或不可读 | `failed` | 1 |
| `format` 缺失、为空、未知值 | `failed` | 2（参数/环境类） |
| v1 且 v1 字段完整、SHA 校验通过、结构恢复成功 | 最高 `incomplete` | 3 |
| v1 字段缺失/格式错误 | `failed` | 1 |
| v1 偶然含部分 v2 字段 | 仍按 v1，最高 `incomplete`，不因字段存在升级 | 3 |
| v2 任一必填字段缺失、为空、格式错误（数值非负整数、SHA 为 64 位十六进制、文件名与批次模式匹配） | `failed` | 1 |
| 重复键 | `failed` | 1 |
| 未知附加键 | 忽略（前向兼容），但不得替代必填键 | — |

### v2 必填字段（在 v1 字段基础上）

`batch_id`、`consistency`（`write_paused` 或 `best_effort`）、`database_snapshot_at`、`uploads_archived_at`、`schema_ledger_digest`、`schema_applied_count`、`table_count`、关键表期望行数（每表一键，如 `rows_merchants`）、`uploads_file_count`、`uploads_total_bytes`、`uploads_inventory_sha256`。manifest 自身无签名，与密文同目录存放时可被一并篡改；机外副本是信任锚，演练记录须注明 manifest 来源为机外核对副本还是服务器本地副本，后者结论强度降一级并在记录中明示。

## 3. uploads 文件级完整性

### 可行性与推荐形态

文件级 SHA-256 可行，但不建议把逐文件清单写进明文 manifest：路径与大小会泄露业务规模与文件命名，且清单体积随文件数线性增长（每文件约 150–200 字节，一万文件约 2MB）。推荐聚合形态：

- 规范化清单：每行 `相对路径 \0 字节数 \0 文件SHA-256`，按路径字节序排序，整体再算 SHA-256 得 `uploads_inventory_sha256`，manifest 只存聚合值、文件数、总字节，体积 O(1)。
- 备份侧在暂停窗口内（甲）或从归档条目导出（乙）计算；恢复侧解压到临时目录后以同一规范重算，三值精确相等才可 `passed`。聚合不符时只能定位到“不一致”，不能定位到具体文件；如需定位，另存一份 age 加密的逐文件清单文件，manifest 记录其 SHA-256，按需解密比对。
- 性能：备份与恢复各增加一次全量读文件算哈希，与 tar+age 同数量级；文件数大时以流式计算、禁止把清单全量载入 shell 变量。

### 链接与特殊文件策略（备份侧预检 + 恢复侧复检，双侧执行）

- 只允许普通文件与目录。符号链接、硬链接（`nlink>1`）、FIFO、设备、socket 一律使备份失败并报告类别，不静默跟随或物化——当前应用只写普通图片文件（`internal/controller/merchant_controller.go`、`merchant_payment_qr.go`、`platform_payment_qr.go` 均写普通文件），出现链接即异常信号。
- 恢复侧归档条目必须全部位于 `uploads/` 前缀下；绝对路径、`..` 穿越、重复路径、非普通文件/目录条目任一出现即 `failed` 且不解压。解压使用 `--no-same-owner --no-same-permissions`，目标限定本次临时目录，严禁指向生产 uploads。
- 空 uploads：文件数 0、总字节 0、聚合值为规范化空清单的 SHA-256，明确通过，区分“本就为空”与“漏备”。

### `passed` 前置

密文 SHA 与 manifest 一致 → 解密成功 → 条目清单合法 → 临时解压成功 → 文件数、总字节、聚合哈希三值与 manifest 精确相等 → 清理复查通过。抽样检查被全量聚合替代，原方案抽样降为可选诊断，不作为通过依据。

## 4. 关键表与关联检查

### 表名与字段核对（模型 + baseline + 迁移三方一致）

原方案关键表清单全部真实存在：`app_schema_migrations`、`admin_users`、`merchant_plans`、`merchants`、`stores`、`store_products`、`orders`、`order_items`、`payment_records`、`refund_records`、`customer_profiles`、`users`。主键均为 `id`（`internal/model/base.go` 的 `BaseModel`，`customer_profiles` 自有 `id` 主键）。外键实况（baseline SQL 与 v11/v16 迁移）：

- 非空外键：`stores.merchant_id`、`store_products.store_id`、`order_items.order_id`、`order_items.product_id`、`customer_profiles.merchant_id`（v16 无外键约束，只有唯一键与索引，孤儿检查在此是真检查而非冗余）。
- 可空外键：`orders.merchant_id`、`orders.store_id`、`orders.user_id`（会员订单可无商家/门店）、`payment_records.order_id`、`refund_records.order_id`、`users.merchant_id`、`merchants.subscription_plan_id`、`admin_users.role_id`。孤儿 SQL 必须带 `IS NOT NULL` 条件，否则把合法空值误判为孤儿。
- `refund_records.merchant_id`、`refund_records.store_id` 在 baseline 只有索引、无外键约束，孤儿检查有实际意义。
- 跨租户一致性（订单的门店是否属于订单的商家、退款的商家/门店是否与订单一致）无复合外键保证；历史数据可能已有不一致。处理：备份时记录跨租户不一致计数写入 manifest，恢复后要求计数相等（证明恢复忠实），不要求为零（不把历史数据质量问题误判为恢复失败）。外键孤儿则要求为零。

### 必须修改两处

1. **取消“行数大于零”断言**：`admin_users`、`merchant_plans` 的种子依赖 `InitialDataSeedEnabled`（`internal/bootstrap/app.go` 的 `seedConfiguredInitialData`），未开种子时合法为零。全部关键表统一用 manifest 期望行数精确相等，含账本表。
2. **schema 版本读法**：账本每版本一行（`version` 主键、`checksum`、`state`、`schema_fingerprint`、`started_at`、`applied_at`，见 `internal/schema/migrate.go`），版本字符串如 `schema-v27-suggestion-action-20261209`，字符串排序下 v10 小于 v2，`MAX(version)` 是错的。改为 manifest 记录账本聚合：`schema_applied_count` 与 `schema_ledger_digest`（`version|checksum|state` 按 version 排序后整体 SHA-256），恢复后重算相等，且 `state='applying'` 行数为零、已应用行 `schema_fingerprint` 非空。`table_count` 只数 `BASE TABLE`，与 manifest 同口径。

## 5. 中断与残留资源

### 现状证据

恢复脚本只设 `trap cleanup EXIT`；清理中删库带 `|| true`、记录写入带 `|| true`，详情在清理复查前预写 `drill_db_dropped=yes`。备份脚本的 uploads 临时文件靠 `trap ... EXIT` 删除，同样无复查。

### 必须修改

- 信号：`trap 'exit 130' INT`、`trap 'exit 143' TERM`，`EXIT` 清理用一次性守卫防重入，清理保存并恢复原始退出码；清理或复查失败强制状态 `failed`、退出码非零。注意 bash 在前台命令（如 mysql 导入）运行中收到信号时 trap 延迟到命令结束，设计须接受该延迟，不得假设即时中断。
- SIGKILL、掉电、崩溃无法靠 trap：临时目录用固定前缀加标记文件（只含进程号、开始时间、批次标识，无敏感内容）；每次启动先扫描同前缀残留目录与 `saas_restore_drill_` 前缀临时库，**只报告不自动删除**——无法确认归属的资源自动删除可能误删他人或掩盖安全事件。发现残留明文即本次最高 `incomplete` 并醒目告警，人工确认后处置。
- 旧 `passed` 防残留：演练开始、解密之前，先把 `restore-drill-latest.txt` 原子覆盖为 `running`/`incomplete`（同目录临时文件加 rename），覆盖失败则在产生任何明文前以退出码 2 中止；最终记录同样原子写入。由此任何中断点留下的最新记录都不可能是旧 `passed`。追加日志与最新记录分开：日志可缺本次行，最新记录不得缺失或陈旧。
- 并发：演练与备份各加 `flock` 互斥，防两实例同写记录、同名临时库互相删除；临时库名含随机后缀且建库前同名存在即失败（原方案已含，保留）。

## 6. 原方案保留 / 必须修改 / 新增阻断

保留：显式 manifest 入口、强制 SHA 三方比对、临时目录收拢与空间预检、关键表期望行数思路、uploads 临时解压与穿越检查、清理复查、三态与退出码、最后写记录、旧批次不误判、测试场景表主体。

必须修改：一致性策略二选一定版且 `passed` 措辞随之限定；期望值采集与 dump 同快照/同暂停窗口；manifest 升 v2 及上表解析规则；uploads 改全量聚合校验、链接与特殊文件双侧拒绝；取消大于零断言；schema 改账本聚合读法；孤儿 SQL 带可空条件、跨租户计数比对而非归零；信号 trap、残留只报告、开始先覆盖旧记录、flock 互斥。

新增阻断：无全新类别。阻断三子项细化为三条，真实演练前必须全部解决：①一致性策略未定版；②期望值采集竞态未消除；③残留与旧 `passed` 防护未实现。其余修改项属实施质量要求，随脚本修复一并完成，不单独阻断。

## 7. 推荐实施文件范围

1. `scripts/shangqing-restore-drill.sh`：主改，含 v2 解析、聚合校验、账本聚合、孤儿与跨租户计数、信号与残留、记录原子写。
2. `scripts/shangqing-backup.sh`：v2 manifest、一致性窗口、期望值与 uploads 聚合采集、链接预检。
3. `scripts/backup-mysql.sh`：甲方案不改；乙方案若需同事务计数接口则小改，实施前单独说明。
4. 新增 `scripts/test-restore-drill.sh`：合成数据与临时密钥覆盖第 8 节。
5. `docs/acceptance/trial-backup-monitoring-2026-12-04.md`：实施后同步断言口径。不改应用代码、schema、加密格式与 identity 逻辑。

## 8. 完整测试场景与通过标准

在原方案 19 场景基础上增补，每场景断言退出码、状态、日志类别、清理与残留、生产路径未触碰：

- 一致性：暂停窗口内写入被拒或排队；窗口外写入不进批次；`best_effort` 记录措辞不含同一时点声称。
- manifest：v1 完整得 `incomplete`/3；v1 含部分 v2 字段仍 `incomplete`；v2 缺字段、空字段、数值格式错误、SHA 格式错误、重复键得 `failed`/1；未知 `format` 得 `failed`/2；未知附加键被忽略且不影响判定。
- uploads：单文件内容改一字节聚合不符得 `failed`；多一文件、少一文件、空目录合法通过；符号链接、硬链接、FIFO、绝对路径、`..`、重复路径条目得 `failed` 且未解压到生产目录。
- 关键表：种子关闭的合法空表精确相等通过；可空外键为空不算孤儿；注入外键孤儿得 `failed`；跨租户不一致计数与 manifest 相等通过、不等得 `failed`；账本含 `applying` 行得 `failed`；账本聚合不符得 `failed`。
- 中断残留：SIGINT/SIGTERM 后临时资源清理且最新记录非 `passed`；SIGKILL 后下次启动报告残留且不自动删除、本次最高 `incomplete`；预置旧 `passed` 后演练中途失败，最新记录被覆盖为失败态；记录覆盖失败时在解密前中止且无明文产生；并发启动第二实例被 flock 拒绝。

通过标准：全部场景退出码与状态符合上表，正常批次（含空 uploads、合法空表）得 `passed`/0 且清理复查通过；任一场景出现误判 `passed` 即整批测试不通过。

下一步动作：暂停等待独立审阅，脚本实施、真实演练与阻断解除均需另行授权。
