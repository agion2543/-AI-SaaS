# A-5 实施前审查：商家 PC 设置抽屉重构与重复入口清理

- 基线：`d3786c0`（A-4 最终验收）；A-3 `9331cee`、A-2 `efa0d44`、A-1 `fa59605` 已验收。
- 本报告只审查，不改业务代码、不部署、不合并 main；不提前 A-6/A-7。
- 证据以基线实际代码为准：`web/src/layout/MerchantLayout.vue`、`web/src/utils/navigation.js`、`web/src/utils/merchantSubscriptionState.js`、`web/src/utils/merchantStaff.js`、`web/src/views/merchants/MerchantStaffView.vue`、`MerchantProfileView.vue`、`MerchantSubscriptionView.vue`、`internal/middleware/auth.go`。
- 补充审查（基于 `3ff1150`，只修订本文档）：核对 `GET /info`、`PUT /password`、`PUT /info` 的实际路由注册与中间件链（`internal/router/router.go` 两套前缀 `/api/v1/merchant` 与旧 `/api/merchant` 注册一致）、角色白名单与订阅中间件白名单的区别、pending 前后端一致性；结论见 §3、§5、§12， supersede 本文初版中与之冲突的表述（尤其 pending「可写」与店员改密待定项）。

## 1. 当前设置抽屉完整功能清单

抽屉为 `MerchantLayout.vue` 左下角「设置」按钮打开的 `el-drawer`（`size="min(360px,100vw)"`，窄屏全宽），当前四组：

| # | 功能 | 位置/实现 | 接口/路由 | 当前权限 | 处置 |
|---|---|---|---|---|---|
| 1 | 订单提示音开关 | 抽屉「订单提醒」`el-switch`，`useMerchantOrderAlerts.setSoundEnabled` | 无接口；偏好写 `localStorage`（`merchantOrderAlerts` 读写函数） | 全角色、全状态可见 | 保留（系统偏好） |
| 2 | 浏览器通知开启 | 同组按钮，`Notification.requestPermission()`，状态文案四态（已开启/被阻止/不支持/未开启） | 浏览器 API，无后端 | 全角色、全状态可见 | 保留（系统偏好） |
| 3 | 收款设置入口 | 「店铺与收款」`goSettings('/merchant/payment-settings')` | 路由 `paymentSettings`，注册表 `access:'basic', sidebar:false` | `!isStaff` 即显示，不看订阅状态 | 保留为跳转；显隐改为注册表判定（见 §5） |
| 4 | 商家信息入口 | 同组 `goSettings('/merchant/profile')` | 路由 `profile`，`basic, sidebar:false`；页内含资料维护+修改登录密码+数据退出申请 | `!isStaff` 即显示 | 保留为跳转（商家资料）；显隐同上 |
| 5 | 快速开通入口 | 同组 `goSettings('/merchant/quick-onboarding')` | 路由 `quickOnboarding`，`basic`，侧栏「门店与商品」已有同入口（A-4） | `!isStaff` 即显示 | 删除抽屉重复入口（侧栏保留，管理员常显规则不变） |
| 6 | 店员账号完整管理 | 「店员账号」组：列表、重置密码、启用/停用（停用二次确认）、新建表单 | `GET/POST /merchant/staff`、`PUT /merchant/staff/:id/status`、`PUT /merchant/staff/:id/password`（`api/modules.js`） | `merchantStaffDrawerAccess`：仅 free/active 有效管理员 `visible+canLoad`，其余全隐藏不加载（A-3 两次修正） | 删除旧实现，改为跳转 `/merchant/staff`（§4） |
| 7 | 平台公告入口 | 「服务」`goSettings('/merchant/announcements')` | 路由 `announcements`，`service`，侧栏服务中心已有 | `!isStaff` 即显示 | 删除抽屉重复入口（侧栏保留；店员本就无此入口，行为不变） |
| 8 | 我的工单入口 | 同组 `goSettings('/merchant/tickets')` | 路由 `tickets`，`service`，侧栏服务中心已有 | `!isStaff` 即显示 | 删除抽屉重复入口（同上） |
| 9 | 订阅状态/升级入口 | 同组 `goSettings('/merchant/subscription')` | 路由 `subscription`，`access:'subscription', sidebar:false`；页内含套餐价格、续费付款、卡密兑换 | `!isStaff` 即显示 | 保留为跳转（订阅管理，管理员）；店员改为只读摘要（§3） |
| 10 | 退出登录 | 不在抽屉内，在顶栏按钮 `logout()` → `authStore.logout()` → `/merchant/login` | 无接口 | 全角色 | 保留顶栏；是否同时进抽屉见待确认 Q3 |

