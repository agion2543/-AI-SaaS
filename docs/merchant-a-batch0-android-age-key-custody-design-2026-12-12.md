# 批次0阶段A：Android端 age 密钥生成与保管方案兼容性审查（2026-12-12）

审查基线：`dev/mainline` HEAD `361badae3e44fddc2ca35c26bb87f8c45fc337e7`，及 `docs/merchant-a-batch0-age-identity-custody-review-2026-12-12.md`。本轮只读设计：只查仓库脚本/文档与 Mage、Proton、age 公开资料；未连接服务器，未生成真实密钥，未读取/输出/复制/传输任何真实 identity、私钥、密码或令牌，未修改代码、脚本、配置或 recipients，未安装/登录/操作用户手机应用，未合并 main，未部署。

## 1. 结论先行

推荐目标形态为**方案2（标准 identity 私钥文本进 Proton Pass 安全笔记 + 独立离线副本，Mage 只作手机端加解密工具），但有一个前置验证门**：公开资料只证实 Mage 能导出/导入「加密身份库备份」并能导入 `age-keygen` 文件，**未证实它能显示、复制或导出标准 `AGE-SECRET-KEY-1...` 私钥文本**。因此正式生成真实身份前，用户须先用一次性测试身份在自己手机上核实该能力；核实通过才走方案2，不通过则退到方案1（Mage 身份库 + 加密导出异地双份），且不得把 Mage 专有身份库当作唯一长期副本。

无论哪种方案，用户新身份必须是**经典 X25519**（recipient 以 `age1` 开头、约 62 字符），**后量子（`age1pq`）选项必须关闭/不选**：age 的后量子 recipient 带 `postquantum` 标签，不能与经典 recipient 混在同一文件，而服务器旧 identity 是经典型——选了后量子，双 recipient 加密会直接失败，旧 identity 也无法兜底解密。公开 recipient 可经聊天交给助理；私钥、Proton 主密码、恢复短语、身份库导出密码永不经聊天、GitHub 或助理。

## 2. 当前项目 age 技术基线

- 工具与版本：`scripts/shangqing-backup.sh`、`scripts/backup-mysql.sh`、`scripts/shangqing-restore-drill.sh` 只调用系统 `age`/`age-keygen`（可用 `AGE_BIN`/`AGE_KEYGEN_BIN` 覆盖），仓库未固定版本、未做版本门禁；`scripts/test-backup-restore-age.sh` 仅在本地测试时打印版本。**服务器实际 age 版本无法确认，待 A-2 只读核实**（只需版本号，不接触密钥）。经典 X25519 recipient/identity 是 age v1 格式的长期稳定部分，正常版本均可互通；后量子需 age v1.3.0+，本项目不采用。
- recipient 格式：旧 identity 由服务器上 `age-keygen` 生成（`shangqing-backup.sh` 身份缺失时创建并 `chmod 600`），recipient 由 `age-keygen -y` 派生，为经典 `age1...`。数据库与 uploads 均以 `age -R <recipients文件>` 加密。age 规范中 recipients 文件可多行、每行一个 recipient，`age -R` 可重复，任一 recipient 对应 identity 均可独立解密——**多 recipient 在格式层完全兼容现有流程**。
- 关键缺陷（双 recipient 的真正阻碍）：`shangqing-backup.sh` 每次运行都执行 `age-keygen -y "$IDENTITY_FILE" > "$RECIPIENTS_FILE.tmp"` 后 `mv` 覆盖 recipients 文件。**手工把用户 recipient 加进现有 recipients 文件，下一次备份就会被静默覆盖删除**，且无告警。这是改造必须先修的点，不是格式问题。
- 并发：脚本在重建 recipients 前已持有 `backup-restore.lock` 的 `flock`，备份/恢复实例之间串行；但锁外的人工编辑不受保护，且临时文件是固定名 `.tmp`。改造时配置编辑须走同一把锁或原子替换，临时文件须唯一命名并 fsync 后 rename。
- 恢复流程：`shangqing-restore-drill.sh` 只接受单个 `AGE_IDENTITY_FILE` 并以一次 `age -d -i` 解密。age 本身支持一个 identity 文件内多行私钥、也可重复 `-i`，但脚本未暴露。双 recipient 后旧 identity 仍可解密新备份，现有演练路径不变；用户 identity 不应因此被放到服务器上，用户侧验证应在手机上用 Mage 解密一份测试文件/备份副本完成。
- 旧备份：历史批次只加密给旧 recipient，用户新身份无法解密，维持上一轮结论；双 recipient 只对改造后新生成的备份生效，须随即生成新备份并机外复制替代历史批次的恢复价值。

