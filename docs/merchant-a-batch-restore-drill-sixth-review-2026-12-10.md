# A 批恢复演练脚本：第六轮独立代码审查报告

日期：2026-12-10。审查基线固定为 `371fe517ca2f5df707f973eb7d6c2d659ed183b2`，开始前确认 `dev/mainline` HEAD 与基线一致、工作区干净；对照第五轮独立审查 `a8f8c20a4cf8de192ef53b932b10df0646841436`。

本轮只读审查实际代码、完整提交差异与测试，并做本地合成故障复现；未连接试用服务器，未接触 age identity、密钥或 `.env`，未执行真实备份、解密或恢复，未修改代码，未合并 main、部署、建标签或强推。部署阻断未解除。

## 结论先行

- **无新 P0。G-P1-1 主路径已修复但前导零参数残余 P1；G-P1-2 顺序单 helper 路径已修复但并发路径残余 P1；共 P1 两项，当前未达到受控真实环境验证的最低代码安全门槛。**
- **H-P1-1（G-P1-1 前导零残余）**：`FAILSAFE_PRECLAIM_MAX=08`/`09` 通过数字正则，但 bash 算术按八进制解析报错，helper/backup 两处钳制与 `count >= PRECLAIM_MAX` 比较全部失效，计数递增却永不停链。合成复现：helper `FAILSAFE_PRECLAIM_MAX=08` 连跑 12 次 count 增至 12、timer 始终 waiting；`010` 时 helper 第 8 次停、wrapper 第 10 次停，三入口不一致。预置计数文件 `count=08` 更使 `preclaim_fail` 在算术错误后异常返回、继续 claim/ensure/guard 并删除计数文件，属 fail-open。属本轮明确要求覆盖的计数参数非法/越界一致性范围。
- **H-P1-2（G-P1-2 并发残余）**：后到 helper 在取得 recovery lock 前先执行 `ensure_successor()` 并消费全批次共享的本地失败计数；计数耗尽时停掉正在恢复的 holder 的全部后继 timer，随后仍以 rc=0 退出并宣称 `successor_repeating`。holder 的进程内 `successor_failed=0/watchdog_armed=1/successors_stopped=0` 不感知 timer 已被停，终态转换再失败时留下非终态、无自动后继批次。
- 合成测试独立复跑与实施报告一致（见第 5 节），但只证明 fake 环境下脚本状态机自洽，不证明真实 systemd/MySQL/age 语义；且现有测试未覆盖上述并发交错。

## 1. 第六轮提交核对

`a8f8c20` 之后为两提交线性链，HEAD 为第二提交：`f9054aa4246fea33d181d9ae3e4efa397a485942`（父 `a8f8c20`，failsafe/backup 脚本与故障注入测试，3 文件）；`371fe517ca2f5df707f973eb7d6c2d659ed183b2`（父 `f9054aa`，实施报告与运维手册，2 文件）。合计 5 文件 +374/−42，未触及商家/顾客/平台业务功能、main 或部署。实施报告所述范围、文件与测试数字与实际 diff、断言一致；个别表述不准确之处见第 3、4 节（本地计数写失败即视为耗尽、wrapper 超大参数钳制）。

## 2. G-P1-1 preclaim 有界失败：主路径已修复，前导零残余 P1

主路径已修复：计数锁打开失败、flock 缺失、锁等待超时、计数文件非普通文件、计数写失败均写 manual-review 标记与 summary 并立即停 own 链，scope=all 时停本批次全部确定性 timer 名、计数不可读时按 watchdog 上限枚举（`scripts/shangqing-backup-failsafe.sh:141-201,120-136`）；`FAILSAFE_PRECLAIM_MAX` 非法回落 5、钳制 1..20（helper `:203-214`、backup 武装源 `scripts/shangqing-backup.sh:39-41`、wrapper 两处一致，内容哈希相同）；exec wrapper 先 `bash -n` 校验，脚本缺失/不可读/语法损坏走同一有界计数并写 summary、rc=127（`failsafe.sh:302-336`、`backup.sh:167-201`）；并发计数在 flock 内 tmp+mv 原子累加，10 并发实跑计数恰为 10、全部非零、timer 停止。