抽屉外相关现状：

- 修改密码：抽屉内无入口。现有能力在商家资料页「修改登录密码」表单（`MerchantProfileView.vue`，`changeMerchantPassword` → `PUT /merchant/password`，原密码+新密码+确认），移动端设置页亦有。店员进不了资料页（注册表 `profile` 无 `staff` 标记，守卫拒绝）。补充核查（§3.2）：`PUT /password` 后端在各订阅状态下对店员实际可用，但 A-5 本批暂不新增店员改密入口（见 §12 Q1 已定版），不新增接口、不改白名单。
- 店员订阅摘要：抽屉店员组说明文案写「看不到……订阅状态」，与既定口径（店员可只读订阅状态/套餐/到期，不看价格/支付）不一致。`merchantStaff.js` 已有 `merchantStaffSubscriptionSummary(merchant)`（移动端在用，只读套餐/状态/到期、无价格）。补充核查（§3.1）：数据源 `GET /info` 在到期/暂停等状态下仍可实时获取，但前端缓存不得冒充实时，展示须以本次成功获取为准。
- 顶栏站内通知铃铛、订单提醒徽标、横幅优先级均为 A-4 已验收，本批不动。

发现的问题（按级）：

- P1：抽屉「店铺与收款」「服务」两组只判 `!isStaff`，不看订阅状态与确认状态。暂停/未开通/待处理/未确认管理员在抽屉里仍看到收款设置、商家信息、快速开通入口，点击后靠守卫跳转订阅页或落点，属入口与权限不一致（非越权，后端与守卫仍拦截）。A-5 应改为与注册表同一判定 `merchantEntryAccess` 驱动显隐。
- P2：公告/工单/快速开通在侧栏与抽屉双入口（A-4 后侧栏已是正式入口），抽屉重复。
- P2：店员管理双实现（抽屉与独立页各一份列表/新建/启停/重置），A-3 计划内中间态，本批消除。
- P3：抽屉文案「看不到订阅状态」与店员只读摘要口径冲突；店员 PC 无改密入口。

## 2. 目标设置中心结构

左下角「设置」按钮不变，抽屉内按「账号与店铺 / 系统偏好」两组平铺跳转行（沿用现有 `settings-link` 样式，不引入新组件库或复杂交互；理由：抽屉宽度 360px、条目 ≤7，跳转行足够，复杂配置继续留在独立页）：

管理员（按 §5 矩阵显隐）：
1. 商家资料 → `/merchant/profile`（含修改登录密码，见 §3.2）
2. 店员账号管理 → `/merchant/staff`（仅 free/active 有效管理员显示，与 A-3 页面权限一致）
3. 收款设置 → `/merchant/payment-settings`
4. 订阅管理 → `/merchant/subscription`
5. 系统偏好：订单提示音开关、浏览器通知开启（原样保留）
6. 退出登录（Q3 确认后决定是否加入；顶栏保留不动）

店员：
1. 订阅摘要（只读一行：套餐/状态/到期，复用 `merchantStaffSubscriptionSummary`，无价格、无跳转、无操作；仅本次 `GET /info` 成功获取后展示，见 §3.1）
2. 系统偏好：订单提示音、浏览器通知（原样保留）
3. 修改密码：A-5 本批暂不实施（后端接口可用但不新增 PC 入口，见 §3.2/§12 Q1）
4. 退出登录（同 Q3）

