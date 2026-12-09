# 商家 PC A-2 实施前审查报告（2026-12-09）

基线：`fa59605`（A-1 验收通过），依据 A 批总方案 `8f3d8a0`、拆分清单 `2ec3824`。本轮只读审查，未改业务代码、未部署、未合并 main。

## 1. A-2 本批目标

拆分清单原文：店员页内动作收窄，页面为订单管理、订单详情、券包与核销、桌台看板；店员无财务入口、关闭、备注、售后退款、券作废、配置跳转，增长版店员券包仅核销；后端白名单不变，前端显隐与后端拒绝一致；验收为店员逐页无管理员动作、管理员无回归、矩阵测试覆盖四页动作。

与 A-1 依赖：A-1 已完成权限可见性单一事实源、路由守卫与基础版店员券包守卫短路修复（拆分清单 A-2 行中「修复基础版店员券包守卫短路」已在 A-1 落地，本批不重复）。A-2 只补页内动作层，复用 A-1 的 `merchantRoleFromToken`（`web/src/utils/merchantSubscriptionState.js:88`）判定角色，不新造判定。

本批不处理：菜单重排与基础版隐藏（A-4）、设置抽屉（A-5）、店员账号页（A-3）、全量计数标注（A-6）、移动端/H5/小程序、后端白名单与业务逻辑、P0 口径、库存。

## 2. 当前代码现状及问题证据

四页写动作显隐目前只看订阅、不看角色：`canWrite = merchantCanWriteBusiness(authStore.merchant)`（MerchantOrdersView.vue:373、MerchantOrderDetailView.vue:486、MerchantCouponsView.vue:154；桌台为 `merchantSubscriptionAccessState !== 'expired'`，MerchantTableBoardView.vue:400）。四页均未引用任何店员判定（grep `staff/店员/isStaff` 四页零命中）。后果：店员看到管理员动作，点击后被后端白名单 403 拒绝，属体验与误导问题，非越权——后端 `merchantStaffRoutes` 白名单（`internal/middleware/auth.go:93-100`）独立裁决，店员仅可接单、确认收款、完成、桌台动作、券核销及相关只读。

逐页管理员动作证据（店员当前可见、后端拒绝）：

- 订单管理 MerchantOrdersView.vue：财务对账入口（:5、:66，跳 `/merchant/finance` 店员守卫拒绝）、关闭（:298，`PUT /orders/:id/close` 不在白名单）、备注（:308，`PUT /orders/:id/note` 不在白名单）、售后入口（:296，跳详情退款区）。店员应保留：确认收款/接单/完成/批量接单完成/打印/详情/筛选（白名单内或纯前端）。
- 订单详情 MerchantOrderDetailView.vue：售后退款（:9、:40、:211、:340、:366）、线下退款登记（:346、:367，`POST /orders/:id/refund` 与 `/refund/manual-record` 不在白名单）、关闭订单（:208）、编辑内部备注（:212）、退款建议区（:337-367 整区）。店员应保留：确认收款/接单/完成/打印/联系顾客/复制。
- 券包 MerchantCouponsView.vue：作废（:109-116，`PUT /coupons/:id/void` 不在白名单）；手动核销（:101）店员保留（增长版，基础版守卫已拒进本页）。页头副标题（:5）对店员提作废需同步收窄文案。
- 桌台看板 MerchantTableBoardView.vue：配置桌台（:12）、去配置桌台（:116）跳 `/merchant/stores` 店员守卫拒绝，且这两处连 `canWrite` 都未挂；去创建门店（:69）同理。店员应保留：桌台动作、确认收款/接单/完成、打印、详情跳转。

共享工具风险：`web/src/utils/merchantStaff.js` 的 `isMerchantStaff(storage)` 读 localStorage `merchant_profile.role`，可被篡改（仅影响显隐，后端仍裁决），且被移动端多页共用（mobile MerchantLayout/MerchantOrders/MerchantHome/MerchantMine/MerchantSettings、router/mobile.js）。A-2 若改其签名或语义会波及移动端，超出本批范围。

