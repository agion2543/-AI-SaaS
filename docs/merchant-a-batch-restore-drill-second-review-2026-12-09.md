# A 批恢复演练脚本：第二轮独立代码审查报告

日期：2026-12-09。审查基线：dev/mainline HEAD `9e1846e`，重点提交 `719109e`、`92bbc6e`、`072b0e7`、`9e1846e`，对照上一轮独立审查 `badbbd6ec522a62a5b1e12a519b5d1016d1764f9`。本轮只读审查实际代码与测试，未连接试用服务器，未接触 age identity、密钥或 `.env`，未执行真实备份、解密或恢复，未修改代码、脚本、测试与配置，未合并 main、部署、建标签或强推。部署阻断未解除。

## 结论先行

- **上一轮 P1-4、P1-5、P2-1 代码层修复通过；P0 因 mysql 客户端命令面未关闭而不能宣称修复，P1-1/P1-2 主体修复但有 DoS 残余，P1-3、P1-6、P1-7、P1-8 主体修复但各留残余边界。当前不具备进入真实环境验证的条件**，须先完成第 3 节最小修复清单并补故障注入测试。
- **新增/残余 P0：一项**——dump 经 stdin 喂给以 root 运行的 mysql 客户端且未加 `--binary-mode`，dump 内 `system`/`\!`/`source`/`tee` 等客户端命令可绕过受限 DB 账号以 OS root 执行，P0 隔离不成立；且合法触发器 DEFINER 使真实带触发器备份大概率无法 passed。**新增/残余 P1：多项**——`cmd_commit_record` replace 后 fsync 失败 latest 已推进；`arm_watchdog` 计数写失败被吞可无界重试；跨批次 defer 武装失败仍 exit 0 断链；`backup_alive` 假阴性错误终态；在途 helper 无复检可扰新批次；快照复制无大小上限/FIFO 挂死；SHOW GRANTS 非精确集合校验。
- 存在误导性 `passed` 保留路径（上述 P1-3 残余，触发需目录 fsync 失败，属窄窗口）；存在看门狗无界循环路径（上述 P1-8 残余，触发需状态更新持续失败而 systemd-run 成功）。未发现接管批次被发布路径；但存在旧 helper 在途扰动新批次、dump 经客户端命令逃逸的代码路径。
- 合成测试 102 项通过只证明脚本逻辑自洽；fake MySQL/age/systemd 使真实授权语义、timer 触发、环境传递仍为零证明（第 5 节）。

## 1. 上一轮问题逐项复核

