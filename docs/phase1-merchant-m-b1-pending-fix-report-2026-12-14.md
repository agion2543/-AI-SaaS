# M-B1 定向补修：移动端店员 pending 状态与异常路由一致性（2026-12-14）

基线：远端 `dev/mainline` HEAD `9a31782ade2fed22f129d9a3e63a61d3824b11a2`（M-B1 补充审查报告），工作区实施前干净、本地与远端回读一致。纯前端补修，未改后端授权中间件、订阅状态机、套餐规则、数据库、API 权限与店员白名单；未处理到期管理员设置入口、free 店员券包入口（继续登记）、P1-F。未合并 main、未部署。

## 修改文件与原因

- `web/src/utils/mobileMerchantSubscription.js`：`mobileMerchantSubscriptionState` 改为商家账号状态优先——`pending` 返回独立 `pending`、`suspended` 返回 `paused`、账号状态非 `active`（含缺失/未知）返回 `unknown`，之后才判订阅 paused/free/active/expired；pending/suspended 不再可能判为 active/free。`mobileSubscriptionActions` 对 pending 全部不可写、可复查。新增 `classifyMobileMerchantInfoError`，按 Axios 错误结构 `error.response.status` 区分 401/403 鉴权失败与网络/超时/5xx。
- `web/src/utils/merchantStaff.js`：新增 `merchantStaffMobileRouteDecision(path, state)` 店员路由分流；`merchantStaffSubscriptionSummary` 账号状态优先文案——pending 显示「账号待审核 · 待确认」、suspended 显示「账号不可用 · 已暂停」、merchant 缺失（刷新失败）显示「订阅状态暂时无法确认」，均不再出现「未开通套餐/服务中」。
- `web/src/router/mobile.js`：店员守卫每次导航仍以服务端 `/info` 刷新状态（不读 localStorage 作授权依据）；401/403 清除 `merchant_token/merchant_profile/merchant_current` 并跳登录；网络/5xx/响应异常置 `error` 只读保护、不清凭证；按路由决策分流。
- `web/src/mobile/merchant/MerchantLayout.vue`：共享店员状态横幅（pending/paused/error/unknown），说明原因并提供「重新确认状态」按钮，真实重新请求 `/info`，恢复后按新状态分流，401/403 清登录跳登录页；业务页固定页头下横幅下移避让。
- `web/src/mobile/merchant/MerchantHome.vue`：首页状态标签 pending 显示「账号待审核」（店员文案走修正后的 summary）。
- `web/src/utils/merchantMobileAccessMB1.test.js`：新增 5 项行为测试（状态矩阵、路由决策、错误分类、文案、守卫/横幅接线）。
- `web/src/utils/merchantStaff.test.js`：守卫断言随实现更新为 `merchantStaffMobileRouteDecision(to.path, state)`。

## 状态判定与路由处理矩阵（店员）

| 账号/订阅 | 前端状态 | 路由 | 写操作 | 提示 |
|---|---|---|---|---|
| active + active 未到期 | active | 店员允许页全开 | 店员白名单内可写 | 服务中 |
| active + free | free | 基础业务页 | 基础可写，券包核销不可（增长功能，入口问题继续登记） | 基础免费版 |
| active + active 已到期 | expired | 只读页放行 | 无 | 已到期只读横幅（既有） |
| pending + inactive/active/free | pending | 业务页（home/orders/详情/table-board/coupons）重定向 Mine；mine/settings/notifications 放行 | 无 | 账号待审核横幅 + 重新确认 |
| active + paused / suspended | paused | 同 pending 分流 | 无 | 已暂停/账号不可用横幅 + 重新确认 |
| /info 网络/超时/5xx/响应异常 | error | 店员允许页只读放行 | 无 | 状态暂时无法确认横幅 + 重新确认，凭证保留 |
| /info 401/403 | — | 清登录跳登录页 | 无 | — |
| 未知账号状态/非法到期 | unknown | 只读放行 | 无 | 状态暂时无法确认横幅 |

管理员分支未改路由规则；状态判定账号优先后，pending 管理员首页状态标签显示「账号待审核」，不再可能误判 active/free。

## 验证

- 新增行为测试 5 项；相关三文件共 26/26 通过（`merchantMobileAccessMB1`、`mobileMerchantSubscription`、`merchantStaff`）。
- 全量 Node：554 项 553 通过，唯一失败为既有 `mobileMerchantCoupons.test.js:74` 的 `phone: phone.value` 断言，与基线一致，非本批引入。
- 前端 `npm run build` 成功（仅既有 chunk 体积警告）。
- Go 全量 `go test ./...` 全过（本批无后端变更）。
- 浏览器桩验证（本地 Vite + 无头 Chromium，接口拦截桩数据、390×844，非真实商家环境）：11 场景全过——active/free 订单页接单可见；expired 只读无接单；pending+active 与 pending+inactive 均重定向 Mine 且横幅「账号待审核」、无接单/服务中/未开通套餐；paused、suspended 重定向 Mine 且横幅已暂停；/info 500 订单只读、横幅「暂时无法确认」、无接单且 token 保留，点击「重新确认状态」且 /info 恢复 active 后横幅消失、接单恢复；/info 401 与 403 均跳登录且 token 清除。截图 8 张在 `docs/phase1-merchant-m-b1-fix-screenshots-2026-12-14/`，均为本地桩数据。

## 遗留

- P1/P2：本批目标问题无遗留。free 店员券包入口可见但接口 403（补充审查 P3-2）按授权继续登记未改；到期管理员设置入口继续保留；店员真机回归待部署后验证，本报告不构成真实商家验收。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不启动 M-B2/M-C/P1-F/AI 专项/平台 C/B2-2/A-3、不合并 main、不部署。
