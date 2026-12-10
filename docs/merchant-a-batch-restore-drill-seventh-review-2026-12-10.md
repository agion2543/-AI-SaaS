# A 批恢复演练脚本：第七轮独立代码审查报告

日期：2026-12-10。审查基线 `371fe517ca2f5df707f973eb7d6c2d659ed183b2`，修复提交 `c467e4a53752ea5bba8b360b9a6733046843fc03`，文档提交 `dd54fbc2c2f97b2a29c04137ff4cedaedd88e736`（审查开始时 HEAD 与远端一致、工作区干净）。只读审查实际代码、完整差异与测试并做本地合成复现；未连接试用服务器，未接触 age identity、密钥或 `.env`，未执行真实备份、解密或恢复，未修改代码，未合并 main、部署、建标签或强推。部署阻断未解除。

## 结论先行

**无新 P0；H-P1-1、H-P1-2 主路径已修复，但残余 P1 两项（R-P1-1、R-P1-2），当前未达到受控真实环境验证最低代码安全门槛。** 按停止线不默认开启第八轮修复：先评估简化或替换恢复机制（见第 6 节），不为赶试用机 2027-01-04 释放期限降低安全要求。

- **R-P1-1 非终态退出前不复查后继实际状态**（`scripts/shangqing-backup-failsafe.sh:653-658,718-734`，另 `:606-607`）：仅终态转换失败分支复查/补建（`:682-691`）；备份存活分支凭进程内 `successor_failed=0` 直接 rc=0 宣称 `watchdog_monitoring`，恢复失败分支凭 `watchdog_armed=1` 宣称 `successor_armed=1`，均不复查 timer、不写 marker。timer 在 ensure 后被停（自身链 preclaim/wrapper 有界停链、scope=all、外部 stop 均可达）即静默卡死。合成复现：恢复中停 initial timer，备份存活时 rc=0、phase=`FAILSAFE_TAKEOVER`、timer inactive、无 marker、summary=takeover；恢复失败时 rc=1、phase=`RECOVERY_FAILED`、timer inactive、无 marker、日志 `successor_armed=1`。`recheck_guard` rc=3 直接 rc=0、其他 rc 直接 rc=1 同样无复查/marker。
- **R-P1-2 recovery lock 打开失败无界重触发**（`:543-547`）：确定性失败只写 marker 后 rc=1，不消费预算、不停链，重复 timer 每轮重跑。合成复现：`recovery.lock` 为目录、`FAILSAFE_PRECLAIM_MAX=3` 连跑 7 次，全部 rc=1、timer 始终 waiting、无计数文件。与 successor lock 打开失败已走有界计数（`:428-429`）不一致。`flock -n` 非竞争错误也被当作有 holder（`:548`），timer active 时 rc=0、无标记。

## 1. H-P1-1 数值规范化：主路径已修复，残余 P2/P3

已修复：`norm_uint` 长度上限+剥前导零+`10#`（failsafe `:49-57`、backup `:42-45`），配置统一规范化、非法在暂停前/claim 前失败关闭（failsafe `:227-236`、backup `:47-56`），preclaim 计数非法停链不 fail-open（`:187-194`），wrapper 纯 shell 计数、超大钳制（failsafe `:331-359`、backup `:193-221`，两份文本一致）。`08/010/count=08` 不再八进制，三入口主路径一致。

残余（均 P2/P3，不单独阻断，但不得宣称全部入口一致失败关闭）：

