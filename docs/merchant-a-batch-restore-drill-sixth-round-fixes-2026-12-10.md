# A 批恢复演练第六轮最小修复实施报告（2026-12-10）

依据：第五轮独立审查 `a8f8c20a4cf8de192ef53b932b10df0646841436`、第六轮任务书及补充验收。范围仅 G-P1-1、G-P1-2 同路径；未连服务器、未接触 age identity/密钥/.env、未真实备份/解密/恢复、未合并 main、未部署。合成测试不证明真实 systemd/MySQL/age 语义。

## G-P1-1 preclaim 有界失败

- 计数锁打开失败、flock 缺失、锁等待超时、计数文件非普通文件、计数写失败：均写 manual-review 标记与 summary 并立即停 own 链（scope=all 时停本批次全部确定性 timer 名，计数不可读时按 watchdog 上限枚举），不再无界重触发且不耗预算。
- `FAILSAFE_PRECLAIM_MAX` 在 helper、backup 武装源与 exec wrapper 三处校验/钳制（非法回落 5，钳制 1..20）；wrapper 写 summary。
- exec wrapper 先 `bash -n` 校验：脚本缺失/不可读/语法损坏均走同一有界计数路径（flock 串行、tmp+mv 原子计数；flock 缺失/锁失败/计数写失败立即停 own timer），rc=127。
- 并发 preclaim 故障注入：10 并发全部非零、计数原子累加、timer 停止。

## G-P1-2 终态本地事实

- watchdog count 更新失败不再先停后继：保留重复 timer，以 successor 锁内本地计数文件（不依赖可能写失败的 state）有界计数；本地预算耗尽才停后继并留标记，人工终态化。
- 终态前以本地 `successor_failed` 事实决定保留非终态，不依赖 state `watchdog_arm_failed` 标志；组合故障（increment+update+终态转换全写失败）下 phase 保留 FAILSAFE_TAKEOVER、timer waiting、rc=1、标记+summary 存在，故障清除后重试可终态化。
- 日志与实际一致：移除 `successors_retained` 宣称，改记 `successor_failed/watchdog_armed/successors_stopped` 实际值；非终态恢复日志不再称 `takeover_recovery_complete`。
- marker/summary 路径为非普通文件时明确失败日志，summary 仍尝试写 manual_review。

## P2-9 / P2-10

未改代码。已列入 `docs/production-runbook.md` 受控真实恢复验证强制人工核对清单：P2-9 SIGKILL 明文 `.staging-*` 滞留处置、P2-10 恢复顺序与 `server_uuid`/InvocationID 实例一致性；未完成核对不得认定真实恢复验证通过。

## 测试（真实运行）

- `bash scripts/test-restore-drill.sh` 完整回归 238/238 通过（3m03s）。首跑 236 通过/2 失败：一处旧断言与 G-P1-2 新要求冲突，更新为保留后继断言；一处日志误称 complete 已改名；未删除或放宽其他断言。
- `python3 scripts/test-backup-common.py`：64 项，rc=0。
- `bash scripts/test-backup-integrity.sh` / `test-backup-retention.sh` / `test-backup-mysql.sh`：PASS。
- `go test ./internal/observability/`：ok。
- `bash -n` 相关脚本：通过。ShellCheck 未安装，未运行。

## 未解决

其余 P2/P3 维持第五轮结论；真实 systemd 重触发/杀组、MySQL grants、age 全链路、MemoryMax 校准仍未验证。部署阻断未解除，暂停等待第六轮独立审查授权。