## 3. Mage 兼容性核查

依据 F-Droid 页面与 Mage 官方仓库 README（2026-12-12 查阅）：Mage 是基于 kage（Kotlin/JVM age 实现）的 Android GUI，非 age 官方出品，当前 v0.1.12（F-Droid 列表为 0.1.11），作者自述「Early… Not independently audited」，Android 8.0+，无网络权限。

已证实：支持经典 `age1...` 与后量子 `age1pq...` 身份（后者不能与其它 recipient 混用）、多 recipient、口令加密、SSH 密钥；身份封存在 Android Keystore（AES-256-GCM，支持时 StrongBox）并以生物识别/设备凭据解锁；recipient 地址簿支持二维码分享公开钥；可导入 `age-keygen` 保存的密钥文件；身份库可加密导出并在新设备导入；不支持 age-plugin。

未证实（公开说明未写明，须用户用测试身份实测）：①能否查看/复制/导出标准 `AGE-SECRET-KEY-1...` 私钥文本或标准 identity 文件；②加密身份库导出的保护机制细节（是否独立导出密码、强度、格式是否 Mage 专有）；③身份库导出文件能否被标准 age 工具直接使用——按现有描述应视为**不能**，它只是 Mage 内部身份库的迁移包，不是标准 identity 文件。

迁移与丢失边界：身份本体绑定本机 Keystore，换机/重装/系统重置后只能靠事先导出的加密身份库（方案1）或标准私钥文本（方案2）恢复；没有导出副本时原手机丢失即身份丢失。Keystore 绑定防的是他人提取，不提供跨设备恢复。兼容风险主要不在经典 X25519 格式（标准互通），而在 Mage/kage 尚早期、未独立审计——故私钥的长期保管不应只依赖 Mage 内部格式。

三者必须分清：**Mage 身份库**（应用内、Keystore 封存、导出为专有加密包）、**标准 identity 私钥**（`AGE-SECRET-KEY-1...` 文本，任何 age 工具可用）、**公开 recipient**（`age1...`，可公开传递）。只有第二种具备工具无关的长期可恢复性。

## 4. Proton Pass 保管可行性

依据 Proton 官方 Android 下载页、使用指南、恢复短语与套餐说明（2026-12-12 查阅）：免费版含无限登录条目、安全笔记与无限设备，端到端加密；**文件附件是 Pass Plus 付费功能**。标准 identity 是约 74 字符的单行文本，免费版安全笔记足够，**无需为此购买付费版**；只有想把 Mage 加密身份库文件也塞进 Pass 时才涉及附件，可改放其它用户自有存储，不必付费。

恢复边界：12 词恢复短语可同时重置主密码并恢复加密数据（含 Pass 笔记）；仅靠邮箱/短信重置密码可能使加密数据保持锁定；主密码与恢复短语同时丢失，笔记内容不可恢复，Proton 也无法代开。恢复短语**不得存入 Proton Pass/Drive 本身**（官方明确警告：被锁在账户外时取不到），须纸质离线、与手机分开保存；同理私钥笔记与恢复短语不能只存在同一个保险箱里形成循环依赖。

## 5. 方案比较

| 维度 | 方案1：Mage 身份库+加密导出 | 方案2：标准私钥进 Proton 笔记+离线副本（推荐目标） | 方案3：其它 Android 标准工具生成（如终端类 age）+Proton 笔记 |
|---|---|---|---|
| 安全性 | Keystore+生物识别强；导出包保护机制未证实 | 私钥文本经剪贴板/录入，须防截屏与剪贴板残留；保管层为成熟密码管理器 | 生成环境可信度与操作失误风险最高 |
| 操作难度 | 最低 | 中（取决于 Mage 是否支持导出私钥文本） | 最高，不适合手机-only 用户 |
| 丢手机恢复 | 靠异地保存的加密导出包+其密码 | 登录 Proton（主密码/恢复短语）取私钥导入 Mage/任意 age 工具 | 同方案2 |
| 换手机迁移 | 导入身份库包 | 导入标准私钥文本 | 同方案2 |
| 付费 | 无 | 无（免费笔记） | 无 |
| 对助理/服务器依赖 | 无（只交 recipient） | 无（只交 recipient） | 无 |
| 标准兼容/长期性 | 弱：专有格式、早期未审计 | 强：工具无关 | 强 |

方案3 仅在 Mage 不支持导出标准私钥、且用户又不接受方案1 的格式锁定风险时再评估，本轮不推荐直接采用。

## 6. 推荐方案与用户手机步骤（待用户决定后执行，本轮不执行）