- P2 wrapper 损坏计数重置（backup `:213-216`、failsafe `:351-354`）：计数文件为空、无 `count=`、末行无换行或重复行取较小值时重置/降低计数；模拟 `count=08` 无换行变 `count=1`，有换行变 9。helper 对空/非法失败关闭（`:182-187`），两入口不一致。单次损坏不至无限且 marker 已先写，定 P2。
- P2 `backup_starttime` 未规范化、字符串比较（`:268-271`）：前导零使存活备份被判死并终态化（合成复现 phase=FAILED）；生产写入为规范值，属防御缺口。
- P2 `HEALTH_RETRY_SLEEP` 未校验且原样传播（failsafe `:315,633`，backup `:129,177,328`）：`=inf` 时健康失败后 sleep 无界，仅靠 RuntimeMaxSec+watchdog 兜底。
- P2 `retry_count` 非法回落 0 并写回（`:707-710`），`MAX_RETRIES=3` 未用（`:31`）；alert 大小超 9 位回落 0 永不轮转（`:67-69`）；后继环境漏传 `FAILSAFE_LOCK_WAIT_SECONDS`、`FAILSAFE_ALERT_LOG_MAX_BYTES`（`:309-320`）；own timer 接受 `watchdog08/0/超大编号` 但枚举只查规范名，终态可漏停仍 rc=0（`:82-90,283-298`）；合法数字越界静默钳制、超 9 位前导零 helper/backup 判非法而 wrapper 接受（语义观察）。

## 2. H-P1-2 并发所有权：主路径已修复，残余见 R-P1-1/2 与 P2

已修复：recovery lock 先于 ensure（`:548-572`），非 holder 不消费本地/共享预算、不停 holder 后继，defer 不再二次 ensure 且复查 active timer（`:476-488`），ensure 各失败路径统一 owner 本地有界计数（`:390-417,428-464`），终态转换失败复查并尝试补建（`:682-691`），无条件 `successor_repeating/marker_retained` 宣称已删除。

残余 P2：非 holder 抢锁前已写 summary=takeover 覆盖 holder 的 manual_review 摘要（`:536`，marker 文件仍在、Go 摘要漏报）；抢锁前 terminal/preclaim scope=all 仍可停全部 timer（`:490-530`，第六轮已知）；配置校验在 batch/nonce 校验前，非法配置+路径型 batch 可在状态目录外写 preclaim 文件（`:225-246`，调用方固定参数，防御纵深）；非 holder 仅 `watchdog_count=0` 补建，count>0 无 active timer 只 marker 不补建（`:558-565`），补建/owner ensure 成功不复查 active 即宣称已建（`:450-468,561-563`）；非 holder 轮询每轮 state 读+枚举，count 大时耗时远超约 2s（`:551-557`）；`stop_timer_verified` 把 systemctl 任意失败当已停（`:126-129`，模拟 systemctl 全失败+终态 rc=0、timer 实际 waiting、marker 被清）；枚举依赖 watchdog_count 不陈旧，偏低漏停更高编号；日志/清理残余：`:472` 宣称 `manual_marker_attempted` 未写 marker、`clear_manual_marker` 写死 summary phase=FAILED（`:123`）、清理失败被忽略仍称 complete、多处 marker phase 写死、tmp 失败不清理可累积、ensure 成功删本地计数失败被忽略（`:466`）。P3：alert 轮转 flock 超时后无锁写、计数末行无换行判非法停链（fail-closed）、sha256sum 缺失时计数跨 nonce 共享。

## 3. P2-9 / P2-10

- **P2-9 部分修复（P2）**：gate 在备份锁后、DSN/停应用前执行，残留 `.staging-*` 阻断新备份且不自动删除（`scripts/shangqing-backup.sh:61-70`），trap 补隐藏明文临时名清理（`:139`），runbook 检查/处置/复查/禁跑条件明确（`docs/production-runbook.md:61`）。但普通失败也留 staging 使后续备份长期停摆；runbook 未给无 state、身份不明、多 staging 的升级处置，也未规定以备份锁确认无进程。明文仍须人工处置，人工核对不能替代代码清理，无人值守不覆盖。
- **P2-10 未修复代码层（P2）**：runbook 已修正 InvocationID 判据并补 `server_uuid` 查询方法/时点（`docs/production-runbook.md:62,64`），但运行时无一致性校验：DSN 解析（backup `:71-76`）与管理连接（`:95`）未绑定同一 host/port/socket，`server_uuid` 仅出现在 runbook；管理连接与 DSN 实例不一致时 `super_read_only` 可能作用于错误实例，`write_paused` 证据不成立，恢复后人工查询太晚。只读解除失败仍启动应用（backup `:112-124`、failsafe `:610-627`：失败仅置失败标志，随后无条件启动且跳过健康检查），与 runbook 顺序不一致；虽不发布备份、恢复返回失败，不能称启动保护已实现。

