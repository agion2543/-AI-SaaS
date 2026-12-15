# M-C-B-PATCH-2B-PATCH-1 PC 授权入口重复显示修正报告

基线：`ca7784388b19217e39eceb2f769393739c1cbb52`（dev/mainline，远端回读一致，工作区干净）。

## 问题与修正

PATCH-2B 在 PC 订阅页按状态名单（pending/paused/suspended）展示授权窄入口，但 pending 管理员经现有 PC 权限矩阵（`PENDING_ALLOWED_IDS` 含 profile）本可进入资料页、资料页已含授权面板，造成重复入口；suspended 账号若订阅字段仍分类为 active/expired，资料页同样可达、同样重复。

修正：`showAuthorizationOnPcSubscription` 不再只看状态名单，改为「管理员 + 状态已确认加载 + 状态属于 pending/paused/suspended + 现有 PC 权限矩阵判定资料页不可达」才展示。资料页可达性直接复用守卫同源的 `merchantEntryAccess` 与导航注册表 profile 条目，不复制判定逻辑、不改全局订阅分类、不改路由守卫。

## 修改文件（3 个 + 本报告）

- `web/src/utils/merchantAuthorizationAccess.js`：PC 订阅页入口判定接入现有 PC 权限矩阵。
- `web/src/utils/merchantAuthorizationAccess.test.js`：PC 入口测试改为矩阵口径，新增 suspended 各订阅字段组合与未知状态断言。
- `web/src/views/merchants/MerchantSubscriptionView.vue`：仅更新入口注释与新判定一致，无逻辑改动。

未修改：H5 入口逻辑、后端、数据库、API、订阅中间件、路由守卫、全局订阅状态判定、授权状态机。

## PC 状态矩阵（管理员，订阅页窄入口）

| 状态 | 资料页（已有面板） | 订阅页窄入口 |
|---|---|---|
| active / free / expired | 可达 | 不显示（不重复） |
| pending | 可达（白名单含 profile） | 不显示（不重复） |
| paused | 不可达 | 显示 |
| suspended + active（未到期）/ expired | 按现有矩阵可达 | 不显示（不重复） |
| suspended + paused / inactive | 不可达 | 显示 |
| suspended + free | 不可达（基础免费版排除 suspended 账号，矩阵拒绝） | 显示 |
| 店员 / 未知角色 / 未加载 / 未知状态 | — | 不显示 |

六种管理员状态在 PC 均保留至少一个可达授权入口且不重复；店员仍无入口，后端 403 兜底不变。H5 矩阵与 PATCH-2B 一致，未改动。

## 测试

- 定向：`node --test src/utils/merchantAuthorizationAccess.test.js src/utils/merchantSettingsAccess.test.js`，18/18 通过（覆盖 pending 不重复、paused 保留、suspended 各组合、active/free/expired 不重复、店员/未知/未加载不显示、H5 设置与订阅入口不回归）。项目无真实 Vue 组件挂载环境，矩阵为纯函数行为断言加源码接线断言，非真实浏览器验证。
- Node 全量：605 项，604 通过，唯一失败为既有 `mobileMerchantCoupons.test.js:74`（`phone: phone.value` 断言），与基线一致，非本批引入。
- 前端构建：`npm run build` 成功（仅既有 chunk 体积警告）。

## 遗留

- PC 全局订阅分类未优先处理 suspended 账号（本批按授权不做全局修复）：suspended + active/expired 仍可进入资料页等页面，属既有行为，本批只保证授权入口不重复、不扩大权限。
- 未部署、未真机、未真实账号验证；main 未合并。

下一步动作：暂停等待 ChatGPT 最终验收，未授权不启动 M-C-C、不合并 main、不部署。