残余 H-P1-1 见结论先行；其余为 P2/P3，不单独阻断受控验证，但不得宣称“全部确定性失败均有界”：

- P2：wrapper 自身钳制对超大数值失效。独立复现：直接以 `FAILSAFE_PRECLAIM_MAX=999999999999999999999999` 运行 wrapper 连跑 7 次，count 递增至 7、timer 未停（`[ : integer expression expected`）。生产武装路径中 backup/helper 已先钳制再以 `--setenv` 传递，故生产 unit 不会带入该值；属防御纵深缺口，实施报告“三处校验/钳制”表述过强。
- P2：wrapper 计数读取依赖 `sed`。独立复现：PATH 无 sed 时连跑 7 次 count 恒为 1、timer 未停。sed 未列入 backup 武装前必需命令检查；helper 本体计数读取为纯 bash，不受影响。
- P2：空/截断为合法语法的脚本经 `bash -n` 后直接执行 rc=0、无 marker/count，timer 无界重触发；wrapper marker/summary 路径为目录时 `mv` 把临时文件移入目录而非报错，人工可见性丢失（helper 已检查非普通文件，wrapper 未同步）。
- P2：链身份未知（own timer 缺失/无效）时，配置非法、非 root、python/flock 缺失、nonce 不符走 scope=own，`stop_own_chain()` 无法停链，可无界重触发（第五轮已定 P2，生产 unit 均传 own timer）；坏参数路径不计数。state 缺失/异常 phase/claim 失败在链身份未知时 scope=all，可停 holder 后继（既有 P2，有标记不静默）；all 枚举只到可读 `watchdog_count+1` 且受未钳制 `MAX_WATCHDOG` 影响，stale count 或配置改小/大于 181 时可漏停现存 watchdog（正常流程不产生该组合，定 P2）。
- P2：锁文件、脚本路径或 alert log 被替换为 FIFO 时打开/读取可阻塞至 RuntimeMaxSec 杀组后重触发、无标记；需 root 可写目录预置，定 P2。
- P3：stop 失败时（systemctl 不可用/停不掉）各路径只能标记+非零退出，timer 仍可重触发；属外部故障，日志已如实记录 unverified。

## 3. G-P1-2 终态与后继保障：顺序路径已修复，并发残余 P1

顺序单 helper 路径已修复：watchdog count 更新失败不再先停后继，保留重复 timer 并以 successor 锁内本地计数文件有界计数，耗尽才停后继并留标记（`failsafe.sh:390-416`）；终态前以本地 `successor_failed` 事实决定保留非终态，不依赖可能写失败的 state 标志（`:582-589`）；组合故障（increment+update+终态转换全写失败）下 phase 保留 `FAILSAFE_TAKEOVER`、timer waiting、rc=1、标记+summary 存在，故障清除后重试可终态化；日志改记 `successor_failed/watchdog_armed/successors_stopped` 实际本地值，不再宣称 `successors_retained`，非终态不再称 `takeover_recovery_complete`（`:587,605,628`）。

