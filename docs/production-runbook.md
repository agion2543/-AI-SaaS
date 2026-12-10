# 生产上线与日常巡检手册

这份手册用于个人开发阶段的低成本上线。目标不是一次性做成大型企业发布体系，而是保证每次上线都能回答四个问题：现在运行是否安全、数据库是否可恢复、发布失败怎么退回、每天应该先看哪里。

## 1. 当前推荐上线形态

- 平台后台、商家端、顾客端共用一套后端 API。
- 前端使用 Vue 构建后由 Nginx 或对象存储/CDN 托管。
- 后端使用 Go 二进制或 Docker Compose 部署。
- MySQL 使用独立数据库账号，不使用 root 作为业务连接账号。
- 平台收 SaaS 订阅费，顾客点单款优先进入商家自有收款账户，平台只做订单、退款、对账和运营巡检。

## 2. 首次部署顺序

1. 准备服务器、域名、HTTPS 和 MySQL。
2. 复制 `.env.production.example` 为生产环境变量文件。
3. 修改 `APP_ENV=production`、`APP_URL`、`FRONTEND_URL`、`JWT_SECRET`、`AES_SECRET`、`INITIAL_ADMIN_PASSWORD`、`MYSQL_DSN`；在安全环境中设置非空 `MYSQL_ROOT_PASSWORD` 和 `MYSQL_APP_PASSWORD`，且后者须与 `MYSQL_DSN` 密码一致。
4. 全新数据库安装使用 `docker compose -p saas-fresh-v1 -f docker-compose.new-install.yml up -d --build`；该入口专用新数据卷，禁止用于已有数据库。
5. 访问 `/health` 确认 HTTP 进程有响应，再访问 `/ready` 确认数据库连接可用；`/health` 不代表数据库已就绪。
6. 登录平台后台，立即修改初始化管理员密码。
7. 打开“运营健康中心”，优先处理危险项。
8. 用测试商家跑通：商家自助注册基础免费版、商品上架、顾客下单、支付状态页、商家接单、小票打印、退款记录。

`AES_SECRET` 必须恰好为 32 字节，程序将其 UTF-8 字节原样用作 AES-256 密钥；不要填入 64 个十六进制字符并期待程序解码。该密钥必须跨重启和升级保持不变：系统配置密文依赖当前密钥，直接更换会使已有密文无法读取。当前项目没有密钥环或自动轮换流程；轮换前必须另行设计并在隔离副本验证“旧密钥解密、用新密钥重加密、核验后切换”的迁移。密钥不匹配时，后台加密配置读取会失败并返回错误，不会把无法解密的密文当明文返回。

`OTP_SEND_RATE_LIMIT_PER_IP_PER_MINUTE` 控制所有 `POST .../send-code` 路由共享的单 IP 发码上限，默认每分钟 10 次；它与手机号/邮箱自身的冷却和滚动小时限额叠加。该计数器是进程内固定窗口：同一实例上的各发码路由共享，多个 API 副本之间不共享；多副本部署不能把它视作全局 IP 配额，且客户端 IP 识别须与受信任代理配置一致。

`TRUSTED_PROXIES` 默认为空，应用会忽略未经信任的 `X-Forwarded-For` / `X-Real-IP`，并以 TCP 对端地址作为客户端 IP；直接访问时这最安全。若 API 位于反向代理之后，未配置时限流和审计会看到代理地址，多个客户可能共享一个 IP 桶。只有在代理会正确维护转发头、且后端网络禁止绕过代理直连时，才将 `TRUSTED_PROXIES` 设置为该部署实际使用的代理 IP/CIDR 逗号列表；不存在可通用复制的网段，不要设置 `0.0.0.0/0` 或 `::/0`。多级代理应按实际链路配置可信代理范围。

## 3. 每次升级发布前

