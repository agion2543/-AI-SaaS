# A 批恢复演练脚本：第三轮独立代码审查报告

日期：2026-12-09。审查基线：`dev/mainline` HEAD `6d9512830e2f429bc2f9d2a45fcee640af2102e9`，重点提交 `3b7842f282ed7bebf7366b59bc1ccc655fe7b43d`、`6e0ad0667ada0e0544666186e6615b6f71c39ec4`、`28015aa8bb74b2dc1aef3b8c5b3dc87dcbabfae8`、`5e56e32e138a1e27e2388ce525e7bc20dfa580fc`、`6d9512830e2f429bc2f9d2a45fcee640af2102e9`，对照第二轮独立审查 `805016f386eebad2c8dcb0c287ffd38a94cda07a` 与第一轮 `badbbd6ec522a62a5b1e12a519b5d1016d1764f9`。

本轮只读审查实际代码、提交差异与测试，并做本地合成复现；未连接试用服务器，未接触 age identity、密钥或 `.env`，未执行真实备份、解密或恢复，未修改代码，未合并 main、部署、建标签或强推。部署阻断未解除。

## 结论先行

- **未发现新的 P0；N-P0-1 主逃逸路径在代码层已关闭，但仍属部分修复，真实 MySQL 语义零证明。** 全部 mysql 客户端入口已统一 `--binary-mode --local-infile=0`，无锚/v1 走同一导入；但 grants 作用域仍是通配模式（下划线未转义），规范化有性能与变体边界。
- **仍有 P1 残余四项，当前未达到受控真实环境验证的最低安全门槛**：grants 作用域非精确、演练 unit 无超时、`latest.commit-failed` 无消费者导致误导性 passed 仍可达、helper 无后继窗口宽于实施报告承认范围。须先完成第 4 节最小修复清单并复审。
- N-P1-1、N-P1-2、N-P1-3、N-P1-4 均为主体修复、残余边界；合成测试复跑 `test-backup-common.py` 51 项 OK、`test-restore-drill.sh` passed=139 failed=0，只证明脚本逻辑与故障分支自洽，不证明真实 MySQL/systemd/age 行为。

## 1. 五提交核对

五提交为严格线性链，`805016f` 是第一提交父提交，HEAD 为最后一提交；区间 `805016f..6d95128` 共 8 文件 `+1386/-130`，无业务代码、部署配置或 main 合并。顺序与内容：`3b7842f` 记录回滚/快照上限/清单限额（common +218/-48、测试 +167）；`6e0ad06` dump 规范化与 grants 精确校验 common 层（+341、测试 +100）；`28015aa` binary-mode 接线、规范化副本导入、快照上限接线、GTID 关闭（5 文件）；`5e56e32` 看门狗预算原子化、恢复 guard、存活三态、gated state-create（common +101、failsafe +96/-43、backup +4/-2、测试 +169）；`6d95128` 仅新增第三轮实施报告 +71，完整 SHA 与内容核实无误。

## 2. 上轮问题逐项复核

