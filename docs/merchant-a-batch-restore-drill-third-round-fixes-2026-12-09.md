# A 批恢复演练脚本：第三轮定向修复实施报告

日期：2026-12-09。依据第二轮独立审查 `805016f386eebad2c8dcb0c287ffd38a94cda07a`，修复 N-P0-1、N-P1-1～N-P1-4。仅代码层修复与合成测试：未连接试用服务器，未接触 age identity/密钥/`.env`，未执行真实备份、解密或恢复，未合并 main、部署、建标签或强推。部署阻断未解除；本报告不宣称真实备份恢复能力已证明。

## 提交（dev/mainline，均已推送）

| 提交 | 内容 |
|---|---|
| `3b7842f282ed7bebf7366b59bc1ccc655fe7b43d` | commit-record 回滚、快照上限、清单深度/隐式父目录限额 |
| `6e0ad0667ada0e0544666186e6615b6f71c39ec4` | dump DEFINER/GTID 规范化、grants 精确集合校验（common 层） |
| `28015aa8bb74b2dc1aef3b8c5b3dc87dcbabfae8` | binary-mode 导入接线、规范化副本导入、快照上限接线、GTID_PURGED 关闭 |
| `5e56e32e138a1e27e2388ce525e7bc20dfa580fc` | 看门狗预算原子化、恢复 guard、存活三态、gated state-create |

修改文件：`scripts/shangqing-backup-common.py`、`scripts/shangqing-restore-drill.sh`、`scripts/backup-mysql.sh`、`scripts/shangqing-backup.sh`、`scripts/shangqing-backup-failsafe.sh`、`scripts/test-backup-common.py`、`scripts/test-restore-drill.sh` 及本报告。未改商家/顾客/平台业务代码，未改原审查报告。

## 逐项对照

### N-P0-1 MySQL 客户端命令执行面 + DEFINER/GTID

- 所有 mysql 客户端调用（演练导入、期望查询、admin `-e`、备份期望采集、failsafe）统一加 `--binary-mode --local-infile=0`：stdin 中的 `system`/`\!`/`source`/`tee`/`pager` 等客户端命令被禁用，`LOAD DATA LOCAL INFILE` 不能读服务器本地文件。无锚/v1 路径走同一导入命令，无旁路。
- 导入前在私有临时副本上做 token 级规范化（`normalize-dump`）：字符串字面量、引用标识符、普通注释为整 token 原样复制，绝不误改字符串数据或过程正文中的字面量；仅剥离 CREATE 上下文（或条件注释起始）中的 `DEFINER=user@host` 子句，保留 `SQL SECURITY DEFINER`（definer 变为演练受限用户）；剥离 `SET @@GLOBAL.GTID_PURGED`、`SET @@SESSION.SQL_LOG_BIN`、`SET @MYSQLDUMP_TEMP_LOG_BIN` 特权语句；语句首的客户端命令直接拒绝；无法识别上下文的 DEFINER、畸形 DEFINER 子句失败关闭、不导入。规范化前后 CREATE TABLE/VIEW/TRIGGER/PROCEDURE/FUNCTION/EVENT 对象计数必须一致，否则失败。未授予 SUPER/SET_USER_ID 等任何高危权限；无法安全处理的对象明确失败，不跳过后报 passed。
- 备份端 mysqldump 加 `--set-gtid-purged=OFF`，新备份不再产生 GTID_PURGED；保留 `--routines --triggers` 覆盖。旧备份由演练侧规范化兜底。
- 测试：恶意 dump（`system touch …`）演练拒绝、哨兵文件未创建、导入参数含 `--binary-mode`/`--local-infile=0`；DEFINER/GTID dump 带锚演练 passed，导入副本无 GTID_PURGED、无触发器 DEFINER、字符串内 `DEFINER=\`root\`@\`localhost\`` 原样保留；单元测试覆盖 client command 六类、DEFINER 上下文外拒绝、畸形拒绝、SQL SECURITY DEFINER 保留。
- 仍需真实 MySQL 验证：`--binary-mode` 下客户端命令确实不执行、带真实触发器 dump 全链路 passed、受限账号对触发器/外键/视图的真实授权语义。

### N-P1-1 记录提交失败边界

- `cmd_commit_record`/`cmd_atomic_record` 共用 `_commit_latest`：日志全量循环写（处理部分写）+ fsync + 日志目录 fsync 在前，latest rename 其后，目录 fsync 最后；日志已有部分行时先补换行隔离。
- rename 成功后目录 fsync 失败：回滚 latest 到上一条非 passed 记录（上一条若为 passed 则写 incomplete 占位，绝不恢复旧 passed），退出非零；回滚也失败则原地覆写 incomplete；再失败写 `latest.commit-failed` 标记并以退出码 5 失败，明确 latest 不可信、须人工核验，不假装回滚成功。
- 故障注入测试：replace 前失败、replace 后目录 fsync 失败、日志部分写、日志 fsync 失败、latest 替换失败、回滚不可能留标记（码 5）、旧 passed 不被恢复、二次提交追加已有日志——均断言 latest/日志/退出码一致，非零退出不与本轮 passed 并存。

### N-P1-2 看门狗计数失效

