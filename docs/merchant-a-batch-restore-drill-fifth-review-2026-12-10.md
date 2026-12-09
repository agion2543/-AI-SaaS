# A 批恢复演练脚本：第五轮独立代码审查报告

日期：2026-12-10。审查基线固定为 `cf32a3764b8b77aff5a5141e196db28be54ba79f`，开始前确认 `dev/mainline` HEAD 与基线一致、工作区干净；对照第四轮独立审查 `64e0fcd3f84a17ff2585804874b1b5620cbc6fbd`。

本轮只读审查实际代码、完整提交差异与测试，并做本地合成故障复现；未连接试用服务器，未接触 age identity、密钥或 `.env`，未执行真实备份、解密或恢复，未修改代码，未合并 main、部署、建标签或强推。部署阻断未解除。

## 结论先行

- **无新 P0。第四轮 F-P1-1、F-P1-2、F-P1-3 均为部分修复，仍有 P1 两项，当前未达到受控真实环境验证的最低代码安全门槛。**
- **G-P1-1（F-P1-1 残余）**：flock 缺失或 preclaim 计数锁被长期占用时，计数器自身失效且不停 timer，确定性失败仍可被重复 timer 无界重触发。
- **G-P1-2（F-P1-2 残余）**：claim 后 state 写失败这一单一成因可使后继 timer 先被停掉、终态转换再失败，留下非终态批次无自动后继（有标记与人工路径、退出码非零，不再静默掩盖）。
- **F-P2-1 生产路径已修复**：流式规范化算法与旧版差分等价或更严，RSS 约为输入加约 21MiB 常数；`MemoryMax=512M` 保护宿主机方向正确，但大 dump 完成性依赖 `/tmp` 文件系统记账，未证明。
- 合成测试复跑：`test-backup-common.py` 64 tests OK（约 5.5s）；规范化定向 13 tests OK；另做三路独立合成复现（见第 4 节）。只证明脚本逻辑与故障分支自洽，不证明真实 MySQL/systemd/age 语义。

## 1. 第五轮提交核对

`64e0fcd` 之后为四提交线性链，HEAD 为最后一提交：`a5277573e29871d8364da99a26285f521a159ee2`（父 `64e0fcd`，failsafe/backup/healthcheck+集成测试，4 文件）；`b5ba5a0700df2a9ae96144d53dadce6877be5e22`（父 `a527757`，common 流式规范化+状态锁有界+drill `MemoryMax`，3 文件）；`f9da0bd1940ca382e0076db55546c0d20eaf3641`（父 `b5ba5a0`，Go observability failsafe 消费者，4 文件）；`cf32a3764b8b77aff5a5141e196db28be54ba79f`（父 `f9da0bd`，实施报告+运维手册，2 文件）。合计 13 文件 +1340/−300，未触及商家/顾客/平台业务功能、main 或部署。`common.py` 虽大改，commit-failed 相关行 diff 为零，多项遗留未修复与此一致。

## 2. 第四轮三项 P1 逐项复核

### F-P1-1 preclaim 有界失败：部分修复，残余 G-P1-1

主路径已修复：`preclaim_fail()` 按链与 nonce 哈希计数、达上限写 manual-review 标记与摘要并停链（`scripts/shangqing-backup-failsafe.sh:127-175`）；state 缺失、claim 失败、phase 异常在链身份未知时停本批次全部 timer（`:380-409`），nonce 不符且已知 own timer 时只停错链（`:391-392`）；python 缺失、非 root、配置非法进入 preclaim（`:178-201`）；脚本缺失/不可读时 unit 内嵌 wrapper 计数并停 own timer（`scripts/shangqing-backup.sh:164-178`、`failsafe.sh:273-287`，两处一致）；alert 日志轮转（`failsafe.sh:45-60`），摘要经 Go/healthcheck 暴露。

残余：

