# A 批恢复演练脚本：最终定向修复实施报告

日期：2026-12-10。依据第六轮独立审查 `7837c8810023535a556ae6bb3efafa73f663523c`（审查基线 `371fe517ca2f5df707f973eb7d6c2d659ed183b2`）。本轮未连接试用服务器，未接触 age identity、密钥或 `.env`，未执行真实备份、解密或恢复，未合并 main、部署、建标签或强推。部署阻断未解除。

## 提交

- `c467e4a53752ea5bba8b360b9a6733046843fc03`（父 `7837c88`）：`scripts/shangqing-backup-failsafe.sh`、`scripts/shangqing-backup.sh`、`scripts/test-restore-drill.sh`。
- 本报告与 `docs/production-runbook.md` 为后续独立提交（见 git 历史）。

## H-P1-1 数值规范化与算术失败关闭（代码层修复）

helper、backup、exec wrapper 三入口统一十进制解析：长度上限（9 位，wrapper 计数 6 位钳制）、前导零剥离、`10#` 强制十进制，永不八进制。覆盖 `FAILSAFE_PRECLAIM_MAX`、`FAILSAFE_PRECLAIM_LOCK_WAIT_SECONDS`、`FAILSAFE_MAX_WATCHDOG`、`FAILSAFE_WATCHDOG_SECONDS`、`FAILSAFE_RUNTIME_MAX_SECONDS`、`FAILSAFE_LOCK_WAIT_SECONDS`、alert 上限、backup 侧 retention/pause 数值，以及计数文件（preclaim count、watchdog_count、本地 ensure 失败计数、retry_count）。`08`/`09` 按十进制 8/9，`010` 三入口一致为 10；超大整数、负数、空值、非数字在 helper 走有界 preclaim 失败、backup 在进入暂停前失败、wrapper 回落默认值并钳制 1..20。计数文件值非法时失败关闭停链并留 marker，不再异常返回继续 claim（`count=08` 递增为 9 并按预算停链）。wrapper 计数读取改纯 shell（不再依赖 sed），marker/summary 非普通文件不再误移，空脚本走有界计数。

## H-P1-2 多 helper 并发恢复安全（代码层修复，简化所有权）

恢复所有权简化为单一持有者：先取得 per-batch recovery lock，才允许 ensure successor、消费 watchdog/本地失败预算、停 timer 与恢复。后到 helper（非持有者）不消费共享或本地失败预算、不停 holder 后继；它短暂轮询确认 successor timer 实际 active 后以 rc=0 退出并记录实际 unit 名；无 timer 可见且 watchdog_count=0 时只补建 watchdog1（不消费预算、不停任何 timer），补建失败写 marker/summary 并 rc=1。日志删除无条件 `successor_repeating`/`marker_retained` 宣称，改为实际 `successor_timer_active=<unit|none>`、`successors_stopped=<0|1>`。defer 不再二次 ensure（消除双重消费），以本地 ensure 结果加实际 timer 状态决定退出码。ensure 全部失败路径（successor lock 打开/超时、arm 失败、count 更新失败、watchdog_count 非法）统一走 owner 本地有界计数，耗尽停后继并留 marker/summary；arm 失败且备份存活时同样写 marker/summary。终态转换失败时复查 successor timer，缺失则尝试补建，日志记录实际状态。复杂度变化：删除“先 ensure 后抢锁”的跨进程共享预算消费，状态修改权收敛到单一持有者，竞态面缩小；代价是非持有者在 holder ensure 窗口内需短暂轮询。

## 直接关联与 P2-9/P2-10

`defer_to_other_batch()` 双重消费已消除；successor lock 失败、计数不可写、timer 停止失败均有界并留人工标记。P2-9：代码新增 gate，残留 `.staging-*` 阻断新备份且不自动删除，trap 清理补隐藏明文临时名；runbook 写明确切检查、处置、复查与禁跑条件。P2-10：runbook 修正 InvocationID 与 MySQL 实例身份的错误对应，补 `server_uuid` 查询方法、时点与恢复顺序判据。真实 systemd/MySQL/age 人工核对清单已完整写入 runbook。

## 测试（真实运行，合成环境）

- `bash scripts/test-restore-drill.sh` 完整回归：首跑 283/284，唯一失败为并发 helper 重复 arm watchdog（非持有者补建与 holder ensure 竞态），已以轮询确认加仅 count=0 补建修复，未删除或放宽断言；复跑 **284/284 通过（3m23s）**。新增断言覆盖 `08`/`010`/`count=08`、超大/负数/空值、wrapper 超大钳制、H1–H4 并发（holder 状态写失败、H2–H4 不消费不停链、本地计数恰为 1、终态失败后 successor 保留、故障清除后终态化）、successor lock 有界、staging gate；断言同时检查退出码、phase、timer 实际状态、marker、summary 与日志。
- `python3 scripts/test-backup-common.py`：64 tests OK。
- `test-backup-integrity.sh`、`test-backup-retention.sh`、`test-backup-mysql.sh`：均 PASS。
- `go test ./internal/observability/`：ok。
- `bash -n` 相关脚本通过；ShellCheck 未安装，未运行。

合成测试只证明 fake 环境下脚本状态机自洽，不证明真实 systemd 重触发/杀组、MySQL grants 语义、age 全链路或文件系统语义。

## 剩余清单与门槛结论

- P0：无已知。P1：H-P1-1、H-P1-2 代码层修复，待独立审查确认，不自称关闭。
- P2/P3：维持第六轮审查结论中未纳入本轮者（如链身份未知 scope、FIFO 阻塞、stop 外部故障、commit-failed 事后窗口、僵尸 PID 等），及 P2-9/P2-10 须按 runbook 强制人工核对；真实 systemd/MySQL/age 语义未验证。
- **结论：是否达到受控真实环境验证最低代码门槛，须待本轮独立审查判定；本报告不作通过宣称。** 若审查再发现 P1，按停止条件暂停真实验证并重新评估简化或替换恢复机制，不默认开启后续轮次，不为赶试用机释放期限降低安全要求。

下一步动作：暂停等待独立审查授权，不进入真实环境验证、不部署。