| 项 | 结论 | 证据与说明 |
|---|---|---|
| P0 dump root 导入逃逸 | **未通过** | SQL 层受限账号成立（见下），但 mysql 客户端命令面未关闭（N-P0-1），且合法触发器 DEFINER 使真实 passed 大概率不可达（N-P0-2）。 `shangqing-restore-drill.sh:238-267` 一次性用户 `sq_drill_*` 仅授本演练库显式权限集（无 FILE/SUPER/GRANT OPTION/ALL），导入前 `SHOW GRANTS` 逐行校验作用域与危险权限，导入与期望查询均用受限用户，清理删库删用户并复查；无锚同样隔离。跨库 USE/DROP、建用户、LOAD DATA/INTO OUTFILE（需 FILE）、SET GLOBAL（需 SUPER）、CREATE DEFINER=他人（需 SUPER/SET_USER_ID）、跨库外键（需对被引用表 REFERENCES）均应被真实 MySQL 拒绝；触发器/视图只能以自身为 definer 且随演练库删除。无 CREATE ROUTINE/EVENT/EXECUTE：含过程/事件的 dump 导入失败关闭，属可用性边界非安全漏洞。残余见 P2-A。 |
| P1-1 锚 TOCTOU | **通过** | manifest 与两份密文及 `.sha256` 先 `snapshot-copy`（O_NOFOLLOW、独占创建、fsync）到 700 私有目录，只对副本哈希/解析/校验/解密（`shangqing-restore-drill.sh:158-205`、`common.py:509-534`）。源文件事后替换不影响已锚定副本。 |
| P1-2 uploads 解压炸弹 | **通过** | 只接受未压缩 tar（`r:`），拒稀疏（pax 头与 GNUTYPE_SPARSE）、链接、特殊文件、穿越路径、重复条目；条目数/单文件/累计展开字节在清单与解压两阶段流式强制，v2 按 manifest 期望值、清单先比对后解压；磁盘测量失败关闭（`common.py:287-394`、`restore-drill.sh:310-345`）。残余见 P2-B。 |
| P1-3 latest 先写 passed | **主体修复，残余 P1** | 日志追加+fsync 在前、latest 改名为提交点，日志失败时 latest 不推进。但 `os.replace()` 后 `_fsync_dir()` 失败时 latest 已是新记录（第 2 节 N-P1-1）；日志 `os.write` 未循环写满，部分写入后仍提交 latest。 |
| P1-4 残留查询失败当无残留 | **通过** | 残留库与残留受限用户查询区分成功为空与失败，后者封顶 incomplete（`restore-drill.sh:79-98`）。 |
| P1-5 incomplete 当失败 | **通过** | 安装脚本接受退出码 3 并继续健康检查、其他退出码仍失败（`install-trial-ops.sh:46-55`）；unit 设 `SuccessExitStatus=3`。 |
| P1-6 暂停启动竞态 | **主体修复** | helper 恢复前先武装看门狗、备份存活期间周期复核实际状态，备份停应用/开只读动作前复核 phase，pid+启动时刻防复用。残余：看门狗预算耗尽（默认 180×60s）后备份再动作并死亡则无兜底，属有界设计须明示；计数写失败问题见 N-P1-2。 |
| P1-7 跨批次旧 helper | **主体修复** | 新备份暂停前非终态旧批次（含 FAILSAFE_TAKEOVER/RECOVERY_FAILED/COMPLETING）设门阻断（`backup.sh:58-68`）；旧 helper 发现更新活跃批次推迟恢复并武装看门狗。残余：`other_active_batch` 无锁读状态文件，靠备份侧设门兜底，未发现可达的破坏时序。 |
| P1-8 helper 被杀/武装失败 | **主体修复，残余 P1** | 恢复前武装看门狗、被杀后重入幂等恢复、武装失败留非终态标记阻断新批次。残余：计数写失败被吞（N-P1-2）；helper 在 systemd-run 执行前被杀仍无看门狗（原 timer 已消费），窗口窄但存在。 |
| P2-1 空 uploads | **通过** | 根条目恰好一次、解压创建 `extracted/uploads`、空目录三方清单相等；无根/双根拒绝。 |

## 2. 新增/残余问题

### N-P1-1 `cmd_commit_record`：replace 成功后目录 fsync 失败，latest 已指向 passed

- 位置：`scripts/shangqing-backup-common.py:537-568`（`cmd_commit_record`），同构 `cmd_atomic_record:571-589`。
- 触发：日志写+fsync 成功、`os.replace(tmp, latest)` 成功，随后 `_fsync_dir(directory)` 因 IO 错误失败抛异常；调用方 `cleanup_and_record`（`restore-drill.sh:134-140`）按“latest 未推进”处理并把退出码改 1。
- 后果：latest 实际已是本轮 `result=passed cleanup=verified`，与非零退出不一致，自动化只读 latest 得到误导性 passed；注释与修复报告“任一步失败 latest 保持上一条”不成立。另：日志 `os.write` 单次调用未循环，部分写入（磁盘满边界）后 fsync 成功仍提交 latest，日志行截断而 latest 为 passed。
- 测试覆盖：现有用例只注入“日志为目录”在 replace 前失败，未注入 replace 后 fsync 失败与部分写。
- 修复：replace 后 fsync 失败须回滚或改写 latest 为非 passed 记录（或先 fsync 目录再 replace 并接受耐久性语义变化，须明示）；日志写入循环写满并校验字节数。验收：故障注入 `_fsync_dir` 在 replace 后失败，latest 不得为 passed 或退出码与 latest 一致；部分写注入同理。

### N-P1-2 `arm_watchdog` 计数写失败被吞，看门狗预算可绕过

- 位置：`scripts/shangqing-backup-failsafe.sh:73-107`（`arm_watchdog`），计数更新 `:85-86` 带 `|| true`，其后无条件 `systemd-run`。
- 触发：状态更新持续失败（状态文件损坏、锁异常、磁盘满）而 systemd-run 成功；或并发 helper 读到同一计数。
- 后果：`watchdog_count` 永不增加，`MAX_WATCHDOG` 预算永不耗尽，看门狗无界链式重试；并发时 unit 名含 `$$` 使多条链并行。恢复本身幂等，不直接破坏服务，但违背有界重试设计，长期噪声与状态文件争用，且掩盖状态层故障。timer 创建成功但计数未落盘时，下一轮仍按旧计数武装。
- 测试覆盖：未注入状态更新失败；现有看门狗用例只测正常计数与武装失败标记。
- 修复：计数更新失败即视为武装失败——不创建 timer、置 `watchdog_arm_failed`、告警退出；或以 timer unit 存在性/单调序号作预算依据。验收：注入 state-update 失败，断言无新 timer、标记落盘、新批次被阻断；并发双 helper 只产生一条链。

