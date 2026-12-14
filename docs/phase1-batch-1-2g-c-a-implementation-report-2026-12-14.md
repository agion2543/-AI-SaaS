# 1-2G-C-A 平台端状态可信度两项定向修复实施报告（2026-12-14）

基线：远端 `dev/mainline` HEAD `43cc2f0eafc7e49a95dab5f0eb0b89a08f4f42db`，工作区干净（本地 ahead 为 SSH 历史残留，远端已回读核实）。代码提交 `ca08ee8bd1041ac123c206386cd49105513818b3`。

## 修改文件（5）

- `web/src/views/merchants/MerchantsView.vue`
- `web/src/views/orders/useOrders.js`
- `web/src/views/orders/OrdersView.vue`
- `web/src/views/orders/OrdersAnomaliesView.vue`（与订单页共用 useOrders，同步错误态）
- `web/src/utils/adminStateCredibilityCA.test.js`（新增 5 项）

未改后端、接口、数据库、权限、菜单、路由、金额公式与全局 CSS。

## 修复一：商家列表空结果

删除 `total=0` 即报错逻辑。列表与汇总统计 `Promise.allSettled` 独立判定：成功空数组显示正常空态“暂无商家数据（当前筛选无匹配）”；响应格式异常（list 非数组/total 非数字）、403 权限不足、请求失败分别显示独立错误横幅与重试按钮，不转空数组冒充空态。汇总统计失败单独警告、数字显示“—”不以 0 代替，列表不受影响。刷新失败保留上次成功数据并明确标注。连续筛选切换以既有 `createLatestRequestGuard` 防竞态，旧请求晚到丢弃。

## 修复二：订单页加载失败伪装零值

`useOrders` 三模块（订单/支付/退款）`Promise.allSettled` 独立判定，`loadErrors`/`loadedModules` 分模块记录；格式异常与 403 分别标注。首次加载失败：订单页与异常页只显示错误横幅与重试，不渲染汇总零值；退款模块未成功加载时退款卡与净额卡显示“—”。真实零值（成功返回空数组）正常显示 ¥0.00。刷新失败保留上次成功数据并标注，不清零、不以旧数据冒充本次。竞态同用 latest-request guard。金额/退款/净额公式未改。

## 浏览器实证（本地桩数据，非真实经营数据）

`docs/phase1-1-2g-c-a-screenshots-2026-12-14/` 五张 1440px：merchants-empty（正常空态）、merchants-fail（错误态+重试）、orders-zero（真实零值）、orders-fail（失败不显零）、orders-retry-success（CDP 实点重试：失败态→成功零值，DOM 断言 fail=false/zero=true）。

## 测试

- 新增 C-A 测试 5/5（含竞态守卫行为验证）。
- 全量 Node 531 项 530 通过，唯一失败既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致（基线 526 项 + 新增 5）。
- `npm run build` 成功。
- `go test ./...` 全过。

## 遗留与回滚

商家登录后真实页面仍待部署前真机验证（沿 B1 条件）；P2-3 详情分区 URL 未在本批处理。回滚：`git revert ca08ee8` 即可，无数据迁移。未合并 main、未部署、未启动 C-B/B2-2/A-3。