- **G-P1-1**：`:201` 检测 flock 缺失后调用 `preclaim_fail`，但计数器自身在 `:137-141` 依赖 `flock -w 5 6`；失败后只写标记并退出，不计数、不停链。计数锁被外部或挂死持有者长期占用同理。合成复现：flock 缺失连跑 7 次 rc 均为 2、timer 仍 waiting、无 count 文件；锁占用连跑 2 次 rc 均为 1、timer waiting、无 count。确定性失败每周期重触发，与“全部有界”不符。修复：计数锁失败路径须停 own/all 链或走不依赖 flock 的有界计数。
- P2：wrapper 未钳制/校验 `FAILSAFE_PRECLAIM_MAX`（`backup.sh:27,156` 原样传递，wrapper 直接比较），值为 `abc` 时永不停链（复现连跑 5 次 count=5、timer waiting、无 summary）；脚本可读但语法损坏时 wrapper 直接执行 rc=2 退出，不计数、不写标记；wrapper 不写 summary，Go/healthcheck 可能显示旧状态。
- P2：链身份未知时配置非法、非 root、python/flock 缺失、nonce 不符走 `scope=own`，`stop_own_chain()`（`:108-111`）在 own timer 无效时直接失败，坏参数路径（`:188-195`）甚至不计数。新建 unit 会传 own timer，主要是旧 unit/手工链残余。

### F-P1-2 终态转换失败关闭：部分修复，残余 G-P1-2

主路径已修复：终态转换失败不再 `|| true`，复读 phase、非 `FAILED` 时写标记、rc=1、不打印 complete（`:520-537`）；`recovery_done` 记录失败且备份存活/未知时标记并 rc=1（`:492-511`），备份死亡时由终态转换原子补齐；`RECOVERY_FAILED` 转换失败、retry_count 记录失败均标记并非零（`:548-571`）；`stop_successors()`（`:232-246`）逐个 stop 后验证，count 不可读视为枚举不完整，已终态与终态后 stop 未验证均 rc=1+标记（`:369-378,538-542`）。

残余：

- **G-P1-2**：`ensure_successor()` 在 watchdog count 更新失败时先 `stop_successors`（`:337-348`）；`mark_arm_failed()`（`:247-253`）若因同一 state 写失败成因同时失败，state 中 `watchdog_arm_failed` 仍为 false，绕过 `:513-519` 保留非终态分支，继续终态转换；转换再失败时 `:533-536` 虽写标记、rc=1，但 timer 已全部 inactive，日志仍称 `successors_retained`。合成复现（claim 后 state increment/update/终态转换均写失败）：rc=1、phase=`FAILSAFE_TAKEOVER`、app 已恢复、只读已解除、timer inactive、标记与摘要存在。后果是非终态批次无自动后继、gate 阻断新备份，只能靠人工终态化。修复：count 更新失败不得先停后继，或终态前以本地 `successor_failed` 事实（而非可写失败的 state 标志）决定保留非终态。
- P2：终态后 stop 确定性失效仍无界重触发（phase 已 `FAILED` 每轮只重试 stop，不消费预算；标记与 rc=1 已避免静默掩盖，复现连跑 3 次 rc 均为 1、timer waiting）。
- P2/P3：摘要为单文件全局状态，后续批次可覆盖前一批 `manual_review` 摘要；标记文件仍在，但 Go/healthcheck 可能不再显示。

### F-P1-3 helper 挂死后继：部分修复，残余 P2

主路径已修复：初始武装与 watchdog 武装均设 `RuntimeMaxSec`、`TimeoutStopSec=30s`、`KillMode=control-group`、`User=root`（`backup.sh:179-184`、`failsafe.sh:324-330`）；主要长-lived 子进程关闭锁 fd 6/7/8（`sysctl/pycommon:63-64`、systemd-run `:330`、mysql `:453`、curl/sleep `:485-486`）；recovery 锁打开失败失败关闭且不触碰服务（`:422-426`），successor/recovery 锁等待有界（`:298-307,427-430`）；common 状态锁 10 秒有界等待、超时 code 7（`scripts/shangqing-backup-common.py:1650-1674`）。

