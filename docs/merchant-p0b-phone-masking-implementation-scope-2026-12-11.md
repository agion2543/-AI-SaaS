# P0-B 手机号暴露专项：最小实施准备与最终范围确认

基线：`dev/mainline` `2af0c664715da3605af5a3fc3d84f5af259c2b49`；依据 `docs/merchant-p0-final-implementation-decision-2026-12-11.md`。本轮只读核对当前代码，不改业务代码/数据库/接口/测试/权限配置，不连服务器、不读密钥、不合并 main、不部署、不开始 P1-1/B-F/M2-3。

结论先行：已确认需修的只有店员可达的两条商家接口——订单详情完整手机号、券列表三处完整手机号（券主、来源订单、嵌套分享活动）及两处片段搜索探针（订单关键词、券手机号）。最小方案是后端按现有角色复用 `utils.MaskPhone` 打码并收口店员片段搜索，老板保持完整；无字段/结构变更、无迁移、无新权限模块。顾客档案、线索、分享统计、财务与经营分析对店员均不在白名单内或已打码，不纳入本批；商家导出已用字段白名单排除手机号。前端只需处理打码后拨打/复制/确认文案的可用性，不能代替后端打码。

## 1. 实际暴露位置清单

角色事实：老板 `merchant_admin`，店员 `merchant_staff`；店员服务端白名单 20 条在 `internal/middleware/auth.go:94-102`，含 `GET /orders`、`GET /orders/:id`、`GET /coupons`，不含顾客、线索、分享统计、财务。以下路由 legacy 与 v1 双前缀同处理器（`internal/router/router.go:180,206,224,465,491,509`），改一处两前缀同时生效。

| 位置 | 路由/函数 | 当前返回与展示 | 老板/店员差异 | 定性 |
|---|---|---|---|---|
| 订单列表 | `GET /merchant/orders` → `OrderController.MerchantOrders`（`order_controller.go:369`）→ `serializeMerchantOrderSummary`（:1069） | `customer_phone` 已 `utils.MaskPhone`（前3后4）；PC `MerchantOrdersView.vue:193`、移动 `MerchantOrders.vue:51` 展示打码值 | 无差异，均打码 | 非问题；但见搜索探针 |
| 订单关键词搜索 | 同上，`keyword` → `OrderRepository.ListByMerchant`（`order_repository.go:60-62`）`customer_phone LIKE %keyword%` | 响应打码，但店员可用任意片段逐位确认完整号码（确认式探针） | 无差异，店员同样可探 | **已确认问题**（本轮新增细化） |
| 订单详情 | `GET /merchant/orders/:id` → `MerchantOrderDetail`（:408，有敏感审计）→ `serializeMerchantOrderDetail`（:1109-1114）把打码值恢复为完整号码 | PC 详情完整展示并可拨打/复制/打印（`MerchantOrderDetailView.vue:65,94-97,988`，列表页打印亦先取详情 :961,986）；移动详情展示打码（`MerchantOrderDetail.vue:283-286`）但响应含完整号码且拨打用完整号码（:387-388），属前端遮掩、后端仍暴露 | 无差异，均完整 | **已确认问题** |
| 券列表 | `GET /merchant/coupons` → `ShareController.MerchantCoupons`（`share_controller.go:174`）→ `ShareService.ListMerchantCoupons`（`share_service.go:519,546-614`，分页上限100、无敏感审计） | 完整 `owner_phone`（模型直出，`customer_lead.go:64`）、来源订单 `source_order.customer_phone`（:597）、嵌套 `share_campaign.customer_phone`（预加载 :546 + 模型 `customer_lead.go:28`）；PC `MerchantCouponsView.vue:57,223`、移动 `MerchantCoupons.vue:74,232-233` 完整展示/确认文案 | 无差异，均完整，可分页批量翻取本商家全部 | **已确认问题，最优先** |
| 券手机号搜索 | 同上，`phone` 参数 → `owner_phone LIKE %phone%`（`share_service.go:549-550`） | 店员片段探针；且只搜券主、不搜来源订单 | 无差异 | **已确认问题** |
| 顾客档案 | `GET /merchant/customers` → `MerchantController.Customers`（`merchant_controller.go:412`）→ `ListMerchantCustomers`（`customer_profile.go:405,448`） | 恒打码、无完整分支、无导出；关键词可按手机号片段搜（:196），但该路由不在店员白名单，店员 403 | 仅老板可达，打码+片段搜索为既定商家自查行为 | 非问题（店员不可达） |
| 顾客线索 | `GET /merchant/leads` → `serializeMerchantLeadSummaries`（`merchant_controller.go:447-461`） | 完整 `customer_phone`，有敏感审计；不在店员白名单 | 仅老板 | 非问题；老板跟进需完整号码，保留 |
| 分享统计 | `GET /merchant/ai/share-stats` → `StatsByMerchant`（`share_service.go:459,496-515`） | 活动 `customer_phone`、券 `owner_phone` 完整（各上限50），PC `ShareOverviewView.vue:126,153` 展示；不在店员白名单 | 仅老板 | 非问题；不顺带改 |
| 财务订单/退款/结算 | `GET /merchant/finance/orders` 复用 `serializeMerchantOrders`（`order_controller.go:898-910`） | 打码；不在店员白名单 | 仅老板 | 非问题 |
| 经营分析/沉睡/分层 | `ops_dashboard_service.go:586,637`、`customer_segment_coupon_service.go:188,222` | 仅打码抽样；AI 提示词手机号替换（`ai_service.go:112`） | 店员不可达 | 非问题 |
| 商家/门店联系电话 | `GET /merchant/info`、`GET /merchant/stores`（店员可达）返回商家与门店 `contact_phone` 完整 | 这是商家自身公开联系方式（顾客 H5 亦展示门店电话），非顾客手机号 | 店员可见 | 非本批问题；如需隐藏老板私人号码另行定版 |
| 店员列表 | `merchant_staff_service.go:32` | 店员手机号已打码，仅老板管理页 | — | 非问题 |
| 顾客 H5 | 查券/下单由顾客本人提交手机号（`order_controller.go:68-75`，限流）；订单状态页展示门店电话 | 不返回其他顾客手机号；顾客本人号码存 `sessionStorage`（`CustomerCouponPanel.vue:104`）为本人输入 | — | 非问题，不改顾客自身展示 |