订阅状态叠加：到期只读时 `canWrite=false` 已隐藏全部写动作，店员收窄与之正交；暂停/未开通店员守卫只放通知，四页不可达；基础版店员可达订单/详情/桌台，券包不可达。动作矩阵须按角色×订阅（基础/增长/到期）验证，暂停态只需守卫证据（A-1 已覆盖）。

安全/支付标注：确认收款、退款登记涉及资金证据口径，本批只隐藏店员入口，不改确认/退款流程与 P0 定义；后端白名单与跨租户校验不动。无数据迁移、无旧路由变更、无移动接口变更（前提是不动 merchantStaff.js 既有导出语义）。

## 3. 计划修改文件清单与目的

- `web/src/utils/merchantStaff.js`：新增页内动作矩阵导出（如 `merchantStaffPageActions(role)` 或按页动作清单），角色入参来自 A-1 `merchantRoleFromToken`；既有导出签名与语义不变，移动端零影响。
- `web/src/utils/merchantStaff.test.js`：扩展矩阵测试（四页动作×管理员/店员×基础/增长/到期）。
- `MerchantOrdersView.vue`：财务入口、关闭、备注、售后入口加店员隐藏；其余不动。
- `MerchantOrderDetailView.vue`：退款/登记/关闭/备注及退款建议区加店员隐藏；处理区文案按角色收窄。
- `MerchantCouponsView.vue`：作废隐藏，副标题文案收窄；核销保留。
- `MerchantTableBoardView.vue`：配置/创建门店跳转对店员隐藏。
- 必要时四页各加一处角色 computed（token 判定），不引入新请求。

不改：后端、路由、菜单、抽屉、移动端、api/modules.js。

## 4. 实施步骤及顺序

1. 先在 merchantStaff.js 落动作矩阵与测试，矩阵与后端白名单逐项对照（白名单内=店员保留，白名单外=隐藏）。
2. 四页逐页接显隐引用，每页只改模板条件与文案，不改 handler 与业务逻辑。
3. 管理员回归：四页动作与改前一致（静态对照+测试断言）。
4. 全量 JS 测试、构建；单独提交推送，不部署、不合并 main，停等验收。

## 5. 风险及规避

- 误藏店员合法动作（接单/确认收款/完成/核销/桌台动作）：矩阵以白名单为据，测试逐项断言保留。
- 误藏管理员动作：管理员角色矩阵全开，回归断言。
- 角色判定来源不一致：统一用 token claims（A-1 口径），不用 localStorage profile；伪造 localStorage 不改变显隐（与 A-1 守卫一致）。
- 共享 util 波及移动端：只新增导出，不改既有函数。
- 到期只读与店员收窄叠加出现空白操作列：券包已有「只读查看」占位，订单操作列保留详情/打印，不空白。

## 6. 测试方案与验收标准

- 矩阵单元测试：四页全部动作 × 管理员/店员 × 基础/增长/到期，断言显隐与白名单一致。
- 静态断言：四页管理员动作按钮均带店员隐藏条件；店员保留动作无隐藏条件。
- 运行时：沿用 A-1 守卫集成测试基建做店员/管理员四页渲染断言（不以静态检查代替；若渲染基建成本过高，至少矩阵+模板断言并明示未做浏览器实测）。
- 后端：不改后端，复跑店员权限 Go 测试确认白名单未变。
- JS 全量测试与 Vite 构建通过；管理员四页动作无回归；旧深链不受影响（无路由变更）。

## 7. 本批明确不处理

菜单/抽屉/店员账号页/计数标注（A-3 至 A-6）、移动端与小程序、后端白名单调整、确认收款与退款业务逻辑、P0 口径、库存、部署与 main 合并。信息接口异常店员落订阅页观察项继续记录，不在本批扩大修改。