- **H-P1-2 并发残余**：`ensure_successor()` 在 recovery lock 之前执行（`:488-498`），本地计数文件全批次共享。后到 helper 即使发现另一 helper 正在恢复，也已消费计数；耗尽时在 `:408-411` 停全部后继，随后 recovery lock 竞争失败处无条件 rc=0 退出并宣称 `another_helper_recovering successor_repeating`（`:496-498`）。合成复现（自然累积，不预置计数）：H1 成功 ensure、取得 recovery lock 并在应用启动阶段停留；其间 state 写故障出现，H2/H3 本地计数 1、2 且 timer waiting，H4 计数到 3（`FAILSAFE_PRECLAIM_MAX=3`）停 timer 却 rc=0 并称 `successor_repeating`；H1 恢复应用成功但终态转换因同一写故障失败，最终 phase=`FAILSAFE_TAKEOVER`、timer inactive、marker/summary 为 manual_review、H1 rc=1，日志却称 `successor_failed=0 watchdog_armed=1 successors_stopped=0`。真实 systemd 下停 timer 不杀正在运行的 service，该交错可发生；fake 至少证明脚本状态机允许。watchdog budget 已耗尽的后到 helper 在 `:359-363` 停全部 timer 同源。
- P2：`defer_to_other_batch()` 再次调用 `ensure_successor()`（`:427-437`），同一 invocation 可双重消费本地计数并停链，违反 `:343` 每 invocation 消费一次的注释。
- P2：本地计数文件本身不可写/非普通文件时直接视为预算耗尽，第一次失败即停后继（`:401-406`）。state 与计数文件同在 `STATE_DIR`，磁盘满/只读单成因可同时打掉两者；停链有界且留标记，故 P2，但实施报告“本地预算耗尽才停后继”表述不准确。
- P2：successor lock 打开失败/超时仍不消费预算，确定性故障可无界重触发（既有）；计数耗尽但 stop 无效时计数继续增长、timer 仍 waiting（既有同类）；arm 失败且备份存活时不补写 marker/summary，日志称 `marker_retained` 不实，Go/healthcheck 摘要漏报 manual。
- P2/P3 日志真实性残余：`:488` `marker_retained`、`:497/:512` 无条件 `successor_repeating`、`:641` `retry_no_successor` 在部分实际状态下不实；陈旧 marker/summary 与成功日志不一致；marker/summary reason 被后续通用原因覆盖。核心顺序路径宣称已改实，上述为残余误导，不掩盖 rc/phase。

## 4. P2-9 / P2-10 与真实语义遗留

- **P2-9 SIGKILL 明文滞留：未修复，人工清单部分覆盖。** 明文 dump 临时文件生成于 `.staging-<batch>` 内，父脚本 trap 清理模式不匹配隐藏临时名，SIGKILL 后无清理，下一轮备份不扫描旧 `.staging-*`。runbook（`docs/production-runbook.md:57-62`）要求验证前后检查、处置、未处置不得记 passed，能覆盖受控验证结论判定；但未给出确切文件名模式、安全处置与复查方法、未处置前禁止下一轮备份。人工核对不能替代代码清理/阻断，无人值守不覆盖。
- **P2-10 恢复顺序/实例一致性：未修复，人工清单部分覆盖且一处不可执行。** 备份与 failsafe 均在 `super_read_only` 解除失败后仍启动应用；管理连接与 DSN 无 `server_uuid` 比对；`orig_invocation` 仅记日志未入 state。runbook 要求核对顺序、两连接 `server_uuid`、InvocationID，但未说明 DSN 查询方法（不暴露密码）、查询时点与最终证据；且 InvocationID 标识应用 service invocation 而非 MySQL 实例、重启后必然变化，“与 state/日志记录是否对应同一实例”判据有误，操作者可能无法判定或误判，须先修正文案。
- **真实 systemd/MySQL/age 遗留未被现 runbook 完整覆盖。** 第六轮只新增 P2-9/P2-10 两项，未纳入第五轮要求的人工核对（identity/recipients 一致、latest 时间戳/batch 与保留清理、list-timers NextElapse/残留、以退出码/journal/marker/API 判读、备份进程非僵尸）及真实语义核实（python3/app unit/健康端点、MySQL 版本与 grants 原文/兄弟库隔离/`--binary-mode`/触发器外键视图与 GTID、systemd 重复 timer 与挂死接管、drill 超时杀组与锁释放、`/tmp` 文件系统与 MemoryMax 校准、真实 age 与机外锚）。合成测试不能证明 `OnUnitActiveSec` 重触发时点、`RuntimeMaxSec` 杀组后接管、停 timer 与 active service 关系、transient unit 回收、真实 grants 转义、age 错钥、tmpfs 记账。仅按现 runbook 执行，人工核对不能覆盖这些遗留；其余第五轮 P2/P3（commit-failed 事后窗口、保留清理、sha256 fsync、僵尸 PID、Go 消费者等）维持原结论。

