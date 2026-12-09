# 商家 PC A-3 实施前审查报告（2026-12-09）

基线：`dev/mainline` HEAD `efa0d44`（A-2 最终提交），工作区干净，与远端一致。依据：A 批总方案 `8f3d8a0`（`docs/merchant-pc-a-batch-plan-2026-12-09.md`）、拆分清单 `2ec3824`（`docs/merchant-pc-a-batch-split-2026-12-09.md`）、A-1 最终验收 `fa59605`、A-2 实施 `ea322ff`+修正 `efa0d44`。本轮只读审查，未改业务代码、未部署、未合并 main。

## 1. A-3 目标与具体范围

拆分清单 A-3 定义明确，无歧义：**店员账号独立路由与页面**。新增 `/merchant/staff` 独立页（列表/新建/停用启用/重置密码，停用加确认），仅管理员可进；抽屉内旧店员管理逻辑本批保留，A-5 再移除，避免中间态无入口。

解决的实际问题：店员账号管理目前只存在于设置抽屉内（`web/src/layout/MerchantLayout.vue:159-174` 列表与新建表单、`:312-345` 逻辑），无独立路由、不可深链、不可收藏/分享链接给管理员直达；抽屉宽度 `min(360px,100vw)` 内塞列表+表单，店员多时拥挤；停用店员无确认（`toggleStaff` `:330-336` 直接调用接口），误点即停用正在营业的店员账号。独立页后：可深链、列表有完整版面、停用有确认、为 A-5 抽屉瘦身（抽屉只留入口）做准备。

本批范围（且仅此范围）：
- 新增 `web/src/views/merchants/MerchantStaffView.vue`：复用既有 staff 接口，列表/新建/启停（停用确认）/重置密码，沿用 PageHeader 与现有页面语言，不另起组件体系。
- `web/src/router/index.js` 新增 `/merchant/staff` 路由（管理员专属 meta，懒加载，与其他商家页一致）。
- `web/src/utils/navigation.js` 注册表新增 staff 条目（见第 3 节，这是守卫生效的必要条件，拆分清单未明写但属 A-1 机制的必然延伸，不算扩范围）。
- `web/src/layout/MerchantLayout.vue` 旧抽屉：保留原有列表、新建、启停、重置密码逻辑，仅给停用操作增加与新页同样的二次确认（取消不调用停用接口，确认后才调用原有接口），防止旧入口绕过确认；旧逻辑移除仍属 A-5，本批不提前移除或重构。
- 对应测试：注册表/矩阵断言扩展、守卫运行时用例补店员直达 `/merchant/staff` 被拒、双入口停用确认/取消、到期只读写操作不可执行。

明确不做：不删抽屉旧逻辑（A-5；本批仅给抽屉停用加二次确认）、不改侧栏菜单（A-4，本页不进侧栏）、不改后端接口与白名单、不改移动端店员管理、不新增店员编辑/删除/门店授权等后端不存在的能力。

## 2. 当前代码现状及证据

