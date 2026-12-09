# A 批恢复演练脚本：独立代码审查报告

日期：2026-12-09。审查对象：实施提交 `ee9001f`、`ddf1d2c`、`c89bfb2`、`97d1809`、`98f51d4`；依据设计 `92767b0`（最终技术设计）、`fa0c8c3`（失效保护竞态补充）、`aec3063`（修复方案）、`a897623`（补充审查）。本轮只读审查实际代码与测试，未连接试用服务器，未接触密钥、age identity 或 `.env`，未执行真实备份、解密或恢复，未修改代码、脚本、测试与配置，未合并 main、部署、建标签或强推。部署阻断未解除。

## 结论先行

- **发现 P0 一项、P1 八项。当前不具备进入真实环境验证的条件**，更不能把带锚演练结果作为完整恢复证明或解除部署阻断的证据。须先修复 P0/P1 并补对应自动化测试，再做受控真实环境核实。
- **存在错误标记或保留 `passed` 的路径**：机外锚校验与实际解析/解密对象未绑定（TOCTOU）；latest 记录先写 `passed`、后续日志失败不回滚；残留数据库查询失败被当作无残留；早期失败保留上一轮旧 `passed`。
- **存在恢复失败后无法恢复服务的路径风险**：演练以 MySQL root 导入未充分信任的 dump 可破坏生产库；失效保护重试 timer 未传递完整运行环境，自定义配置下重试可能失效。状态锁原子认领协议本身未发现接管批次被发布的路径，`COMPLETING`/`FAILSAFE_TAKEOVER` 互斥成立。
- 设计骨架大部落实：停应用加 `super_read_only` 屏障、期望值双采集、uploads 同源聚合、manifest v2 非执行解析、无锚封顶 `incomplete`、备份/恢复共用互斥锁、状态锁认领、manifest 最后发布、清理失败强制 `failed`。问题集中在信任边界（导入权限、锚绑定）、资源上限、记录提交顺序与若干边界情形。
- 测试可信度：本机复跑 `python3 scripts/test-backup-common.py` 与 `bash scripts/test-restore-drill.sh`，后者 61 项全过。合成测试对纯 Python 清单/解析、shell 状态机、文件锁与三态记录有证明力；对真实 MySQL、age、systemd transient timer、`super_read_only` 权限与服务恢复几乎无证明力，替身掩盖了真实语义（见第 4 节）。

## 1. P0

### P0-1 演练以 MySQL root 导入未充分信任的 dump，可逃逸隔离库

- 证据：`scripts/shangqing-restore-drill.sh:15` 默认 `MYSQL_ADMIN_USER=root`；`:185-193` 创建演练库后直接把解密 SQL 以该用户导入。无专用受限用户、权限隔离或独立 MySQL 实例。
- 触发：同目录 manifest 与密文被整体替换（最终设计 §6 明示此威胁）后，无锚定时演练仍会解密并导入；dump 内含跨库 `USE`/`DROP`、建用户授权或文件写出语句。带锚时锚只绑定 manifest 摘要，且存在 P1-1 的 TOCTOU。
- 后果：`incomplete` 封顶只影响记录，不阻止生产库或主机被破坏；“隔离演练”不成立，恢复能力与生产数据完整性同时受损。
- 修复：使用仅对本次演练库有权限、无 `FILE`/`SUPER`/`GRANT OPTION` 等权限的专用用户，或隔离 MySQL 实例；SQL 文本扫描只能作辅助，不能替代权限隔离。
- 验收：合成 dump 尝试跨库删除、建用户、写文件均失败，生产哨兵表不变，结果不得 `passed`；无锚演练同样受此约束。

## 2. P1

### P1-1 机外锚与实际解析/解密对象未绑定（TOCTOU）

