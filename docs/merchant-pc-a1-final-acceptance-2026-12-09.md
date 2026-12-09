# A-1（bd66784）最终验收报告：路由守卫运行时验证

日期：2026-12-09。范围：只加自动化集成测试与本报告，不改业务逻辑、不部署、不合并 main、不进 A-2。
基线：dev/mainline HEAD = 1ade92a（补充验收报告），工作区干净。
前置结论：后端权限、JWT、跨租户、基础版限制、订阅状态、路由注册表已于 1ade92a 补充报告验收通过；本报告补最后一项——路由守卫运行时验证。

## 方法（运行时，非静态推算）

新增 `web/src/router/merchantGuardRuntime.test.js`：通过 Vite SSR 加载真实 `src/router/index.js`、真实 Pinia 商家 auth store 与真实 axios 实例（`src/api/http.js`，含其请求/响应拦截器）；仅以 axios adapter 替身商家信息接口的网络响应，并以最小假浏览器全局（window/localStorage/sessionStorage/history/location）承载 `createWebHistory`。守卫、重定向、拦截器、懒加载路由组件均真实执行；每次导航断言守卫执行次数 ≤4 以排除重定向循环，信息接口异常时另断言接口调用 ≤2 次。

执行结果（2026-12-09 实测）：

```
node --test src/router/merchantGuardRuntime.test.js   → 7/7 pass（1 主测试 + 6 子测试）
node --test "src/**/*.test.js"                        → 442/442 pass（补充报告时 435，新增 7）
npm run build                                         → 成功（仅既有 chunk 体积警告）
```

## 覆盖与结果

1. **店员直访管理员路由**：基础版店员直访 dashboard/finance/profile/payment-settings/ai/customers/stores/subscription/coupons 全部落 `/merchant/orders`，无一放行；localStorage 预置伪造 `merchant_profile.role=merchant_admin` 不改变判定（角色只取 token claims）。店员合法路由 orders/:id、table-board 正常；增长版店员 coupons 放行、dashboard 仍被拒。
2. **旧深链与重定向**：管理员增长版 `/merchant/monthly-review?foo=1` → `/merchant/ops-dashboard?foo=1&tab=monthly`（查询参数保留）；`/merchant/share` → `/merchant/share/overview`；`/merchant` 按角色落 dashboard（管理员）/orders（店员）；未知路径停留在原路径并命中 `merchantNotFound` 404 组件；店员访问 monthly-review 深链落 orders，无循环。
3. **商家信息接口异常**：超时（ECONNABORTED）、403、500 三种失败下管理员访问 dashboard 均落 `/merchant/subscription?error=merchant_info_unavailable&redirect=...`，守卫与接口调用次数有界、无循环；接口恢复后 dashboard 立即正常，无残留拦截。401 时响应拦截器清除 localStorage 中 `merchant_token`；模拟刷新（store 状态仅从 localStorage 重建）后访问 dashboard 落登录页并保留 redirect 参数。
4. **刷新/退出/切换角色**：刷新后凭 localStorage token 恢复会话正常；`logout()` 后直访 `/merchant/orders/42` 落登录页且 redirect 保留深链；管理员退出后切店员账号，profile 被拒落 orders（无旧权限残留）；再切回管理员，profile 正常。
5. **订阅状态落点**：paused 管理员 dashboard → subscription、announcements 可达；paused 店员 orders → notifications；pending 管理员 orders → profile；pending 店员 orders → notifications。均无重定向循环。

## 观察项（记录，不在本批修改）

- 商家信息接口异常时店员同样落订阅页渲染（订阅相关 API 后端对店员仍 403，无数据泄露，属体验问题）。已由本测试固定现状断言，后续批次如调整落点需同步更新断言。

## 结论

A-1 路由守卫运行时验证通过：无错误放行、无重定向循环、无旧权限残留。等待最终确认后进入 A-2。
