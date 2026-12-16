# M-D-02-A 退款待复核提示真实性修复实施报告（2026-12-16）

## A. 基线与 Git 状态

- 基线 dev/mainline `d46e128bfb117483879b0e667cb736dd39b1a15a`，本地与远端回读一致，工作区开始时干净；main `315b80ff3f0612c0bf22287914e90ebb2a5c7b76`。
- 本批独立提交推送 dev/mainline；未合并 main、未部署。提交 SHA 见交付汇报（报告随提交入仓，SHA 以远端回读为准）。

## B. 修改文件

1. `web/src/utils/refundReview.js`：新增 `refundSubmitOutcome(data)` 统一判定与 `refundErrorClearsIdempotency(message)`；`refundSubmitMessage` 改为基于 outcome。说明：授权文案称复用 `manualRefundRecord.js` 中的 `refundSubmitMessage`，实际该函数位于 `refundReview.js`（线下登记用的是 `manualRefundSubmitMessage`），且原实现对空/未知响应默认返回成功文案，与本批“未知不得默认成功”冲突，故在此最小修正。
2. `web/src/views/merchants/MerchantOrderDetailView.vue`（商家 PC 详情）
3. `web/src/mobile/merchant/MerchantOrderDetail.vue`（移动 H5 详情）
4. `web/src/mobile/merchant/MerchantOrders.vue`（移动 H5 列表）
5. `web/src/utils/refundReview.test.js`、`web/src/utils/merchantOrdersStateMA1.test.js`：新增/更新测试。
6. 本报告。未修改后端、数据库、接口、阈值、P0 关单门禁；未实施 02-B/C/D。顾客 H5 无退款入口，本批未新增，也不声称顾客端退款状态展示已完成。平台端 `useOrders.js` 未在本批范围，其提示文案随 `refundSubmitMessage` 同步变真实，但其清键行为未改，登记为范围外观察。

## C. 三个调用点修改前后

后端事实（未改）：`POST /merchant/orders/:id/refund` 超阈值返回 HTTP 200、`refunded:false, review_pending:true`，仅建 pending_review 预占、不调渠道（`order_controller.go:547`、`order_refund.go`）；真正成功返回 `refunded:true`。

| 调用点 | 修改前 | 修改后 |
|---|---|---|
| PC 详情 | 不读响应，无条件“支付宝退款已确认成功”、清幂等键、关弹窗 | 按 outcome：成功才 success 提示/清键/关弹窗；待复核 warning“退款申请已提交，等待平台审核，审核通过后才能执行退款”、保留幂等键、不关弹窗并刷新；未知 warning 待核实、保留键；切单后提示原订单真实 outcome |
| 移动详情 | 不读响应，无条件 showSuccessToast“退款渠道已确认处理”、清键 | 成功才 success toast；待复核/未知普通 toast 真实文案、保留键 |
| 移动列表 | 同移动详情 | 同移动详情 |

判定规则：`review_pending=true` 或退款记录 `pending_review` → 待复核；`review_rejected` → “退款复核未通过，未执行退款”；仅 `refunded===true` → 成功；`refunded:false`/空/未知/类型异常 → “退款结果待核实，请勿重复提交，先核对退款记录”。请求失败/超时走原 catch 错误提示，不显示成功。

## D. 幂等键机制核查

- 生成/复用：前端 `refundIdempotency.js` 按订单存 sessionStorage（键+请求指纹），同内容复用、同键异内容冲突拦截；后端 `order_refund.go` 按 order_id+idempotency_key 查既有记录并校验指纹，success 回放、pending_review/processing/unknown 拦截不重复派发、review_rejected/failed 要求换新键。
- 本批清键规则：仅结果确定（refunded=true、复核拒绝响应）或报错为后端终局拒绝（`definitively rejected` / `rejected during review`）时清键；待复核、未知、超时、网络失败保留键。复核拒绝后清键可重新申请；待复核期间同键重试被后端如实拦截，不会双退，也不会因清键另起一笔绕过预占。
- 原缺口：复核拒绝报错不含 `definitively rejected`，旧代码不清键，同会话重新申请会被旧键卡死；本批已补。

## E. 测试

新增覆盖：待复核三形态不含成功文案且不清键；仅 refunded=true 成功；refunded=false/空/null/undefined/字符串 "true" 均未知不成功不清键；复核拒绝不成功且清键；终局拒绝报错清键、待复核/超时不清键；三调用点源码接线断言（均用 outcome、均按 clearIdempotency 清键、无无条件成功文案）。
定向：`node --test src/utils/refundReview.test.js src/utils/merchantOrdersStateMA1.test.js src/utils/manualRefundRecord.test.js` 27/27 通过。

## F. 全量结果

- 前端 utils 全量 `node --test src/utils/*.test.js`：603 项，602 通过，唯一失败为既有基线 `mobileMerchantCoupons.test.js:74` 旧断言（phone: phone.value），与本批无关。
- `npm run build` 成功（仅既有 chunk 体积警告）。
- Go `vet ./...`、`build ./...`、`test ./...` 全包通过（本批未改后端）。
- GitHub Actions 结果以推送后回读为准，见交付汇报；Local 既有基线红（MySQL 60/56、优惠券断言）不写成通过。

## G/H/I. 边界

未修改后端、数据库、接口。main 未合并，服务器未部署。本批完成后停止，等待 ChatGPT 独立验收；不代表授权 02-B/C/D。