侧栏不重新加入资料/收款/订阅/店员入口（注册表 `sidebar:false` 不变）；公告/工单只留侧栏服务中心；快速开通只留侧栏。

## 3. 补充核查：info / password / pending 实际权限

先分清两套白名单，不可混为一谈：

- **角色白名单** `merchantStaffRoutes`（`internal/middleware/auth.go`，`MerchantStaffMiddleware`）：只限制 `merchant_staff`，管理员直接放行；不在表内的路由店员一律 403。
- **订阅中间件** `MerchantSubscriptionMiddleware`：只挂在 `merchantProtected` 子组上（`internal/router/router.go`，`/api/v1/merchant` 与旧 `/api/merchant` 两套注册结构一致），按商家 `status` 与订阅状态裁决 free 白名单（`basicFreeMerchantRoutes`）、到期只读白名单（`expiredMerchantReadOnlyRoutes`，仅 GET）等。**不在 `merchantProtected` 内的路由不经过订阅中间件**，订阅状态不影响其可达性。

### 3.1 店员订阅摘要数据可靠性（GET /info）

路由与中间件链：`GET /merchant/info` 注册在 `merchantGroup`（`Auth(cfg,"merchant",db)` + `MerchantStaffMiddleware`），**不在** `merchantProtected` 内，即不经订阅中间件。角色白名单含 `GET /info`。处理函数 `Info` 对店员返回裁剪字段（`merchantForAuthUser`：id/name/status/subscription_status/subscription_plan/subscription_expire_at），无联系方式、价格、暂停原因等敏感字段；已有路由测试断言店员可读且字段不泄露（`merchant_staff_permissions_test.go`）。

各状态实际可达性（前提：登录用户 `status=active`、token 角色与凭据版本有效，`Auth` 校验）：

| 商家/订阅状态 | 店员 GET /info | 说明 |
|---|---|---|
| 基础免费版（status=active, subscription_status=free） | 可 | 实时返回 free/套餐/到期（无到期） |
| 增长版有效（active 且未到期） | 可 | 实时返回套餐与到期时间 |
| 到期（active 但已过到期） | 可 | 不经订阅中间件，到期只读白名单与此无关 |
| 暂停（subscription_status=paused） | 可 | 同上；返回 paused，摘要如实显示已暂停 |
| 未开通/异常（inactive、subscription_status=pending、缺到期等） | 可 | 返回原始状态字段，前端摘要显示未开通/状态待确认 |
| 商家 status=pending / suspended | 可 | `Auth` 只校验用户账号，不校验商家 status；返回 status 原值 |

结论：到期/暂停/异常状态下**可以实时获取**商家信息，不需要、也不允许用旧缓存冒充实时状态。但前端现有数据流有缓存冒充窗口，A-5 实施必须处理：

- `authStore.merchant` 初始值来自 `localStorage.merchant_current`（登录/上次刷新写入的缓存）；布局 `subscriptionConfirmed` 以「缓存非空」初始化为 true。正常导航时路由守卫先 `fetchMerchantInfo()` 成功并 `setMerchant` 覆盖，布局拿到的是本次守卫获取值；但守卫获取失败且落点为订阅页时（守卫 catch 放行 `/merchant/subscription`），布局会先以旧缓存渲染、确认标记为 true，直到布局 `refreshSubscriptionState()` 失败后才清空。页面打开期间服务端状态变化（如被暂停）也要等下次导航/刷新才反映，摘要是「最近一次成功获取」而非实时推送。
- 处理方案（A-5 范围内，不改后端）：店员订阅摘要仅在**本次会话 `GET /info` 成功获取**后展示；确认标记须区分「缓存存在」与「本次获取成功」，获取失败/未确认时隐藏摘要或显示「订阅状态暂时无法确认」，不得展示缓存中的套餐/状态/到期冒充当前状态。管理员账号类入口显隐沿用同一原则（未确认不展示，见 §5）。
- 摘要文案边界：`merchantStaffSubscriptionSummary` 对 `status=suspended` 与 `subscription_status=paused` 同显「已暂停」，对 `status=pending` 且 `subscription_status=free` 会显「基础功能已开通」——pending 商家实际未开通工作台，实施时须按商家 status 优先判定（pending/suspended 不得显示已开通/服务中），并加测试锁定；不改函数对移动端的既有语义时，以 PC 侧入参/展示门控实现并在提交说明注明。