- 无独立页：`web/src/views/merchants/` 下无 MerchantStaffView；全仓 `merchant/staff` 仅 API 路径（`web/src/api/modules.js:48-51` 四个既有接口：GET/POST `/merchant/staff`、PUT `/merchant/staff/:id/status`、PUT `/merchant/staff/:id/password`），前端路由无 `/merchant/staff`，直达该路径当前落商家 404（`router/index.js:182` catch-all）。
- 抽屉现状：`MerchantLayout.vue:158-175` 店员区（`v-if="!isStaff"`），含说明文案、列表（姓名/手机号/状态）、重置密码、停用/启用按钮、新建表单（姓名/手机号/初始密码≥6 位）；逻辑 `:312-345`，打开抽屉时 `loadStaff`（`watch(settingsOpen)`）；停用无确认；重置密码用 `ElMessageBox.prompt` 校验 ≥6 位。抽屉 `isStaff` 仍读 localStorage（`:259` `isMerchantStaff(window.localStorage)`），非 A-1 的 token 判定——既有状态，A-5 抽屉重构时处理，本批不碰（后端白名单兜底，无越权，见下）。
- 后端已就绪且权限正确：路由 `internal/router/router.go:211-214`（及 `:496-499` 另一组挂载）四接口齐全；店员白名单 `internal/middleware/auth.go:93-100` 不含任何 `/staff` 路径，店员直请求 403（A-1 补充验收已实测，`merchant_staff_permissions_test.go:153-154` 含店员 GET/POST staff 被拒）；基础版白名单 `auth.go:61-64` 含四条 staff 接口，基础版管理员可正常管理店员；到期只读由订阅中间件拦截写操作（A-1 已验证）。故本批零后端改动成立。
- 移动端共享面：`web/src/mobile/merchant/MerchantSettings.vue:292-326` 独立使用同一组 staff 接口做移动端店员管理，与 PC 抽屉互不共享组件；本批新增 PC 页只复用 `api/modules.js` 接口函数，不改其签名，移动端零影响。顾客 H5、超管端不涉及 staff 接口。

## 3. 页面与操作调整清单

| 对象 | 调整 | 说明 |
|---|---|---|
| 新增 MerchantStaffView.vue | 列表/新建/启停/重置密码 | 逻辑平移抽屉实现（表单校验、错误文案、成功提示保持一致），停用新增确认弹窗；到期只读时写按钮隐藏/禁用并明示只读（与 A-2 四页 `canWrite` 口径一致，角色判定复用 `merchantRoleFromToken`） |
| router/index.js | 新增 `/merchant/staff` | 懒加载、管理员专属 meta；旧路径与重定向全保留 |
| navigation.js 注册表 | 新增 staff 条目 | `access:'basic'`、不设 `staff:true`、`hidden:true`（不进侧栏，A-4/A-5 再决定入口呈现）、group 沿用「服务与设置」、order 续排。**必要性**：A-1 后守卫以注册表判定为准（`router/index.js:248` `merchantPcNavEntryForPath`），只加路由 meta 而不入注册表，守卫查不到条目，权限行为不可预期；拆分清单只写了路由 meta，此点为实施时必须补齐的注册表条目，先在此明示 |
| MerchantLayout 抽屉 | 仅停用加二次确认 | 保留原有列表、新建、启停、重置密码逻辑；停用须二次确认，取消不调用停用接口，确认后才调用原有接口；旧店员区保留至 A-5 移除，本批出现「抽屉+独立页」双入口属计划内中间态 |
| api/modules.js、后端、移动端 | 不动 | 接口签名与白名单不变 |

操作级处置（新页与旧抽屉一致）：新建店员、启用、重置密码——管理员保留原样；停用——两个入口均保留但必须二次确认，取消确认不得调用停用接口，确认后才调用原有接口，不得通过旧抽屉绕过确认；店员本人——整页不可达，无任何操作。

## 4. 权限及订阅状态影响分析

依赖 A-1：守卫判定 `merchantEntryAccess`（`merchantSubscriptionState.js:106-130`）对 `access:'basic'`、无 `staff` 标记条目的结果恰好等于总方案矩阵（`merchant-pc-a-batch-plan` 第 49 行）：

| 状态 | 管理员 | 店员 |
|---|---|---|
| 基础免费 free | 可进可写 | 守卫拒绝跳落点 |
| 增长有效 active | 可进可写 | 守卫拒绝 |
| 到期 expired | 可进只读（写按钮隐藏，后端亦拦写） | 守卫拒绝 |
| 暂停 paused / 未开通 unavailable | 守卫拒绝（仅公告/工单/通知/订阅可达） | 守卫拒绝 |
| 待处理 pending | 守卫拒绝（不在 PENDING_ALLOWED_IDS） | 仅通知 |

与后端一致性：基础版四接口在基础版白名单内（可写成立）；到期写接口被订阅中间件拦（只读成立）；店员四接口全不在店员白名单（拒绝成立）。前端判定不宽于后端，无需改后端。A-2 依赖：无直接依赖，仅复用其 `canWrite` 只读显隐口径与 token 角色判定惯例。

