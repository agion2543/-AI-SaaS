# 批次 1-1 实施后独立核查（2026-12-13）

核查对象：代码提交 `0843f7c0eb687662a74cadf40c60cf044d3d5fc4`（父提交 `d88cac3`），报告提交 `7be7c00`。只读核查，未改业务代码/测试，未合并 main，未部署，未连服务器。

## B 权限边界：通过

- legacy 与 v1 `PUT /merchant/info` 均位于 `middleware.Auth(cfg,"merchant",db)` + `MerchantStaffMiddleware()` 组内（router.go 两处），仅移出 `MerchantSubscriptionMiddleware` 子组；身份认证与商家上下文（`currentMerchantID(c)` 取自令牌，请求体无 merchant_id）未绕过。
- 店员白名单 `merchantStaffRoutes` 不含 `PUT /info`，店员两路由 403（含 pending 商家店员，路由测试覆盖）。
- 字段白名单后端真实生效：DTO `UpdateMerchantInfoRequest` 仅 name/contact_phone/contact_email，`ShouldBindJSON` 忽略额外字段，service 只写三字段；路由测试验证 status/subscription_status/review_reason 等额外字段不落库。
- service 状态守卫与原中间件等价：pending 放行；active 要求付费有效或基础免费（`PUT /info` 原在 basicFreeMerchantRoutes 内，基础免费原可达，未扩大）、paused 拒绝、到期拒绝；suspended 与未知状态拒绝。到期只读中间件原仅放行 GET，写操作原即拒绝，现行为一致。
- 前端：`canEditProfile` 已去掉 `authStore.merchant?.status==='pending'` 缓存兜底，审核状态/原因以 GET /info 服务端响应为准，缓存仅被服务端响应覆盖。残余小点（P3）：`canWrite` 仍读 authStore 缓存，页面加载完成前可能短暂显示可编辑，load 后被服务端数据覆盖，且后端守卫为最终防线，不构成越权。
- 本轮复跑：`go test ./internal/router/ ./internal/service/ -run 'MerchantInfo|UpdateInfo'` 通过。

## A 文案与数据准确性：通过，1 处 P3

- 抽查财务/订单/活动/顾客/订阅/导出 diff：均为字符串与导出列名替换，数值字段、公式、API 结构零变更（导出行对象键名随列名同步，字段集合不变）。
- 商家端 grep 营业额/实收/净收入/净结算/ROI/支付转化率（非测试、排除超管）仅剩 4 处否定式释义，逐条核对准确：财务「非完整经营净收入」、经营分析「非完整经营净收入、非计税凭证」、团购「点击统计不能代替订单或营业额」、移动财务「不等于渠道到账、营业额或净利润」。
- 新增 P3 一处：MerchantOrdersView 确认后净额 hint 改为「本页确认后净额 - 已记录退款」，与该值本身已是确认减退款的定义自相矛盾（原 hint「本页已确认实收 - 已记录退款」公式正确）。建议随下一小批顺手改为「本页已确认收款 - 已记录退款」，不阻断验收。

## C 门店上下文：通过

- PC：storeLabel 由 fetchMerchantStores 真实接口按 route storeId 精确匹配，请求序号防异步旧响应，失败/无匹配回退「门店 ID {id}」，不显示旧名或猜名；页头、新增/编辑/导入/批量分类弹窗、下架 Popconfirm（即删除接口入口）、批量上/下架确认均含 storeLabel，与实际 storeId 参数一致。门店数 >100 时第一页匹配不到回退 ID，属可接受兜底。
- 移动：单店补门店名，多店保留 tabs 切换，storeId 与接口未改；未引入店员跨店权限变化（P1-F 仍独立）。

## 前端测试失败归因：既有问题，证据确凿

- 当前提交与父提交 `d88cac3`（独立 worktree）同法运行 `node --test src/utils/mobileMerchantCoupons.test.js`：两者均为 9 项中 8 过 1 败，失败断言相同（期望 `/phone: phone\.value/`，现代码为 P0-B 店员打码的 `phone: isStaff ? '' : phone.value`）。本批未触碰该文件，确为本批之前已存在的问题，建议单独小修测试断言。

## 结论

无新增 P0/P1/P2；新增 P3 两项（订单 hint 公式表述、canWrite 加载前缓存短暂显示）均不阻断。建议正式验收批次 1-1（代码+自动化层；未部署、真机未验，部署与真机仍属批次 0/后续）。下一步：暂停等待决定，未授权不合并 main、不部署。
