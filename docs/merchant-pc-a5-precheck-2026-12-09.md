# A-5 实施前审查：商家 PC 设置抽屉重构与重复入口清理

- 基线：`d3786c0`（A-4 最终验收）；A-3 `9331cee`、A-2 `efa0d44`、A-1 `fa59605` 已验收。
- 本报告只审查，不改业务代码、不部署、不合并 main；不提前 A-6/A-7。
- 证据以基线实际代码为准：`web/src/layout/MerchantLayout.vue`、`web/src/utils/navigation.js`、`web/src/utils/merchantSubscriptionState.js`、`web/src/utils/merchantStaff.js`、`web/src/views/merchants/MerchantStaffView.vue`、`MerchantProfileView.vue`、`MerchantSubscriptionView.vue`、`internal/middleware/auth.go`。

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

- 修改密码：抽屉内无入口。现有能力在商家资料页「修改登录密码」表单（`MerchantProfileView.vue:67-81`，`changeMerchantPassword` → `PUT /merchant/password`，原密码+新密码+确认），移动端设置页亦有。店员进不了资料页（注册表 `profile` 无 `staff` 标记，守卫拒绝），但后端店员白名单含 `PUT /password`（`auth.go` `merchantStaffRoutes`），即店员改密接口可用、PC 无入口。处置见待确认 Q1，不自行设计接口。
- 店员订阅摘要：抽屉店员组说明文案写「看不到……订阅状态」，与既定口径（店员可只读订阅状态/套餐/到期，不看价格/支付）不一致。`merchantStaff.js` 已有 `merchantStaffSubscriptionSummary(merchant)`（移动端在用，只读套餐/状态/到期、无价格），PC 抽屉可直接复用已加载的 `merchant` 信息，不新增接口。
- 顶栏站内通知铃铛、订单提醒徽标、横幅优先级均为 A-4 已验收，本批不动。

发现的问题（按级）：

- P1：抽屉「店铺与收款」「服务」两组只判 `!isStaff`，不看订阅状态与确认状态。暂停/未开通/待处理/未确认管理员在抽屉里仍看到收款设置、商家信息、快速开通入口，点击后靠守卫跳转订阅页或落点，属入口与权限不一致（非越权，后端与守卫仍拦截）。A-5 应改为与注册表同一判定 `merchantEntryAccess` 驱动显隐。
- P2：公告/工单/快速开通在侧栏与抽屉双入口（A-4 后侧栏已是正式入口），抽屉重复。
- P2：店员管理双实现（抽屉与独立页各一份列表/新建/启停/重置），A-3 计划内中间态，本批消除。
- P3：抽屉文案「看不到订阅状态」与店员只读摘要口径冲突；店员 PC 无改密入口。

## 2. 目标设置中心结构

左下角「设置」按钮不变，抽屉内按「账号与店铺 / 系统偏好」两组平铺跳转行（沿用现有 `settings-link` 样式，不引入新组件库或复杂交互；理由：抽屉宽度 360px、条目 ≤7，跳转行足够，复杂配置继续留在独立页）：

管理员（按 §5 矩阵显隐）：
1. 商家资料 → `/merchant/profile`（含修改登录密码，见 Q1）
2. 店员账号管理 → `/merchant/staff`（仅 free/active 有效管理员显示，与 A-3 页面权限一致）
3. 收款设置 → `/merchant/payment-settings`
4. 订阅管理 → `/merchant/subscription`
5. 系统偏好：订单提示音开关、浏览器通知开启（原样保留）
6. 退出登录（Q3 确认后决定是否加入；顶栏保留不动）

店员：
1. 订阅摘要（只读一行：套餐/状态/到期，复用 `merchantStaffSubscriptionSummary`，无价格、无跳转、无操作）
2. 系统偏好：订单提示音、浏览器通知（原样保留）
3. 修改密码（Q1 确认后决定形式）
4. 退出登录（同 Q3）

侧栏不重新加入资料/收款/订阅/店员入口（注册表 `sidebar:false` 不变）；公告/工单只留侧栏服务中心；快速开通只留侧栏。

