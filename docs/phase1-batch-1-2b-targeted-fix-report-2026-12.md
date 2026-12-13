# 1-2B 定向修复报告：结算口径与导航测试补强（2026-12-13）

基线：`b76f3c051de8a26f5819630c4355f13852eb0515`（报告提交 `6d75adc`）。本批只做定向文案修正与导航测试补强，不改结算计算、订单筛选、API、数据库、导出结构、permissions/superOnly、路由 URL 与后端权限；未合并 main、未部署、未连接服务器。

## 修复前只读预检

- 后端真实筛选（`internal/service/admin_service.go` `unsettledMerchantOrdersTx`）：`order_type='store_order'`、`settlement_id IS NULL`、状态 `accepted/completed`、`paid_at IS NOT NULL`、`total_amount > 0`。原表述“只归集商家已确认收款”与筛选条件不一致（系统记录已支付 ≠ 商家已确认收款 ≠ 渠道到账），须改。
- 人工结算主页面汇总卡片仍为裸称“待结算净额”，与同页表格/弹窗的“系统记录待结算净额”不一致。
- Dashboard 最近结算表列名“净结算”为裸称，且该表含已付款与待付款记录，不能称“待结算净额”。
- 六域菜单此前只有标题级断言，无完整 ID 集合校验，遗漏/重复/错域不会被测试发现。带 children 的父项（subscriptions/orders/system）渲染为子菜单标题、不可导航，叶子为其子项；orders 父子同 ID，叶子口径下恰好出现一次。

## 修改（3 文件）

1. `web/src/views/merchants/MerchantDetailView.vue`：汇总卡片“待结算净额”→“系统记录待结算净额”；口径说明改为“只归集系统记录已支付且符合结算条件的门店订单；系统记录待结算净额 = 订单金额合计 - 系统记录退款金额，非渠道实际到账金额，也不等于商家完整经营净收入”。
2. `web/src/views/dashboard/DashboardView.vue`：最近结算列“净结算”→“系统记录结算净额”（含已付款/待付款，不写待结算）。
3. `web/src/utils/adminNavigation.test.js`：新增六域叶子 ID 完整预期集合（33 个）断言——每 ID 恰好出现一次、六域归属与注册表 section 一致、无遗漏无重复，非菜单注册项（adminRoot/merchantDetail/subscriptions/platformCosts/system/limitedAccess）不入菜单；原角色菜单与直输 URL 拒绝测试保留。

## 产品方向决策记录（本批不实施）

- 当前阶段继续保留商家收款码、平台人工核算与人工结算确认，不改支付业务逻辑，不提前建设自动收付款。统一术语：系统记录订单金额 / 系统记录退款金额 / 系统记录待结算净额 / 实际渠道到账金额，系统计算金额不得描述为商家已确认收款、渠道已到账或完整经营净收入。人工结算是过渡方案；未来支付资质、经营主体、渠道能力与业务规模成熟后，再单独规划自动核验、自动结算、退款对账、异常处理与资金审计的完整闭环。
- 1-2C 角色模板暂缓：目前没有第二位平台运营人员，只保留已有固定权限模板，不扩展自定义角色与复杂 RBAC；平台运营规模扩大、出现实际多人协作需求后再启动。

## 测试

- `adminNavigation.test.js` + `adminSystemHealth.test.js`：12/12 通过（含新增六域完整性断言与原权限矩阵）。
- 前端全量 Node（`src/**/*.test.js`）：486 项，485 通过，唯一失败 `mobileMerchantCoupons.test.js` 1 项。
- 历史失败对照：基线 `b76f3c0` 临时 worktree 与当前工作区同跑该文件，均为 9 项 8 过 1 败，失败断言相同（`phone: phone.value` 期望与店员打码后 `phone: isStaff ? '' : phone.value` 不符），确属本批之前既有问题，本批未触碰优惠券业务。
- `go test ./...`：全包通过。
- `npm run build`：成功（仅既有 chunk 体积警告）。

## 回退

回退本批代码提交即可恢复原文案与测试；无数据、配置与权限变更，回退无副作用。

完成后暂停等待独立审查，不自动进入 1-2C 或 1-2D。
