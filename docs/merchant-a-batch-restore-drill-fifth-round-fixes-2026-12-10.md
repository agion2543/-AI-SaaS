# A 批恢复演练脚本：第五轮定向修复实施报告

日期：2026-12-10。依据第四轮独立审查 `64e0fcd3f84a17ff2585804874b1b5620cbc6fbd`，仅修复 F-P1-1、F-P1-2、F-P1-3、预算耗尽人工终态化路径与 F-P2-1。代码层修复 + 本地合成故障注入；未连接试用服务器，未接触 age identity/密钥/`.env`，未执行真实备份/解密/恢复，未合并 main、部署、建标签或强推。部署阻断未解除，本报告不授权真实环境验证。

## 提交（dev/mainline，线性链）

| 提交 | 父提交 | 内容 |
|---|---|---|
| `a5277573e29871d8364da99a26285f521a159ee2` | `64e0fcd3f84a17ff2585804874b1b5620cbc6fbd` | failsafe/backup/healthcheck 脚本 + 集成测试：有界 preclaim、终态失败关闭、挂死接管 |
| `b5ba5a0700df2a9ae96144d53dadce6877be5e22` | `a5277573e29871d8364da99a26285f521a159ee2` | common 流式规范化 + 状态锁有界等待 + drill unit `MemoryMax=512M` + common 测试 |
| `f9da0bd1940ca382e0076db55546c0d20eaf3641` | `b5ba5a0700df2a9ae96144d53dadce6877be5e22` | Go observability failsafe 状态消费者 + config/controller 接线 + 测试 |
| 本报告提交 | `f9da0bd1940ca382e0076db55546c0d20eaf3641` | 运维手册人工终态化路径 + 本报告 |

## 逐项修复

### F-P1-1 claim 前确定性失败有界化（代码层已修复）

纯 bash preclaim 计数器按（timer 链 kind、nonce 哈希）键控，不依赖 python/state；state 缺失/损坏、nonce 不符、claim 解析/IO 失败、phase 异常、python/flock 缺失、非 root、配置非法全部走 `preclaim_fail`：计数递增，达 `FAILSAFE_PRECLAIM_MAX`（默认 5，钳制 1..20）写 `<batch>.manual-review` 标记 + `backup-failsafe-status` 摘要并停链。nonce 不符只停自己链，永不误停正确链；state 类失败且链身份未知时才停本批次全部 timer。参数非法且链已知时首次即停 own timer。脚本被删/不可读的 ExecStart 失败由 unit 内嵌 bash 包装器消费同一计数预算并停 own timer（exit 127）；备份武装前预检升为 `-x`。alert 日志 1MiB 轮转一代（备份与 failsafe 两处）。错误状态可发现：摘要文件经 Go `failsafe` 状态（枚举白名单，缺失=unavailable、未知=unknown，永不冒充 ok）与 healthcheck `backup-failsafe:manual-review` 失败项双路暴露。

### F-P1-2 终态转换失败关闭（代码层已修复）

终态 `state-transition --to FAILED` 删除 `|| true`：转换 rc 非零或复读 phase 非 FAILED 时不停后继、不打印 complete、exit 1、写 manual-review 标记；rc=3 时复读 phase，确属终态才走已终态路径。`recovery_done` 记录失败在备份存活/未知分支 exit 1 + 标记（死亡分支由终态转换原子补齐）。`RECOVERY_FAILED` 转换与 retry_count 记录失败同样标记 + 非零。`stop_successors` 改为逐个 stop 后验证 inactive，枚举不完整（count 不可读）返回失败；已终态/guard 终态路径 stop 未验证一律 exit 1 + 标记，不再 rc=0 掩盖。日志写入成功不再等同状态持久化成功。

### F-P1-3 helper 挂死接管（代码层已修复，真实 systemd 语义未验证）

两处武装统一加 service 属性 `RuntimeMaxSec`（默认 300s，钳制 60..900；Type=simple 须用 RuntimeMaxSec 而非 TimeoutStartSec）、`TimeoutStopSec=30s`、`KillMode=control-group`、`User=root`，并经 `FAILSAFE_OWN_TIMER` 传递链身份。子进程不继承锁 fd：systemctl/python/mysql/curl/sleep 调用统一关闭 fd 6/7/8。successor 锁打开失败/等待超时（`flock -w`，默认 15s）、recovery 锁打开失败均失败关闭（非零 + 标记 + 不触碰服务状态），与锁被占（exit 0、后继已确保）严格区分。common 状态锁改有界等待 10s、超时 Fail code 7。挂死 helper 被 RuntimeMaxSec 杀组后，重复 timer 独立再触发（fake 证明不了，列真实验证）。