### P2-A MySQL 隔离残余（真实环境核实项）

- `SHOW GRANTS` 逐行校验依赖真实输出格式：角色、部分撤销（partial revokes）、额外 USAGE 行变体未经真实 MySQL 验证；校验为大小写敏感子串匹配，格式变化可能误拒（失败关闭）或漏检。受限用户为 `'localhost'` 账号，若 mysql 客户端默认走 TCP 127.0.0.1 且 skip-name-resolve，导入将失败关闭——可用性须真实核实。`MYSQL_PWD` 经环境传递，/proc 可见范围限 root。以上均失败关闭，不构成逃逸，但决定真实演练能否跑通。

### P2-B uploads 残余

- `_ensure_dir_nofollow` 为路径式 mkdir+lstat 后按路径 open，检查与打开间换链接的 TOCTOU 未用 openat(dir_fd) 绑定；新鲜 700 临时目录使触发需本地并发写者。清单全量驻留内存、递归深度无界（条目/字节上限已强制，深层目录 RecursionError 失败关闭）。隐含父目录入账不计入条目上限，极端深路径下 entries 字典可超 max_entries 数倍，内存有界性弱于宣称。

### N-P0-1 mysql 客户端命令绕过受限账号以 OS root 执行；合法触发器 DEFINER 阻断 passed

- 位置：`shangqing-restore-drill.sh:265` 导入未加 `--binary-mode`/`--local-infile=0`；`backup-mysql.sh:56-57` `--routines --triggers` 不剥离 DEFINER。
- 触发：dump 含 `system <cmd>`、`\!`、`source`、`tee`、`pager` 客户端命令（MySQL 文档：`--binary-mode` 才在非交互输入禁用除 charset/delimiter 外客户端命令）；无锚/v1 封顶 incomplete 仍执行导入。`LOAD DATA LOCAL INFILE` 在 local_infile 开启时可读本地文件入演练表。
- 后果：OS root 命令执行，可读 identity/配置、改记录，受限账号与 grants 校验全被绕过。另一面：真实触发器 `DEFINER=\`root\`@\`localhost\`` 以受限用户导入被拒（1227），真实演练恒 failed；授 SET_USER_ID/SUPER 又形成持久化逃逸，不可。
- 测试：fake 只正则识别跨库 SQL，无客户端命令/DEFINER 用例。
- 修复：导入加 `--binary-mode --local-infile=0`；私有明文副本上安全改写/剥离 DEFINER（不得误改字符串数据）或 dump 端处理；真实 MySQL 验证客户端命令不执行、带触发器全链路 passed。GTID 开启时 `SET @@GLOBAL.GTID_PURGED` 亦须核（`--set-gtid-purged=OFF` 未设）。

### N-P1-3 看门狗 defer 断链、backup_alive 假阴性、在途 helper 无复检

- defer 路径 `arm_watchdog || true; exit 0`（failsafe:148-153）：武装失败/预算耗尽无后继，旧批次停非终态永久堵 gate 且退出码 0 掩盖。预算耗尽分支不写 `watchdog_arm_failed`。
- `backup_alive`（failsafe:53-59）：starttime=unknown/读失败即判死，helper 恢复后错误终态 FAILED，pending watchdog 见终态 no-op，备份随后停 app/开只读再死则无人恢复。
- 在途 helper 只查一次 other_active_batch（无锁 sed）后直接恢复，阻塞期间新批次进入 PAUSED 可被其关只读/启 app；check_paused 保完整性但备份丢失、服务扰动。
- 修复：defer 武装失败非零退出并留标记；判死须确证（unknown 按存活处理并靠预算）；恢复动作前在状态锁内复检 phase 与 other 批次。补交错故障注入测试。

### N-P1-4 快照复制 DoS 与 grants 非精确校验