- 新增 `state-increment`：状态锁内原子递增并先落盘，之后才创建 timer；计数更新失败不创建 timer、置 `watchdog_arm_failed=true` 标记、告警；预算耗尽在同一锁定更新内写标记并返回专用码 5，helper 非零退出。timer 存在必然已消费预算；并发 helper 不能读到同一计数（多进程并发递增单元测试：10 并发结果唯一、终值精确）。
- timer 创建成功但状态更新失败的窗口已消除（顺序反转）；timer 创建失败置标记。unit 名由计数确定（去掉 `$$`）。每批恢复锁保证同时只有一个 helper 恢复/武装，并发双 helper 集成测试只武装一条看门狗。
- 测试：计数更新失败（无 timer、标记落盘、计数未消费、非零）、预算耗尽（无 timer、标记、非零）、并发 helper 单链、helper 恢复中被 SIGKILL 后看门狗重入（既有用例）。

### N-P1-3 跨批次恢复与存活判断

- defer 路径武装失败非零退出并留标记，不再 `arm_watchdog || true; exit 0` 断链；预算耗尽同样标记+非零，人工处置状态为非终态批次+`watchdog_arm_failed=true`，阻断新批次 gate。
- `backup_alive` 三态：pid+starttime 匹配=存活；pid 不存在或 starttime 不符（pid 复用）=确认死亡；pid/starttime 缺失、unknown、不可读=未知。未知按存活处理：恢复后不终态化、重新武装看门狗监控。备份脚本读不到自身 starttime 时在暂停前直接失败，不再写 unknown。
- 恢复动作前在状态锁内复检（`state-guard-recovery`）：自身 phase 仍为接管态且无其他活跃暂停批次，才解除只读/启动应用；初始 guard 与每次服务变更前各查一次。备份侧 state-create 改为 gated 原子创建（锁内扫描非终态旧批次+创建），与 helper guard 互斥，新批次不能在 helper 恢复期间进入暂停。
- 完成时存活/未知必重新武装（防预武装看门狗已在恢复期间触发并因恢复锁退出）；恢复失败必重新武装。全部受预算上界约束。
- 测试：defer 武装失败非零+标记+服务未动；存活未知不终态化、确认死亡后终态化；guard 复检注入新批次后不解除只读/不启动应用；gated create 阻断非终态旧批次（单元）。

### N-P1-4 快照上限/FIFO 与 grants 精确校验

- `snapshot-copy` 新增 `--max-bytes` 硬上限：`O_NONBLOCK|O_NOFOLLOW` 打开，FIFO/非普通文件立即失败不挂死；复制前按 fstat 大小与目标剩余空间预检，复制中累计超限即失败并删除部分副本，源大小变化失败。演练侧 manifest 上限 1MiB、密文上限为 manifest 声明字节数、`.sha256` 上限 4096；磁盘预检前移到快照之前（按声明大小）。
- uploads 清单：路径深度上限 64、路径长度上限 1024，隐式父目录计入条目上限，目录树递归深度有界。
- SHOW GRANTS 改精确集合校验（`validate-drill-grants`）：恰两行，一行 `GRANT USAGE ON *.*`、一行演练库授权且权限集合与实际授予集合完全相等，grantee 精确匹配，无 `WITH GRANT OPTION` 或任何尾巴；CREATE ROUTINE/EVENT/EXECUTE/FILE/SUPER 等额外权限、缺权限、错 grantee、多行全部拒绝；请求权限本身超出允许宇宙也拒绝。fake 已改为真实 MySQL 的反引号格式。
- 测试：FIFO 拒绝不阻塞、超限拒绝且部分副本删除、精确大小通过、符号链接拒绝、深路径/隐式父目录超限、grants 额外权限/USAGE 尾巴/错 grantee/多行拒绝、集成层超大密文快照拒绝与 grants 变体拒绝。
- 仍需真实环境验证：SHOW GRANTS 真实输出格式（角色、partial revokes、USAGE 行变体）、`localhost` 账号匹配方式。

## 测试结果（真实运行）

- `python3 scripts/test-backup-common.py`：51 项 OK（原 21 + 新增 30）。
- `bash scripts/test-restore-drill.sh`：passed=139 failed=0（原 102 + 新增 37 断言）。
- `scripts/test-backup-integrity.sh`、`test-backup-retention.sh`、`test-backup-mysql.sh`：均 PASS。
- `bash -n` 全部改动脚本通过；shellcheck 本机未安装，未跑（不宣称已跑）。

## 证据边界与未验证事项

合成测试只证明脚本逻辑与故障路径自洽。fake mysql/age/systemd 不证明：真实 MySQL `--binary-mode` 客户端命令禁用与受限授权语义、真实触发器/DEFINER 导入、SHOW GRANTS 真实格式、localhost 账号匹配、super_read_only 权限、systemd transient timer 真实触发与环境传递、目标机 python3、应用 unit/健康端点、真实 age 全链路。以上均保留为真实环境验证事项，未写成已验证。

残余风险：helper 在武装看门狗之前被 SIGKILL 的窄窗口仍存在（原 timer 已消费；恢复锁+预武装已把窗口压到 claim 后、arm 前的数条命令）；目录 fsync 持续失败时 latest 可能短暂为 passed 直到回滚/标记落盘，靠标记与非零退出识别；规范化对极端 dump 构造（非常规 DEFINER 位置）失败关闭，可能使个别真实备份演练 failed，需真实 dump 样本核对；上一轮 P2-2～P2-10/P3 不在本轮范围，未处理项维持原审查结论。

## 结论

N-P0-1、N-P1-1～N-P1-4 已代码层修复并有对应故障注入测试，具备进入第三轮独立审查的条件。未进入真实环境演练，未解除部署阻断。

下一步动作：暂停等待第三轮独立审查授权。
