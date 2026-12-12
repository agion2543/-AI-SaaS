# 批次 1-1 商家端信任与使用体验小修：实施前预检（2026-12-13）

基线：`dev/mainline` HEAD `eac4ef5f31cb2b1568af241256c179794027f020`（审查基线 a02db44 之后仅路线报告一提交）；main 未同步、不假设同步。本轮只读，未改代码/数据库/API，未部署、未合并 main。

## A 金额口径与名称清理

证据分级已落地处（保留）：经营分析/月报/移动财务已用「系统确认交易金额 L1／系统记录净额（L1−R1）／非渠道到账、非完整经营净收入」并注明渠道验证 L3 未接入（MerchantOpsDashboardView、MerchantMonthlyReviewView、mobile MerchantFinance/MerchantHome）；团购点击已明示「仅跳转点击，不等于订单/核销/收入」（PC/移动 GroupBuy）；AI 用量为周用量估算、促销计算器明示估算非对账。以上为白名单释义，不改。

裸称残留（本批只改文案、不改计算）：

| 位置 | 现称 | 实际来源 | 建议替换 |
|---|---|---|---|
| MerchantFinanceView 描述/只读提示/洞察/导出列 | 营业额、实收、净收入、经营净收入（netIncome=financeSummary.net_amount） | 系统确认交易−系统记录退款，含商家确认与来源未核实，非渠道到账 | 系统记录净额；历史系统记录；导出列同改 |
| MerchantOrdersView/OrderDetail（PC+移动） | 实收、净实收、已确认实收 | 商家人工确认收款−已记录退款（pageNetReceived 前端本页汇总） | 已确认收款（本页）；净额（本页，已确认−已记录退款） |
| MerchantPromotionsView | 活动实收、ROI 判断、支付转化率 | revenue_amount 为活动关联已付订单金额；转化=有效支付/活动带单；ROI 实为转化/折扣规则判断、无成本投入分母 | 活动关联已确认金额；效果判断（非 ROI）；带单支付比例 |
| MerchantCustomersView | 券单实收 | 券关联订单金额（已注非全部营收） | 券关联订单已确认金额 |
| MerchantSubscriptionView 功能文案 | 实收、净收入 | 宣传性列举 | 已确认收款、系统记录净额 |
| MerchantFinanceView 结算区/MerchantDetailView（超管，见排除） | 净结算 | 订单实付−已记录退款的对账参考，收款码模式平台不打款 | 对账净额（参考，非平台结算打款）；超管页本批不动、另批 |

退款金额为记录字段名、语义准确，保留；手工登记须带「商家登记」前缀处已在分级文案中覆盖，裸「退款」汇总建议统一「系统记录退款」。交易金额裸称仅月报走势小字，改「系统确认交易金额」。

## B pending 资料一致性（N-01）

证据：前端 MerchantProfileView `canEditProfile = canWrite || status==='pending'`，pending（含被拒待重提）表单可编辑并显示保存；但 `PUT /merchant/info`（legacy+v1，router.go）位于 MerchantSubscriptionMiddleware 保护组内，该中间件对 status!=active 直接 403「商家账号当前不可用」；重提接口 `PUT /onboarding/resubmit` 在保护组外可达。结果：pending 商家改资料必失败、却可点重新提交，刷新后状态不变、资料未存——前后端不一致确认。唯一可信来源：后端 merchants.status/review_reason/reviewed_at（GET /info 返回），前端 localStorage 缓存仅展示。
最小方案二选一（推荐前者）：①后端将 PUT /info 移出订阅保护组并在 service 层限定 pending 仅可改名称/电话/邮箱、active 维持原规则、suspended 拒绝，配路由级测试；②前端 pending 改只读并明示联系平台。①保留被拒修正重提的既有产品意图，改动一处路由分组+守卫判断，不重构审核系统。注意店员白名单不得因此放行 PUT /info（现有 staff 403 测试须保持）。

## C 商品页门店上下文（C-3）

证据：PC MerchantStoreProductsView 以路由参数 storeId 为准（fetch/create payload 带 store_id），但页头只写「当前门店商品」、不显示门店名，切换须返回门店列表；多店时靠 URL 区分，误改风险在人不在数据——后端 ListStoreProductsFiltered/Create/Update 均以 merchant_id+store_id 校验归属（merchant_service.go），跨商家不可达，店员跨店仍属 P1-F 不在本批。移动 MerchantProducts 多店有门店名 tabs、单店无标识，query storeId 可定位。
最小方案：PC 页头与新增/编辑/导入弹窗标题显示门店名（复用已有门店接口取 name，取不到显示门店 ID 不猜名）；删除/批量上下架确认文案带门店名；移动单店时顶部补门店名一行。不改接口、不做店员门店范围。

## D PC/移动金额口径对照表

| 指标 | PC | 移动 | 来源 | 统一名称 | 误导 |
|---|---|---|---|---|---|
| 交易额 | 系统确认交易金额 L1 | 同（财务页） | L2商家确认+L3渠道验证(未接入)+L0未核实 | 系统确认交易金额 | 低 |
| 净额 | 系统记录净额/净收入混用 | 系统记录净额 | L1−R1 | 系统记录净额 | PC 中 |
| 收款 | 实收/净实收 | 实收/已确认实收 | 人工确认−已记录退款 | 已确认收款/确认后净额 | 中 |
| 退款 | 退款金额 | 订单中已记录的退款金额 | R1 三来源 | 系统记录退款 | 低 |
| 活动 | 活动实收/ROI/支付转化率 | 无对应页 | 关联已付订单/带单 | 活动关联已确认金额/效果判断/带单支付比例 | 高（ROI） |
| 客单价 | 系统确认交易÷订单数 | — | 同左 | 客单价（系统确认口径） | 低 |
| 点击 | 跳转点击 | 累计跳转点击 | 入口打开次数不去重 | 跳转点击 | 低（已明示） |
| AI 用量 | 周用量估算 | 同 | 估算非账单 | 本周用量（估算） | 低 |

## 测试与验收

grep 裸称（营业额/净收入/实收/ROI）商家端清零，白名单释义句除外并逐条列明；pending 改资料成功+重提、suspended 拒绝、店员 PUT /info 仍 403、active 不回归（Go 路由测试 legacy+v1）；多店 PC/移动门店名可见、弹窗与确认文案带名、单店不误报；前端构建与既有 node 测试通过。真机与部署不在本批，验收为代码+自动化层。

## 排除

超管端文案（Dashboard/MerchantDetail 净结算等）、金额计算与统计口径、API 结构、P1-F 店员门店范围、B–F 其他模块、平台端整改。实施须另行授权。
