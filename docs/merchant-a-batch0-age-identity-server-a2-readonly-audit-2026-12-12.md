# A-2 服务器 age 身份与历史备份只读核查报告（2026-12-12）

基线：dev/mainline `0e3602a8c2b309f95606ae5b4001738c004235c5`。只读承诺：未读任何私钥内容，未写服务器，未改代码/配置，未合并 main，未部署。

## 关键前提：SSH 本轮未能建立

- 方法：`ssh -o BatchMode=yes -i ~/.ssh/id_ed25519 root@81.70.35.201`（及 ubuntu 用户各一次）。
- 结果：两次均 `kex_exchange_identification: read: Connection reset by peer`，经代理 198.19.0.1:3128 重置，与 2026-12-09 以来记录一致；属本环境 SSH 出站被代理拦截，不能据此判断服务器 sshd 状态。
- 因此 A-2-1/A-2-2 的服务器侧项目（旧 identity 存在性/权限/大小/时间、age 版本、服务器备份目录清单）**本轮未验证**，不得写成已确认。以下结论来自本地脚本与机外备份密文的公开证据。

## A-2-1 旧 identity（服务器侧未验证）

- 脚本引用路径：`scripts/shangqing-backup.sh:12`、`scripts/shangqing-restore-drill.sh:12` 默认 `/root/.config/shangqing/backup-identity.txt`，可由 `AGE_IDENTITY_FILE` 覆盖。
- 备份脚本行为（第 85-91 行）：identity 不存在时自动 `age-keygen -o` 新建并 chmod 600；每次运行用 `age-keygen -y` 从旧 identity 重建 recipients 文件（固定 `.tmp` 名后 mv 覆盖）。
- 存在性、权限是否 600、所有者、大小、修改时间：**未验证**（SSH 未通）。历史记录称唯一已知位置在试用机、用户无副本，本轮无新证据推翻或证实。

## A-2-2 age 环境（服务器侧未验证）

- 脚本调用：`age -R "$RECIPIENTS_FILE"` 加密（backup.sh:303、backup-mysql.sh 经 AGE_RECIPIENTS_FILE）、`age -d -i "$IDENTITY_FILE"` 解密（restore-drill.sh:229/239）；启动时校验 age/age-keygen 存在。
- 服务器 age 版本：**未验证**。age 官方工具自 v1 起 `-R` recipients 文件支持多行多 recipient、同一密文可被任一对应 identity 解密；但服务器实际版本与多 recipient 实测须 A-3 前在服务器确认。

## A-2-3 历史备份（本地机外副本实测）

对象：`~/workspace/ai-saas-offmachine-backup/20261208-173411/`（2026-12-08 批次机外副本）。

| 文件 | 字节 | SHA-256 与 manifest |
|---|---|---|
| saas_billing-20261208-173411.sql.age | 210276 | 一致（acaf0236…afc） |
| uploads-saas_billing-20261208-173411.tar.age | 10440 | 一致（836ff59d…5c5b1） |
| backup-manifest-…173411.txt | 597 | format=v1，created_at=2026-12-08T17:34:11+08:00 |

- 方法：本地 `sha256sum` 复算与 manifest 比对一致（.sha256 文件内为服务器绝对路径，本地直接 `-c` 不适用，改人工比对）。
- recipient 核查（不解密）：两密文文件头均为 `age-encryption.org/v1` + **单个** `-> X25519 …` stanza，即每份密文只加密给一个经典 X25519 recipient。stanza 中的是临时公钥，不能反推 recipient 公钥本身；结合脚本每次仅由旧 identity 派生单行 recipients，可判定历史备份为旧 identity 单 recipient（脚本证据+文件头证据，非解密验证）。
- 服务器上是否还有更新批次备份：**未验证**（SSH 未通）。

## A-2-4 历史备份恢复风险

- 历史密文只依赖服务器旧 identity；无证据证明旧 identity 有独立副本（机外目录只有密文/manifest/校验和）。
- 若旧 identity 丢失或试用机释放（2027-01-04），2026-12-08 及此前单 recipient 密文将永久不可恢复——P0 风险，但当前数据为开发/测试数据、无真实商家数据，实际损失限于历史快照。
- 完整性：哈希一致只证明密文未损坏，不证明可解密/可恢复；隔离恢复从未实证（既有结论不变）。
- 用户新身份（Mage 经典 X25519、Proton Pass+双机 727 B 身份库恢复已验证，用户自述）**不能**解密历史单 recipient 密文，只能用于未来双 recipient 备份。

## A-2-5 新旧兼容与脚本缺陷

- 兼容性：新旧均为经典 X25519，age `-R` 多 recipient 机制上可同批双加密、各自独立解密；服务器版本待确认。
- 现脚本阻断：每次运行覆盖重建 recipients 文件，手工加入的用户 recipient 会被静默删除，退回单 recipient——A-3 必须先改。
- A-3 最小改造（既有定版）：独立额外 recipients 文件、锁内合并、唯一临时文件原子替换、格式/后量子校验、缺失/为空/非法整批失败关闭、旧 recipient 指纹断言、manifest 记录 recipient 完整 SHA-256 指纹（同步 v3 解析器）。
- 恢复侧：restore-drill 只接受单 identity 文件；双身份分别验证需允许指定 identity 路径逐一演练，用户新私钥不交服务器，用户侧在本人手机验证。

## 风险分级

- P0：旧 identity 单点且无独立副本，历史密文随试用机释放永久不可恢复（数据为测试数据，降实际影响）。
- P1：SSH 出站被代理拦截，服务器现状持续未核实，A-3 实施前必须解决连接路径（如用户在腾讯云控制台开 WebShell 协助，或代理放行）。
- P1：recipients 覆盖重建缺陷，未改前禁止手工加 recipient。
- P2：manifest v1 无 recipient 指纹，历史批次 recipient 只能靠脚本+文件头推断。

## A-3 前置条件

1. SSH 或等效只读/操作通道恢复，先补 A-2 服务器侧核查（identity 元数据、age 版本、备份清单）。
2. 用户提供新身份公开 recipient，完整 SHA-256 指纹三方核对（私钥永不发送）。
3. 双 recipient 失败关闭改造与测试获单独授权。
4. 双身份分别解密同一新备份、数据库与 uploads 分别核验后，旧 identity 才可讨论退役（另行授权）。

## 七问回答

1. 旧 identity 是否存在：未验证（SSH 未通；脚本默认路径与历史记录指向试用机）。
2. 权限是否正确：未验证。
3. 历史备份 recipient：单个经典 X25519（旧 identity），文件头单 stanza+脚本证据。
4. 可恢复证据：无；仅哈希完整性一致，未做解密/隔离恢复。
5. 永久丢失风险：有，旧 identity 无独立副本，试用机 2027-01-04 释放后历史密文不可恢复。
6. 新身份能否加入双 recipient：机制可行（同为经典 X25519），须先改 recipients 覆盖缺陷并确认服务器 age 版本。
7. A-3 缺什么：连接通道、公开 recipient+指纹、改造授权。
8. 本轮变更：无任何服务器/文件/配置/数据库变更；仅新增本报告。