| 项 | 结论 | 证据与说明 |
|---|---|---|
| N-P0-1 客户端命令/DEFINER/GTID | **部分修复** | 演练 admin/受限用户/导入（`shangqing-restore-drill.sh:59,268-269`）、备份 admin 与期望查询（`shangqing-backup.sh:69,187`）、failsafe admin（`shangqing-backup-failsafe.sh:204`）全部带 `--binary-mode --local-infile=0`，无旁路；`backup-mysql.sh:61` 加 `--set-gtid-purged=OFF`。mysqldump 典型条件注释触发器、视图 `SQL SECURITY DEFINER`、字符串内 DEFINER 字面量、典型 GTID_PURGED 均合成验证正确剥离/保留且对象计数一致（`shangqing-backup-common.py:937-1001`）。残余见 T-P1-1、T-P2-1、T-P2-2。 |
| N-P1-1 记录提交边界 | **主体修复，残余 P1** | 日志全量循环写+fsync 先于 latest rename、旧 passed 不被回滚恢复、部分写/日志 fsync 失败不推进 latest（`common.py:589-595,692-751`）。但回滚不可能时写的 `latest.commit-failed` 无任何消费者（T-P1-3），误导性 passed 路径仍在。 |
| N-P1-2 看门狗计数 | **主体修复，残余 P1** | 计数锁内递增先落盘后建 timer、预算耗尽写标记、defer 武装失败非零（`common.py:1385-1416`、`failsafe.sh:75-140`），无界重试已堵。残余为无后继窗口与预算双倍消耗（T-P1-4、T-P2-3）。 |
| N-P1-3 跨批次/存活 | **主体修复，残余 P1** | gated state-create 与 guard 复检在正常路径使跨批次恢复与新暂停互斥（`common.py:1364-1382,1419-1438`）；存活未知不终态化、确认死亡才终态化。残余同 T-P1-4。 |
| N-P1-4 快照/grants | **部分修复** | 快照 `O_NONBLOCK\|O_NOFOLLOW`、fstat 拒非普通文件、复制前/中双重上限、失败删部分副本（`common.py:525-586`），接线 manifest 1MiB、密文=声明字节、`.sha256` 4096，磁盘预检在快照前（`restore-drill.sh:161,183-219`）；FIFO/符号链接/稀疏大文件/超限合成均立即拒绝。uploads 深度 64、长度 1024、隐式父目录计入上限。grants 权限集合精确，但作用域非精确（T-P1-1），unit 超时未实现（T-P1-2）。 |

## 3. 新增/残余问题

### T-P1-1 grants 作用域是通配模式，非精确库名

授权 `restore-drill.sh:255-258` 对 `` `saas_restore_drill_...`.* `` 未转义下划线，校验正则 `common.py:1074-1076` 只接受未转义形式，fake 同样输出未转义形式（`test-restore-drill.sh:160`）。MySQL 库级 GRANT 中 `_` 是单字符通配，须写 `\_` 才是字面库名；当前受限用户实际对所有同长度、仅下划线位不同的库名持有该权限集，dump 可用 `DATABASE()` 动态构造同模式兄弟库名尝试建库建表，清理只删精确演练库。反之把授权改成正确转义后，真实 `SHOW GRANTS` 显示转义形式，现有校验器会拒绝（本地合成已复现：未转义通过、转义报形状错误）。修复须授权转义、校验器只接受转义形式、fake 改真实格式，并加兄弟库不可建/不可访问用例。另 `cmd_validate_drill_grants` 只读 stdin 前 65536 字节（`common.py` 该函数），超长输出的尾部额外授权行会被截断忽略——本地合成复现：完整文本被拒、截断到 65536 字节后被接受；真实输出虽短，仍应改全量读取并限长失败关闭。

### T-P1-2 演练 unit 超时仍未实现

`deploy/trial/shangqing-restore-drill.service:6-10` 无 `TimeoutStartSec`，`deploy/` 与安装脚本全无 Timeout 设置；第二轮 N-P1-4 明确包含 unit 超时，第三轮报告未提及。FIFO 挂死已堵，但 mysql 导入/元数据锁、age、规范化任一挂死仍无限期持 `backup-restore.lock`，阻断后续备份与演练，latest 停在 incomplete。

### T-P1-3 `commit-failed` 标记无消费者，误导性 passed 仍可达

回滚/标记在 `common.py:626-689`，replace 后 fsync 失败回滚在 `:727-738`；但全仓 `commit-failed` 只有写入方与单元测试引用，无读取方。演练侧 `restore-drill.sh:61-65` 丢弃 stderr 与退出码细节，`:136-142` 把 code 5 折叠成普通失败且注释仍称“latest 未推进”；Go 消费者 `internal/observability/status.go:163-205` 只读 latest 本身，见 `result=passed` 即报 passed，不看标记。本地合成复现：replace 成功、目录 fsync 失败、回滚均失败 → 退出码 5、标记存在，但 latest 仍为 `result=passed`，UI 仍显示通过。另一复现：预置标记后成功提交 passed，标记不被清除、永久残留。另持久目录 fsync 失败时 log 已有 passed 行而 latest 回滚为 incomplete，log/latest/退出码不一致，现有测试 `test-backup-common.py:390-405` 只断言标记与 code 5。触发需 IO 故障属窄窗口，故 P1；但“标记使 latest 不可信”的宣称在消费者层不成立。修复：消费者识别标记、成功提交清除标记、透传 code 5。

