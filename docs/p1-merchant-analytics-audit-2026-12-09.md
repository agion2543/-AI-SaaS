# P1 商家经营分析现状审查（2026-12-09）

基线：dev/mainline `077a961`（P0 已部署，main 未合并）。本轮只审查，不改代码。指标以 `docs/metrics-dictionary.md`（含 P0 证据分级）为唯一口径：L1=L2+L3+L0、R1=R1-M+R2+R1-U、系统记录净额 L1−R1 不截断、渠道净额暂不展示、手工不并入、未接入不显示 0。

## 现有功能盘点

商家 PC：经营总览 `MerchantDashboardView`（今日摘要、基础诊断、钩子）、经营分析 `MerchantOpsDashboardView`（日报/同环比/商品体检/沉睡/异常/建议等 tab）、月度复盘 `MerchantMonthlyReviewView`（线图日历菜品时段活动）、AI 经营分析 `MerchantAIView`（诊断入口+营销生成）、财务 `MerchantFinanceView`（汇总/订单/月汇总/对账）。三入口分散重复。
商家移动：首页摘要、财务月汇总 `MerchantFinance`、AI 页 `MerchantAI`；无完整经营分析整合页。
顾客 H5：点单/订单状态，无经营分析（正确，不新增）。
超管：门店运营总览、平台经营报、平台矩阵、AI 用量/成本中心、转化漏斗；属 P3，不在 P1 改。

## 接口与数据

接口复用：`/merchant/ops-dashboard/*`（daily、monthly-review、period-comparisons、product-health、dormant、anomaly、suggestions）、`/merchant/finance/*`（summary/orders/monthly/reconciliation，P0 已加 store_id 归属校验）、`/merchant/turnover`、`/merchant/basic-diagnostics`、`/merchant/ai/*`。
服务：`ops_dashboard_service.go`、`ops_monthly_detail.go`、`merchant_finance_aggregation.go`、`dashboard_service.go`、`merchant_analytics.go`。表：orders/order_items/payments/refunds（以实际模型为准）、customer_profiles、promotions/coupons、ai_suggestion_executions、merchant_ai_usage_logs。聚合须订单/支付/退款分别聚合防 JOIN 重复 SUM（P0 约束延续）。

## 重复/缺失/来源问题

重复：经营分析、月度复盘、AI 三入口指标重叠；财务月汇总与月报口径例外（创建时间 vs paid_at）已在字典标注，整合时须统一或明示。
缺失：统一时间切换（今日/本周/本月/自定义）贯穿四区；日明细联动下钻；多门店对比；移动端经营分析整合；数据不足空状态统一。
来源：手工确认≠渠道到账、团购手工≠系统交易、点击≠成交，页面须按证据等级标注；店员无授权门店字段、财务路由不在店员白名单（P0-B 记录），P1 不放宽。

## P1 最小可用范围与小阶段

P1-A 菜单归位：经营分析一级（概况/走势/结构/AI 诊断 tab 或分区），AI 营销助手独立一级只整理现有生成，月度复盘并入经营分析本月视图，旧路由重定向。验收：菜单无重复入口、旧链接可达、基础版隐藏增长入口、店员权限不变。
P1-B 数据整合：统一周期参数与指标字段（L1/L2/L0/R1 分级、净额、客单、退款、商品排行、时段），日历/折线/柱状联动日明细，多门店筛选走后端归属校验。验收：与字典一致、时间筛选正确、越权测试、空数据明示、明细可追溯。
P1-C 移动与验收：移动端经营分析摘要整合、PC/手机密度与空状态、真机扫码业务流。验收：双端可用、构建测试通过、部署后 1–2 家真实商家试用（不等待 P5）。

每阶段独立提交推送 dev/mainline、部署试用机排除 .env、main 不合并；区分已完成/已推送/已部署/已验证。P2 再做 AI 证据行动闭环，历史建议先盘点。
