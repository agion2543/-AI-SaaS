# 第一阶段批次 1-1 商家端信任与使用体验小修：实施报告（2026-12-13）

基线：`dev/mainline` 预检提交 `d88cac37150496f3d9b08291b0be6daba5dbf703`（授权基线 eac4ef5 之后仅预检报告一提交）。代码提交：`0843f7c0eb687662a74cadf40c60cf044d3d5fc4`。未合并 main、未部署、未连服务器、未改超管端。

## A 金额口径与名称清理（只改文案）

- 财务（MerchantFinanceView）：营业额/实收/净收入/经营净收入→历史系统记录/已确认收款/系统记录净额；净结算→对账净额（参考，非平台结算打款）；退款汇总列与导出项→系统记录退款。
- 订单 PC/移动：实收/已确认实收→已确认收款；净实收/本页已确认实收（pageNetReceived 为确认减退款）→确认后净额/本页确认后净额。
- 活动（MerchantPromotionsView）：活动实收→活动关联已确认金额；ROI 判断→效果判断；支付转化率→带单支付比例。
- 顾客：券单实收→券关联订单已确认金额；订阅文案、分层发券文案、到期只读文案、月报走势小字同步；导出列（merchantExportRows）净收入→系统记录净额、净结算→对账净额参考、活动实收/转化率/ROI判断/实收金额/成功退款金额→活动关联已确认金额/带单支付比例/效果判断/已确认收款金额/系统记录退款。
- grep 商家端（views/merchants+mobile+utils，非测试，排除超管 MerchantDetailView）营业额/实收/净收入/净结算/ROI/支付转化率仅剩 4 处准确否定式白名单释义：财务 hint「非完整经营净收入」、经营分析「非完整经营净收入、非计税凭证」、团购「点击统计不能代替订单或营业额」、移动财务「不等于渠道到账、营业额或净利润」。L1/R1/L3 分级与估算提示未动。
- 未改任何金额计算、统计口径、API 结构、数据库：A 项 diff 全部为字符串/导出列名替换，数值字段与公式零变更（导出白名单字段集合不变，仅列名）。

## B pending 资料修改与重新提交（方案①）

- 路由：legacy 与 v1 `PUT /merchant/info` 移出 MerchantSubscriptionMiddleware 保护组（router.go 两处），与 resubmit 同层；店员白名单未放行该路由。
- service 层守卫（MerchantService.UpdateInfo）：pending 允许；active 保持原权益（付费有效或基础免费，paused/到期拒绝，与原中间件行为一致，不因移出扩大权限）；suspended 拒绝；未知状态拒绝。可写字段仍为 DTO 白名单 name/contact_phone/contact_email，额外字段（status/subscription_status/review_reason 等）不写入。
- 前端 MerchantProfileView：canEditProfile 只认服务端 GET /info 状态，去掉 localStorage/authStore 缓存兜底；审核状态与原因仍以服务端为准，缓存仅由服务端响应覆盖。
- 测试：新增 internal/router/merchant_info_update_test.go（pending legacy 改名+额外字段不写入、v1 修改+resubmit 清拒绝、suspended 两路由拒绝且不落库、到期 active 拒绝、基础免费 active 两路由成功、店员两路由 403 含 pending 商家店员）与 internal/service/merchant_info_update_test.go（pending/付费/基础免费通过，到期/暂停/禁用/未知状态拒绝且不落库）。

## C 商品页面门店上下文

- PC MerchantStoreProductsView：页头、新增/编辑/导入/批量分类弹窗标题、下架 Popconfirm、批量上/下架确认（新增确认）均显示 storeLabel；门店名经 fetchMerchantStores 真实接口按 route storeId 精确匹配，请求序号防异步旧响应，取不到/失败显示「门店 ID {id}」，不猜名、不显示旧名。
- 移动 MerchantProducts：单店顶部显示门店名，多店保留原 tabs 与切换；storeId 参数与接口未改。未扩展店员门店权限（P1-F 独立）。

## 测试结果

- Go：`go test ./...` 全包通过（11 包 ok）；新增路由/服务测试通过；go vet router/service 无输出。
- 前端 node：相关 30 项全过（含新增 merchantBatch11.test.js 3 项）；全量 464 项中 462 过，1 项本批相关断言已同步更新（merchantListDensity 下架文案），剩余 1 项失败为既有问题 mobileMerchantCoupons.test.js 期望 `phone: phone.value` 与现代码 `phone: isStaff ? '' : phone.value` 不符，本批未触碰该文件，未顺带修改。
- 前端构建：`npm run build` 成功（仅既有 chunk 体积警告）。
- 真机/真实账号/部署验证未执行（本批不部署），验收为代码+自动化层。

## 未解决与后续

- 超管端净结算/实收文案（MerchantDetailView、Dashboard、OrdersView）按排除范围未动，留平台收口批。
- mobileMerchantCoupons 既有测试失败建议单独小修。
- 回退：revert 代码提交 0843f7c 即可，无迁移、无数据变更。