### 3.2 店员修改密码实际可用性（PUT /password）

路由与中间件链：`PUT /merchant/password` 同样注册在 `merchantGroup`（`Auth` + `MerchantStaffMiddleware`），不在 `merchantProtected` 内，不经订阅中间件；角色白名单含 `PUT /password`。服务层 `ChangePassword` 接受 `merchant_admin` 与 `merchant_staff`，校验原密码、新密码 ≥6 位且两次一致，只改本人密码。

各状态实际结果：基础免费版、增长版有效、到期、暂停、未开通/异常、商家 pending——**均可调用**（订阅状态不参与裁决；仍需用户账号 active、原密码正确）。即后端能力完整可用，缺的只是 PC 店员入口（资料页守卫对店员拒绝，抽屉无表单；移动端已有改密）。

定版：**A-5 本批暂不新增店员修改密码入口**。理由：本批目标是抽屉重构与重复入口清理，新增改密表单属新功能面（表单校验、错误提示、改密后凭据版本使旧 token 失效的登录态处理需单独验收）；后端零改动、不新增接口、不改白名单的前提下也不应顺带扩围。管理员改密继续走资料页表单（各状态可达性见 §5 注）。店员 PC 改密留待后续批次单独立项，届时直接复用现有 `PUT /password`。

### 3.3 pending 状态前后端一致性（风险，不在本批修复）

此处 pending 指商家 `status=pending`（历史待处理/审核中），与 `subscription_status=pending`（待确认付款，前端归 unavailable）是两个字段，不可混淆。

- 前端：`merchantEntryAccess` 对 `status=pending` 管理员按 `PENDING_ALLOWED_IDS`（profile/subscription/announcements/tickets/notifications）放行，profile 标 `canWrite=true`；守卫对 pending 管理员默认落 `/merchant/profile`；资料页 `canEditProfile` 对 pending 为 true，表单可编辑、保存按钮可见。
- 后端：资料页读取 `GET /info` 可达（§3.1）；但保存 `PUT /info` 注册在 `merchantProtected` 内，订阅中间件先判商家 status：`status != active` 直接 403「商家账号当前不可用」，free 白名单含 `PUT /info` 也轮不到。**即 pending 管理员能进资料页、能填表，保存必被后端拒绝**，前后端不一致（前端承诺可写、后端实际不可写）。资料页改密表单不受影响（`PUT /password` 在订阅中间件外，pending 管理员可改密）；被拒重提 `PUT /onboarding/resubmit` 亦在中间件外可达，但「先改资料再重提」的路径被 `PUT /info` 403 阻断。
- 处置：列为既有风险记录，**不在 A-5 扩大范围修复**（修复需动后端中间件或前端 pending 口径，属独立批次决策）。A-5 矩阵与文案不得再把 pending 资料写成「可写」；抽屉入口可保留跳转（进页查看状态/改密/重提仍有价值），但验收标准不包含 pending 保存资料成功。

## 4. 旧店员管理逻辑迁移与删除方案

