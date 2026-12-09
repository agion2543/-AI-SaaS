# A 批恢复演练脚本：第四轮独立代码审查报告

日期：2026-12-10。审查基线固定为第四轮修复后 `dev/mainline` HEAD `e76e04a6a5f9e25a831c1589e83034a45b4e69c5`，不跟随后续分支变化；对照第三轮独立审查 `a3b1d32be59e0a3824dbbf7805f6a0a9e8665c26`。

本轮只读审查实际代码、完整提交差异与测试，并做本地合成故障复现；未连接试用服务器，未接触 age identity、密钥或 `.env`，未执行真实备份、解密或恢复，未修改代码，未合并 main、部署、建标签或强推。部署阻断未解除。

## 结论先行

- **未发现新 P0。** T-P1-1 代码层已修复；T-P1-2 定时 unit 路径已修复；T-P1-3 主体已关闭；T-P1-4 主路径已修复但**部分修复**。
- **仍有 P1 三项，当前未达到受控真实环境验证的最低安全门槛**：claim 前确定性失败被重复 timer 无界重触发且不耗预算（F-P1-1）；终态转换失败仍停全部 timer 并以 rc=0 掩盖（F-P1-2）；helper 挂死时无超时、重复 timer 不产生新实例，后继链永久沉默（F-P1-3）。须先完成第 4 节最小修复清单并复审。
- 合成测试复跑：`test-backup-common.py` 退出 0、`test-restore-drill.sh` passed=151 failed=0、`go test ./internal/observability/` 相关用例 PASS。只证明脚本逻辑与故障分支自洽，不证明真实 MySQL/systemd/age 语义。

## 1. 五提交核对

五提交为严格线性链，`a3b1d32` 是第一提交父提交，HEAD 为最后一提交：`a2beb3c158f5924145cde4d57536bcc215636a63` grants 精确转义/unit 超时/规范化预算（6 文件）；`20facd10701be5c7580a1bcb01c88b6a99b82af3` commit-failed 消费者与清除、code 5 透传（6 文件，含 Go observability）；`eb27bf11147d7972b9ba683ab182f8ebe8e7d2e5` 重复 timer 后继保障（5 文件）；`a72c25af0319f3d1b839e3ca398508a5f7a5d661` fake 日志完整 GRANT（2 文件）；`e76e04a6a5f9e25a831c1589e83034a45b4e69c5` 仅新增第四轮实施报告，完整 SHA 与内容核实无误。无业务功能、main 合并或部署。瑕疵：三提交带入 `scripts/__pycache__/*.pyc` 二进制产物（P3 仓库卫生）。

## 2. 第三轮四项 P1 逐项复核