- 证据：`scripts/shangqing-restore-drill.sh:133-141` 先对 manifest 路径做 SHA，再重新打开解析；`:153-164` 按路径校验密文大小与 SHA，`:177-182` 再次按路径解密。
- 触发：哈希后、解析前替换 manifest，或密文校验后、解密前替换密文（同目录可写者、并发清理或误操作）。
- 后果：锚验证的是旧文件，实际解密的是新文件，`manifest_anchor=verified` 失真，可错误 `passed`。
- 修复：在全局锁内把 manifest 与密文复制到 700 私有临时目录，对副本哈希、解析、校验并解密；或全程使用同一已打开文件描述符并复核 inode。
- 验收：故障注入在哈希后与密文校验后换文件，演练必须在解密前失败或只使用已锚定副本。

### P1-2 uploads 解压前未与 manifest 比对且无展开上限（解压炸弹）

- 证据：`scripts/shangqing-restore-drill.sh:226-241` 先 tar 清单、解压、目录清单，最后才比对 manifest 四项；`scripts/shangqing-backup-common.py:269-322` 用 `tarfile.open(..., "r:*")` 接受压缩 tar，稀疏文件属普通文件，未限制条目数、单文件与累计展开字节；`scripts/shangqing-restore-drill.sh:167-171` 磁盘预检仅按密文四倍估算，`df` 失败时还继续。
- 触发：小体积密文内含 gzip tar 或稀疏大文件。
- 后果：根文件系统被填满、长时间持全局锁，清理也可能失败，波及同机服务。
- 修复：首次 tar 清单先与 manifest 四项比对再解压；流式强制条目数、单文件、累计字节上限，拒绝压缩/稀疏或明确设上限；磁盘检查失败关闭。
- 验收：压缩/稀疏炸弹在解压目录增长超过上限前失败，不产生 `passed`，临时资源清理复查通过。

### P1-3 latest 记录先写 `passed`，后续日志失败仍保留误报

- 证据：`scripts/shangqing-restore-drill.sh:58-64,115-120` 先原子改名 latest，再追加日志并 `chmod`；任一步失败只改退出码，不回滚 latest。`atomic_record` 亦无文件与目录 `fsync`。
- 触发：日志不可写、磁盘满或 `chmod` 失败；或崩溃发生在改名后。
- 后果：自动化读取 latest 得到 `result=passed cleanup=verified`，但进程实际失败，属错误报告 `passed`。
- 修复：临时文件预设 600、先写日志并 `fsync`，最后以 latest 改名作为唯一提交点并 `fsync` 目录。
- 验收：分别注入日志、chmod、rename 失败，latest 永不出现与非零退出不一致的 `passed`。

### P1-4 残留数据库查询失败被当作无残留

- 证据：`scripts/shangqing-restore-drill.sh:79-84` 残留库查询失败被 `|| true` 吞掉，空结果不封顶。
- 触发：残留扫描时 MySQL 查询瞬时失败、后续恢复正常。
- 后果：未知残留演练库存在时仍可 `passed`，违背残留封顶 `incomplete` 的设计。
- 修复：区分“查询成功且为空”与“查询失败”，后者至少封顶 `incomplete`。
- 验收：替身首次残留查询失败，最终只能 `incomplete`/`failed`。

### P1-5 安装脚本与定时演练把预期 `incomplete` 当失败

- 证据：`scripts/install-trial-ops.sh:41-42` 在 `set -e` 下直接运行无锚演练，演练按设计返回退出码 3（`incomplete`），安装随即失败、健康检查不执行；`deploy/trial/shangqing-restore-drill.service` 未设置 `SuccessExitStatus=3`，每周无锚演练将把 unit 记为 failed。
- 触发：按验收文档安装或等待定时演练。
- 后果：安装流程中断、健康检查未跑；长期 unit failed 噪声掩盖真实故障，或诱使操作者忽略告警。
- 修复：安装脚本显式接受退出码 3 并继续健康检查；unit 设置 `SuccessExitStatus=3`，同时保留记录层三态区分。
- 验收：合成无锚演练下安装完整走完，unit 不记 failed，latest 仍为 `incomplete` 而非 `passed`。

### P1-6 暂停启动竞态：helper 已完成恢复后备份仍可停应用/开只读