残余（均 P2）：successor 锁打开失败/等待超时发生在 count increment（`:337-340`）之前，不消费 watchdog 预算，备份存活或恢复持续失败时可无界重触发（复现连跑 3 次 `watchdog_count=0`、timer waiting、标记存在）；count increment 前挂死（如 `timer_active` 挂死）同理，`RuntimeMaxSec` 杀 helper 后重复 timer 理论可再触发，但每轮都在 increment 前被杀、无标记、恢复不推进（复现 2 秒模拟杀组连跑 2 次 rc=137、count=0、无标记）；初始武装配置未钳制（`backup.sh:26-27,154-157,181-182` 原样传递，极大 `RuntimeMaxSec` 可使初始 helper 长时间挂死）；少量短命子进程仍继承锁 fd（`date/mv/chmod/grep` 等），正常很快退出。

真实 systemd 语义未证明：fake 不真实触发 timer、不执行 `OnUnitActiveSec` 重复/立即重触发、不验证 `RuntimeMaxSec` 杀组后独立接管、service active 时 stop own timer、transient unit 生命周期与 `User=root`。挂死接管链在真实 systemd 上仍待验证。

## 3. F-P2-1 流式规范化与 MemoryMax

**生产路径已修复。** `cmd_normalize_dump` 单份输入缓冲加 O(1) tokenizer/counter 状态（`common.py:822` span tokenizer、`:851` 分块扫描、`:958` 对象计数双状态机、`:1062-1143` 有界前瞻快照/回滚、`:1291` cmd 路径单 `bytearray` 原地填充、输出缓冲约 2MiB），token 密度不再放大 RSS。

算法差分（旧版 `64e0fcd` vs 新版）：101 个定向用例（DEFINER 各种形态与跨条件注释、特权 SET、客户端命令、字符串转义/双写引号、反引号、注释、高字节/非法 UTF-8/NUL、未终止构造等）与 24000 个随机 token 汤用例，除有意收紧（特权 SET 删除补空格、跨条件注释边界 fail-closed）与报错先后外无语义差异；前瞻回滚线性（每 token 至多扫约 2–3 次）。证明边界：对象计数是同遍双状态机（`:1256-1262`），不是对输出字节独立再 token 化，emit 区间 bug 靠差分覆盖；MySQL 真实语义（`NO_BACKSLASH_ESCAPES`、条件注释版本执行）未用真实 MySQL 验证。

RSS 独立复测（子进程 `ru_maxrss`）：2MiB `a;` 密集 23.0MiB/4.06s；1MiB `;` 21.7MiB；16MiB `a;` 36.7MiB；16MiB 特权 SET/DEFINER 删除密集约 37.5MiB；约 32MiB 正常 INSERT 52.9MiB；64MiB 单 token 类 84.7–84.9MiB；20M 个 `;` 39.7MiB 且超限正确 Fail。RSS 约为输入加约 21MiB 常数，与实施报告量级一致；256MiB 上限外推匿名 RSS 约 277MiB（未实测满上限）。

P2 残余：

- **F-P2-2 时间预算仍非硬墙钟**：deadline 检查点未覆盖读文件循环、最终 flush 写出、尾部写出+fsync 与单次无界 C 扫描（注释/行注释/标识符 `find`、字符串正则）。实测预算 0.2s、64MiB 输入：块注释 0.33s、行注释 0.329s、标识符 0.227s、单词 0.281s 均超预算仍 rc=0；空白/字符串/密集 token 正确 rc=1。超支量级为一次 C 扫描加一次写出，相对 600s 预算与 unit 30min 兜底不构成持锁失控。既有测试用已过期 deadline，未真正证明扫描中途过期被捕获。
- **MemoryMax 完成性依赖文件系统记账**：unit 注释只算一份输入缓冲加解释器，未计同 cgroup 内保留的明文 `database.sql` 与写出的 `database.normalized.sql`。若 `/tmp` 为 tmpfs，两文件页计入 cgroup，约 dump 超 163MiB 时 normalize 阶段可被 OOM 杀；磁盘 `/tmp` 则 page cache 通常可回收。两种情形宿主机都被保护、latest 预写 incomplete 而 fail-closed，但大 dump 演练可能确定性失败。真实 systemd 记账与 OOM 杀目标未验证；`RESTORE_DRILL_NORMALIZE_MAX_BYTES` 环境覆盖无上限钳制；无测试断言 unit 含 `MemoryMax` 行。
- 非生产路径 `normalize_dump()`（`common.py:1268-1282`）仍有删除密度放大（16MiB 删除密集 RSS 约 194–231MiB），全仓生产调用只有 cmd 路径、该函数仅测试使用；未来若有生产调用方直接用它，放大回归。