1. 记录当前版本或提交号。
2. 配置 `AGE_RECIPIENTS_FILE` 公钥清单及 `age`，再运行 Bash 或 Windows PowerShell 备份脚本；确认生成非空 `.sql.age`。数据库密码只通过受控环境变量提供，不要放在命令参数中；对应私钥 identity 必须另行安全保管并留有离线副本。
3. 将 `scripts/backup-integrity.py` 的 SHA-256 清单保存到独立目录，创建后再运行 `verify`，并把备份密文与清单复制到机外位置后核对校验和（仓库脚本不会自动上传，见 `docs/production-deploy.md` 第 7 节）。清单可校验密文变化，但不是加密或签名，也不证明备份可恢复。
4. 运行 `scripts/backup-retention.py --backup-dir <明确目录>` 预览 30 天以上的过期密文候选；只有逐项核对并确认后，才使用该预览令牌运行 `--apply --confirm-token`。工具不自动运行、不删明文 `.sql`，且会保留最后一份密文。
5. 明确本次是空库首次安装还是既有数据库升级；旧库升级前先满足本节的 schema 基线要求，不按文件名猜测 SQL 顺序。
6. 本地执行 `go build -o saas-server.exe ./cmd/server`。
7. 本地执行 `cd web && npm.cmd run build`。
8. 确认 `.env.production`、私钥、数据库密码没有进入 GitHub。
9. 在业务低峰期发布。

如需本地复跑 Bash 加密备份的合成恢复演练，在 Linux 非 root 环境执行 `bash scripts/test-backup-restore-age.sh`。它要求本地已有 `age`、`age-keygen`、MySQL 8.x（`mysqld`、`mysql`、`mysqladmin`）、`ss`、`ps` 及常见 Linux 命令行工具，不会联网、下载或安装工具；流程使用 mock `mysqldump`、合成 SQL、临时 age 密钥和仅 Unix socket 的临时 MySQL。该测试不读取现有/生产备份，也不证明生产密钥、异地副本或 Windows PowerShell 恢复可用，不能替代生产恢复验证。

### 备份失效保护预算耗尽 / manual_review 人工终态化

当健康状态出现 `backup-failsafe:manual-review`，或 `/var/lib/shangqing-ops/backup-failsafe-status` 为 `status=manual_review`，或 failsafe 目录出现 `<batch>.manual-review` 标记时，按以下顺序人工处置（全程记录操作者、时间、批次号与每步结果）：

1. **确认批次身份**：读标记与 `<batch>.state` 的 `batch_id/phase/result/watchdog_count/watchdog_arm_failed`，与 `backup-failsafe-alert.log`、journal 中同批次记录核对；批次号不一致时停止处置，先查清来源。
2. **确认备份进程状态**：按 state 中 `backup_pid/backup_starttime` 核对 `/proc/<pid>/stat` 启动时间；进程仍存活或无法确认时不得终态化，等其退出或先按事故流程处置备份进程。
3. **确认数据库状态**：以管理员只读查询 `SELECT @@global.super_read_only;`。仅当 state 记录本批次 `intent_set_read_only=true` 且 `orig_super_read_only=off`、当前为 ON 时，才可执行 `SET GLOBAL super_read_only=OFF;` 并复查为 OFF；原本就是 ON 的不得解除。
4. **确认应用健康**：仅当 state 记录本批次 `intent_stop_app=true` 且 `orig_app_active=active` 时才启动应用服务，随后核对服务 active 且本机 `/health` 成功；原本停机的不得擅自启动。
5. **终态化**：上述全部验证通过后，用状态工具而非手改文件完成转换（nonce 从 state 文件读取，不外传）：
   `python3 scripts/shangqing-backup-common.py state-transition --state /var/lib/shangqing-ops/failsafe/<batch>.state --lock /var/lib/shangqing-ops/failsafe/state.lock --nonce <state中的nonce> --from FAILSAFE_TAKEOVER,RECOVERY_FAILED --to FAILED --set result=failsafe_takeover --set recovery_done=true --set watchdog_arm_failed=false`
   转换成功后停止该批次全部 failsafe timer 并逐个确认 inactive，再删除 `<batch>.manual-review` 标记；摘要状态由下一次 helper/备份运行刷新，人工处置记录保留在运维日志中。
6. **禁止事项**：不得直接删除锁文件、state 文件、preclaim 计数或 manual-review 标记来绕过保护；不得手改 state 的 `phase/watchdog_count`；不得在未验证数据库只读与应用健康前终态化；不得把该批次备份当作已发布（接管批次永不发布 manifest，需重新跑一次完整备份并做机外锚记录）。