- 证据：`scripts/shangqing-backup.sh:147-161` 先写意图标志再执行停应用/开只读，中间无状态复核，直到转移 `PAUSED`；`scripts/shangqing-backup-failsafe.sh:56-124` 接管后按意图幂等恢复、写 `recovery_done=true` 后退出，不再武装复查。
- 触发：timer 恰在意图落盘后、停应用或开只读动作前触发，helper 看到应用 active、只读 OFF 判定恢复完成；备份随后执行 stop 或开只读，再被 SIGKILL 或挂死。
- 后果：应用被停或只读被开，helper 已退出且无重试，服务长期不可用，失效保护被绕过。备份存活时靠 trap 兜底，属窄窗口条件触发。
- 修复：helper 成功恢复后仍武装有界复查/看门狗直到备份终态；或暂停动作前以状态锁做可撤销阶段认领并让 helper 等待确认。仅动作前复核 phase 不够。
- 验收：屏障控制交错，在 stop 前、开只读前注入接管，动作后立即 SIGKILL 备份；有界时间内应用 active、只读 OFF、批次未发布。

### P1-7 跨批次旧 helper/重试可破坏新批次暂停

- 证据：`scripts/shangqing-backup.sh:58-63` 残留扫描只告警不设门，且不含 `FAILSAFE_TAKEOVER/RECOVERY_FAILED`；`scripts/shangqing-backup-failsafe.sh:71-76,137-155` 旧批次未完成恢复继续恢复并武装重试，helper 按设计不取全局锁。
- 触发：旧批次恢复后认领前被杀或恢复失败待重试，全局锁已释放，新批次进入暂停时旧 timer 触发，按旧意图解除只读、启动应用。
- 后果：新批次暂停屏障被打破，长阶段内恢复写入可能产出不一致的 `write_paused` 批次。
- 修复：新批次暂停前设门，存在未终态、恢复未完成接管或待触发 failsafe/重试 unit 时中止告警；或 helper 发现更新活跃批次时推迟恢复。
- 验收：构造旧 `RESTORING` 待触发与旧 `RECOVERY_FAILED` 待重试，在新批次 dump/tar 阶段注入触发；新批次不进入暂停或不发布，服务不被旧 helper 改动。

### P1-8 helper 自身被杀或重试武装失败后无兜底

- 证据：`scripts/shangqing-backup-failsafe.sh` 无 trap 与看门狗，认领后恢复，重试 timer 只在恢复明确失败后武装，武装失败仅告警；下次备份不报告 `FAILSAFE_TAKEOVER`。
- 触发：helper 认领后、恢复完成前被 SIGTERM/SIGKILL/OOM，或恢复失败后重试武装失败。
- 后果：原 timer 已消费、无重试、备份可能已死，应用停机/只读开启长期滞留，只能人工发现。
- 修复：helper 认领/恢复前先武装看门狗重试，或以目标环境验证过的 systemd 重启策略兜底；武装失败留下下次运行可检出的未完成标记并阻止新批次。
- 验收：认领后、解除只读后、启动应用前分别杀 helper 并注入武装失败；有界时间内服务恢复、批次未发布、记录可查。

## 3. P2

### P2-1 空 uploads 无法通过三方校验

- 证据：`scripts/shangqing-backup-common.py:280-283` 遇到 `uploads` 根目录直接 `continue`，不创建 `extracted/uploads`；`scripts/shangqing-restore-drill.sh:228-232` 随后对不存在目录做清单。本轮合成验证：tar 与解压清单均为零计数，目录树清单失败。
- 后果：合法空 uploads 的 v2 带锚演练必 `failed`，违背最终设计 §3“空 uploads 明确通过”；`scripts/test-backup-common.py:132-140` 只测 tar，未测解压后目录树。
- 修复：安全创建并验证提取根目录，同时要求根条目恰好一次。验收：空 uploads 带锚演练 `passed`；无根条目的空 tar 失败。

### P2-2 解压父目录跟随符号链接，备份打包校验后竞态