## 4. 独立复现汇总

| 场景 | 结果 |
|---|---|
| state 缺失，max=3 连跑 3 次 | rc 均为 1，第 3 次 timer inactive，标记存在 |
| flock 缺失，max=3 连跑 7 次 | rc 均为 2，timer waiting，无 count（G-P1-1） |
| preclaim 锁外部占用连跑 2 次 | rc 均为 1，timer waiting，无 count（G-P1-1） |
| nonce 不符且无 own timer 连跑 7 次 | rc 均为 1，count=7，timer waiting，phase 未变 |
| wrapper `PRECLAIM_MAX=abc` / 语法损坏脚本连跑 5 次 | timer waiting；前者无 summary，后者无标记无 count |
| claim 后 state 写全失败组合 | rc=1，非终态，timer inactive，标记存在（G-P1-2） |
| phase=`FAILED` 且 stop 无效连跑 3 次 | rc 均为 1，timer waiting，count=0，标记存在 |
| successor 锁为目录/外部占用、备份存活 | rc=1，count=0，timer waiting，标记存在 |
| `timer_active` 挂死模拟杀组连跑 2 次 | rc=137，count=0，timer waiting，无标记，app 未恢复 |
| 规范化差分 101 定向 + 24000 随机 | 除有意收紧与报错先后外无差异 |
| 僵尸 PID 判活 | 状态 Z、starttime 匹配判存活（P3 未修复） |
| 标记 stat 非 ENOENT（ELOOP） | Go 落入读 latest 分支可显 passed（P3） |

## 5. 第四轮遗留 P2/P3 回归

| 项 | 结论 | 等级 | 说明 |
|---|---|---|---|
| F-P2-3 commit-failed 事后窗口 | 未修复 | P2 | 标记仍事后创建（`common.py:679-696`），replace 后文件系统转只读单成因仍可终态 `passed` 无标记、仅退出码 5 是信号；并发读窗口仍在。 |
| 多 helper 互停 | 部分修复 | P2 | preclaim 按链隔离；预算耗尽/计数失败仍停全部后继含 holder 的 successor，链身份未知 scope=all 仍停全部；现留标记不再静默。 |
| 终态 timer 残留 | 部分修复 | P2 | stop 逐个验证；枚举仅 `count+1`，count 损坏/偏低时更高编号链不枚举；`is-active` 出错当 inactive 假验证；`backup.sh` on_exit 停 timer 未验证。 |
| 预算双耗 | 部分修复 | P2 | 单 invocation 只耗一次；锁竞争/guard 失败/并发各耗一次，`timer_active` 假阴性或旧链可建第二条链；`WATCHDOG_SECONDS/MAX_WATCHDOG` 仍无钳制。 |
| 预算耗尽 | 部分修复 | P2 | 标记+摘要+停链与人工终态化 runbook 已有；恢复已验证、备份已死仍拒绝自动终态化靠人工；runbook 删标记后摘要仍 `manual_review`，人工路径不完整。 |
| P2-5 保留清理删 latest 目标 | 未修复 | P2 | manifest 清扫无条件删旧批次密文，`referenced` 保护不覆盖该路径，latest 指向的旧批次密文仍可被删。 |
| P2-6 sha256 未 fsync/静默换钥 | 未修复 | P2 | identity 缺失自动生成、recipients 每轮覆写；fsync 清单不含两份 `.sha256`。 |
| P2-9 SIGKILL 明文滞留 | 未修复 | P2 | 明文 dump 临时名与父 trap 清理模式不匹配；SIGKILL 后下轮仅 gate 阻断不清 `.staging-*` 明文。 |
| P2-10 恢复顺序/实例一致性 | 未修复 | P2 | 只读解除失败仍启动应用；`orig_invocation` 未入 state；无 `server_uuid` 比对，管理与 DSN 连接可能指向不同实例，`write_paused` 无实例一致性证据。对验证结论有效性影响最大。 |
| backup_alive 僵尸 PID | 未修复 | P3 | 只查 `/proc` 存在+starttime，不查状态字段；永不终态化、烧预算转人工。 |
| timer NextElapse 重复窗口 | 未修复，仅真实可验证 | P3 | 生产代码从不读 NextElapse；长恢复后背靠背重触发烧预算窗口未核。 |
| Go 消费者错误处理 | 部分修复 | P3 | failsafe 消费者白名单良好、永不冒充 ok；标记检查仅 `err==nil` 判 untrusted，非 ENOENT 可显 passed；摘要过期仍报 ok；前端不渲染 failsafe、标签未映射。 |

