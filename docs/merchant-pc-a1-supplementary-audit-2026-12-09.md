# A-1（bd66784）补充验收报告

日期：2026-12-09。范围：只报告，不改代码、不进 A-2、不部署、不合并 main。
基线：本地 dev/mainline HEAD = bd66784，与远端一致，工作区干净。
证据分级：下文标注「运行时」为本次实际执行测试/构建；「静态」为代码核对，不等同运行时验证。

## 1. JWT 角色来源（静态核对 + 后端运行时测试佐证）

- 后端签发确实含 claims.role：`internal/utils/jwt.go` Claims 结构 `Role string json:"role"`，`generateToken` 写入 Role 并 HS256 签名；商家登录走 `GenerateUserToken`，role 取数据库 user.Role（merchant_admin/merchant_staff），同时写入 UserCredentialVersion（绑定密码哈希、状态、角色、merchant_id 的带密钥摘要）。
- 前端 `merchantRoleFromToken`（web/src/utils/merchantSubscriptionState.js）仅 base64 解码 payload 读 role，白名单只认 merchant_admin/merchant_staff，用于入口可见性与路由守卫落点；不验签、不作身份认证。伪造 token 改 role 只能改变前端显示，API 调用仍被后端拒绝（见下）。
- 后端独立校验：`internal/middleware/auth.go` Auth 中间件 ParseToken 验 HS256 签名与有效期 → 查数据库用户状态 → claims.Role 必须等于数据库当前角色且 UserCredentialVersion 常量时间比对一致（角色/密码/状态/租户变更即旧 token 失效）→ effectiveRole 取数据库角色。门店归属在服务层按登录上下文 merchant_id 校验（如 merchant_finance_aggregation.validateMerchantStore、订单/门店查询带 merchant_id 条件），不信任前端传参。

## 2. 后端接口权限（运行时）

实际执行（Go 工具链环境变量按 AGENTS.md）：

```
go test ./internal/middleware/ ./internal/router/ -run 'TestMerchantStaffLeastPrivilegeAndLifecycle|TestMerchantCannotReadOrWriteAnotherMerchantsResources|TestMerchantExpiredReadOnlyPauseLockAndRenewalRoutes|TestMerchantSubscriptionMiddleware|TestExpiredMerchantReadOnly|TestBasicFreeMerchant|TestAuth' -count=1
ok  go-web-gin-health/internal/middleware
ok  go-web-gin-health/internal/router
```

覆盖的实际拒绝（httptest 真实请求，非静态推断）：

- 店员访问管理员接口：internal/router/merchant_staff_permissions_test.go，店员 token 请求 turnover/customers/ops-dashboard/check-subscription/subscription 及订阅下单/付款/卡密、payment-config、staff 列表与创建、finance/reconciliation、建店、改商家资料，均断言 403；允许的订单/桌台/券包（增长版）为 200。
- 跨门店/跨租户：同文件跨租户老板禁用他店店员失败、店员对他租户订单 accept/confirm-payment/complete/close 均非 200 且订单状态未被改动；internal/router/merchant_tenant_boundary_test.go 跨商家读改门店商品、订单、券作废被拒（400/404），无 token 401。
- 基础版增长功能直请求：店员测试将商家切 free 后 GET /api/v1/merchant/coupons 断言 403、订单仍 200——基础版店员不能绕过前端直请求券包；middleware/merchant_subscription_test.go TestBasicFreeMerchantRoutesAllowBasicWritesAndBlockGrowth 覆盖基础版白名单外增长路由默认拒绝。

## 3. 路由完整性（静态对照 + 前端运行时测试）

- 对照方法：脚本提取 router/index.js 商家子路由与 navigation.js merchantPcNavEntries（26 条）逐项比对。注册表 26 条全部在路由中存在；路由中不在注册表的仅 login、register（公开页）与 :pathMatch(.*)*（404），无遗漏有效业务路由。
- 旧深链/重定向保留：monthly-review → ops-dashboard?tab=monthly（保留 query）、share → share/overview；动态参数 orders/:id、stores/:storeId/products 注册表含参匹配，merchantAccessMatrix.test.js 断言 /merchant/orders/42、/merchant/stores/3/products 命中。
- 未知路由：merchantNotFound 明确 404 页，仍要求登录 token，未登录先跳登录。
- 重定向循环（静态推理，未做浏览器运行时验证）：未登录→login（login 不受守卫）；无权限管理员→subscription（该页守卫内放行）；pending 管理员→profile（pending 可见）；店员→orders 或 notifications（均为其可见集）；暂停/到期管理员→subscription 放行；商家信息接口异常→subscription?error=merchant_info_unavailable，落在 subscription 时 catch 直接放行，不再跳转。以上落点均为终止态，未发现循环路径。
- 观察项（非阻断）：信息接口异常时店员也会被送到 subscription 页渲染（守卫 catch 放行），但订阅相关 API 后端对店员 403，无数据泄露；属体验问题，可留后续批次。

## 4. 权限状态（前端运行时矩阵 + 后端运行时）

- 过期只读阻止实际写操作：后端 isExpiredMerchantReadOnlyRoute 仅放行白名单 GET，非 GET 一律拒绝；entitlements 测试实测到期商家建店/改店/删店/券核销作废/经营分析写接口均 403，只读 GET 200，续费下单与付款通知仍可用。前端矩阵 expired 条目 readOnly=true、canWrite=false，与后端一致。
- 五状态边界（merchantAccessMatrix.test.js 运行时断言）：free 管理员 13 基础入口、增长全隐藏；active 管理员全 26 入口；expired 管理员增长专属（ai/opsDashboard/monthlyReview/share 系）隐藏、其余只读；paused 与 inactive(unavailable) 管理员仅公告/工单/通知/订阅；pending 管理员仅资料/订阅/公告/工单/通知。店员：free 桌台/订单/详情/通知，active 加券包，expired 订单只读且无订阅入口，paused/pending 仅通知。
- 后端对应：paused 业务路由 403、pending 业务读 403、inactive 走订阅不可用拒绝（middleware 测试覆盖），与前端矩阵方向一致；前端隐藏不替代后端，后端为最终裁决。

## 5. 测试证据（运行时）

- 前端定向：`node --test src/utils/merchantAccessMatrix.test.js src/utils/navigation.test.js src/utils/merchantSubscriptionState.test.js` → 28/28 pass。
- 前端全量：`node --test "src/**/*.test.js"` → 435/435 pass（注：A-1 汇报的 429 为当时口径，本次全量 glob 实测 435）。
- 构建：`npm run build` 成功（built in 4.96s），dist 无 localhost:8080/qrserver；仅既有 chunk 体积警告。
- 后端：见第 2 节命令与 ok 结果，为独立运行时证据。
- 未做：浏览器真机/模拟器守卫跳转实测、试用机部署验证——本轮约束不部署，守卫循环结论为静态推理，已在第 3 节标注。

## 结论

A-1 的 JWT 角色来源、后端独立授权、券包直请求拒绝、路由注册表完整性、过期只读写阻断均有运行时或静态证据支撑，未发现需阻断的权限放宽；仅信息接口异常时店员落订阅页一处体验观察项。等待最终验收，通过后再进入 A-2。