## 3. 店员订阅摘要

- 数据源：布局已加载的 `merchant`（守卫写入 `authStore.merchant` + `fetchMerchantInfo` 刷新），店员 `GET /info` 在后端白名单内，无新接口、无新请求。
- 展示：`merchantStaffSubscriptionSummary` 输出的套餐/状态/到期文本；不展示价格、付款、续费入口；不可点击跳转订阅页（注册表 `subscription` 对店员 `denied`，守卫与后端不变）。
- 未确认状态（`subscriptionConfirmed=false`）不展示摘要，避免闪烁错误状态。

## 4. 旧店员管理逻辑迁移与删除方案

- 入口：抽屉「店员账号管理」跳转行 → `goSettings('/merchant/staff')`，显隐复用现有 `merchantStaffDrawerAccess(...).visible`（free/active 有效管理员），与独立页 `basicNoExpired` 判定一致；到期/暂停/未开通/待处理/店员/未确认均不显示、不加载。
- 删除 `MerchantLayout.vue` 内：店员列表模板、新建表单、`staffList/staffLoaded/staffCreating/staffForm` 状态、`loadStaff/createStaff/toggleStaff/resetStaff`、`watch(settingsOpen)` 与 `watch(canLoad)` 两个店员加载 watcher、相关 API import（`fetchMerchantStaff/createMerchantStaff/updateMerchantStaffStatus/resetMerchantStaffPassword`）与 `ElMessageBox`（若无其他使用）。
- `merchantStaff.js`：`toggleMerchantStaffStatusWithConfirmation` 被独立页共用，必须保留（停用二次确认、取消不调接口的 A-3 验收行为在独立页继续成立）；`merchantStaffDrawerAccess/loadMerchantStaffIfAllowed` 删除抽屉实现后仅剩测试引用——建议保留 `merchantStaffDrawerAccess` 作为入口显隐判定（语义改为「设置中心店员入口」），删除 `loadMerchantStaffIfAllowed` 或保留待 A-7 清理，二选一在实施时以测试影响最小为准并在提交说明注明。移动端共用导出（`isMerchantStaff`、移动白名单、订阅摘要等）一律不动。
- 不新增第二套逻辑：独立页 `MerchantStaffView.vue` 零改动；接口零改动。

## 5. 权限矩阵（设置抽屉入口）

判定统一复用 A-1 `merchantEntryAccess(entry,{role,merchant})` + `subscriptionConfirmed`；未确认时除系统偏好外不展示账号类入口（与 A-4 侧栏未确认只留服务中心同一原则）。下表「显示」指抽屉入口可见；页面进入仍由守卫+后端裁决，前端隐藏不替代权限。

| 状态 | 商家资料 | 店员管理 | 收款设置 | 订阅 | 系统偏好 |
|---|---|---|---|---|---|
| 管理员 free | 显示，可写 | 显示，可管理 | 显示，可写 | 显示，可管理 | 显示可调 |
| 管理员 active（增长有效） | 显示，可写 | 显示，可管理 | 显示，可写 | 显示，可管理 | 显示可调 |
| 管理员 expired | 显示，只读（`basic` 到期只读） | 不显示（A-3 既定，跳订阅） | 显示，只读 | 显示，可续费 | 显示可调 |
| 管理员 paused | 不显示 | 不显示 | 不显示 | 显示（恢复入口） | 显示可调 |
| 管理员 unavailable（未开通） | 不显示 | 不显示 | 不显示 | 显示（开通入口） | 显示可调 |
| 管理员 pending（待处理） | 显示，可写（`PENDING_ALLOWED_IDS` 含 profile） | 不显示 | 不显示 | 显示 | 显示可调 |
| 店员 free | 不显示 | 不显示 | 不显示 | 只读摘要 | 显示可调 |
| 店员 active | 不显示 | 不显示 | 不显示 | 只读摘要 | 显示可调 |
| 店员 expired/paused/异常 | 不显示 | 不显示 | 不显示 | 只读摘要（状态如实显示已暂停/到期） | 显示可调 |
| 未确认（信息未返回/刷新失败） | 不显示 | 不显示 | 不显示 | 不显示（店员摘要亦不显示） | 显示可调 |

