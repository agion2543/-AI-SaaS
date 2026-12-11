# P0-B 手机号暴露专项：实施报告

基线：`dev/mainline` `98b964251d4c6caafdf8e4fe19e3b6c94a44f15e`；范围依据 `docs/merchant-p0b-phone-masking-implementation-scope-2026-12-11.md` 与用户 2026-12-11 正式授权（老板完整、店员统一打码无例外；店员券 `phone` 参数服务端忽略；店员订单关键词不再匹配手机号）。代码提交：`2cb7ee2a4bdf97be33dadc3370d59b74e4ad5222`，已推送 `dev/mainline`（SSH 连接被代理重置，改用已认证 GitHub CLI 的 HTTPS 推送成功）。未合并 main、未部署、未连服务器、未读密钥、未改数据库/迁移/导出规则/顾客 H5/团购白名单，未开始 P1-1/B-F/M2-3。

## 实际修改文件与函数

后端：`internal/controller/order_controller.go` 的 `MerchantOrders` 仅老板传 `allowPhoneSearch=true`，`MerchantOrderDetail` 把角色传给 `serializeMerchantOrderDetail(order, role)`，仅 `merchant_admin` 恢复完整 `customer_phone`，店员及任何异常角色保留摘要打码值（fail-closed）；`internal/service/order_service.go` `MerchantOrders` 与 `internal/repository/order_repository.go` `ListByMerchant` 增加 `allowPhoneSearch`，店员关键词只匹配订单号与商品；`internal/controller/share_controller.go` `MerchantCoupons` 非老板传 `MaskCustomerPhones=true`；`internal/service/share_service.go` `CouponListParams.MaskCustomerPhones` + `ListMerchantCoupons`：店员忽略 `phone` 筛选（其他筛选正常），组装后用既有 `utils.MaskPhone` 打码 `owner_phone`、`source_order.customer_phone`、`share_campaign.customer_phone`，嵌套对象先拷贝再打码，不改共享预加载对象与存储数据。字段名与响应结构不变，无迁移。

前端：新增 `web/src/utils/customerPhone.js` `isContactableCustomerPhone`（仅纯数字号码可拨打/复制，打码值不可）；PC `MerchantOrderDetailView.vue` 联系顾客/拨打/复制仅完整号码时显示，`callCustomer` 同步守卫；移动 `MerchantOrderDetail.vue` 顾客电话行仅完整号码可点拨；PC `MerchantCouponsView.vue` 与移动 `MerchantCoupons.vue` 对店员隐藏手机号搜索框（移动端同时不发送 `phone`、空状态文案不提手机号），核销/作废确认文案直接使用后端返回的打码值。打印小票取订单详情响应，店员打印自动为打码号码，老板打印仍完整，无需改打印代码。

测试：新增 `internal/router/merchant_p0b_phone_masking_test.go`（路由级正负向）、`web/src/utils/customerPhone.test.js`；既有 `order_controller_test.go` 详情断言改为老板角色、`order_boundary_test.go` 补新参数，未删测试、未放宽断言。

## 老板与店员行为对照

| 场景 | 老板 merchant_admin | 店员 merchant_staff |
|---|---|---|
| 订单详情 `customer_phone` | 完整（不变） | `139****5678` 式打码，响应全文无完整号码 |
| 券列表三处手机号 | 完整（不变） | 全部打码，分页/嵌套无绕过 |
| 订单关键词手机号片段 | 可搜（不变） | 不匹配手机号，订单号/商品搜索保留 |
| 券 `phone` 参数 | 正常筛选（不变） | 服务端忽略，不报错、不空列表、不扩大范围，状态/券号等筛选正常 |
| 拨打/复制/打印 | 完整可用 | 拨打复制入口隐藏/不可点，打印为打码值 |
| 接单等履约 | 不变 | 不变（测试覆盖接单成功） |

## 测试证据（自动化，合成数据）

新增路由测试 `TestMerchantP0BPhoneMaskingOwnerVsStaff` 在 legacy `/api/merchant` 与 v1 `/api/v1/merchant` 双前缀逐项验证：老板详情与券三处完整、老板订单/券片段搜索正常；店员详情与券三处打码且响应不含任一完整号码；店员订单片段探针查不到、订单号与商品名可查；店员券 `phone=0000000&status=unused` 仍返回该券（参数被忽略）而 `status=used` 正常收窄、券号关键词可查；未登录两前缀均 401；店员跨商家订单详情不可达且不泄露；店员白名单外 `/customers` v1 为 403（legacy 无此路由为 404）；店员接单成功；店员读后老板仍完整、数据库存储值未被打码污染。结果：通过。

全量回归：`go test ./... -count=1` 全部包通过（含 controller/service/router/utils/middleware 等）；前端 `node --test` 相关四文件（customerPhone、merchantStaff、navigation、orderReceipt）30 项通过，`merchantExportRows.test.js` 4 项通过（导出白名单未改、仍无顾客标识）；`npm run build` 成功（仅既有 chunk 体积警告）。以上为本地自动化与构建证据；模拟账号即上述合成老板/店员路由测试。真实商家账号与真机验证未执行（未部署），不宣称真实环境验收；CI 结果未在本轮核查，历史 MySQL schema lifecycle 问题未触及、与本批无关。

## 未完成事项、已知风险与回退

未完成：部署与真机验收（须另行授权）；店员联系顾客改走老板为已定版规则，如未来确需店员联系再单独评估。已知风险低：仅收窄店员所见号码与搜索匹配，老板零变化；非 11 位号码按 `MaskPhone` 既有规则打码且前端不可拨打，与列表既有口径一致。回退：`git revert 2cb7ee2a4bdf97be33dadc3370d59b74e4ad5222` 即恢复原行为，无数据回填、无迁移回滚。

下一步动作：暂停等待独立审查，未授权不合并 main、不部署、不连接服务器、不开始 P1-1/B-F/M2-3。