| 项 | 结论 | 证据与说明 |
|---|---|---|
| T-P1-1 grants 作用域 | **代码层已修复，真实语义未证明** | 授权 `shangqing-restore-drill.sh:263` 下划线转义为 `\_`，符合 MySQL 库级 GRANT 字面语义；校验器 `shangqing-backup-common.py:1102` 只接受转义形式、恰两行、权限集合与 grantee 精确；超长输入读 65537 字节后拒绝、不再截断（`:1123-1131`）。合成复现：未转义、双反斜杠、下划线位与末字符兄弟库、NUL 尾巴、70k 处藏额外授权行均拒绝。fake 只是回显 GRANT，不证明真实 `SHOW GRANTS` 格式、兄弟库隔离及 `partial_revokes=ON` 下的匹配/显示。 |
| T-P1-2 unit 超时/规范化预算 | **定时路径已修复，规范化部分修复** | `deploy/trial/shangqing-restore-drill.service:15-17` `TimeoutStartSec=30min`/`TimeoutStopSec=2min`/`KillMode=control-group`；脚本无 setsid/nohup，子进程同 cgroup，锁随进程死亡释放，最长持锁约 32min；latest 解密前覆写 incomplete，超时误 passed 不可达。规范化 256MiB/600s/20M token 已接线，但内存放大与计时盲区仍在（F-P2-1、F-P2-2）；手动/安装入口无超时包装（F-P3-2）。 |
| T-P1-3 commit-failed 闭环 | **主体已关闭，残余 P2** | Go 唯一 latest 读取方 `internal/observability/status.go:163-172` 见标记报 `untrusted`，经管理端接口到系统健康页；成功提交在 replace+目录 fsync 后才清除标记（`common.py:734-745`）；Shell 透传 code 5。合成 11 场景中回滚成功、标记写失败、清除失败、旧标记再成功等终态均一致。残余：标记事后创建而非事前武装，单故障全败与并发读窗口仍可短暂/终态误显 passed（F-P2-3）。 |
| T-P1-4 helper 后继 | **部分修复，残余 P1 三项** | 时序改为 claim（`shangqing-backup-failsafe.sh:166-200`）→ `ensure_successor`（`:95-152,203`，恢复锁与 guard 之前）→ 恢复锁 → guard → 服务变更/验证 → 终态 → `stop_successors`；初始 timer 重复触发并传递 watchdog 环境，guard 他批损坏、计数后 SIGKILL、创建后计数前 SIGKILL 均已有后继。但 claim 前失败、终态转换失败、helper 挂死三条路径仍断链或无界（F-P1-1～3），“有界后继保障”尚不成立。 |

## 3. 新增/残余问题

### F-P1-1 claim 前确定性失败无界重触发、不耗预算、不停 timer

state 缺失（`failsafe.sh:161-164`）、nonce 不符（`:175-178`）、claim 解析/IO 失败（`:195-197`）、phase 异常（`:191-193`）、python 缺失/非 root/参数非法（`:34-56`）都在 `ensure_successor` 之前退出；重复 timer 每周期重触发，`watchdog_count` 永不增加、无标记、无停止。合成复现：自有 state 损坏连跑 3 次均 rc=1、timer 仍 waiting、alert 日志每轮 +1 行且无轮转；nonce 不符、state 缺失同。服务 exec 失败（脚本缺失/不可执行）同理 helper 根本不运行、预算永不消费。后果：无界噪声、永不恢复、gate 永久阻断后续备份，与实施报告“never unbounded”表述不符。修复：claim 前失败须停 timer 或走有界计数/标记路径。

### F-P1-2 终态转换失败仍停全部 timer 并 rc=0

终态 `state-transition ... || true` 后无条件 `stop_successors`、打印 complete、exit 0（`failsafe.sh:290-296`，guard 完成路径同型）。合成注入转换失败：rc=0、phase 停 `FAILSAFE_TAKEOVER`、app 已恢复、全部 timer inactive——非终态批次无后继且退出码掩盖。`recovery_done` 记录失败仅告警继续终态化（`:274-277`）同属此类。修复：转换失败不得清理后继、须非零退出并保留可发现标记。

### F-P1-3 helper 挂死时无后继

transient service 未设 `TimeoutStartSec/RuntimeMaxSec`（`shangqing-backup.sh:156-160`、`failsafe.sh:124-128` 均无）；`flock 7`（`:103-104`）、common 状态锁、mysql/systemctl 调用均无超时。`OnUnitActiveSec` 以 service 上次激活为基准，service 仍 active 时 timer 不产生新实例——恢复挂死即永久沉默，预算也不再消费。另子进程继承 fd7/fd8 锁：合成复现 SIGKILL helper 本体后，存活子进程持有 successor 锁，下一 helper 阻塞至子进程退出；锁文件不可开时 `exec 7>` 失败被吞、无锁继续，串行化静默失效。修复：helper 超时、子进程关闭锁 fd、锁打开失败失败关闭。

### P2 残余（均已合成复现）

