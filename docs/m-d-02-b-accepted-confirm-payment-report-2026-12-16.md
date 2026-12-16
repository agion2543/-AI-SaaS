# M-D-02-B 移动端 accepted 状态确认收款入口修复报告

## A. 基线与 Git 状态

- 基线：`03f2fe70cd381699bd18bed202705aff9e7cdd8f`（M-D-02-A 最终提交，短 SHA `03f2fe7`），实施前本地 HEAD 与远端 `dev/mainline` 回读一致，工作区干净。
- `main`：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并；未部署。

## B. 修改文件

- `web/src/utils/merchantConfirmPayment.js`（新增）：共享判断 `canConfirmMerchantPayment(order)` 与文案 `merchantConfirmPaymentHint(order)`。状态集仅 `payment_confirming`、`accepted`；`paid_at` 已设或金额非正不显示。
- `web/src/utils/merchantConfirmPayment.test.js`（新增）：状态判断行为测试。
- `web/src/mobile/merchant/MerchantOrders.vue`：列表入口改共享判断，卡片下加核实提示行。
- `web/src/mobile/merchant/MerchantOrderDetail.vue`：详情入口改共享判断，顶部提示按状态区分文案。
- `web/src/mobile/merchant/MerchantHome.vue`：首页待处理卡片入口改共享判断，accepted 按钮文案为“核实到账后确认收款”。

## C. 三页面修改前后对比

| 页面 | 修改前 | 修改后 |
|---|---|---|
| 移动订单列表 | 仅 `payment_confirming` 显示确认收款 | `payment_confirming` 与未付款 `accepted` 显示，附状态区分提示 |
| 移动订单详情 | 仅 `payment_confirming` 显示，提示仅该状态 | 两状态均显示；accepted 提示“已接单、待收款：请先核实实际到账”，payment_confirming 提示顾客标记不等于实际到账 |
| 移动首页 | 仅 `payment_confirming` 显示 | 两状态均显示，accepted 文案明示核实到账 |

`submitted`、`preparing` 本批不新增入口；其他状态不显示。权限判断不变：列表/详情仍经 `actions.*.confirmPayment`，首页仍经 `canWrite`，店员与管理员在可写订阅状态下一致，过期/暂停/未知无入口。

## D. 接口与后端规则未变

三处仍调用原 `confirmMerchantOrderPayment(id)`（`PUT /merchant/orders/:id/confirm-payment`，`web/src/api/modules.js:120`）。未修改后端接口、Service、Controller、数据库、顾客付款标记状态集、退款/关单逻辑与 P0 资金门禁。成功后按原逻辑刷新订单，失败透传后端文案，前端不提前标记已付款。

## E. 测试

- 新增定向测试 8 例：accepted 未付款（含桌台单）入口可见、payment_confirming 回归、submitted/preparing 不新增、其他状态不可见、已付款/非正金额不可见、文案区分、店员/管理员权限一致且未知状态无入口、三页面共用判断与原接口。定向连同 M-B1 权限测试 17/17 通过。
- 前端 utils 全量：611 项，610 通过，唯一失败为既有 `mobileMerchantCoupons.test.js:74` 旧断言（`phone: phone.value`），与本批无关。
- 前端构建成功。Go vet/build/test 全包通过（后端未改）。

## F. 边界

未修改后端、数据库、接口；未实施 M-D-02-C/D；未合并 main；未部署。真机与真实账号验收未做。

下一步动作：暂停等待 ChatGPT 独立验收，未授权不启动下一批、不合并 main、不部署。
