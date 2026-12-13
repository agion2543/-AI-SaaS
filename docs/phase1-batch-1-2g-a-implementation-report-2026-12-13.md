# 1-2G-A 状态可信度与导航基础实施报告（2026-12-13）

基线 `506cdeab7331e1e391229d0a9a3bb975ab87ad6f`（远端回读一致，工作区干净）。代码提交 `0bb3fa641eb52e1157769c603a933e23eef9cc71`。纯前端，未改后端/数据库/API/权限/注册表/金额公式，未合并 main、未部署、未启动 A-3。

## 文件清单（预检称 10 文件，实际列举 12 个实施文件，另 3 份测试，共 15）

实施：`layout/AdminLayout.vue`、`router/index.js`、`views/orders/subscription-revenue/SubscriptionPendingView.vue`、`views/dashboard/DashboardView.vue`、`views/system/FollowUpTodosView.vue`、`views/packages/PackagesView.vue`、`views/cards/CardsView.vue`、`views/platform/PlatformReportView.vue`、`views/system/system-config/useSystemConfig.js`、`views/system/system-config/SystemConfigView.vue`、`views/system/AnnouncementsView.vue`、`views/system/MaintenancePlansView.vue`。测试：`utils/adminNavigation.test.js`（扩）、`utils/adminStateCredibility.test.js`（新）、`utils/adminLoadState1_2gC.test.js`（新）。

## 逐项修改（前后）

- 三态：待办/套餐/卡密/日报原失败冒充空态或空白，现错误条+重试、失败不渲染 0/空汇总，空态仅成功无数据时出现，刷新失败保留旧数据并标注「上次成功加载」。
- 总览子块：漏斗与平台销售独立 loading/error/loaded 与块内重试，部分失败不清空成功数据；销售周期标签跟随已加载周期，切换失败不以新周期名义展示旧数据。
- 卡密：`Promise.allSettled` 两区块独立反馈，套餐未加载时下拉与生成禁用并明示。
- 配置防覆盖：配置与维护公告各有独立 loaded/loading/error 状态，完整加载成功前保存按钮、表单、上传按钮禁用且 composable 内 save 直接拦截；任一必要请求失败只锁对应表单、不以默认空值可保存；重新加载成功自动解锁；保存后回读失败重新锁定。汇总未加载显示「—」。
- 导航：按可见叶子最长前缀反推 active/openeds，当前域自动展开、商家详情高亮商家运营、父子同名不双高亮（父级浅色标记）、侧栏去 description（注册表数据保留）；33 叶子+详情副标题承接已核查锁定（3 页自有页头副标题承接，未额外改页）。收起/展开/跳转补开当前域，不关用户手动展开域。
- 深链：`subscriptions` 重定向改函数保 query，目标页读 keyword/status（白名单校验）初始化筛选；截图实证 URL 保留参数。
- 分页：公告/维护上一页/下一页（满 20 才可下一页），标注「第 N 页·本页 X 条（总数未知）」，汇总改本页口径，不伪造总数；失败不清空上一成功页。维护状态请求失败显式错误条。

## 测试与截图

全量 Node 514 项 513 过、1 败，为既有 mobileMerchantCoupons 基线失败（`phone: phone.value` 断言），与本批无关；新增三态/导航/分页测试全过。`npm run build` 成功（仅既有 chunk 警告）。`go test ./...` 全过。桩数据截图 `docs/phase1-1-2g-a-screenshots-2026-12-13/` 6 张（1440/1024，标注非真实经营数据）：总览、待办失败、系统配置失败禁用保存、公告第 2 页、商家详情导航、订阅深链。

## 遗留与回滚

公告/维护无 total（总数恰为 20 整数倍时下一页为空页，可返回）；安全检查/AI 状态错误态不在本批文件范围；配置「完整成功」按独立表单口径（配置与维护公告互不连锁锁定）。回滚：`git revert 0bb3fa6` 单提交。

完成后暂停，等待 ChatGPT 独立审查与验收，不自动进入 1-2G-B。