## 4. 测试审查与证明边界

独立复跑（真实运行）：`bash scripts/test-restore-drill.sh` **283/284**（6m14s），唯一失败 `watchdog armed before helper recovery`（`scripts/test-restore-drill.sh:668-670` 固定 sleep 1 后断言，并行负载下时序敏感；后续 watchdog 恢复断言均通过，判为 flaky 而非本轮逻辑回归，但不能宣称本轮完整回归全过）；`python3 scripts/test-backup-common.py` 64 tests OK；integrity/retention/mysql 三份 PASS；`go test ./internal/observability/` ok（cached）；`bash -n` 通过；ShellCheck 未安装未运行。

断言缺口：wrapper `count=08` 用例注释称覆盖实际未预置计数（`:1183-1197`）；坏数值/`010` 用例不断言停链时点、rc、计数精确值且只测 failsafe wrapper（`:1141-1181`）；P2-9 只测目录型 staging 且只断言任意非零（`:1254-1260`），未测 symlink/FIFO/多 staging 与无副作用；P2-10 无只读解除失败不启动、server_uuid 不一致断言；R-P1-1/R-P1-2 场景（非终态退出复查、recovery lock 打开失败有界）无断言，正由此漏过。fake systemd/MySQL/age 只证明脚本状态机自洽，不证明 `OnUnitActiveSec` 重触发时点、RuntimeMaxSec 杀组接管、停 timer 与 active service 关系、真实 grants 转义、age 错钥、tmpfs/MemoryMax 记账；runbook `:63-66` 已列真实 systemd/MySQL/age/状态判读强制人工核对，未完成不得记 passed。

## 5. 遗留清单

P0：无。P1：R-P1-1、R-P1-2 两项。P2：wrapper 计数重置、starttime/HEALTH_RETRY_SLEEP/retry_count、非 holder summary 覆盖与补建边界、stop 验证误判、P2-9 处置死角、P2-10 运行时校验与启动保护，及第六轮其余未纳入项（链身份未知 scope、FIFO 阻塞、commit-failed 事后窗口、僵尸 PID 等）维持原结论。P3：见第 1、2 节。真实 systemd/MySQL/age/文件系统语义无法由代码审查证明，属无法验证项，须受控真实环境人工核对。

## 6. 门槛结论与停止线评估

**明确结论：无新 P0，H-P1-1/H-P1-2 主路径已修复，但残余 P1 两项，当前未达到受控真实环境验证最低代码安全门槛。** 不得使用“基本通过”表述；部署阻断维持，不授权连接服务器、真实备份恢复或部署。

停止线评估：七轮审查 P1 残余 8→4→3→2→2→2，未再收敛，且新残余同属“退出路径未复查实际状态/确定性失败未有界”同一类，说明当前多 timer+多 helper+本地计数状态机复杂度已超过可逐轮补丁验证的范围。不默认开启第八轮定向修复；下一步应先比较两条路线成本再决策：一是简化机制（如单一重复 timer+单一所有者、所有非终态退出统一复查补建、全部确定性失败统一有界计数，删除非 holder 补建与多链计数），二是替换为更简单可验证的恢复方案（如备份进程外单一守护进程轮询 state 并幂等恢复）。在选定并重新独立审查通过前，暂停真实环境验证；试用机释放期限不构成降低门槛的理由，机外备份与人工恢复路径须先行保障。

下一步动作：暂停等待下一步授权，先评估简化或替换恢复机制，不进入真实环境验证、不部署。
