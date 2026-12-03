# 轻量级会员/顾客列表执行小结（2026-11-29）

开发主线 `dev/mainline`，本次 2 个提交，已推送到 GitHub（`b89692d..67c3d43`，0 ahead），工作树干净：

- `8aa4ebf` feat(member): merchant-isolated customer list API with dormant tiers（后端 6 文件）
- `67c3d43` feat(member): merchant customer list pages (PC + mobile)（前端 11 文件）

工作方式：只读调查员先核对底子并产出契约 `本地工作区文件（未进仓库）`，后端与前端按契约并行开工（均不提交），验证工人统一做全量测试与浏览器验证，最后协调员复核（构建/vet/新后端测试/JS 测试重跑 + 抽查共享沉睡 helper 与 ops_dashboard 改动行为一致）后提交推送。

## 1. 做的内容

**后端（`8aa4ebf`）**
- 新接口 `GET /api/v1/merchant/customers`（只注册 v1，`internal/router/router.go` v1 `merchantProtected` 组内 ops-dashboard 路由后；legacy 未注册）。Handler `MerchantController.Customers`（贴着 `Leads`）；service 方法 `MerchantService.ListMerchantCustomers`（`internal/service/customer_profile.go`）。
- merchant_id 只取登录 token 上下文，绝不接受前端传参。支持分页、keyword 搜索（手机号/最近门店名）、沉睡档筛选（light/medium/deep/active）、门店筛选（只匹配顾客最新一单的门店 last_store_id）、按订单数/累计金额/最近到店排序。返回 `{list, total}` 信封；手机号只返回掩码，无完整号码查看。
- `customerProfileListRow` 补 `LastPaidAt` 列与 select；`CustomerProfileRow` 新增 `last_paid_at` 与 `dormant_tier` 字段（超管端 `dormant_tier` 保持 `""`，不填；超管端列表行为不变）。
- 沉睡分层抽成共享 helper（`dormantTierForDays / dormantDaysSince / dormantTierForPaidAt`），`OpsDormantCustomers` 改用同一 helper，行为不变（协调员已抽查：新 helper 的北京自然日算法与原内联逻辑逐行一致）。

**前端（`67c3d43`）**
- PC 新页 `web/src/views/merchants/MerchantCustomersView.vue`，路由 `/merchant/customers`（`requiresMerchantAuth` + `allowExpiredReadOnly`），挂 `MerchantLayout.vue`“活动与效果报告”分组、经营看板之后。列：手机号（脱敏）、标签、订单数、累计消费（分→元）、上次到店（`last_paid_at`）、最近门店、最近订单状态、建议（`ai_suggestion`）；页内 hint 写清“手机号仅展示打码；门店筛选只按顾客最新一单的门店”；首次加载骨架屏；空状态按有无筛选给不同原因 + 主操作按钮；请求序号守卫防重复提交与旧响应覆盖。
- 移动端新页 `web/src/mobile/merchant/MerchantCustomers.vue`（只读列表，同一接口），路由 `/m/merchant/customers`；入口两个：`MerchantHome.vue`“日常管理”九宫格加“顾客”项（无 `canWrite` 限制）、`MerchantMine.vue`“我的”页加 cell；`getMerchantMobileActiveTab` 归 tab 0，未加第 5 个 tab。
- 每行唤醒入口：行内“唤醒草稿”按钮打开弹窗展示经营看板模板原文（可复制），弹窗内另有“去经营看板查看”跳 `/merchant/ops-dashboard?tab=dormant`；草稿逐字复用 `opsDashboard.js` 的 `opsDormantDraft` 三段模板原文，权益留空，绝不生成顾客评论内容。
- `web/src/utils/opsDashboard.js` 新增 `opsDormantTierName`（带天数区间的全名）、`opsDormantDraft`、`opsCustomerSegmentLabel/Type`（沉睡优先，非沉睡按单数分新客/常客），PC 与移动共用；标签与分层一律以后端 `dormant_tier` 字段为准，前端不自算天数。

## 2. 标签定义（与经营看板同一口径，已写进代码注释）

基准 `last_paid_at` + 北京时间自然日（`dormantDaysSince`：北京 00:00 今天 − `last_paid_at` 落在北京的日期）：

| 标签 | 定义 |
|---|---|
| 轻度沉睡 light | 31–60 天 |
| 中度沉睡 medium | 61–90 天 |
| 重度沉睡 deep | 91 天以上 |
| 非沉睡 active | 30 天以内（含当天）；`last_paid_at` 为空时也按非沉睡处理 |
| 新客 | order_count==1 且非沉睡 |
| 常客 | order_count>=2 且非沉睡 |

沉睡优先于新客/常客。`高价值顾客`只是 `ai_tag` 的一个取值，不另立互斥标签。

**已知口径缝（本批未改）**：`buildCustomerInsight` 的 `ai_tag="沉睡顾客"` 用 `time.Since(last_order_at) >= 30 天`（自下单、30 天），与沉睡分层的“自付款、≥31 天”差约 30 天。列表筛选与标签一律以 `dormant_tier` 为准，`ai_tag` 仅作建议文案列。

## 3. 验证结果（最终 HEAD `67c3d43`）

