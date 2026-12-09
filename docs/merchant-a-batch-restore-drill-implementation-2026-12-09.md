# A 批恢复演练脚本修复：代码层实施报告

日期：2026-12-09。依据：最终设计 `92767b0b122197e781da0cf7119b681421e79708`、失效保护竞态补充 `fa0c8c39390eeb9363a160844de9125b23690709`、原方案 `aec3063`、补充审查 `a897623`。

本轮只做代码层实施与合成环境测试：未连接试用服务器，未接触密钥/age identity/`.env` 真实内容，未执行真实备份/解密/恢复，未改服务器/systemd/Nginx/数据库配置，未停重启任何真实服务，未部署、未合并 main、未建标签、未强推，未改商家业务代码。**本报告不宣布 A 批部署阻断解除。**

## 提交与文件

| 提交 | 内容 |
|---|---|
| `ee9001f` | 新增 `scripts/shangqing-backup-common.py`（manifest 严格非执行解析、uploads 清单聚合、tar 校验与安全解压、期望值摘要、状态锁转移、原子发布）+ `scripts/test-backup-common.py` |
| `ddf1d2c` | `scripts/shangqing-backup.sh` 重写（写入暂停、失效保护武装、双采集、暂存、认领、原子发布、保留清理）；新增 `scripts/shangqing-backup-failsafe.sh`；`scripts/backup-mysql.sh` 小改（调用方指定暂存目录与批次文件名）；`scripts/install-trial-ops.sh` 小改（python3/flock 检查、failsafe/common 安装权限、状态目录） |
| `c89bfb2` | `scripts/shangqing-restore-drill.sh` 重写（锚核对、v2 解析、聚合三方、账本摘要、期望行数、孤儿/跨租户、清理复查、三态记录） |
| `97d1809` | 新增 `scripts/test-restore-drill.sh` 合成集成测试 |
| 本提交 | `docs/acceptance/trial-backup-monitoring-2026-12-04.md` 口径同步 + 本报告 |

## 设计要求落实情况

- 数据库一致性屏障：停应用 + 连接/事务/元数据锁核查 + `super_read_only` 开启回读 + 每阶段复核（应用仍停、只读仍开、状态未接管、软期限）；原始状态保护（应用本停/只读本开即中止不认领）；维护计划不冒充暂停，无 `best_effort` 降级。
- 双重采集：期望值 dump 前后各采集并逐项精确相等；`applying`/非 applied 账本、视图/例程/事件非零即中止。
- uploads 同源：清单从实际 tar 条目计算，恢复侧 tar/解压/目录树三方聚合相等；链接、特殊文件、穿越、重复、非 UTF-8 双侧拒绝；安全解压排他创建不跟随链接。
- manifest v2：严格非执行解析（重复键、未知 `rows_`、注入字符、CR/BOM、超长均解密前失败）；v1 最高 `incomplete`；批次与文件名互派生。
- 机外信任锚：无锚最高 `incomplete`，锚不符 `failed` 且不解密；同目录 SHA 不宣称防篡改。
- 互斥锁：备份/恢复共用全局 `flock`（取锁失败退出 2、不改记录），覆盖发布与保留清理；helper 不取全局锁，只短暂取状态锁。
- 失效保护竞态：状态锁内原子认领（`COMPLETING` 与 `FAILSAFE_TAKEOVER` 互斥），认领在恢复+健康验证后、发布前；timer 取消只是清理，未确认不发布；helper 先落盘接管后幂等恢复，重复/误跑/nonce 不符安全；恢复失败保留 timer/退避重试上限 3 次并告警。
- manifest 原子发布：密文先落名、manifest 最终名硬链接为提交点、latest 原子切换（废弃 `cp`）；接管/失败批次不发布、latest 不动。
- 三态：`passed` 要求数据库、uploads、批次、完整性、关键数据、清理复查全过；清理失败强制 `failed`；开始即覆盖旧 `passed`；残留只报告不自动删且封顶 `incomplete`。
- 环境依赖明确检查：python3 缺失退出 2 不回退 shell 解析；其余命令缺失退出 2。

## 测试结果（合成环境，真实运行）

- `python3 scripts/test-backup-common.py`：18 项全过（manifest 注入/重复/CR/BOM、恶意 tar 条目、三方聚合、空 uploads、账本摘要、状态认领单胜者、nonce）。
- `bash scripts/test-restore-drill.sh`：61 项全过。覆盖正常备份+带锚恢复 `passed`、无锚 `incomplete`、错锚不解密、密文损坏、manifest 注入、v1 封顶、孤儿、applying、导入失败、清理删库失败强制 `failed`、磁盘预检、残留封顶不删、并发锁、uploads 篡改重算 SHA 仍失败、原停机/原只读不认领、未知连接、双采集不一致、timer 取消未确认不发布、认领后 helper 空转、接管竞态、helper 幂等/nonce、SIGTERM 恢复、SIGKILL 后 helper 恢复。
- 既有测试：`test-backup-mysql.sh`、`test-backup-retention.sh`、`test-backup-integrity.sh` 均 PASS；全部脚本 `bash -n` 通过。shellcheck 本机未安装，未运行。

## 未验证事项（必须真实环境验证）

- 目标服务器 python3 可用性、systemd transient timer 属性（`AccuracySec`/`RemainAfterElapse`/stop 后查询语义、SIGKILL 后独立触发）、应用 unit 名与健康端点、MySQL 管理账号 `super_read_only` 权限与 `performance_schema.metadata_locks` 可读性、真实 age/MySQL 8 备份恢复全链路、暂停窗口时长与健康检查告警噪声。
- 本机无 age/MySQL/shellcheck，合成测试用替身证明脚本逻辑与状态机，不证明真实工具行为。

## 剩余风险

沿用设计残余风险：主机 root 篡改不在证明范围；停应用切断在途请求无优雅排空；schema 完整指纹未在恢复侧重算；机外锚依赖操作者分离存放纪律；掉电后 transient timer 丢失靠开机自启；外部操作者暂停窗口内干预以中止批次收敛。

## 结论

代码层实施完成，具备进入独立代码审查的条件。部署阻断**未解除**：须独立审查通过后，另行授权在真实试用环境核实依赖并做最新批次带锚演练留证，再讨论阻断解除与部署。

下一步动作：暂停等待独立审查与下一步授权。
