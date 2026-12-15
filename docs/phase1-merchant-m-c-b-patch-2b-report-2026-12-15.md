# M-C-B-PATCH-2B PC/H5 授权撤销入口一致性实施报告（2026-12-15）

基线：远端 `dev/mainline` `bf7e877cb675e8a337f4e81e687a204a0ff87ae9`（PATCH-2A）。本批纯前端，无后端、数据库、接口、订阅中间件、路由变更，无迁移，未合并 main，未部署，未启动 M-C-C。

## 修改文件

- `web/src/utils/merchantSettingsAccess.js`：`showAuthorizationPanel` 改为 active/free/expired 管理员可见（店员全状态不可见，pending/paused/unknown/error 在 settings 内仍不放行）；店员管理、资料编辑、收款入口门控不变。
- `web/src/utils/merchantAuthorizationAccess.js`（新增）：订阅页窄入口判定。PC 以服务端商家对象分类六状态（账号状态优先，仅用于本入口，不改全局分类），仅 pending/paused/suspended 管理员且订阅状态已成功加载时显示；H5 以服务端状态判定，仅 pending/paused（含 suspended 映射 paused）管理员显示，loading/error/unknown 不显示。
- `web/src/utils/authorizationPanel.js`（新增）：授权面板唯一加载/撤销状态机，供全部挂载点共用。
- `web/src/components/AuthorizationPanel.vue`：接状态机，明确加载中/成功/失败三态与重试；文案“已撤销，同步已停止”改为“已撤销，撤销记录已留存”。
- `web/src/views/merchants/MerchantSubscriptionView.vue`：嵌入 `<AuthorizationPanel v-if="showAuthorizationEntry" />`，角色取 token claims（`merchantRoleFromToken(authStore.token)`），不带数据退出等其他账户功能。
- `web/src/mobile/merchant/MerchantSubscription.vue`：同上嵌入，角色取 `merchantMobileRole(window.localStorage)`（token claims，非 profile）。
- `web/src/utils/merchantAuthorizationAccess.test.js`（新增）、`web/src/utils/merchantSettingsAccess.test.js`（更新 expired 断言）。

## 入口矩阵（管理员）

| 状态 | PC | H5 |
|---|---|---|
| active / free | 资料页（订阅页不重复） | 设置页（订阅页不重复） |
| expired | 资料页只读可撤销（订阅页不重复） | 设置页恢复面板可撤销（订阅页不重复） |
| pending | 订阅页窄区块（资料页原入口保留） | 订阅页窄区块（设置页仍不可达） |
| paused | 订阅页窄区块 | 订阅页窄区块 |
| suspended | 订阅页窄区块 | 订阅页窄区块（状态映射 paused） |

店员两端全状态无授权入口；直调接口后端双前缀 403（PATCH-2A，未改）。未认证/身份不明/状态未确认不渲染入口、不发授权请求。settings/profile 路由边界未放宽，直接访问不扩大其他账户权限。

## 面板行为

加载失败显式错误态加重试，不再静默空列表；响应格式异常同样进错误态。撤销成功后刷新失败保留撤销前列表并标注“可能不是最新状态”，同时禁止继续撤销直至重试成功；重复撤销由后端幂等承接，按钮在已撤销/stale/加载中禁用。撤销失败透传后端 message，确认文字不符不发请求。

## 测试

- 定向：`node --test src/utils/merchantAuthorizationAccess.test.js src/utils/merchantSettingsAccess.test.js src/utils/complianceFlows.test.js` 24/24 通过，覆盖六状态分类、PC/H5 订阅页矩阵、店员与未知角色、未加载不显示、expired 恢复且其他门控不变、加载失败/重试成功/重试再失败、格式异常、撤销后刷新失败保旧数据与 stale 禁撤销、撤销失败与确认文字、文案、接线与路由边界。面板行为由状态机纯逻辑实测；项目无 Vue 组件挂载环境，接线部分为源码断言，不冒充真实浏览器验证。
- Node 全量：605 项 604 通过，唯一失败为既有 `mobileMerchantCoupons.test.js:74`（`phone: phone.value` 断言，与基线一致，非本批引入）。
- 前端构建：`npm run build` 成功（既有 chunk 体积警告）。
- 后端零改动回归：`go test ./internal/router/ ./internal/service/ -run 'TestMerchantAuthorizationRevokeAuthMatrix|TestAuthorizationRevoke|TestDataExitExecutionAndAuthorizationRevoke'` 通过，店员 403 与跨商家隔离保持。

## 未验证与遗留

真实浏览器、真机、真实六状态账号未验证，未部署。PC 全局订阅分类对 suspended 账号无账号优先的问题按授权未做全局修复，仅本入口分类独立处理，列遗留。H5 Mine 入口 pending/paused 展示与守卫可达性不一致未在本批处理。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不启动 M-C-C、不合并 main、不部署。