- 证据：`scripts/shangqing-backup-common.py:296-313` 用 `os.makedirs(..., exist_ok=True)` 创建父目录，`O_NOFOLLOW` 只保护最终文件；`:385-421` 先 `inventory_dir` 校验再二次遍历打包，非目录一律按普通文件打开。
- 触发：预置 `extracted/uploads/<dir>` 符号链接，或校验后把源文件换成符号链接/FIFO。
- 后果：解压可写到临时目录外；备份可把链接目标物化进 tar 或阻塞。新鲜 700 临时目录与暂停窗口降低外部触发概率，但不满足最终设计 §3“不跟随符号链接”契约。
- 修复：逐级 `openat + O_NOFOLLOW` 创建/验证目录；打包单遍 `lstat`/`open(O_NOFOLLOW)`/`fstat` 绑定同一 inode 并拒绝非普通文件。验收：预置父级链接与校验后换链接均失败，目标外无新文件。

### P2-3 manifest 已知字段未全部严格校验

- 证据：`scripts/shangqing-backup-common.py:106-120` v1 不校验 `created_at`；`:187-191` 将 `retention_days`、`off_machine_custody`、`age_identity` 作为已知键输出，但 `:102-164` 未校验其格式，v2 同样受影响。
- 后果：当前 shell 未 `source`/`eval`，非直接命令执行；但畸形字段进入解密/导入流程，未来消费者二次解释 parsed 输出有风险，违背严格解析承诺。
- 修复：每个输出字段须有格式/枚举/范围校验，不需要的字段不要输出；v1 时间格式明确冻结。验收：逐字段畸形用例均在 age 调用前失败。

### P2-4 早期失败保留旧 `passed`，锁描述符未对所有子进程关闭

- 证据：`scripts/shangqing-restore-drill.sh:27-54` 参数、root、依赖、状态目录失败发生在覆盖 latest 与安装 trap 前；锁争用按设计不改 latest，但其他早期失败也留旧 `passed`。仅部分子进程显式 `9>&-`，其余继承锁 fd。
- 后果：latest 被误读为本轮结果；父进程被杀时孤儿子进程继续占锁。
- 修复：除锁争用外尽早在锁内写 `incomplete/running` 或失败记录；统一包装外部命令关闭 fd 9。验收：早期配置失败后 latest 不再是旧 `passed`；杀父进程后锁可立即取得。

### P2-5 保留清理可删除 latest 指向的旧批次

- 证据：`scripts/shangqing-backup.sh:250-274` latest 切换失败仅记录 `latest_ok=0` 后仍执行保留清理；清理只跳过 `backup-manifest-latest.txt` 文件名与本批，不跳过 latest 实际指向的旧批次 manifest 与密文。
- 触发：latest 切换失败且旧批次超过保留期。
- 后果：latest 成为悬空硬链接目标已删的指针，后续演练读不到 manifest，恢复入口丢失。
- 修复：清理前解析 latest 指向批次并跳过；latest 切换失败时跳过保留清理。验收：注入 latest 切换失败加过期旧批次，latest 目标完整保留。

### P2-6 `.sha256` 暂存文件未 fsync，identity 缺失时静默换钥

- 证据：`scripts/shangqing-backup.sh:221` fsync 清单只含两份密文、manifest 与暂存目录，不含两份 `.sha256`；`:51-56` identity 缺失时自动生成新 identity 并覆盖 recipients。
- 后果：掉电后已发布批次的 `.sha256` 可能为空或半截，演练必失败；identity 被误删后新备份静默改用新钥，机外旧 identity 无法解密新批次且无醒目阻断。
- 修复：fsync 覆盖全部暂存产物；identity 缺失默认失败关闭，首次生成须显式开关并醒目告警。验收：掉电模拟后已发布文件完整；删 identity 后备份中止且 recipients 不变。

### P2-7 失效保护重试环境不完整

- 证据：`scripts/shangqing-backup-failsafe.sh` 武装重试 timer 时只传递 `OPS_STATE_DIR` 与 `FAILSAFE_STATE_DIR`，不传 `MYSQL_ADMIN_USER` 及自定义二进制路径；首轮 helper 由备份脚本传递了部分环境，重试轮次丢失。
- 后果：自定义管理用户或路径配置下，首轮恢复失败后的重试必然再失败，服务可能长期停机，违背退避重试设计。
- 修复：重试武装传递与首轮一致的环境集合。验收：自定义 `MYSQL_ADMIN_USER` 下注入首轮恢复失败，重试轮次成功恢复。

