# 1-2G-A P1 定向修复报告（2026-12-13）

基线：远端 dev/mainline `1a6a5d7`（1-2G-A 报告提交，实施提交 `0bb3fa6`），工作区干净，本地 tracking ahead 为 SSH 历史残留，远端经 GitHub API 核实一致。仅修复独立复核两项 P1，未改后端、接口、权限、导航、分页、金额公式，未部署、main 未合并、未启动 A-3/1-2G-B。

## P1-1 总览竞态与区间归属

根因：主 `load` 无序号，`rangeText` 取当前选择器，改日期未查看或刷新失败时旧数据被新区间冒充；重试先清警告。

修复：新增 `web/src/utils/latestRequest.js` 最新请求守卫（只有最新请求可应用成功/失败/收尾）；`DashboardView.vue` 主请求经守卫执行，成功数据绑定 `loadedRange` 快照，`rangeText` 只读已加载区间（无数据时才回退选择器），刷新失败警告标注旧数据所属区间，重试期间保留警告直至最新请求成功。漏斗/平台销售既有序号逻辑未动。

## P1-2 系统配置完整加载保护

根因：后端对非超管过滤支付键（payment_gateway、platform_alipay_qr_code、platform_wechat_qr_code、platform_subscription_note），前端部分键返回即置 loaded 解锁，默认值被报为待配置/0 个，保存假成功。

修复：新增 `web/src/utils/systemConfigCompleteness.js`，必需键按角色定义（普通：site_name/filing_info/notice；超管另加 4 个支付键），全部必需键以字符串返回才算完整（空字符串收款码为合法未配置，缺失/非字符串/非数组为不完整）。`useSystemConfig.js`：重新加载先锁定，完整才解锁并应用值；维护公告同理校验 6 字段；保存防重入，保存后回读不完整则锁定并明示未核对、不报成功；维护公告回读不完整锁定；收款码上传在 composable 内校验超管+完整加载。`SystemConfigView.vue`：支付区 5 项仅超管可见，非超管汇总显超管维护/无权查看并有说明，保存按钮带保存中状态。两表单（系统配置/维护公告）保持独立锁定，业务保存互不绑定。

已知边界：若数据库从未写入某必需键，页面将锁定并列出缺失键（按授权的完整性要求执行，不以默认值冒充已加载）；正式环境已保存过配置则键齐全。

## 文件清单（7）

- `web/src/utils/latestRequest.js`（新）
- `web/src/utils/systemConfigCompleteness.js`（新）
- `web/src/views/dashboard/DashboardView.vue`
- `web/src/views/system/system-config/useSystemConfig.js`
- `web/src/views/system/system-config/SystemConfigView.vue`
- `web/src/utils/adminP1RaceConfig.test.js`（新，11 项：deferred 竞态场景 A/B 乱序、晚失败、B 失败保留 A 区间、快速切换/重试交错；配置完整性角色/缺失/类型/空值；接线断言）
- `web/src/utils/adminLoadState1_2gC.test.js`（既有断言同步新行为）

## 测试

- 相关四份 Node 测试 30/30。
- 全量 Node 525 项、524 通过、1 失败，唯一失败为既有 `mobileMerchantCoupons.test.js` 的 `phone: phone.value` 断言，与基线一致、非本批回归。
- `npm run build` 成功（仅 chunk 体积警告）。
- `go test ./...` 全过。

## 回滚

单提交回滚本批代码提交即可（纯前端，无数据迁移）；报告提交可保留。