### 受控真实恢复验证强制人工核对清单（P2-9 / P2-10 与真实语义，未完成不得认定验证通过）

以下为遗留 P2 与真实环境语义核对。受控真实环境验证时必须逐项人工核对并记录操作者、时间、批次号、命令输出摘要与结论；任一项未核对或不通过，结论只能记为未通过/不完整，不得记为 passed。合成测试（fake systemd/MySQL/age）通过不证明下列任何一项。

- **P2-9 SIGKILL 明文滞留（检查/处置/复查/禁跑条件）**：验证前后及每次备份前检查备份目录下 `.staging-*` 目录及其中的隐藏临时文件（`.*.tmp`、`.tmp-*`、`uploads.tar`、明文 `.sql`）是否存在，只记录路径、大小、修改时间，不打开、不复制、不外传明文内容。发现残留时：先确认无备份/恢复进程运行且该批次 state 为终态或已人工终态化，再按事故流程安全删除整个 `.staging-<batch>`（记录处置人、时间、方式），随后复查 `.staging-*` 为空。代码已加 gate：残留 staging 存在时新备份直接失败且不自动删除；未处置、处置未复查或批次身份不清时，禁止启动下一轮备份，验证不通过。
- **P2-10 恢复顺序与 MySQL 实例一致性**：核对实际顺序为先解除本批次设置的 `super_read_only` 并复查 OFF、再启动应用并健康检查；解除失败时应用不得被当作已正常恢复。`server_uuid` 查询方法与时点：备份暂停前、恢复动作后各查一次——管理连接用管理员账号执行 `SELECT @@global.server_uuid;`；应用 DSN 所指实例用 DSN 中的 host/port/user（密码只经受控环境变量/配置文件提供，不写命令行、不记录）执行同一查询。两次及两连接的 `server_uuid` 必须一致并记录摘要。注意：应用服务 `InvocationID` 只标识该 service 的一次启动实例，重启后必然变化，与 MySQL 实例身份无关，不得用它判断数据库实例一致性；它仅可用于确认应用确实重启过。任一不一致或无法确认时验证不通过，不得以健康接口成功代替实例一致性证据。
- **真实 systemd**：核对 python3 路径、应用 unit 名、健康端点与脚本配置一致；`systemctl list-timers` 确认 failsafe timer 的 NextElapse 与重复触发（OnUnitActiveSec）行为、终态后无残留 timer；helper 挂死时 RuntimeMaxSec 杀整个 cgroup、锁释放、后继 timer 独立接管；停 timer 不杀正在运行的 service 时后到 helper 不停 holder 后继。drill unit 超时（TimeoutStartSec）后进程组终止、锁释放、无错误 latest。
- **真实 MySQL**：记录 MySQL 版本；核对 drill 受限用户 `SHOW GRANTS` 原文与作用域转义、兄弟数据库不可访问、`--binary-mode` 下客户端命令不执行；触发器/外键/视图/例程/事件与 GTID 剥离后导入完整性；管理连接与 DSN 的 `server_uuid` 一致（见 P2-10）。
- **真实 age 与机外锚**：identity 与 recipients 一致性（由 identity 派生 recipient 与备份所用一致）、错钥解密失败、机外 manifest SHA-256 锚与本地 manifest 一致、latest 时间戳/batch 与保留清理结果核对。
- **状态判读**：以退出码、journal、manual-review 标记、summary 文件与管理端健康状态接口共同判读，不以单条日志宣称（如 complete/retained）为准；确认备份进程非僵尸（pid+starttime）、`/tmp` 文件系统类型与 MemoryMax 在 2GB 机器上的实际余量。

## 4. 数据库迁移规则