### T-P1-4 helper 无后继窗口宽于报告承认范围

claim 在 `failsafe.sh:148-176`，恢复锁 `:181-185`（第二 helper 直接 exit 0 不武装），guard `:186-195` 在武装 `:196` 之前，计数递增与 `systemd-run` 在 `:84-115`。合成复现一：计数已落盘后、timer 创建完成前 SIGKILL helper → 无 timer、`watchdog_arm_failed=false`、phase=`FAILSAFE_TAKEOVER`、app 停、只读开，无后继。复现二：其他批次 state 文件损坏使 guard 返回 1 → helper exit 1、无 timer、服务未动、标记为 false，属确定性路径。恢复耗时超过看门狗间隔（健康检查上限约 70s > 默认 60s）时预武装 timer 先触发并因恢复锁退出，此后 holder 在结尾重武装（`:253`/`:288`）前被杀同样无后继。后果：服务停在停机/只读态，非终态批次经 gate 阻断后续备份，只能人工处置。修复：武装前移到 guard 之前，或给 guard/claim 失败留带预算重试，并补四类故障注入。

### T-P2-1 规范化性能与内存无界放大

`common.py:776-845` 逐字节 token 化、`1004-1028` 全量载入，上限 1GiB 但无时间/内存预算。本地合成 0.5MB token 密集 INSERT 约 2.19s、峰值 RSS 约 70MB；4MB 极端输入峰值 RSS 约 729MB。真实 dump 涨到百 MB 即分钟级耗时、GB 级内存，可能 OOM 或长期持锁；无锚路径同样先规范化。需流式/提速，或明确大小与时间预算并与 unit 超时配套。

### T-P2-2 规范化第二道屏障不完整、变体仅失败关闭

命令集 `common.py:769-770` 缺 `use/ego/go/help/clear/nopager/notee/print/prompt/warnings` 等，仅语句首词检测，反斜杠形式仅拒 `\!`；合成 `DELIMITER // ... system id//`、`use saas_billing;`、`ego`、`\s` 均通过规范化。实际屏障是 `--binary-mode`，当前不构成逃逸，但报告表述过宽。GTID 变体 `SET GLOBAL GTID_PURGED=`、`SET @@GTID_PURGED=`、组合 SET 靠后 GTID、`SET SESSION SQL_LOG_BIN=0` 不剥离（`:886-909`），导入被受限用户拒绝，属可用性边界；`backup-mysql.ps1` 未同步 `--set-gtid-purged=OFF`。列名恰为 `definer` 的等值比较被误报畸形而整轮失败；未加引号 IP 主机剥离后残留语法错误。mysqldump 典型形式不受影响。

### T-P2-3 看门狗预算双倍消耗且耗尽后无法终态化

存活/未知与恢复失败路径每周期武装两次（预武装 `:196` + 结尾 `:253`/`:288`），默认 180 次预算实际只覆盖约 90 分钟，重复 timer 争锁空转。预算耗尽后即使恢复已验证、备份确认死亡，`:260-265` 仍因标记保留非终态 exit 1，批次永不终态化、gate 永久阻断后续备份，无文档化清除路径。结尾重武装应改为仅预武装已失效时执行，并给已验证批次一条可终态化路径。

### P3 残余

`backup_alive` 不查进程状态，僵尸 pid+starttime 匹配即判存活，靠预算烧完兜底；Go 消费者不识别 `result=incomplete`，UI 显示 unknown；`arm_watchdog` 对 phase 已终态的 rc=3 按计数失败处理可误报非零；初始 timer 未传递 `FAILSAFE_WATCHDOG_SECONDS/MAX` 环境，首个 helper 用默认值。

## 4. 真实验证前最小修复清单

1. T-P1-1：grants 授权转义下划线、校验器只接受转义形式、fake 改真实格式、grants 输入全量限长读取；补兄弟库用例。
2. T-P1-2：演练 unit 加 `TimeoutStartSec` 并验证超时后锁释放；规范化给出大小/时间/内存预算（T-P2-1）与之配套。
3. T-P1-3：`commit-failed` 接消费者、成功提交清除标记、透传 code 5；补 log/latest/退出码一致性断言。
4. T-P1-4：武装前移或 guard/claim 失败带预算重试；补 SIGKILL 于递增后、guard 确定性失败、长恢复、锁退出四类故障注入。
5. 修复后重新独立审查，再进入受控真实验证。