导出与出口：商家端财务/结算/活动/对账导出走前端字段白名单，明确排除手机号等顾客标识（`web/src/utils/merchantExportRows.js:1-3`），收入导出取数接口本身亦打码；顾客数据无商家导出（既定决策）。平台侧导出在超管权限与审计下、默认脱敏（`admin_privacy.go:45-90`、`admin_order_privacy.go:131-211`），不在商家店员范围。日志方面未发现商家接口把顾客手机号写入日志/错误响应的代码路径（审计记录对象与动作、不含号码）；前端无商家端手机号持久缓存，完整号码只存在于详情/券列表响应与页面内存，打印小票会带出详情完整号码（随详情打码自动收口）。

## 2. 打码规则与业务边界（建议定版）

- 老板保持现状：订单详情、券列表三处、线索、分享统计完整可见；订单/券/顾客片段搜索不变。老板正常业务零影响。
- 店员统一打码：订单详情 `customer_phone`、券列表 `owner_phone`/`source_order.customer_phone`/`share_campaign.customer_phone` 均经 `utils.MaskPhone`（`internal/utils/privacy.go:6-18`，11位前3后4，与列表/顾客档案同口径）；字段保留不删除，避免前端结构兼容问题。
- 店员片段搜索收口：订单 `keyword` 不再匹配 `customer_phone`（仍匹配订单号/商品），券 `phone` 参数对店员忽略或返回空筛选——二选一须在实施时定死并写测试，推荐忽略参数且不报错（前端搜索框对店员可保留但无探针效果，或顺带隐藏，属前端可选）。完整号码精确查询也不保留：店员以券号/订单号定位即可，无完整号码必要性依据。
- 履约联系：店员详情打码后 PC/移动拨打与复制对店员不可用（前端须按打码值禁用或隐藏，避免拨打 `138****8000`）；联系顾客由老板处理，为最终裁定默认取舍。若商家确需店员联系，后续单独授权敏感权限，不在本批保留全量号码。
- 不新增配置、不建敏感权限系统、不扩大任何角色；搜索在服务端按角色决定匹配范围，响应与页面均不出现完整号码，不靠前端隐藏。

## 3. 最小修改清单（实施时）