`docker-compose.prod.yml` 保留现有 `mysql_prod_data` 卷键，但命名卷带项目名前缀；切换时沿用旧部署相同的 `-p` 项目名，若旧命令未指定 `-p`，则从同一项目目录执行。不再挂载 `sql/init.sql` 或历史 SQL；Compose 先等待 MySQL healthy，再运行 `/app/schema-migrate`，只有迁移成功后才启动 API，并显式关闭 `DB_AUTO_MIGRATE` 与 `INITIAL_DATA_SEED_ENABLED`。运行前确认 `.env.production` 的 `MYSQL_DSN` 指向此 Compose 的 `mysql:3306/saas_billing`，密码与 `MYSQL_APP_PASSWORD` 相同；生产与全新安装 Compose 都要求 `MYSQL_ROOT_PASSWORD`、`MYSQL_APP_PASSWORD` 非空，否则拒绝启动。独立 MySQL 使用 `docker-compose.managed.yml`。迁移器只接受真正空 schema（安装 v1→v24）、精确受管 v1–v23（升级至 v24）或精确受管 v24（no-op）；未知历史库、部分初始化或结构漂移会拒绝，backend 不会启动，也不会回退到 GORM `AutoMigrate`。全新安装请使用 `docker-compose.new-install.yml`，不要同时运行两条路径：它使用独立专用卷，从版本化 v1 基线安装，并保留初始管理员和默认套餐种子。v1 候选来源为 HEAD `15274c8` 加 2026-11-13 生成时的本地未提交模型改动，仅批准用于全新安装，不适用于历史库。

若数据库已独立创建，可选择 `docker-compose.managed.yml` 版本化入口：它不带 MySQL 服务/数据卷，按 `.env.production` 的 `MYSQL_DSN` 连接目标库，并且只在迁移成功后启动 API。后端设置 `DB_AUTO_MIGRATE=false` 和 `INITIAL_DATA_SEED_ENABLED=false`，所以升级启动不会执行初始角色、管理员、会员套餐或商家计划种子写入；生产 Compose 和 managed Compose 都显式关闭这类启动写入。虽然该迁移器接受空 schema，但这条路径不初始化应用种子；真正新装且需要初始管理员、默认套餐/计划时，仍用上面的 `docker-compose.new-install.yml`。支持目标仅为真正空 schema（安装 v1→v24）或 checksum、账本及 schema 指纹精确匹配的受管 v1–v23（升级至 v24）；精确 v24 为 no-op。所有未知旧结构、部分迁移、额外对象或结构漂移均拒绝。切换前先备份、停止旧应用写入，并确认 DSN 指向预期数据库；不要让两套 Compose 同时连接同一库。

历史 SQL 分散在 `sql/migrations/` 和 `migrations/`，当前没有可信旧版 schema 基线或迁移版本表，按文件名顺序并不可靠。**不要**把任一目录或两个目录当作可直接批量执行的升级清单，也不要对生产库/既有业务库手动重放 `sql/init.sql`。旧库升级目前未支持、未验证；先取得对应旧版本的 schema-only 基线，再在隔离副本上设计并验证变更。详细依赖、重跑与数据副作用风险见[数据库迁移现状与安全边界](database-migration-status.md)。

迁移容器成功退出才会启动 API；迁移器拒绝未知非空库、旧版结构、部分初始化和任何版本/校验和/结构指纹不匹配，不会静默把旧库标记为 v1。生产 Compose 不再运行应用侧 GORM AutoMigrate；目标库若未精确受管，就必须保持停止并先完成基线识别和隔离副本验证。迁移 DDL 中途失败可能留下 `applying` 账本或部分对象；不要删账本或强行启动 API，应停止并从经验证备份恢复，或只在隔离副本排查。具体账本行为、来源和安全限制见[数据库迁移现状与安全边界](database-migration-status.md)。不要按历史 SQL 文件名猜测执行顺序。

### MySQL 专用集成测试

默认 `go test ./...` 不运行这些测试。它们只可用于 MySQL 8.0.46、TCP 已关闭、位于
`/tmp/cue-refund-mysql-*` 下的临时 Unix socket，以及名称以 `cue_refund_p1_`
开头的空合成数据库上运行：

```bash
MYSQL_REFUND_IT_DSN='root@unix(/tmp/cue-refund-mysql-<id>/mysql.sock)/cue_refund_p1_<id>?parseTime=true&loc=UTC' \
  go test ./internal/service -run '^TestMySQL' -count=1 -v
```

该测试会为迁移顺序用例新建并清理一个同前缀临时数据库；不得指向业务库或外部主机。

