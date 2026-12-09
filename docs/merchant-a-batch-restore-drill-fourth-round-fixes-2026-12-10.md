# A 批恢复演练脚本：第四轮定向修复实施报告

日期：2026-12-10。依据第三轮独立审查 `a3b1d32be59e0a3824dbbf7805f6a0a9e8665c26`，范围严格限定 T-P1-1～T-P1-4 与 T-P2-1。代码层修复与合成测试，未连接试用服务器，未接触 age identity/密钥/.env，未执行真实备份/解密/恢复，未合并 main、未部署。部署阻断未解除。

## 提交

- `a2beb3c158f5924145cde4d57536bcc215636a63` grants 精确转义、演练 unit 超时、规范化预算
- `20facd10701be5c7580a1bcb01c88b6a99b82af3` commit-failed 消费者、成功清除、code 5 透传
- `eb27bf11147d7972b9ba683ab182f8ebe8e7d2e5` 重复 timer 后继保障（guard/锁/被杀窗口）
- `a72c25af0319f3d1b839e3ca398508a5f7a5d661` fake mysql 记录完整 GRANT SQL（测试）
- 本报告提交（见 git log）

修改文件：`scripts/shangqing-backup-common.py`、`scripts/shangqing-restore-drill.sh`、`scripts/shangqing-backup.sh`、`scripts/shangqing-backup-failsafe.sh`、`deploy/trial/shangqing-restore-drill.service`、`internal/observability/status.go`、`internal/observability/observability_test.go`、`scripts/test-backup-common.py`、`scripts/test-restore-drill.sh`、本报告。

## 逐项修复

- **T-P1-1 grants 作用域**：GRANT 数据库名下划线按 MySQL 规则转义（`saas\_restore\_drill\_...`），校验器只接受转义形式、未转义与兄弟库作用域均拒绝；`cmd_validate_drill_grants` 全量读取 stdin 并硬限 65536 字节，超限失败关闭不截断；fake SHOW GRANTS 随 GRANT 原样回显转义形式。测试：未转义拒绝、兄弟库拒绝、超长输入拒绝、集成断言 GRANT SQL 含转义作用域。真实 MySQL 转义显示格式与兄弟库隔离仍须真实环境验证。
- **T-P1-2 unit 超时 + T-P2-1 规范化预算**：演练 unit 增加 `TimeoutStartSec=30min`、`TimeoutStopSec=2min`、`KillMode=control-group`（超时杀整个控制组释放锁，latest 停在开始时写入的 incomplete，残留次轮报告）；规范化默认上限 256MiB 输入、600s 时间预算（token 化循环内周期检查）、2000 万 token 上限，演练脚本可经环境变量调低。测试：unit 超时配置断言、规范化时间预算超限拒绝。真实 systemd 超时杀组与大 dump 耗时/内存仍须真实验证。
- **T-P1-3 commit-failed 消费者**：Go 消费者 `restoreDrillStatus` 见 `latest.commit-failed` 标记一律报 `untrusted`，永不 passed，并识别 `incomplete`；成功提交在 latest replace+目录 fsync 后才清除标记，清除失败走回滚路径；回滚标记也写不进时尝试删除 latest（absent=unavailable）；演练脚本透传 code 5 为专用退出码。测试：Go 标记存在 passed→untrusted、成功提交清除旧标记、既有回滚/code5 用例。
- **T-P1-4 helper 无后继窗口**：备份初始 timer 改为重复触发（`OnUnitActiveSec`）并传递 watchdog 环境；helper 在 claim 后、guard 与恢复锁之前先 `ensure_successor`（后继锁串行、每 invocation 消费一次预算、终态/预算耗尽停全部后继 timer 并留人工标记）；初始 timer 不活跃时先建重复 watchdog timer 再计数，被杀于建 timer 与计数之间仍有重复后继；计数确定性失败停后继并留标记，防无界重触发。测试新增：guard 其他批次状态损坏（后继已武装、服务未动、清除后恢复）、被杀窗口模拟（timer 已建计数未消费）、恢复锁竞争（第二 helper 退出且后继存在、随后恢复）；既有并发单链、预算耗尽、计数失败（改为断言已建 timer 被停）、defer、alive-unknown 用例继续通过。

## 测试结果（真实运行）

- `python3 scripts/test-backup-common.py`：56 项 OK。
- `bash scripts/test-restore-drill.sh`：passed=151 failed=0（约 142s；此前一轮 150/1 为 fake 日志截断 GRANT SQL 的测试问题，已修 fake 记录长度后全过，非时序偶发）。
- `scripts/test-backup-integrity.sh`、`test-backup-retention.sh`、`test-backup-mysql.sh`：均 PASS。
- `go test ./internal/observability/`：ok。
- 修改脚本 `bash -n` 全过；shellcheck 本机未安装未跑。

## 未解决与真实未验证

- 其余 P2/P3（T-P2-2 起）不在本轮范围，维持第三轮审查结论。
- 合成测试不证明真实 MySQL（grants 转义显示、兄弟库隔离、binary-mode、触发器导入）、真实 systemd（重复 timer 触发、超时杀组、SIGKILL 后独立触发）、python3/unit/健康端点、真实 age 全链路；均须受控真实环境验证。
- 代码层已修复、合成测试通过；是否达到真实验证门槛由第四轮独立审查判定。

下一步动作：暂停等待第四轮独立审查授权，不进入真实环境验证、不部署。