- **F-P2-1 规范化内存放大未被预算约束**：token 化全量 tuple 列表且两次 token 化、chunks+join 双份（`common.py:792-867,964,1018,1043-1054`），unit 无 `MemoryMax`。实测 1MiB 分号峰值 RSS 181MiB、2MiB `a;` 重复 345MiB（约 170 倍）；20M token 上限对应数 GB，试用机 2G 内存下数 MiB token 密集 dump 即可 OOM 并可能波及 mysqld/应用。
- **F-P2-2 600s 计时盲区**：deadline 仅每 8192 token 步检查（`common.py:803`），巨型单 token 内层扫描、对象计数、主循环、读写均不查。预算 0.2s 下 16MiB 空白 12.0s 正常完成未报错；最终由 unit 30min 兜底。
- **F-P2-3 commit-failed 事后标记窗口**：replace 后文件系统转只读这一单一成因可同时使回滚两路、标记创建、删除 latest 全败，终态 latest=`result=passed`、无标记、退出 5，Go/UI 显示通过（仅 journal exit 5 是信号）；replace 生效到标记创建之间并发读亦短暂见 passed。修复方向：replace 前预置标记、成功后清除。
- **多 helper 互停 timer**：预算耗尽/计数失败的 helper 无条件停全部后继（`failsafe.sh:107-110,139-143`），包括正在恢复的 holder 的 successor；复现中 holder 恢复失败后无任何 timer 且不告警。计数损坏同样停掉初始 timer。
- **终态遗留 timer**：`stop_successors` 全部 `|| true` 不验证（`:82-86`）；stop 持续失败时终态 helper 每周期重触发、rc=0、不耗预算；count 损坏时枚举范围外链遗留。
- **预算耗尽不可终态化（T-P2-3 残余）**：恢复已验证、备份确认死亡，仍因 `watchdog_arm_failed=true` 保留非终态 rc=1，人工再跑相同；无文档化人工路径。timer 创建失败同；确定性创建失败每轮重试同一 unit 名、count 不消费。
- **预算双耗残余**：单链每 invocation 消费一次已修，但锁竞争、defer、guard 失败、并发双 helper 各消费一次；`timer_active` 假阴性会建第二条重复链使消耗翻倍；长恢复退出后立即重触发背靠背烧预算。
- **fallback 窗口与配置无界**：初始 timer 不活跃时 claim 后、timer 创建完成前 SIGKILL 仍无后继；`FAILSAFE_WATCHDOG_SECONDS=0` 被接受生成 `OnUnitActiveSec=0s`，MAX 极大值使预算名存实亡。

### P3 残余

预算环境变量/CLI 无上限钳制（`inf`/`nan` 被接受、`0` 静默换默认）；手动/安装入口无超时、超时杀客户端后 mysqld 服务端会话可能残留；前端未映射 `untrusted/incomplete` 标签（英文原样、info 类型，告警显著性不足）；log 尾行与 Shell echo 在 replace 后失败时仍为 passed 且 Python 错误详情被丢弃（无 log 消费者、退出码权威）；Go 标记检查仅 `err==nil` 判 untrusted，非 ENOENT 错误落入读 latest 分支；`backup_alive` 僵尸 pid 仍判存活；common docstring 与 fallback 顺序矛盾；alert 日志无轮转；提交带入 `.pyc`；unit 超时仅 grep 存在性断言、规范化时间测试不覆盖巨型 token。

## 4. 真实验证前最小修复清单

1. F-P1-1：claim 前确定性失败停 timer 或有界计数+标记，exec 失败亦须有界；alert 日志轮转。
2. F-P1-2：终态转换/`recovery_done` 记录失败不得停后继、非零退出、保留标记。
3. F-P1-3：helper transient service 加超时，子进程关闭锁 fd，锁打开失败失败关闭；补挂死注入测试。
4. 预算耗尽后给出可操作的人工终态化路径并文档化（与 F-P1 同批处理，避免永久 gate 阻断）。
5. 修复后重新独立审查，再进入受控真实验证。F-P2-1 建议同批至少加 `MemoryMax`，或明确接受为受控验证已知残余。

