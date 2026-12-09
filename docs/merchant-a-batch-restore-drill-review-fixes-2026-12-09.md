# A 批恢复演练脚本：独立审查问题修复报告

日期：2026-12-09。依据独立审查 `badbbd6ec522a62a5b1e12a519b5d1016d1764f9`。本轮仅代码层修复与合成自动化测试：未连接试用服务器，未接触 age identity/密钥/`.env`，未执行真实备份、解密或恢复，未部署、未合并 main。**部署阻断未解除**，修复不证明真实备份恢复能力。

## 修复对照表

| 问题 | 修复 | 自动化证据 |
|---|---|---|
| P0 dump 以 root 导入可逃逸隔离库 | 演练库导入与期望查询只用一次性受限用户 `sq_drill_*`：随机口令经环境变量传递，授权仅本演练库的显式权限集（无 FILE/SUPER/GRANT OPTION/ALL PRIVILEGES，无跨库权限）；导入前 `SHOW GRANTS` 逐行校验作用域与危险权限；清理删库删用户并复查。无锚演练同样隔离。 | 跨库 `DROP DATABASE`/建用户 dump 被拒、生产哨兵完好、导入用户为受限用户且演练后已删除；危险授权注入在导入前被拒。 |
| P1-1 锚 TOCTOU | manifest 与两份密文及 `.sha256` 先复制到 700 私有临时目录（`O_NOFOLLOW`、独占创建、fsync），只对副本哈希、解析、校验、解密。 | 快照后替换源 manifest 与密文，带锚演练仍按已锚定副本通过。 |
| P1-2 uploads 解压炸弹 | 只接受未压缩 tar；拒绝稀疏条目；条目数/单文件/累计展开字节在读取与解压时流式强制上限（v2 按 manifest 期望值，v1 按默认上限）；tar 清单先与 manifest 四项比对再解压；磁盘测量失败关闭。 | gzip tar、稀疏条目被拒；超限清单在解压前失败且不落文件（common 单测）。 |
| P1-3 latest 先写 passed | 记录提交改为日志追加+fsync 在前、latest 原子改名+目录 fsync 为唯一提交点；任一步失败 latest 保持上一条非 passed 记录，退出码非零。 | 日志为目录注入失败：退出 1 且 latest 非 passed。 |
| P1-4 残留查询失败当无残留 | 残留库与残留受限用户查询区分成功为空与查询失败，后者封顶 `incomplete`。 | 残留查询故障注入退出 3。 |
| P1-5 安装/unit 把 incomplete 当失败 | 安装脚本显式接受演练退出码 3 并继续健康检查，其他退出码仍失败；`shangqing-restore-drill.service` 设 `SuccessExitStatus=3`。 | 合成安装完整走完、健康检查执行、unit 含 `SuccessExitStatus=3`。 |
| P1-6 暂停启动竞态 | helper 接管后先武装看门狗再恢复；备份存活期间看门狗周期复核实际服务/只读状态，备份在 helper 恢复后停应用/开只读再死亡时由看门狗再恢复；备份记录 pid+启动时刻防 PID 复用误判；停应用/开只读动作前复核 phase。 | 交错场景：helper 先恢复、备份随后停应用并被杀，看门狗再恢复且批次终态未发布。 |
| P1-7 跨批次旧 helper | 新备份暂停前设门：任一非终态旧批次（含 `FAILSAFE_TAKEOVER`/`RECOVERY_FAILED`/`COMPLETING`）阻断新暂停；旧 helper 发现更新活跃暂停时推迟恢复并武装看门狗，不触碰服务状态。 | 旧 `RECOVERY_FAILED` 阻断新备份；旧 helper 在新批次 `PAUSED` 时不启应用不解除只读。 |
| P1-8 helper 被杀/武装失败无兜底 | helper 在恢复前先武装看门狗 timer（完整环境传递）；被杀后看门狗重入幂等恢复；武装失败保留非终态标记并告警，该标记阻断新批次；恢复成功且备份已死才终态化。 | helper 恢复中被 SIGKILL 后看门狗恢复服务；武装失败退出非零、标记保留且阻断新备份。 |
| P2-1 空 uploads 必失败 | tar 根条目恰好一次且解压时创建 `extracted/uploads`，空目录三方清单相等；无根/双根 tar 拒绝。 | 空 uploads 带锚演练 `passed`；common 单测覆盖空树与无根/双根。 |

## 修改文件

- `scripts/shangqing-backup-common.py`：tar 限额/未压缩/稀疏拒绝/根条目、逐级无链接解压目录、快照复制、记录提交原语、状态新字段。
- `scripts/shangqing-restore-drill.sh`：受限演练用户、快照绑定、残留查询封顶、记录提交顺序、uploads 预比对与限额、磁盘失败关闭。
- `scripts/shangqing-backup.sh`：非终态旧批次设门、备份 pid/启动时刻、helper 环境完整传递、暂停动作前 phase 复核、接管终态化。
- `scripts/shangqing-backup-failsafe.sh`：看门狗武装/复核、跨批次推迟、武装失败标记、终态化条件。
- `scripts/install-trial-ops.sh`、`deploy/trial/shangqing-restore-drill.service`：incomplete 退出码处理（安装路径可由环境变量覆盖，默认不变）。
- 测试：`scripts/test-backup-common.py`、`scripts/test-restore-drill.sh`。

## 测试结果（合成环境，真实运行）

- `python3 scripts/test-backup-common.py`：21 项 OK。
- `bash scripts/test-restore-drill.sh`：102 项通过、0 失败（含原 61 项与新增 P0/P1/P2-1 场景、竞态交错、SIGKILL、故障注入）。
- 既有 `test-backup-integrity.sh`、`test-backup-mysql.sh`、`test-backup-retention.sh`：PASS。
- `bash -n` 全部改动脚本通过；shellcheck 本机未安装，未运行。

## 未验证与剩余风险

- 真实 MySQL 受限用户授权语义、`SHOW GRANTS` 输出格式、触发器/外键导入权限、本地 socket 与 `localhost` 账号匹配，须真实环境核实；合成 fake 只证明脚本逻辑。
- 真实 systemd transient timer 看门狗触发、精度与 unit 生命周期，应用 unit 名与健康端点，目标机 python3，真实 age 全链路，均未验证。
- 看门狗依赖操作者不删除状态文件；主机 root 篡改不在证明范围；看门狗预算耗尽后靠非终态标记阻断新批次并人工处理。
- 审查报告其余 P2/P3（P2-2 至 P2-10 等）不在本轮范围，未处理。
- 进入真实环境验证前仍须第二轮独立代码审查；部署阻断维持。

下一步动作：暂停等待第二轮独立代码审查，不进入真实环境演练，不解除部署阻断。