### P2-8 双采集只检出净变化，期限与长子进程不设防

- 证据：`scripts/shangqing-backup.sh:163-168` 仅阶段开始复核暂停与软期限，双采集字段只有行数、跨租户计数与 schema 摘要，无内容摘要或 binlog 位点，uploads 打包后不再复核；exp2 后至认领前无软期限复核，mysql/mysqldump/age/systemctl 无超时，SIGTERM 只发主进程时 bash 等前台子进程结束才执行 trap。
- 后果：瞬时屏障失效做同行数 UPDATE 或 tar 后改文件，两次期望值仍相等却发布 `write_paused`；慢阶段可跨硬期限后仍认领发布，挂死子进程拖延暂停。
- 修复：下调声称边界或增加内容级证据与持续监测；exp2 后、转移 `STAGED` 前、认领前复核软期限；子进程有界超时，SIGTERM 终止子进程组。验收：注入同行数 UPDATE、tar 后改动、慢 exp2 跨硬期限、挂死 mysqldump，均不发布且服务期限内恢复。

### P2-9 SIGKILL 后暂存明文长期滞留

- 证据：`scripts/shangqing-backup.sh:108` trap 只删 `uploads.tar` 与 `.tmp-*`，不匹配 `scripts/backup-mysql.sh:40,47` 明文 dump 临时名；SIGKILL 时 trap 不执行，下次运行只告警状态残留，保留清理不处理 `.staging-*` 子目录。
- 后果：明文数据库 dump 与 uploads tar 以 root-only 权限长期滞留，违背明文临时文件立即清理。
- 修复：下次运行持全局锁识别残留暂存，删除明文模式文件并复查报告；trap 同步覆盖 dump 临时名。验收：dump/tar 阶段分别 SIGKILL，下次运行后无明文残留。

### P2-10 恢复顺序与外部干预判定不严，管理连接可能指向错误实例

- 证据：备份与 helper 在只读解除失败时仍启动应用；`orig_invocation` 只记日志未入状态文件，恢复时应用已 active 即接受不比对 InvocationID。管理连接无 host 走本地连接，期望采集与 dump 用 DSN host，无 `server_uuid` 一致性校验。
- 后果：应用在只读下启动写入失败；外部重启被认领为正常恢复并发布；DSN 指向远程/容器 MySQL 时屏障打在错误实例却声称 `write_paused`。
- 修复：只读未回读 OFF 前不启动应用；状态记录 InvocationID 并比对冲突；武装前比对管理与 DSN 连接 `@@server_uuid`，不一致失败关闭。验收：注入只读解除失败断言未 start，外部重启不进入 `COMPLETING`，DSN 指向另一实例时暂停前中止。

## 4. P3 与测试可信度