## 5. P2-2～P2-10 与 P3 现状

五提交未系统性解决旧 P2/P3，第三轮报告亦明示不在范围。P2-7 此前已修复（看门狗环境传递完整，但 fake 不校验 `--setenv`）；P2-2 局部缓解（深度限额，`_ensure_dir_nofollow` 路径式检查与打包二次遍历竞态仍在，`common.py:286-300,458-507`）；P2-4 大部缓解（取锁后覆盖旧 passed，取锁前早期失败仍留旧 passed、部分短命令继承锁 fd）；P2-3、P2-5、P2-6、P2-8、P2-9、P2-10 仍存在，证据与第二轮报告第 4 节一致，本轮无变化。P3 中清理失败退出码、tar 根条目已修；时间戳日历合法性、锁文件链接、清单驻留、状态身份字段可改、timer NextElapse 窗口未核仍在。

按受控真实验证口径（试用机、测试数据、人工在场、不宣称生产恢复证明），上述残余不必然单独阻断验证，但 P2-5、P2-6、P2-9、P2-10 必须人工前后核对：identity/recipients 前后一致、管理与 DSN 连接 `@@server_uuid` 一致且窗口无外部干预、latest 判读看时间戳/batch 且无过期批次与 staging 残留。无人值守运行或解除部署阻断前应修复。

## 6. 测试覆盖与证明边界

本轮实跑：`python3 scripts/test-backup-common.py` 51 项 OK；`bash scripts/test-restore-drill.sh` passed=139 failed=0（约 127–194s；一次并行负载下曾出现 138/1，干净重跑未复现，疑似时序敏感，建议留意）；`bash -n` 改动脚本通过；shellcheck 本机未安装未跑。

能证明：真实文件系统上的 tar/清单/快照上限与 FIFO 拒绝；mock 注入下的记录 replace/fsync/部分写回滚；dump 规范化样本与 grants 字符串集合；状态锁计数并发唯一性、gated create/guard 分支；fake 环境 shell 状态机与手动 helper 调用逻辑。

不能证明：fake age 为明文加前缀，不证明真实格式与 identity 不匹配；fake mysql 按关键字分发、期望查询返回 fixture，合成 passed 不证明 dump 含关键表/数据，也不证明真实授权、DEFINER/触发器/外键/视图导入、`SHOW GRANTS` 真实格式、localhost 匹配、`super_read_only` 权限，binary-mode 禁用亦为 fake 模拟；fake mysqldump 忽略参数；fake systemd-run 从不真正触发且不校验 `--setenv`，timer elapse、环境传递、unit 生命周期、SIGKILL 后独立触发均未证明；`FAKE_DUMP_FAIL` 等故障开关仍未启用。T-P1-1 转义、T-P1-3 消费者、T-P1-4 窗口均无自动化覆盖。

## 7. 真实环境验证前置条件与结论

完成第 4 节最小修复并复审后，受控真实验证须逐项核实、任一不符失败关闭：python3 可用性；应用 unit 名/健康端点；systemd transient timer 真实触发、NextElapse 窗口、备份 SIGKILL 后独立触发；MySQL `--binary-mode` 下客户端命令不执行、`LOAD DATA LOCAL INFILE` 被拒、兄弟模式库不可建不可访问、`SHOW GRANTS` 真实格式（含转义）与校验器一致、localhost 账号匹配、super_read_only 权限；带真实触发器/外键/视图 dump 全链路（现期望查询要求 views/routines/events 为 0，含此类对象的备份无法 passed，须先确认生产 schema 构成）；GTID 开启的真实 mysqldump 样本；代表性大小 dump 规范化耗时/内存；unit 超时与锁释放；真实 age 全链路与 identity 机外一致；带机外锚演练留证；第 5 节人工核对。

**明确结论：当前未达到受控真实环境验证的最低安全门槛。** 无新 P0，但 T-P1-1～T-P1-4 四项 P1 残余须先修复并复审；验证通过前部署阻断维持。

下一步动作：暂停等待下一步授权，先按第 4 节清单修复并补故障注入测试、复审后再谈真实环境验证。
