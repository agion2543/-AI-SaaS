# 商擎订阅到期只读白名单修复小结（2026-12-03）

## 背景与范围

用户批准审计文档 `ai-saas-expired-readonly-audit-2026-12-03.md` 的推荐 A：到期商家补开顾客名单、优惠券、营业额三类已有经营数据的只读查看；每日经营摘要与沉睡顾客未获批准，继续关闭、单独决策。本次未开放任何写操作、AI 生成、新单能力或顾客数据导出，也未放松“商家不能导出顾客/会员数据”的既有政策。

## 代码改动

- `internal/middleware/auth.go`：`expiredMerchantReadOnlyRoutes` 新增 GET `/customers`、`/coupons`、`/turnover`。中间件仍只放行 GET，并同时剥离 `/api/v1/merchant` 与 legacy `/api/merchant` 前缀后查白名单，两套受保护商家路由共用同一 `MerchantSubscriptionMiddleware`。
- 前端最小一致性修复：PC 与移动端优惠券路由补 `allowExpiredReadOnly: true`；移动商家首页优惠券入口不再因 `canWrite=false` 被隐藏。顾客名单 PC/移动路由原本已允许到期只读；营业额无独立前端页，财务对账页原本已允许到期只读，其调用的订单、退款、门店、结算接口原本已在白名单。
- 测试扩充：`internal/middleware/merchant_subscription_test.go` 覆盖三条新增 GET、legacy `GET /api/merchant/coupons`、既有白名单不回归，并确认 `/customers/export`、`/ops-dashboard/daily`、`/ops-dashboard/dormant-customers`、AI 相关 GET、优惠券核销/作废写操作、AI 营销文案生成仍拒绝。`internal/router/merchant_subscription_entitlements_test.go` 在真实路由表上验证 v1 三条 GET 与 legacy 优惠券 GET 可读，门店增改删、优惠券核销/作废、daily、dormant 仍 403。

## Legacy 路由说明

legacy `/api/merchant` 是冻结子集：有 `GET /api/merchant/coupons`，本次到期可读；没有 legacy `/customers`、`/turnover` 路由。本次未扩 legacy 路由面，前端实际使用 `/api/v1`。三条接口的控制器均从登录上下文取 merchant ID：顾客名单只返回打码手机号且无导出分支，优惠券与营业额按本商家过滤，租户隔离未被白名单绕过。

## 测试

- 目标测试：`TestExpiredMerchantReadOnlyRoutesAndPausedFullLock`、`TestMerchantExpiredReadOnlyPauseLockAndRenewalRoutes` 通过。
- 完整 Go 测试：18 个包，顶层 426 pass / 33 skip / 0 fail；含子测试 899 pass / 33 skip / 0 fail。
- JS 测试：`node --test src/utils/*.test.js`，194 pass / 0 fail / 0 skipped。
- Vite 生产构建：通过。

## 真实运行验收

一次性 MySQL 8.0.46（socket-only）+ 版本化迁移 + demo seed + 真实后端 + Vite + Chromium。构造商家 `status=active`、`subscription_status=active`、到期时间为验收前 1 天，演示数据含 15 条顾客档案、4 张优惠券。结果 13/13 通过：

- 到期商家登录成功；
- v1 `GET /customers`、`/coupons`、`/turnover` 均 200，legacy `GET /api/merchant/coupons` 200；
- `/ops-dashboard/daily`、`/ops-dashboard/dormant-customers` 仍 403；
- 写操作抽查 `PUT /coupons/:id/void` 仍 403；
- PC 顾客列表、券包/核销管理、财务对账页均可打开且对应接口 200；移动端优惠券页可打开且接口 200；浏览器无 page error。

验收脚本与结果保留在 `本地工作区文件（未进仓库）`（`run.sh`、`acceptance.mjs`、`acceptance.log`、`acceptance-results.json`）。无需截图，未生成截图。

## 仍未开放与风险

- 每日经营摘要、沉睡顾客仍关闭，等待单独决策；前端横幅“现有经营数据可只读查看”的承诺与这两项之间仍有口径差。
- 优惠券页核销/作废等写按钮在到期状态下仍可能可见，但后端写操作返回 403；本次未做写入口显隐的 UI 清理。
- 营业额只有 API 与财务对账页验收，没有独立营业额页面可验。
- legacy 无顾客名单/营业额路由；若未来仍有 legacy 客户端依赖，需要单独决定是否补路由，而不是默认扩冻结子集。