| 文件/函数/路由 | 修改 | 理由/对应风险 | 影响 | 接口/DB |
|---|---|---|---|---|
| `internal/controller/order_controller.go`：`MerchantOrderDetail`（:408）传角色；`serializeMerchantOrderDetail(order, role)`（:1109） | 店员不恢复完整号码（保持摘要打码值），老板恢复；审计保留 | 详情完整暴露 | PC/移动详情、打印随之打码 | 字段不变；无迁移 |
| `internal/controller/order_controller.go` `MerchantOrders`（:369）→ 服务/仓储 `ListByMerchant`（`order_repository.go:49-62`） | 增加 `allowPhoneSearch`（老板 true/店员 false），店员关键词不拼 `customer_phone LIKE` | 订单搜索探针 | 店员搜索行为收窄 | 参数不变；无迁移 |
| `internal/controller/share_controller.go` `MerchantCoupons`（:174）传角色；`internal/service/share_service.go` `ListMerchantCoupons`（:519） | 店员：忽略 `Phone` 筛选；组装后对 `OwnerPhone`、`SourceOrder.CustomerPhone`、`ShareCampaign.CustomerPhone`（注意嵌套指针拷贝，避免改到共享对象）打码；老板不变 | 券列表批量完整+探针 | PC/移动券列表、核销/作废确认文案显示打码 | 字段不变；无迁移 |
| `web/src/views/merchants/MerchantOrderDetailView.vue`、`MerchantOrdersView.vue`（打印）、`web/src/mobile/merchant/MerchantOrderDetail.vue` | 识别打码值时禁用/隐藏拨打与复制（老板完整号码不受影响）；移动端现有前端打码可保留 | 防无效拨打、口径一致 | 仅店员体验 | 无 |
| `web/src/views/merchants/MerchantCouponsView.vue`、`web/src/mobile/merchant/MerchantCoupons.vue` | 确认文案直接用返回的打码值即可；可选对店员隐藏手机号搜索框 | 一致性 | 仅店员 | 无 |
| 测试：`internal/controller/order_controller_test.go`（现断言详情完整 :210 须改为按角色）、`internal/router/merchant_staff_permissions_test.go`、`merchant_tenant_boundary_test.go`（现断言老板详情完整 :186 保留）、券列表相关 service/controller 测试 | 新增店员打码/探针负向与老板正向用例（见 §4） | 防回归 | — | 无 |

明确不改：顾客档案/线索/分享统计/财务/经营分析、商家导出白名单、平台侧脱敏、顾客 H5、门店范围（P1-1）、令牌版本、团购登记白名单（除非授权时另行确认裁定默认②）、数据库与迁移。回退：逐文件独立提交可单独回退，回退即恢复完整返回、不丢数据；无数据回填。

## 4. 验收标准（实施批）

自动化（合成数据，正负向齐备，本地与 CI 分开记录）：①老板订单详情、券列表三处完整，订单/券/顾客片段搜索正常；②店员直调 API（legacy 与 v1）详情与券列表只得打码值，响应全文不含完整号码；③店员订单关键词、券 `phone` 片段不能探针还原（已知片段查不到对应行），订单号/券号/状态筛选仍正常；④列表/详情/券列表打码口径一致，导出文件不含手机号；⑤店员接单/确认收款/完成/核销正向流程不受影响；⑥未登录 401、白名单外（顾客/线索/财务）403、跨商家隔离不回归；⑦前端构建与导航测试通过，店员拨打/复制禁用、老板可用。构建测试与模拟账号验证单列；真实商家账号与真机验证不在本批、部署后另行授权，未执行不写通过。

## 5. 风险与待确认

风险低：仅收窄店员所见号码与搜索匹配，老板零变化；主要回归面是详情序列化调用方（仅一处）、券嵌套对象打码遗漏（须测 `share_campaign`）、前端拨打误用打码值。待确认仅两项且均有默认：店员履约联系改走老板（默认是）；券 `phone` 参数对店员忽略而非报错（默认忽略）。若用户否定任一默认，须在授权时明示，不自行推断。

## 6. 建议授权的精确实施范围

只授权：后端订单详情按角色打码、券列表三处按角色打码、店员订单关键词与券手机号片段搜索收口、前端拨打/复制可用性修正、对应正负向测试；独立提交推送后暂停审查。不授权：P1-1 门店范围、自定义/敏感权限、线索与分享统计打码、导出改造、团购登记白名单变更（另行确认）、合并 main、部署、连服务器。完成后即可回到商家端核心功能交付。