本地可用 `bash scripts/test-otp-mysql-concurrency.sh` 验证 OTP 首次发码与消费并发。脚本要求非 root 环境和本机 MySQL 8.x；会新建仅 Unix socket、禁用 TCP 的临时 MySQL，确认默认隔离级别为 `REPEATABLE-READ`，使用合成手机号/邮箱/验证码并清理本次临时目录。它不连接业务库，也不能证明多副本限流或生产数据库配置。

### 退款预留逾期与人工核对

平台后台“退款异常核对”同时显示 `processing` 与 `unknown` 预留。`processing`
距持久化的 `updated_at` 已满 **15 分钟**时只作逾期提示（历史时间为空时回退至创建时间）；
这不是渠道退款 SLA，也不代表成功、失败或可释放额度。当前仓库未定义退款渠道的更长处理 SLO；
支付下单的 10 分钟有效期不是退款处理时限。正式接入渠道前须结合实际退款延迟复核此人工分流阈值。

只有平台 `admin` / `super_admin` 可填写必填操作原因，将逾期 `processing` 转为 `unknown`。
服务器在事务内重新检查时间与状态，按订单、退款的顺序加锁，并在同一事务追加操作员、时间、
前后状态、金额及原因的不可修改审计。相同操作重试不会重复转态或追加审计；未满 15 分钟的请求不可强转。

该操作不释放预留额度、不计入已退款金额、不重试或查询支付渠道，也不自动决定退款结果。
`unknown` 仍须由平台管理员在独立渠道后台核验后，填写渠道侧退款/查询凭证号与核对说明，
才能记录确定成功或确定失败。已有后台处理的迟到结果不得覆盖 `unknown`；没有外部证据时继续保留额度。
商户与顾客不能执行上述转态或人工核对。请每日检查逾期项，不要以换幂等键或直接改库替代核对。

## 5. 回滚流程

发布前先留好回滚锚点，否则回滚只能靠猜：记录当前提交号（或镜像标识）、Compose 项目名（`-p` 值，决定数据卷前缀）、`.env.production` 是否变更、当前 schema 版本，以及发布前备份的 `.sql.age` 与清单位置，并确认该备份已复制到机外且校验和核对通过（见 `docs/production-deploy.md` 第 7 节）。回滚全程不要更换 JWT/AES 密钥（会使登录态与系统配置密文失效），不要执行 `docker compose down -v` 或删除数据卷，不要把开发环境的 `.env`、数据库或密钥临时顶替生产。

如果发布后出现严重问题，按这个顺序处理：

1. 先判断影响面：是否影响收款、下单、商家接单或后台登录；影响资金/订单时先暂停新写入（维护公告或停后端），保留现场日志与失败版本信息，再决定回滚范围。
2. 只是前端展示问题：只回退前端静态包到上一版并重建 frontend，后端与数据库不动；回退后强刷验证顾客端与商家端页面。
3. 后端接口异常但 schema 未变或新 schema 向后兼容旧代码：停止新版本 backend，在独立目录检出发布前记录的提交号，用同一 Compose 项目名、同一 `.env.production` 和同一数据卷重建启动（例如 `docker compose -p <原项目名> -f docker-compose.prod.yml up -d --build backend frontend`）；迁移器对已是最新受管版本应为 no-op，若迁移器拒绝启动说明 schema 与预期不符，停下按第 4 步评估，不要删迁移账本或改 `DB_AUTO_MIGRATE` 绕过。
4. 数据库迁移已改变结构且旧代码不兼容：先评估能否只回滚代码并保留新 schema；不能时才从发布前备份恢复。恢复会覆盖备份之后写入的订单、支付与退款记录，恢复前必须先导出/记录这段时间的数据并制定人工对账与补录方案，确认后再在隔离副本验证备份可解密导入，最后才对生产库恢复；age 私钥从离线保管处取用，不要临时把私钥放进仓库或备份目录。
5. 回滚后验证：`/health` 与 `/ready` 正常，平台后台可登录，商家端可接单，顾客端可下单，收款/退款状态与回滚前记录一致，日志无持续报错；同时确认 `APP_ENV=production` 未被改动、固定验证码与演示种子未被启用。
6. 记录事故原因、影响订单、处理时间、回滚到的版本与后续修复项；修复版重新发布前重复第 3 节的备份与预检，不要直接在回滚后的生产环境上试错。

## 6. 每日运营巡检

每天打开平台后台后，先看“运营健康中心”：