- 入口：抽屉「店员账号管理」跳转行 → `goSettings('/merchant/staff')`，显隐复用现有 `merchantStaffDrawerAccess(...).visible`（free/active 有效管理员），与独立页 `basicNoExpired` 判定一致；到期/暂停/未开通/待处理/店员/未确认均不显示、不加载。
- 删除 `MerchantLayout.vue` 内：店员列表模板、新建表单、`staffList/staffLoaded/staffCreating/staffForm` 状态、`loadStaff/createStaff/toggleStaff/resetStaff`、`watch(settingsOpen)` 与 `watch(canLoad)` 两个店员加载 watcher、相关 API import（`fetchMerchantStaff/createMerchantStaff/updateMerchantStaffStatus/resetMerchantStaffPassword`）与 `ElMessageBox`（若无其他使用）。
- `merchantStaff.js`：`toggleMerchantStaffStatusWithConfirmation` 被独立页共用，必须保留（停用二次确认、取消不调接口的 A-3 验收行为在独立页继续成立）；`merchantStaffDrawerAccess/loadMerchantStaffIfAllowed` 删除抽屉实现后仅剩测试引用——建议保留 `merchantStaffDrawerAccess` 作为入口显隐判定（语义改为「设置中心店员入口」），删除 `loadMerchantStaffIfAllowed` 或保留待 A-7 清理，二选一在实施时以测试影响最小为准并在提交说明注明。移动端共用导出（`isMerchantStaff`、移动白名单、订阅摘要等）一律不动。
- 不新增第二套逻辑：独立页 `MerchantStaffView.vue` 零改动；接口零改动。

## 5. 权限矩阵（设置抽屉入口）

判定统一复用 A-1 `merchantEntryAccess(entry,{role,merchant})`；数据来源统一为本次导航守卫/布局刷新 `GET /info` 成功获取的商家信息（§3.1），未确认（获取失败或尚未返回）时除系统偏好外不展示账号类入口与店员摘要，不得以 `localStorage.merchant_current` 缓存冒充。下表「入口显示」指抽屉内可见；「页面访问」为守卫裁决；「实际操作」为后端接口裁决（角色白名单+订阅中间件），前端隐藏不替代权限。

| 状态 | 数据来源 | 商家资料 | 店员管理 | 收款设置 | 订阅 | 系统偏好 |
|---|---|---|---|---|---|---|
| 管理员 free | GET /info 本次获取 | 显示；可进；资料保存可写（free 白名单含 PUT /info）、改密可 | 显示；可进；可管理 | 显示；可进；可写 | 显示；可进；可管理 | 显示可调 |
| 管理员 active（增长有效） | 同上 | 显示；可进；可写、改密可 | 显示；可进；可管理 | 显示；可进；可写 | 显示；可进；可管理 | 显示可调 |
| 管理员 expired | 同上（info 不受到期限制） | 显示；可进只读；资料保存后端拒绝（到期仅 GET 白名单）、改密仍可（PUT /password 在订阅中间件外） | 不显示；直访跳订阅（A-3 既定） | 显示；可进只读；保存拒绝 | 显示；可进；可续费 | 显示可调 |
| 管理员 paused | 同上 | 不显示；直访守卫拒绝 | 不显示 | 不显示 | 显示（恢复入口）；可进 | 显示可调 |
| 管理员 unavailable（未开通/异常） | 同上 | 不显示；直访守卫拒绝 | 不显示 | 不显示 | 显示（开通入口）；可进 | 显示可调 |
| 管理员 pending（商家 status=pending） | 同上 | 显示；可进；**资料保存后端 403 不可写（§3.3 风险）**、改密可、被拒重提可 | 不显示 | 不显示 | 显示；可进 | 显示可调 |
| 店员 free | GET /info 本次获取（裁剪字段） | 不显示；直访守卫+后端拒绝 | 不显示 | 不显示 | 只读摘要（无价格/跳转/操作） | 显示可调 |
| 店员 active | 同上 | 不显示 | 不显示 | 不显示 | 只读摘要 | 显示可调 |
| 店员 expired/paused/未开通/pending/异常 | 同上（各状态 info 均可实时获取，§3.1） | 不显示 | 不显示 | 不显示 | 只读摘要如实显示到期/已暂停/未开通；pending/suspended 不得显示已开通/服务中 | 显示可调 |
| 未确认（info 获取失败/未返回） | 无可信数据（缓存不作数） | 不显示 | 不显示 | 不显示 | 不显示（店员摘要亦不显示，或显「暂时无法确认」） | 显示可调 |