### 预算耗尽人工终态化（已文档化）

`docs/production-runbook.md` 新增专节：确认批次身份 → 备份进程存活（pid+starttime）→ 数据库 `super_read_only` 原始意图核对 → 应用健康 → 用状态工具终态化 → 停 timer 并确认 → 删标记；明确禁止删锁/state/计数/标记绕过保护、手改 phase/count、未验证先终态化、把接管批次当已发布。

### F-P2-1 规范化内存放大（代码层已修复，RSS 实测）

单遍流式 token 化：生成器逐 token 返回 span，不建全量 tuple 列表、不复制 token 文本，DEFINER/特权 SET 前瞻有界回滚；before/after 对象计数同遍双状态机，不再二次 token 化；输出区间合并增量 emit，`cmd_normalize_dump` 单份缓冲原地填充。token/时间预算保留且覆盖巨型单 token/空白长扫描；drill unit 加 `MemoryMax=512M`。语义保留（DEFINER/GTID/SQL_LOG_BIN 剥离、客户端命令拒绝、字符串逐字、计数断言），两处收紧：特权 SET 删除补空格防拼注释、跨条件注释/源文件变大小 fail-closed。

实测（子进程 `wait4` ru_maxrss，本机限流 CPU）：

| 输入 | 峰值 RSS | 耗时 |
|---|---|---|
| 2MiB `a;` 密集 | 22.8 MiB（旧 347.9 MiB） | 6.06s |
| 1MiB `;` 密集 | 21.9 MiB（旧约 181 MiB） | 1.14s |
| 16MiB 单字符串 token | 36.8 MiB | 0.25s |
| 16MiB 空白 | 36.9 MiB | 0.16s |
| 约 2.4MiB 正常 dump 形态 | 23.2 MiB | 2.42s |

RSS ≈ 输入大小 + 约 20MiB 常数，无 token 密度放大。

## 测试（真实运行，合成环境）

- `python3 scripts/test-backup-common.py`：64 tests OK（约 5.1s），含密集/超大单 token/空白/时间预算/RSS 断言（2MiB `a;` <80MiB）。
- `bash scripts/test-restore-drill.sh`：passed=192 failed=0（2m53s）。第五轮新增场景：state 缺失有界停链+标记+alert 有界、nonce 不符只停错链且正确链可恢复、python 缺失计数、exec 包装器 127 有界、alert 轮转、终态转换失败保留后继+标记+重试成功、stop 未验证非零、recovery 锁打开失败服务未触碰、子进程无锁 fd 且被杀 helper 的孤儿不持锁、武装 argv 含 RuntimeMaxSec/KillMode/OWN_TIMER/包装器、预算耗尽标记+摘要。首跑 191/192，唯一失败为旧用例期望 late helper rc=0，与新失败关闭行为冲突，已按新语义修正预期（非放宽断言：改为断言非零 fail-closed）后复跑全过。
- `scripts/test-backup-integrity.sh`、`test-backup-retention.sh`、`test-backup-mysql.sh`：均 PASS。
- `go test ./internal/observability/ ./internal/config/ ./internal/controller/`：ok，含 failsafe 四态（manual_review/ok/unknown/unavailable）。
- 修改脚本 `bash -n` 全过；ShellCheck 本机未安装，未跑。

故障场景矩阵（初始状态/注入/预期/实际/退出码/timer/人工介入）由上述集成用例逐项断言：正常、单点失败、连续失败达界、进程被杀、文件系统写失败（计数/标记/终态转换注入）、锁竞争与锁打开失败、多 helper 并发（既有用例）、重复 timer 触发（计数消费）、预算耗尽、恢复成功但终态写入失败。

## 未解决 / 真实环境未验证

- 其余 P2/P3（F-P2-2 计时盲区已随流式时间检查收窄但未单独复审、F-P2-3 commit-failed 事后标记窗口、多 helper 互停、终态遗留 timer 的 stop 确定性失败残余等）维持第四轮结论，未在本轮范围。
- fake systemd/MySQL/age 只证明脚本逻辑与故障分支自洽。真实环境仍须验证：RuntimeMaxSec 杀组后 OnUnitActiveSec 立即重触发、包装器在脚本删除时计数停链、stop own timer 语义、真实 MySQL grants/兄弟库隔离、python3/unit/健康端点、真实 age 全链路、代表性 dump 耗时/RSS 与 MemoryMax 校准。
- 残余：计数/标记/stop 全部同时失败（如文件系统只读且 systemctl 失效）时 helper 内无手段再 bound，靠 journal + 标记可发现；`/bin/bash` 本身缺失不在防护范围。

下一步动作：暂停等待第五轮独立审查授权，不进入真实环境验证、不部署。