依据：`merchantEntryAccess` 中 `basic` 在 free/active 可写、expired 只读、paused/unavailable 拒绝；`basicNoExpired` 仅 free/active；`subscription` 管理员全状态可见、店员拒绝；pending 仅 profile/subscription/announcements/tickets/notifications。注：paused 管理员当前抽屉能看到收款/资料入口，A-5 后隐藏——这是与守卫对齐的收敛，非功能删除，深链仍由守卫按原规则处理。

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
- 风险：误删 `merchantStaff.js` 共用导出影响移动端/独立页——删除前以引用检索为准；抽屉入口显隐与守卫不一致——统一 `merchantEntryAccess` 后加矩阵测试锁定。

## 9. 涉及文件与预计修改范围

- `web/src/layout/MerchantLayout.vue`（主改：抽屉结构、删店员实现、入口显隐判定、店员订阅摘要行）
- `web/src/utils/merchantStaff.js`（可能：`loadMerchantStaffIfAllowed` 去留；其余导出不动）
- 测试：`web/src/utils/merchantStaff.test.js`（抽屉矩阵/摘要）、`navigation.test.js` / `merchantAccessMatrix.test.js`（如需补抽屉入口矩阵断言）、布局模板断言（如已有）
- 不改：后端、路由表、注册表条目、独立店员页、资料/收款/订阅页、移动端/H5/小程序/超管。

## 10. 测试方案与验收场景

- 抽屉入口矩阵单测：九状态（§5）逐项断言显隐；未确认仅系统偏好。
- 模板断言：抽屉无店员列表/表单/新建按钮；含 `/merchant/staff` 跳转行；无公告/工单/快速开通重复行；店员摘要无价格字段。
- 回归：A-1 守卫运行时、A-2 动作矩阵、A-3 店员页与停用确认、A-4 侧栏/横幅测试全跑；前端全量 JS 测试 + 生产构建；后端店员权限测试复跑（预期零后端变更）。
- 场景验收：free/active 管理员抽屉进店员页完成新建/停用确认/重置；expired 管理员抽屉无店员入口、资料只读、订阅可续费；paused 仅订阅+偏好；店员抽屉只有摘要+偏好、直访 `/merchant/staff` 仍被拒；窄屏抽屉全宽可滚动；提示音开关与浏览器通知行为不变。

## 11. 实施顺序、回滚

1. 先加抽屉矩阵判定与测试（红），再改 `MerchantLayout.vue` 抽屉结构与显隐。
2. 删旧店员实现与无用 import/watcher，引用检索确认无残留。
3. 全量测试+构建+后端店员权限复跑，独立提交推送，不部署、不合并 main，停等验收。
- 回滚：单提交 revert 即可恢复抽屉旧实现；无数据/接口变更，无迁移风险。

## 12. 待产品确认

- Q1 修改密码形式：管理员已有资料页改密表单。建议抽屉加「修改密码」跳转行指向 `/merchant/profile`（与商家资料同页，文案区分）；店员 PC 无改密入口但后端接口可用——是否给店员在抽屉内加改密表单（复用 `PUT /merchant/password`，新增 UI 非新接口），还是本批只做管理员跳转、店员维持移动端改密？
- Q2 店员订阅摘要：按既定口径（只读状态/套餐/到期）加入抽屉，是否确认？（与抽屉现文案「看不到订阅状态」冲突，需以确认为准。）
- Q3 退出登录：顶栏已有。抽屉是否再加一份（设置中心完整性）还是保持单一入口？建议保持顶栏单一入口，抽屉不加，避免重复。
- Q4 抽屉分组文案：建议「账号与店铺 / 系统偏好」两组；或沿用现「店铺与收款 / 服务」改名。文案不影响功能，实施时按确认稿。

以上未确认前不自行决定；其余方案可直接执行。