遗留 P2 本身不单独阻断受控真实验证（试用机、测试数据、人工在场），前提是验证清单强制人工前后核对：identity/recipients 一致、管理与 DSN 连接 `@@server_uuid` 一致且窗口无外部干预、latest 时间戳/batch 且目标未被保留清理、staging 无明文残留、`list-timers` 查 NextElapse 与残留 timer、判读以退出码/journal/标记/API 为准不以 UI passed 为准、备份进程非僵尸。无人值守或解除部署阻断前应修复或逐项豁免。

## 6. 测试覆盖与证明边界

本轮实跑：`test-backup-common.py` 64 tests OK（约 5.5s）；规范化定向 13 tests OK；三路合成复现覆盖 preclaim/终态组合/helper 锁与挂死、规范化差分与 RSS、僵尸与标记 stat 错误。完整 `test-restore-drill.sh` 本轮未复跑（实施报告称 192/192）。

能证明：fake 环境下脚本状态机、计数、标记、退出码与 timer 文件状态自洽；规范化与旧版等价或更严、RSS 输入加常数；Go 标记判读与 failsafe 四态。

不能证明：真实 systemd 重复/立即重触发、`RuntimeMaxSec` 杀组后独立接管、service active 时 stop own timer、transient unit 生命周期、`MemoryMax` 记账与 OOM 杀目标；真实 MySQL grants/触发器/条件注释语义；真实 age 全链路；文件系统只读/掉电持久化子集；代表性 dump 耗时与 512M 校准。

## 7. 结论与最小修复清单

**明确结论：无新 P0，F-P2-1 生产路径通过；但 F-P1-1～F-P1-3 均部分修复、仍有 P1 两项（G-P1-1、G-P1-2），当前未达到受控真实环境验证的最低代码安全门槛。** 不得使用“基本通过”表述；部署阻断维持。

最小修复清单：

1. G-P1-1：preclaim 计数锁打开/等待失败与 flock 缺失路径须停 own/all 链或走不依赖 flock 的有界计数；wrapper 校验/钳制 `FAILSAFE_PRECLAIM_MAX` 并写 summary，语法损坏脚本亦计数。
2. G-P1-2：watchdog count 更新失败不得先停后继；终态前以本地 `successor_failed` 事实决定保留非终态，不依赖可能写失败的 state 标志。
3. 同批建议：successor 锁失败与 increment 前挂死增加预算消费或停链/标记闭环；初始武装参数钳制；终态 stop 确定性失效有界化。
4. 修复后重新独立审查；通过后受控真实验证仍须逐项核实 python3、应用 unit/健康端点、MySQL 版本与 grants 原文、兄弟库隔离、`--binary-mode` 客户端命令、带触发器/外键/视图 dump 与 GTID 样本、systemd 重复 timer 与挂死接管、drill 超时杀组与锁释放、`/tmp` 文件系统类型与代表性 dump RSS/512M 校准、真实 age 与机外锚留证及第 5 节人工核对，任一不符失败关闭。

下一步动作：暂停等待下一步授权，先按最小清单修复并补故障注入测试、复审后再谈真实环境验证。