## 5. 测试审查与证明边界

独立复跑（真实运行）：`bash scripts/test-restore-drill.sh` 完整回归 238/238 通过（3m53s）；`python3 scripts/test-backup-common.py` 64 tests OK（约 14s）；`test-backup-integrity.sh`/`test-backup-retention.sh`/`test-backup-mysql.sh` 均 PASS；`go test ./internal/observability/` ok（cached）；`bash -n` 相关脚本通过；ShellCheck 未安装未运行。与实施报告数字一致。

断言有效性：新增断言真实验证 rc、timer 文件状态、phase、marker、summary 与日志一致性，非仅验日志；唯一改动的旧断言是 count 失败由“停 timer”改为“保留 timer”，与 G-P1-2 新要求一致，非放宽；未发现删除或弱化其他断言。缺口：并发断言只验 preclaim 计数与停链，未覆盖多 helper ensure/recovery 交错（H-P1-2 正由此漏过）；并发用例 `conc_rc` 逻辑只能证明至少一个非零、count 只断言 `>=5` 而非精确值（独立合成 20 并发实际精确 20，但测试本身证明不了）；非法 max/语法损坏只断言跑满后 inactive，不断言停链时点与 count 精确值；锁超时用例依赖 sleep 时序有 flaky 风险；wrapper 只抽取 failsafe 一份测试（两份内容经核一致）；前导零/超大参数、sed 缺失、FIFO、空脚本、链身份未知、all 枚举边界、defer 双消费、计数文件不可写均无断言。fake systemd/MySQL 不证明真实语义，见第 4 节。

## 6. 结论与最小修复清单

**明确结论：无新 P0，G-P1-1 主路径已修复但前导零残余 P1，G-P1-2 顺序路径已修复但并发残余 P1，共两项（H-P1-1、H-P1-2），当前未达到受控真实环境验证的最低代码安全门槛。** 不得使用“基本通过”表述；部署阻断维持，不授权连接服务器、真实备份恢复或部署。

最小修复清单：

1. H-P1-1：所有数值（`PRECLAIM_MAX`、`PRECLAIM_LOCK_WAIT`、`MAX_WATCHDOG`、计数文件内容）在三入口统一长度限制并十进制规范化（`10#` 或拒绝前导零）；确保 `preclaim_fail` 任何算术错误都退出而非返回主流程；补 `08`/`09`/`010`/超大值与 `count=08` 故障注入断言。
2. H-P1-2：后到 helper 确认 recovery holder 存在时不得消费本地失败预算、不得停后继，ensure 失败不得 rc=0；或将 `successor_failed/successors_stopped` 做成跨进程共享事实，holder 终态前复读并复查 timer 实际状态。补并发 H1/H2/H3/H4 故障注入测试，断言 timer/phase/rc/marker/log 一致。
3. 同批修 defer 双重消费、arm 失败备份存活补 marker/summary、无条件 `successor_repeating/retry_no_successor/marker_retained` 日志；明确计数写失败、successor lock 失败、stop 无效的有界策略或人工边界。
4. runbook 补齐 P2-9 确切检查/处置/复查与禁跑下一轮条件，修正 P2-10 InvocationID 判据并补 `server_uuid` 查询方法与时点；将真实 systemd/MySQL/age 人工核对清单完整纳入 runbook。
5. 修复后重新独立审查；通过前不进入真实环境验证。试用机 2027-01-04 自动释放，排期须为真实验证与机外备份留余量，若下一轮复审再出新 P1，先评估受控验证加人工核对或缩小复杂度，不默认无限轮次。

下一步动作：暂停等待下一步授权，先按最小清单修复 H-P1-1、H-P1-2 并补参数与并发故障注入测试、复审后再谈真实环境验证。