- `go build ./...`、`go vet ./...` 通过；`go test ./... -count=1`：**417 通过 / 0 失败 / 32 跳过**（跳过全部为无 DSN 的 MySQL 集成测试）；JS 测试 **175 通过 / 0 失败**（基线 172 + 新增 3）；`vite build` 通过。
- MySQL 集成（本批无新增迁移；仓库里 3 个覆盖 `customer_profiles` 的集成测试，在一次性 MySQL 8.0.46 上逐个跑过）：**3/3 通过**——`TestMySQLCustomerProfilesV16Migration`、`TestMySQLDemoSeedDatasetAndOpsDashboard`、`TestMySQLMobileCustomerOrderAPIContract`。
- 真实浏览器验证（一次性 MySQL 8.0.46 + 全新安装后端迁移至 v18 + Demo 种子 + vite + Playwright）：测试数据全部自造（开发固定码 123456 注册）：商家 A（验证一店/验证二店）8 单已付并确认收款，商家 B 1 单；沉睡三档用 SQL 回拨付款时间实现（轻度 45 天、中度 75 天、重度 100 天，订单本身全程走真实接口）；商家 A 共 6 位顾客（常客 2 单 ¥84.00、新客、轻/中/重度沉睡各 1、跨店 1）。
  - API 层抽查：6 行、掩码、分层（light/medium/deep/active=3）、搜索、排序、门店筛选、隔离、未登录 401、超管端 `/admin/customers` 正常（22 行，含 Demo 种子，掩码）——全部符合预期。
  - PC 端（1440×900，25 项检查，**全部通过**）：列表可达；搜索手机号/门店名、筛选各档（非沉睡 3 行）、排序、重置；页面无任何完整手机号；唤醒草稿与经营看板沉睡页三档草稿逐字一致（权益留空、无评论生成）；商家 B 登录只看到自己的 1 行；超管端 `/admin/users` 行为不变。
  - 移动端（390×844，13 项检查，**全部通过**）：九宫格与“我的”页入口、6 项、掩码、搜索、各筛选、排序、唤醒草稿。
- 协调员复核：构建/vet/新后端测试/JS 测试重跑通过；抽查 `ops_dashboard_service.go` 改动与共享 helper 行为一致。

## 4. 验证中修掉的 2 个 bug（均只动本批新写代码，已重验）

1. **非沉睡筛选缺失**：沉睡下拉只有轻/中/重三档，后端已支持 `dormant_tier=active` 但 UI 选不到。修法：PC 与移动端各加一项“非沉睡（30 天以内）value="active"”。重验：PC 筛出 3 行、移动端筛出 3 项。
2. **移动端顾客详情行整行不渲染**：第二个 `van-cell` 只用了 `#label` 插槽、没有 `#title`，而 Vant 4 的 Cell 只在有 title 时才渲染 label，导致每张卡片只剩手机号和标签，订单数/累计消费/上次到店/门店/建议全部看不见。修法：`#label` 改为 `#title`，并加注释说明原因。重验：详情行全部出现，按订单数排序为 2,2,1,1,1,1。

## 5. 截图

均在 `本地工作区文件（未进仓库）`：

- `member-list-pc.png` — PC 顾客列表
- `member-list-mobile.png` — 移动端顾客列表（修复后重拍）
- `member-list-wake-draft.png` — 唤醒草稿弹窗
- `member-list-filtered-light.png` — 轻度沉睡筛选后视图

验证脚本与日志留在 `本地工作区文件（未进仓库）`（seed.mjs、api-check.mjs、browser-verify.mjs、browser-verify-mobile.mjs、run-mysql-customer.sh、mysql-*.log）。

## 6. 明确不做的（均遵守）

积分、储值、会员等级权益；任何顾客/会员数据导出（Excel/CSV）；跨商家汇总与平台级顾客大数据；手动打标签；超管端已有的 `ExportCustomerProfiles` 未动、未删。

## 7. 遗留问题

1. **无姓名数据（需产品决策）**：核查确认全链路无姓名——门店订单只有 `CustomerPhone`，两个下单入口请求 DTO 也只有手机号；`customer_profiles` 表无姓名字段；`User.DisplayName` 只用于平台会员购买类订单，扫码点餐不关联平台 User；`CustomerLead.CustomerName` 是跟进线索流程，不能挪用。因此 DTO 未加姓名字段，keyword 不支持按姓名搜索（搜索仅手机号/最近门店名）。如后续要姓名列，需先定姓名采集来源（下单时让顾客填姓名/昵称，或从其他渠道补），并加字段+迁移，本批不做。
2. `last_paid_at` 为空的行按非沉睡处理，未接日志（service 层无现成 logger 可用；契约要求“计入日志/排查”未做，如需单独立项）。
3. 掩码号关键词搜索返回 0 条（搜 `138****0511` 匹配不到）：后端按原始手机号匹配，符合代码注释口径，不是 bug。
4. 非法 `dormant_tier` 值 → 不筛选（6 行）；不属于本商家的 `store_id` → 0 行；未登录调接口 → 401。
5. `via.placeholder.com` 的 logo 图片请求失败（`ERR_TUNNEL_CONNECTION_FAILED`，该域名无外网出口）——旧有问题，与本批无关，出现在移动端登录/首页。
6. `gofmt -l` 仅剩 `customer_profile.go` 第 35 行注释一处 HEAD 已有格式漂移，与本批无关，未动。

## 8. 下一步建议

按 2026-11-29 ~01:47 的优先级清单：下一步是服务器到位后的部署验证与两台手机验收（第 1 位），然后是人工确认退款缺口的口径定夺（第 2 位）。本批之后会员列表已可用，试点时可直接拿给商家看。
