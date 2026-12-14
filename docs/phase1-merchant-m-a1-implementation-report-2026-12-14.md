# M-A1 商家 PC 订单与订单详情状态可信度修复实施报告（2026-12-14）

基线：远端 `dev/mainline` HEAD `fb34c26c41b19ea766ae3632a1eb7bc4abe702de`（M-A 预检报告提交，含预检基线 `8f8d8ce`），GitHub API 回读一致，工作区干净。代码提交 `0d3783fdeb6bc1ddcba103cbb85a202989fac61b`。

## 修改文件（3，严格授权范围）

- `web/src/views/merchants/MerchantOrdersView.vue`
- `web/src/views/merchants/MerchantOrderDetailView.vue`
- `web/src/utils/merchantOrdersStateMA1.test.js`（新增 6 项）

未改后端、接口、数据库、权限、金额/退款/净额公式、全局 CSS 与导航。竞态复用既有 `createLatestRequestGuard`（替代原序号，语义等价）。

## 订单列表

- 首次加载失败：错误横幅+重试，汇总/状态计数显示“—”，表格空态显示“订单加载失败，无法确认当前是否有订单”，不冒充“暂无扫码点单订单”或零汇总；格式异常（list 非数组/total 非数字）与 403 分别标注，不转空数组。
- 真实零订单：成功空数组正常显示空态与真实零值，无错误提示。
- 刷新/20 秒轮询失败：保留上次成功数据，横幅明示“同步失败，以下为上次成功数据（真实最后成功时间），不是最新订单”，自动刷新条同步标注失败；后续成功自动清除。不频繁弹窗。
- 筛选/分页变化后旧数据不冒充新筛选结果：以查询键绑定上次成功数据，未成功加载当前查询时列表与汇总不展示旧值。
- 门店列表独立失败：单独警告+重试加载门店，不冒充“全部门店”正常态，不清空订单。
- 重试真实触发请求并恢复（浏览器实点验证）。

## 订单详情

- 加载/成功/失败三态明确；首次失败只显示错误空态+重试+返回，不渲染假订单/零金额。
- 404“订单不存在或已被删除”、403“权限不足”、其他失败分别标注；格式异常走失败态。
- 未成功加载当前订单时打印、复制、联系顾客、退款入口禁用，`printOrder`/`acceptAndPrint`/`openRefund`/`openNote` 函数层同步守卫。
- 路由订单 ID 变化以 guard 防竞态并重新加载，旧请求晚到丢弃，旧订单不冒充当前订单（以 loadedOrderId 与路由 id 绑定渲染）。
- 操作成功后刷新失败：横幅+提示明示“操作已成功，但订单详情刷新失败，当前展示可能不是最新数据”，不把操作成功等同刷新成功；接单/确认收款/完成/关闭/备注/两类退款均接入。

## 浏览器实证（本地桩数据，非真实经营数据）

`docs/phase1-merchant-m-a1-screenshots-2026-12-14/` 七张 1440px，CDP 拦截接口：orders-first-fail（失败横幅、汇总“—”）、orders-real-zero（真实零空态）、orders-retry-success（实点重试：失败→正常空态，DOM 断言 empty=true/fail=false）、orders-sync-fail-keeps-old（同步失败横幅+上次成功时间+旧订单保留，DOM 断言 banner/old=true/true）、detail-403/404/500（分别标注，打印按钮 disabled 实测 true）。轮询失败与立即同步共用同一 loadOrders 失败路径，截图以立即同步触发；20 秒定时器本身未做整周期等待验证。

## 测试

- 新增 M-A1 测试 6/6（含竞态守卫行为验证：旧成功/旧失败晚到均丢弃）。
- 全量 Node 537 项 536 通过，唯一失败既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致（基线 531 + 新增 6）。
- `npm run build` 成功。
- `go test ./...` 全过（本批无后端变化）。

## 遗留与回滚

商家登录后真实页面仍待部署前真机验证；M-A2 未启动。回滚：`git revert 0d3783f` 即可，无数据迁移。未合并 main、未部署、未启动 M-A2/M-B/M-C/B2-2/A-3/平台 C 批次。

下一步动作：暂停等待 ChatGPT 独立验收，未授权不启动 M-A2、不合并 main、不部署。