依据：`merchantEntryAccess` 中 `basic` 在 free/active 可写、expired 只读、paused/unavailable 拒绝；`basicNoExpired` 仅 free/active；`subscription` 管理员全状态可见、店员拒绝；pending 前端仅 profile/subscription/announcements/tickets/notifications（与后端不一致处见 §3.3）。后端实际操作以中间件链为准：`GET /info`、`PUT /password` 在订阅中间件外（各状态可达，店员在角色白名单内）；`PUT /info`、收款保存、店员管理接口在 `merchantProtected` 内（free 白名单/到期只读/暂停与非 active 商家拒绝）。注：paused 管理员当前抽屉能看到收款/资料入口，A-5 后隐藏——这是与守卫对齐的收敛，非功能删除，深链仍由守卫按原规则处理。店员改密后端可用但 A-5 不设入口（§3.2），矩阵不列该项。

## 6. 重复入口清理清单

| 入口 | 现状 | A-5 处置 |
|---|---|---|
| 平台公告 | 侧栏服务中心 + 抽屉 | 删抽屉，留侧栏 |
| 我的工单 | 侧栏服务中心 + 抽屉 | 删抽屉，留侧栏 |
| 快速开通 | 侧栏门店与商品 + 抽屉 | 删抽屉，留侧栏（管理员常显不变） |
| 店员管理 | 抽屉完整实现 + 独立页 | 删抽屉实现，留跳转行 |
| 商家资料/收款/订阅 | 仅抽屉（侧栏 `sidebar:false`） | 保留抽屉跳转，不回侧栏 |
| 订阅（页面内钩子/横幅/概览入口） | 多处场景入口 | 不动（场景钩子非设置重复） |
| 退出登录 | 顶栏 | 保留；抽屉是否加见 Q3 |

历史深链 `/merchant/profile`、`/merchant/payment-settings`、`/merchant/subscription`、`/merchant/staff`、`/merchant/announcements`、`/merchant/tickets`、`/merchant/quick-onboarding` 路由与注册表条目全部保留，守卫规则不变。

## 7. 系统偏好核查

- 订单提示音：`useMerchantOrderAlerts` 初始化读 `localStorage` 偏好、切换写回；抽屉开关是唯一 PC 设置位置（桌台页抑制播放逻辑在布局层）。A-5 原样保留开关与文案，不改存储键、不改轮询/播放逻辑。
- 浏览器通知：`Notification.permission` 状态 + `requestPermission()`，无后端、无存储。原样保留。
- 不新增偏好项、不新增后端接口或存储结构。

## 8. 兼容与风险

- 窄屏：抽屉 `min(360px,100vw)`，删除店员表单后内容变短，无溢出风险；侧栏窄屏抽屉行为（≤960px）不动。设置按钮在折叠侧栏只留图标（A-4），不变。
- 身份切换：角色取 token（A-4），登出清 `authStore`；抽屉显隐随角色/商家信息响应式更新，无残留入口。店员登录看不到管理员组（现 `!isStaff` 改为矩阵判定后更严）。
- 订阅变化：`merchant` 由守卫与 `refreshSubscriptionState` 同步；状态变化后入口显隐即时跟随；未确认不展示账号入口，避免 A-3 同类竞态（打开抽屉不再触发任何店员请求，竞态面进一步缩小）。
- 退出登录：逻辑不变；若 Q3 加入抽屉，复用同一 `logout()`。
- A-1~A-4 回归面：守卫/注册表/侧栏/横幅/店员页/四页动作权限均不改；唯一共享文件 `MerchantLayout.vue` 需回归侧栏渲染、横幅、订单提醒徽标与声音开关。
- 风险：误删 `merchantStaff.js` 共用导出影响移动端/独立页——删除前以引用检索为准；抽屉入口显隐与守卫不一致——统一 `merchantEntryAccess` 后加矩阵测试锁定；缓存冒充实时——`authStore.merchant` 初始来自 localStorage 且确认标记以缓存非空初始化，守卫获取失败落订阅页时存在旧状态渲染窗口，摘要/账号入口须以本次 `GET /info` 成功为准（§3.1）；pending 资料保存前后端不一致为既有风险，本批只记录不修复（§3.3）。