## 5. 关联模块与回归风险

- 注册表条目新增会改变矩阵测试的入口总数断言（A-1 矩阵测试、navigation 测试需同步更新期望值）——预期内，测试更新随批提交。
- 新路由与 catch-all 404 的顺序：`/merchant/staff` 须注册在 catch-all 之前（现有商家子路由同级添加即可），否则深链落 404；守卫运行时测试覆盖。
- 双入口中间态：抽屉与独立页同时可管理店员，两处列表各自加载、无状态共享，操作后另一处需重开抽屉/刷新页面才更新——功能正确性无影响，体验上 A-5 消除；本批不做跨入口同步。两处停用确认机制须一致，任一入口取消确认均不得调用接口。
- 抽屉 `isStaff` 读 localStorage 的既有不一致不因本批放大：新页走守卫+token 判定，抽屉维持原样，后端始终裁决。
- 移动端/顾客 H5/超管：仅共享 `api/modules.js` 函数签名（不改），无回归面；`merchantStaff.test.js` 现有断言钉住抽屉 `createMerchantStaff(staffForm.value)` 写法，本批抽屉仅停用加确认，相关断言随批更新。

## 6. 分步骤实施方案（待授权）

1. 注册表加 staff 条目（hidden、basic、无 staff 标记）+ 矩阵/navigation 测试期望更新，先跑判定层测试。
2. 路由加 `/merchant/staff` 懒加载 + 管理员 meta；守卫运行时测试补：管理员深链可达、店员直达被拒跳落点、暂停/待处理被拒、未知路径仍 404。
3. 新增 MerchantStaffView.vue（平移抽屉逻辑+停用二次确认+到期只读显隐），PageHeader 与现有页一致；MerchantLayout.vue 旧抽屉仅给停用增加同样的二次确认，其余列表、新建、启停、重置密码逻辑不变。
4. 全量 JS 测试、Vite 构建、后端 staff 权限测试复跑；独立提交，不部署、不合并 main，停等验收。

## 7. 测试用例与验收标准

- 矩阵：六状态×管理员/店员对 staff 条目的 visible/canWrite 与第 4 节表一致。
- 守卫运行时：管理员（基础/增长）深链进页；店员直达被拒且无循环；到期管理员进页只读；暂停/待处理被拒；旧深链与 404 回归。
- 页面：列表/新建/启用/重置全流程可用（接口 mock 或既有测试方式）；新页面停用确认与取消确认、旧抽屉停用确认与取消确认均须覆盖，两个入口取消确认均不得调用停用接口，确认后才调用原有接口；到期只读管理员不能执行新建、启用、停用、重置密码；店员无法通过直接访问 `/merchant/staff` 进入页面。
- 回归：JS 全量、构建 dist 无 localhost/qrserver；后端 `merchant_staff_permissions_test` 复跑通过；抽屉旧店员区仍可用且停用须确认；移动端文件零 diff。

## 8. 暂不处理的问题及原因

- 抽屉旧店员逻辑移除、抽屉入口指向新页：A-5 范围，本批保留防中间态无入口。
- 侧栏是否出现店员账号入口：总方案定为只从设置抽屉进入，A-4 菜单重排时按 hidden 处理，本批不进侧栏。
- 抽屉 `isStaff` 改 token 判定：属 A-5 抽屉重构，后端兜底无安全问题，不提前扩围。
- 店员编辑资料、删除账号、按门店授权：后端无此能力，不新增功能。
- 抽屉旧店员逻辑的移除或重构：A-5 范围；本批只给旧抽屉停用补二次确认，不提前移除。

结论：A-3 原始定义清楚，与 A-1/A-2 无冲突、无重复待办；需明示的补充是注册表条目（第 3 节，属 A-1 机制的必然延伸）与双入口停用二次确认一致（新页和旧抽屉均须确认、取消不调接口）。等待独立审查与实施授权。