- 时间戳只验形状不验日历与顺序：`scripts/shangqing-backup-common.py:38,145-148` 接受 `9999-99-99T99:99:99Z`，不校验暂停/快照/归档/创建顺序。修复用严格 UTC 解析并校验区间。
- tar 规范化遗漏：`scripts/shangqing-backup-common.py:269-299` 接受无 `uploads` 根条目、目录多重尾斜杠、带 payload 的目录条目。修复要求根条目恰好一次、目录 size 为零。
- 清理失败退出码不一致：`scripts/shangqing-restore-drill.sh:104-111` 原退出码 3 时清理失败虽强制 `result=failed` 仍退出 3。修复统一映射至少退出 1。
- 记录与锁文件依赖可信状态目录：锁路径跟随符号链接、latest 临时名可预测且无 `fsync`、日志追加跟随链接（`scripts/shangqing-restore-drill.sh:49-64,115`）。700 状态目录缓解，仍应 `O_EXCL/O_NOFOLLOW` 并校验属主。
- 清单全量驻留内存且递归深度无界：`scripts/shangqing-backup-common.py:269-382` 保存全部条目字典并递归遍历，违背最终设计 §3 不全量载入清单。应流式或设明确上限并迭代遍历。
- 状态更新接口可改身份字段：`scripts/shangqing-backup-common.py:710-747` nonce 校验后允许 `--set` 覆盖 `batch_id`/`nonce` 等字段，当前调用方未这样做，但削弱状态机契约。应禁止更新身份与原始状态字段。
- timer 武装验证未核下次触发窗口：`scripts/shangqing-backup.sh:143-144` 只查 `ActiveState` 为 waiting/active，未按失效保护设计核对下次触发时间在预期窗口内。
- 测试替身掩盖真实语义：`scripts/test-restore-drill.sh` 的 fake age 是明文加前缀、fake mysql 按 SQL 关键字返回固定 fixture、fake systemctl/systemd-run 用状态文件模拟，真实 age 格式、MySQL 权限与 `super_read_only` 行为、transient timer 精度与 `RemainAfterElapse` 查询、unit 名与健康端点均未被证明。61 项通过只证明合成环境逻辑，不证明真实恢复。
- 未覆盖场景：P0 跨库逃逸、P1-1 换文件竞态、P1-2 解压炸弹、P1-3 记录提交失败、P1-4 残留查询失败、P1-6 至 P1-8 失效保护竞态、P2-1 空 uploads 全链路、P2-5 latest 目标保留，均无自动化用例。测试中已写好的故障注入开关（dump 失败、武装失败、show 失败、只读开关失败、应用启动失败、健康失败、期望查询失败）从未启用，核心失败路径实际未测；fake mysql 期望查询原样返回 fixture，恢复 `passed` 对数据库可恢复性是循环证明。

## 5. 设计落实对照

| 设计要求 | 落实情况 |
|---|---|
| 停应用加 `super_read_only` 屏障、原状态不认领 | 已落实，合成测试覆盖原停机/原只读/未知连接 |
| 期望值双采集精确相等 | 已落实，合成测试覆盖不一致中止 |
| uploads 清单同源三方聚合 | 基本落实，空 uploads 目录树失败（P2-1），解压上限缺失（P1-2） |
| manifest v2 严格非执行解析、v1 封顶 | 基本落实，已知字段校验不全（P2-3） |
| 机外锚、无锚封顶、锚不符不解密 | 封顶落实，锚绑定 TOCTOU（P1-1），导入权限未隔离（P0-1） |
| 备份/恢复共用互斥锁、helper 不取全局锁 | 已落实，锁 fd 继承不全（P2-4） |
| 状态锁原子认领、接管不发布 | 已落实，合成竞态测试覆盖 |
| manifest 最后发布、latest 原子切换 | 基本落实，保留清理可删 latest 目标（P2-5），`.sha256` 未 fsync（P2-6） |
| 清理失败强制 `failed`、残留只报告 | 基本落实，残留查询失败漏封顶（P1-4），记录提交顺序问题（P1-3） |
| 三态与退出码 | 基本落实，安装/unit 未适配退出码 3（P1-5），清理失败退出码不一致（P3） |

## 6. 真实服务器验证条件与待验证项

进入真实环境验证前必须先修复 P0/P1 与 P2-1，并为每项补自动化验收用例。修复后真实环境须逐项核实，任一不符失败关闭：

- python3 可用性与版本；应用 unit 名、健康端点与端口；systemd transient timer 属性支持（`AccuracySec`、`RemainAfterElapse`、stop 后查询语义、备份进程 SIGKILL 后 timer 独立触发）。
- MySQL 管理连接方式与权限：`super_read_only` 开关权限、应用用户对关键表的 SELECT 权限、演练专用受限用户权限边界、dump 触发器与 routines 实际构成。
- 真实 age 加解密全链路、identity 机外保存与 recipients 一致性。
- 带机外锚人工演练留证：锚在机外独立保存、演练 `passed`、清理复查、服务恢复与健康验证。
- 暂停窗口对业务的影响与健康检查告警噪声，须在验收记录明示。

在上述修复与验证完成前，部署阻断维持，不得宣布解除。

下一步动作：暂停等待下一步授权，先修复 P0/P1 再谈真实环境验证。