## 9. 涉及文件与预计修改范围

- `web/src/layout/MerchantLayout.vue`（主改：抽屉结构、删店员实现、入口显隐判定、店员订阅摘要行）
- `web/src/utils/merchantStaff.js`（可能：`loadMerchantStaffIfAllowed` 去留；其余导出不动）
- 测试：`web/src/utils/merchantStaff.test.js`（抽屉矩阵/摘要）、`navigation.test.js` / `merchantAccessMatrix.test.js`（如需补抽屉入口矩阵断言）、布局模板断言（如已有）
- 不改：后端、路由表、注册表条目、独立店员页、资料/收款/订阅页、移动端/H5/小程序/超管。

## 10. 测试方案与验收场景

- 抽屉入口矩阵单测：九状态（§5）逐项断言显隐；未确认仅系统偏好。
- 数据可靠性测试：`GET /info` 失败/未返回时店员摘要与账号入口不展示缓存值（预置过期 `merchant_current` 亦然）；到期/暂停/未开通/pending 店员摘要以本次获取值如实显示，pending/suspended 不显示已开通/服务中；模板断言抽屉无店员改密表单（本批暂不实施，§3.2）。
- 模板断言：抽屉无店员列表/表单/新建按钮；含 `/merchant/staff` 跳转行；无公告/工单/快速开通重复行；店员摘要无价格字段。
- 回归：A-1 守卫运行时、A-2 动作矩阵、A-3 店员页与停用确认、A-4 侧栏/横幅测试全跑；前端全量 JS 测试 + 生产构建；后端店员权限测试复跑（预期零后端变更）。
- 场景验收：free/active 管理员抽屉进店员页完成新建/停用确认/重置；expired 管理员抽屉无店员入口、资料只读、订阅可续费；paused 仅订阅+偏好；pending 管理员可进资料页但不以保存资料成功为验收项（§3.3）；店员抽屉只有摘要+偏好、直访 `/merchant/staff` 仍被拒；窄屏抽屉全宽可滚动；提示音开关与浏览器通知行为不变。

## 11. 实施顺序、回滚

1. 先加抽屉矩阵判定与测试（红），再改 `MerchantLayout.vue` 抽屉结构与显隐。
2. 删旧店员实现与无用 import/watcher，引用检索确认无残留。
3. 全量测试+构建+后端店员权限复跑，独立提交推送，不部署、不合并 main，停等验收。
- 回滚：单提交 revert 即可恢复抽屉旧实现；无数据/接口变更，无迁移风险。

## 12. 待产品确认

- Q1 修改密码形式（补充审查已定版）：后端 `PUT /password` 对管理员/店员在各订阅状态下均可用（§3.2），管理员继续走资料页表单，抽屉可加跳转行指向 `/merchant/profile`；**店员 PC 改密入口 A-5 本批暂不实施**，不新增接口、不改白名单，后续单独立项时复用现有接口。
- Q2 店员订阅摘要（补充审查已核实数据可靠性）：`GET /info` 各状态可实时获取且字段已裁剪（§3.1），按既定口径（只读状态/套餐/到期、无价格）加入抽屉；实施须满足「本次获取成功才展示、缓存不冒充」与 pending/suspended 文案门控。是否确认加入仍待产品确认（与抽屉现文案「看不到订阅状态」冲突）。
- Q3 退出登录：顶栏已有。抽屉是否再加一份（设置中心完整性）还是保持单一入口？建议保持顶栏单一入口，抽屉不加，避免重复。
- Q4 抽屉分组文案：建议「账号与店铺 / 系统偏好」两组；或沿用现「店铺与收款 / 服务」改名。文案不影响功能，实施时按确认稿。

以上未确认前不自行决定；其余方案可直接执行。