- 快照复制无大小上限且在磁盘预检前，超大/稀疏源文件可填满临时盘；`-f` 检查后换 FIFO，`O_RDONLY` 无 O_NONBLOCK 打开挂死持锁，unit 无超时。
- SHOW GRANTS：USAGE 行不查 `WITH GRANT OPTION` 尾巴；演练库作用域只黑名单四项，CREATE ROUTINE/EVENT/EXECUTE 可通过；不校验精确集合与 grantee。应改精确集合比对并补测。
- uploads 隐式父目录不受条目上限（深路径 entries 可远超 max_entries），无路径深度上限，v2 前已耗内存。

## 3. 最小必要修复清单（真实验证前）

1. N-P0-1：导入 `--binary-mode --local-infile=0`，DEFINER 安全改写，真实 MySQL 客户端命令与触发器矩阵验证。
2. N-P1-1/N-P1-2：commit-record 回滚与日志写满；watchdog 计数失败即武装失败；补故障注入。
3. N-P1-3/N-P1-4：defer 断链、判死确证、恢复前复检；快照上限/O_NONBLOCK、grants 精确集合、unit 超时。
4. 修复后重新独立审查，再进入受控真实验证。

## 4. 上轮 P2-2~P2-10 与 P3 现状

本轮修复明示只处理 P0/P1+P2-1。逐项现状：P2-2 半修复（解压逐级拒链接，打包二次遍历竞态仍在）；P2-3 仍存在（已知字段未全校验，无命令执行面）；P2-4 大部缓解（取锁后覆盖旧 passed，锁前早期失败仍留旧 passed，部分子进程仍继承锁 fd）；P2-5 仍存在（保留清理可删 latest 指向旧批次密文）；P2-6 仍存在（`.sha256` 未 fsync、identity 缺失静默换钥）；P2-7 已修复（看门狗环境传递完整）；P2-8 仍存在（双采集只检净变化、无子进程超时）；P2-9 仍存在（SIGKILL 暂存明文滞留，跨批次门使其可发现）；P2-10 仍存在（只读解除失败仍启动应用、无 server_uuid 比对）。P3：清理失败退出码、tar 根条目/目录 payload 已修；时间戳形状校验、锁文件链接、清单驻留、状态身份字段可改、timer 下次触发窗口未核仍在。

上述无一项单独阻断**受控**真实验证（试用机、测试数据、人工在场、不宣称生产恢复证明），前提是验证清单补三项人工核对：identity/recipients 前后一致（P2-6）、管理与 DSN 连接 `@@server_uuid` 一致且窗口无外部干预（P2-10）、latest 判读看时间戳/batch 且无过期批次与 staging 残留（P2-4/5/9）。开启无人值守定时运行或宣称解除部署阻断前，P2-5、P2-6、P2-9、P2-10 应修复，其余排期或逐项豁免。

## 5. 测试证明边界

能证明：shell 状态机与分支、记录提交顺序（replace 前失败）、快照绑定逻辑、tar 限额/根条目/空 uploads（真实文件系统）、跨批次门与看门狗重入逻辑（手动调用 helper 前提）、安装接受退出码 3。

不能证明：fake mysql 期望查询原样返回 fixture，`passed` 不证明 dump 含关键表/数据；fake mysql 关键字分发默认成功，掩盖真实授权、definer、触发器/外键/视图导入、SHOW GRANTS 格式、localhost 账号匹配、super_read_only 屏障；fake systemd-run 从不真正触发，timer elapse、环境传递、unit 生命周期未证明，P1-6/P1-8 场景靠手动调用 helper 模拟“被调用后逻辑对”而非“会被调用”；fake age 不证明真实格式与 identity 不匹配。故障开关 FAKE_DUMP_FAIL/FAKE_RO_FAIL_*/FAKE_APP_START_FAIL/FAKE_HEALTH_FAIL/FAKE_EXP_QUERY_FAIL 仍未启用，核心失败路径无用例。N-P1-1/N-P1-2 均无故障注入覆盖。

## 6. 真实环境验证条件

完成第 3 节最小修复并复审后，受控真实验证须逐项核实、任一不符失败关闭：python3 可用性；应用 unit 名/健康端点；systemd transient timer 属性与备份进程 SIGKILL 后独立触发、看门狗 NextElapse 窗口；MySQL 受限用户授权与 SHOW GRANTS 真实格式、localhost 匹配、super_read_only 权限、dump 触发器/routines 构成；真实 age 全链路与 identity 机外一致；带机外锚演练留证（passed、清理复查、服务恢复）；第 4 节三项人工核对。验证通过前部署阻断维持。

下一步动作：暂停等待下一步授权，先修复 N-P1-1/N-P1-2 并补测试，再谈真实环境验证。
