# A-2 补充审查：recipient 修改时间与备份加密关系（2026-12-13）

只读调查。未连接服务器、未读取私钥、未解密、未修改 recipients/脚本、未实施 A-3。服务器事实来自用户 OrcaTerm 只读核查回报；代码事实来自 dev/mainline 当前 HEAD `3680875` 及历史提交。

## 已确认事实（用户回报）

- age / age-keygen 1.0.0；旧 identity `/root/.config/shangqing/backup-identity.txt`，600 root:root，189 B，mtime 2026-12-04 14:03:55。
- recipients `/root/.config/shangqing/backup-recipients.txt`，600 root:root，63 B，mtime 2026-12-13 03:17:26；公开 recipient `age1jlgzas2j6yse6e64gsmv5tv7ldcs53vhqxjz6d00d23saucnwcjqtcd2ft`（62 字符，文件 63 B = 62+换行，单行单 recipient）；其 SHA-256（无换行）`541538922dfb8b8e0e5032c25366f528bc9ae1be79cb7dfb1a5b606a859fd626` 已本地复算一致。
- 最新备份 `saas_billing-20261213-031726.sql.age`、`uploads-saas_billing-20261213-031726.tar.age`，manifest 创建 03:17:28，保留 14 天，异地标记 `not_automated`。
- 三个 timer 存在；restore-drill 下一次预计 12 月 20 日。

## A. recipient 文件修改原因

`scripts/shangqing-backup.sh` 每次运行无条件执行（当前 HEAD 约第 105–110 行）：

```bash
if [[ ! -s "$IDENTITY_FILE" ]]; then age-keygen -o "$IDENTITY_FILE"; chmod 600; fi
age-keygen -y "$IDENTITY_FILE" > "$RECIPIENTS_FILE.tmp"; chmod 600 .tmp; mv .tmp "$RECIPIENTS_FILE"
```

即：identity 仅缺失/为空时生成；recipients **每次运行从 identity 重新派生并原子覆盖**。该行为自脚本引入（`278f86f`，2026-12-04）至当前 HEAD 所有版本一致（已核 `278f86f`/`a48c70b`/`ddf1d2c`/HEAD）。

时间吻合：`deploy/trial/shangqing-backup.timer` 为每日 03:17:00 + RandomizedDelaySec 10m；12-13 批次名时间戳 031726、recipients mtime 03:17:26、manifest 03:17:28。结论：**recipients 修改由当日备份脚本运行造成**，是预期行为而非异常改动。推论：手工追加到该文件的 recipient 会在下一次备份时被静默覆盖删除——A-3 双 recipient 不能靠手工编辑此文件，必须改脚本（独立额外 recipients 文件、锁内合并、失败关闭，见既有最终复核报告）。

## B. 备份加密时实际使用的 recipient

数据库：`backup-mysql.sh` 以 `age -R "$AGE_RECIPIENTS_FILE"` 加密（调用方传入同一 recipients 文件）；uploads：`shangqing-backup.sh` 以 `age -R "$RECIPIENTS_FILE"` 加密。加密发生在 recipients 重写之后、同一批次内。故 12-13 备份实际 recipient = 当日重写后的单行 recipient，即上列 `age1jlgz…cd2ft`，单 recipient。manifest 不记录 recipient/指纹（当前格式无此字段），此结论来自代码路径+时间戳，非 manifest 自证。

注：服务器备份命名 `saas_billing-<时间戳>` 与当前 HEAD 脚本命名 `database-<batch>.sql.age` 不同，说明服务器运行的脚本版本早于当前 HEAD（未部署新版）；但 recipients 覆盖与 `-R` 加密行为在全部历史版本一致，不影响上述结论。服务器脚本确切版本未验证。

## C. 旧 identity 与当前 recipient 对应关系

高度可信、非密码学实证：recipients 由 `age-keygen -y <identity>` 派生是唯一代码路径，mtime 与备份同秒且其后无再改证据；identity mtime 停在 12-04 14:03:55，与脚本引入日一致且此后未被重建（脚本仅缺失时生成）。因此当前 recipient 应为旧 identity 的公钥。

未验证项：未在服务器执行 `age-keygen -y` 现场比对（只输出公钥，用户可在 OrcaTerm 安全执行并回报指纹），也无解密成功记录在手。在取得该比对或 drill 解密记录前，严格标记为**未实证**，不得表述为已证明可恢复。

## D. 历史备份兼容性

12-08 机外密文（本地副本）文件头均为单个 X25519 stanza（只读查看文件头，未解密）；age 文件头 stanza 是每次加密的临时公钥，**不能**从文件头反推 recipient 是否相同。兼容性判断依据 identity 未变：mtime 12-04 后未动、脚本不轮换，故 12-08 与 12-13 密文应同为旧 identity 单 recipient 加密，旧 identity 可解两者——同样属代码+元数据推论，未实证。旧 identity 无独立副本证据（既有结论不变）；试用机 2027-01-04 释放后若 identity 随之消失，全部历史密文永久不可恢复（当前为开发/测试数据）。

## E. 自动备份与恢复演练

- backup.timer 每日 03:17 随机延迟 ≤10 分钟，Persistent=true（关机错过会补跑）；12-13 批次已实际产出，自动备份在工作。保留 14 天由脚本清理；异地 `not_automated` 与现状一致（机外仅 12-08 手工副本）。
- restore-drill.timer 每周日 04:17（下一次 12-20 与此一致），service 执行 `shangqing-restore-drill.sh`：隔离解密、导入、结构/行数/跨租户核验、uploads 清单三方比对、清理验证；定时运行无机外 anchor，结果上限 `incomplete`（exit 3，unit 设 SuccessExitStatus=3），即使解密导入全过也不记 passed。真实成功记录（`restore-drill-latest.txt`/日志）在服务器上，本轮未取得，**无证据证明 drill 曾成功**；incomplete 的解密环节若跑过，本可作为 identity 对应实证，待用户回报该文件一行结果。
- 静默失败风险：backup service 无 OnFailure 通知；失败只写本地 alert 日志。healthcheck 每 5 分钟查最新 `.sql.age` 超 36 小时告警，但 webhook 未配置（既有结论），告警只落本地日志，无人看即等于无告警。备份连续失败最迟 36 小时后才被 healthcheck 记录，且不外发。

## F. 风险等级与最小后续建议

- P1：recipients 每跑覆盖——A-3 前禁止手工追加 recipient 到该文件（会被静默删除且备份仍单 recipient，看似成功）。
- P1：旧 identity 单点且无机外副本，服务器释放即历史密文全失；用户新身份已双机恢复（既有事实），A-3 双 recipient 是唯一解，须改脚本失败关闭后实施。
- P2：drill 无 anchor 永远 incomplete、无成功证据；建议用户 OrcaTerm 回报 `restore-drill-latest.txt` 一行 + `age-keygen -y` 公钥指纹，两项只读即可把 C/D 从推论升为实证。
- P2：告警无外发通道，自动备份失败可静默 ≥36 小时；正式阶段前接 webhook 或等价通知。
- P3：manifest 不记 recipient 指纹，事后无法自证加密对象；A-3 改造时同步加入（须同步解析器）。

下一步：暂停等待 ChatGPT 复核；未授权不实施 A-3、不合并 main、不部署。