- 交易链路：待支付、支付失败、待接单、超时履约。
- 支付退款：退款记录、退款原因缺失、沙箱支付配置。
- 结算对账：待结算、逾期结算、未配置收款资料。
- 商家风险：冻结商家、历史待处理/风险商家、未关闭跟进。
- 商品准备：可营业门店、上架商品、无图商品。
- 部署配置：生产环境、域名、密钥、备份、限流、日志。

### 告警 webhook 配置（可选，未配置即无外部告警）

仓库的 `scripts/shangqing-healthcheck.sh`（验收机由 systemd timer 周期运行）检查 `/health`、`/ready`、关键服务、磁盘与备份新鲜度，状态变化时写本机 journal 与 `/var/lib/shangqing-ops/ALERT`。外部通知只走一个可选 webhook，配置方式：

- 在服务器上把真实地址写进 root-only 文件 `/etc/shangqing-ops.env`（权限 `600`，`scripts/install-trial-ops.sh` 首次安装会生成仅含注释占位的文件），形如 `ALERT_WEBHOOK_URL=<部署方自己的接收地址>`；webhook 地址本身常含令牌，按密钥对待：不要写进 Git、`.env.production`、文档或聊天记录，仓库与示例中只保留占位说明。
- 脚本以 `POST` 发送 JSON `{"text": "<状态消息>"}`，仅在状态变化（失败开始/恢复）时各发一条；接收端须能接受该格式（企业微信/钉钉/飞书等机器人通常需要各自的签名或字段格式，不兼容时需自备转发服务，不要改脚本去适配未验证的格式）。
- webhook 发送失败会被脚本忽略（不影响健康检查退出码），所以“配了地址”不等于“告警能送达”：上线前必须实测一次失败与恢复通知确实收到，并定期复核接收人仍有效。未配置时只有本机日志与 `ALERT` 文件，不算外部告警，巡检时应明确记录这一状态。

## 7. MVP 上线前最低通过标准

- 管理员默认密码已经修改。
- `APP_ENV=production`。
- `JWT_SECRET` 和 `AES_SECRET` 已替换为强随机值。
- MySQL 不暴露公网，业务连接不使用 root。
- 至少有一套已验证可恢复的数据库备份；本地合成演练不满足此项。备份密文与清单已复制到机外并核对校验和，age 私钥与机外备份分开保管，恢复演练从机外副本取回验证过。
- `scripts/preflight-production-deploy.py` 通过，`WARNING` 项（明文 HTTP、支付宝沙箱、DSN 时区）已逐项确认；告警 webhook 已实测送达，或已明确记录暂无外部告警。
- 至少一个真实商家可完成商品上架和接单。
- 顾客端能完成扫码浏览、下单、支付状态查看和失败重试。
- 小票包含订单号、取餐码、商品、客户备注、商家备注和金额。
- 运营健康中心没有危险项，或危险项已有明确处理计划。

## 8. 后续增强方向

- 接入迁移版本表，避免人工判断 SQL 是否执行。
- 接入日志轮转和错误告警。
- 增加订单支付失败率、退款率、商家响应超时的阈值告警。
- 增加数据库备份恢复演练记录。
- 真实支付资质准备好后，再接入服务商分账或子商户模式。

## 9. 时区约定（Asia/Shanghai）

全平台按北京时间计日、计月，约定见 `docs/production-deploy.md` 第 10 节。日常巡检与每次发布前确认三点：

- 容器 `TZ=Asia/Shanghai` 未被改动，容器内 `date` 显示 `CST`/`+0800`；
- MySQL `SELECT @@global.time_zone, @@system_time_zone;` 为 `SYSTEM` 加 `CST` 或 `Asia/Shanghai`；
- `.env.production` 的 `MYSQL_DSN` 用 `loc=Asia/Shanghai`，不是 `loc=Local`。写进 DSN 时斜杠必须转义为 `loc=Asia%2FShanghai`，否则驱动拒绝解析（见 `docs/production-deploy.md` 第 10 节）。

不要只改容器时区就以为换了时区：每日总结、复盘、营业额按日归属用代码内固定的北京时间，成本中心等处的 `time.Local` 仍依赖容器 TZ；改时区约定前先改代码。