前置验证（用一次性测试身份，做完删除）：安装 Mage（优先 F-Droid 官方渠道）→ 生成测试经典身份 → 核实：能否查看/复制/导出标准私钥文本、加密身份库导出是否要求独立密码、新装导入是否成功、recipient 分享是否正常。把核实结果（只说有/无，不发任何密钥内容）回报，再决定走方案2 还是方案1。

正式步骤（方案2）：①先建好 Proton 账户：强主密码（自己记忆+纸质备份）、启用恢复短语并纸质离线保存、开启双重验证；②Mage 生成经典身份（后量子关闭），recipient 形如 `age1...` 短串，如出现 `age1pq` 长串立即停下重选；③把标准私钥文本存入 Proton 安全笔记（标题不写「商擎备份私钥」等可识别字样以外的敏感信息，笔记内可附 recipient 与日期）；④另做一份离线副本（纸质抄写私钥并核对，或加密文件异地保存），与恢复短语分开存放；⑤只把公开 recipient 发给助理，并通过复述首尾字符核对防替换；⑥服务器改造与新备份生成后，用户用 Mage 解密一份测试文件验证身份可用（A-3 阶段）。

放置规则：私钥→Proton 安全笔记+离线副本；公开 recipient→可聊天/GitHub/服务器配置；Proton 主密码→记忆+纸质；恢复短语→纸质离线，绝不进 Proton/手机相册/聊天；Mage 导出密码（如走方案1）→Proton 笔记，与导出包分开保存。

恢复流程：换手机→装 Proton 取私钥→装 Mage 导入→核对 recipient 与服务器记录一致。丢手机→同上，并远程锁定/擦除旧机、改 Proton 主密码。忘主密码→用恢复短语重置并恢复数据。主密码与恢复短语全失→Proton 笔记不可恢复，只能靠离线私钥副本；两者皆无则用户身份永久丢失，此时仍有服务器旧 identity 兜底新备份，须重新生成用户身份并更新 recipient。

## 7. 服务器端双 recipient 最小改造范围（设计，不实施）

只改备份脚本一处逻辑：新增独立的「额外 recipients」配置文件（只含公开 recipient，可纳入版本管理或服务器配置），备份时在既有 `flock` 内生成最终 recipients = 旧 identity 派生行 + 额外文件逐行校验后合并去重，唯一临时文件、fsync、原子 rename；额外文件已配置但缺失/含非法行（非经典 `age1`、含 `age1pq`/SSH/plugin 形态）时整批失败关闭，不得静默退回单 recipient。manifest 应记录 recipient 数量与各 recipient 的公开指纹（哈希）以便事后核对加密对象。恢复演练脚本不改（旧 identity 路径不变）；用户侧解密验证走手机。合成测试须覆盖：双 recipient 任一 identity 可解密、额外文件被覆盖重建后仍保留、非法行失败、并发编辑不写坏。

## 8. 分阶段授权事项

A-2（服务器只读核实，单独授权）：age/age-keygen 版本、旧 identity 文件存在性与权限（只看元数据）、当前 recipients 行数与指纹、服务器脚本版本与仓库是否一致、备份锁与定时任务现状。不读 identity 内容。
A-3（实施与验证，单独授权）：按第7节改脚本并合成测试→写入用户公开 recipient→生成新双 recipient 备份→机外复制与哈希校验→用户手机试解密验证→旧 identity 隔离恢复演练。用户生成真实身份与保管设置由用户本人在手机完成，不需也不应授权助理接触。

## 9. 风险与未验证项

Mage 早期未审计、kage 兼容性未经本项目实测；Mage 导出标准私钥能力与身份库导出保护机制未证实（前置验证门）；服务器 age 版本与旧 identity 现状未核实；Proton 免费版条款可能变化；私钥录入剪贴板、截屏、手机云备份可能造成残留，操作时须关闭相关自动备份并清理剪贴板；recipient 传递存在被替换风险，须核对指纹；历史备份仍单点依赖旧 identity，直到新备份生成并验证完成。以上任一项未闭环前，不得宣称用户已具备独立恢复能力。

资料来源：https://f-droid.org/packages/dev.mage.age/ ；https://github.com/ElCruncharino/mage ；https://proton.me/pass/download/android ；https://proton.me/support/use-pass-android ；https://proton.me/support/recovery-phrase ；https://proton.me/support/proton-pass-plans-explained ；age 多 recipient 与 identity 格式见 age 官方 README/man 页。

下一步：暂停等待用户决定——先做 Mage 测试身份前置验证并回报能力有无，或直接选定方案；未授权不生成真实密钥、不连服务器、不改 recipients、不合并 main、不部署。
