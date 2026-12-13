# 1-2F-A 金额展示与口径说明实施报告（2026-12-13）

基线 HEAD `efbf47fe45e2bf1d4a04de2f9a8c73c6bd0d3463`（远端回读一致，工作区干净）。代码提交 `e9629a30138aab059d10e056ea940a9b51150b7a`。仅改授权 8 文件，未改后端/API/数据库/权限/导航/依赖/公式，未部署、未合并 main、未启动 A-3/1-2G。

## 逐项修改

- `DashboardView.vue`：hero 混合流水移出首屏摘要条，降为流水结构区参考行，保留支付记录口径、与环图分段不同源、非累计净额、非渠道到账说明；删除随之无用的 count-up 动画引用。退款巡检标签改「最近退款（最近 8 条 · 不限区间）」，新增状态列直接用接口 `status` 字段映射已知状态（success/processing/pending_review/unknown/failed/rejected），未知状态显示「未知状态（原值）」不推断。
- `OrdersView.vue`：四卡加「（筛选内）」后缀并加注汇总随筛选变化、退款卡仅按日期+关键词筛选、系统记录含人工确认非渠道到账；「待支付不计入实收」改「不计入系统记录已支付金额」；净额卡注退款大于交易时为负不截断、非结算净额。
- `useOrders.js`：`customerTradeNet` 去 `Math.max(...,0)` 纯展示截断，负数正常显示。引用核查：该值仅 `OrdersView.vue` 汇总卡展示，`OrdersAnomaliesView.vue` 只用 `refundableAmount`；可退额度 `refundableAmount` 业务下限未动，结算逻辑未动。
- `PlatformCostIncomeView.vue`：「平台真实收入台账」改「人工登记收入台账」，注明手工登记、非渠道到账、与订单订阅收入两套口径不可相加不可替代。
- `PlatformCostMrrView.vue`：页头与 MRR 卡注明数据源为人工收入台账（非订阅订单）、漏登误登影响 MRR、与订阅付费现金口径不可比。
- 三份测试新增 1-2F-A 断言；AI 成本页未改，仅在 PlatformCost 测试中断言估算标注不回退。

## 验证

- 三份相关 Node 测试 15/15 通过（含导航权限矩阵相关断言所在文件）。
- 全量 Node 496 项，495 通过，唯一失败为既有 `mobileMerchantCoupons.test.js`（`phone: phone.value` 断言），与基线一致，非本批回归。
- `npm run build` 成功（仅既有 chunk 体积警告）。
- `go test ./...` 全过。
- diff 核查：8 文件、+56/−32，无公式、接口、业务规则变化（唯一数值变化为订单页净额可显负数，属预期展示修正）。
- 桩数据截图 `docs/phase1-1-2f-a-screenshots-2026-12-13/`（dashboard/orders-negative-net/income-ledger/mrr），图内横幅标注「本地桩数据截图，非真实经营数据」；订单页桩数据交易 ¥100、成功退款 ¥150，净额显示 ¥-50.00 不截断。

## 遗留与回滚

B/C 阶段问题（归属日、结算防线、台账勾稽、MRR 换源、AI 账单对齐等）按计划登记未动。回滚：单提交 `git revert e9629a3`（报告与截图提交可一并 revert）。

下一步动作：暂停等待 ChatGPT 独立审查与验收，未授权不部署、不合并 main、不启动下一批。