## 5. P2/P3 回归现状

T-P2-1 部分修复（见 F-P2-1/2）；T-P2-2 规范化第二屏障未改（命令集仍缺 use/ego 等、GTID 变体与 `backup-mysql.ps1` 未同步，维持第三轮结论，实际屏障是 `--binary-mode`）；T-P2-3 部分修复（双倍武装已消除，耗尽不可终态化仍在）。旧 P2-2～P2-10 四轮 diff 未触及相关逻辑，维持第三轮报告第 5 节原状；P2-5、P2-6、P2-9、P2-10 受控验证时仍须人工前后核对（identity/recipients 一致、管理与 DSN 连接 `@@server_uuid` 一致且窗口无外部干预、latest 时间戳/batch 且无过期批次与 staging 残留），无人值守或解除部署阻断前应修复。P3 中 Go 识别 incomplete、初始 timer 环境传递已修，僵尸判活、timer NextElapse 窗口未核仍在。

## 6. 测试覆盖与证明边界

本轮实跑：`test-backup-common.py` 退出 0；`test-restore-drill.sh` passed=151 failed=0（约 142s）；`go test ./internal/observability/` 相关用例 PASS；`systemd-analyze verify` 对 drill unit 无语法错误；三路合成复现覆盖 grants 拒绝集合、超长输入、commit-failed 11 场景、helper 状态机/锁/计数/互停/遗留/僵尸/fd 继承。

能证明：转义字符串生成与校验器接受/拒绝集合、超长失败关闭、预算参数接线、mock 故障下记录状态机终态与退出码透传、Go 标记判读与消费者清单完整性、fake 环境 shell 状态机分支。

不能证明：真实 MySQL 转义存储/显示/兄弟库隔离与 `partial_revokes` 语义；真实 systemd 重复/立即重触发、transient unit 生命周期、超时杀组与锁释放、SIGKILL 后独立触发（fake 从不触发、忽略 `--on-active/OnUnitActiveSec/--setenv`、stop 永成功）；真实 age 格式与 identity 不匹配；代表性 dump 规范化耗时/RSS 与 30min 是否足够合法演练；真实文件系统只读/掉电后的持久化子集。十场景中 timer 创建前后 SIGKILL、计数前后 SIGKILL、guard 失败、锁竞争、长恢复、备份死亡、多批次、timer 创建失败、状态损坏、预算耗尽均已合成复核，结论见第 2、3 节；真实接管责任仍待真实 systemd 验证。

## 7. 真实环境验证前置条件与结论

完成第 4 节最小修复并复审后，受控真实验证须逐项核实、任一不符失败关闭：python3 可用性；应用 unit 名/健康端点；MySQL 版本与 `partial_revokes`、转义 GRANT 后 `SHOW GRANTS` 原文与校验器一致、演练用户不可建/不可访问下划线位兄弟库、localhost 匹配、super_read_only 权限；`--binary-mode` 下客户端命令不执行、`LOAD DATA LOCAL INFILE` 被拒；带真实触发器/外键/视图 dump 全链路与 GTID 样本；systemd 重复 timer 真实触发、helper SIGKILL/挂死后独立接管、drill 超时杀组与锁释放、latest 非 passed、残留被下轮报告；代表性 dump 规范化耗时/RSS 与预算校准；真实 age 全链路与 identity 机外一致；带机外锚演练留证；第 5 节人工核对。

**明确结论：当前未达到受控真实环境验证的最低安全门槛。** 无新 P0，T-P1-1/T-P1-2/T-P1-3 代码层主体关闭，但 F-P1-1～F-P1-3 三项 P1 残余须先修复并复审；验证通过前部署阻断维持。

下一步动作：暂停等待下一步授权，先按第 4 节清单修复并补故障注入测试、复审后再谈真实环境验证。
