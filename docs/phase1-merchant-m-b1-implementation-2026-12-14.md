# M-B1 商家移动 H5 权限与订阅一致性——实施报告（2026-12-14）

## 基线与提交

- 基线：远端 `dev/mainline` HEAD `3c3bf3c2104c68867209a8c258f91e0a92d1feb0`（M-B1 预检报告，含 M-A2 补修 `7e30d37`），工作区干净，本地与远端回读一致。
- 代码提交：`4ad5d4645dc4429e8843e2b7ae9535208b0ff3d2`。纯前端，未改后端授权中间件、订阅状态机、套餐规则、数据库与接口；未合并 main，未部署，未启动 M-B2/M-C/P1-F/AI 专项/平台 C/B2-2/A-3。设置页到期访问（P2-1）按授权未改。

## 订阅查询接口可访问性证据

后端店员白名单 `merchantStaffRoutes`（`internal/middleware/auth.go`）不含 `GET /subscription`，店员调用必然 403；但含 `GET /info`，且 `Info` 对店员返回只读订阅摘要（`merchantForAuthUser`：id/name/status/subscription_status/subscription_plan/subscription_expire_at，无价格与支付信息）。因此守卫对店员改用 `/info` 刷新订阅状态，不改后端授权。

## 修改文件与逐项说明

- `web/src/utils/merchantStaff.js`：新增 `merchantMobileRole`/`isMerchantStaffByToken`（复用 PC `merchantRoleFromToken`，仅前端展示与入口判断，后端 JWT+DB 回查仍为授权依据；token 缺失/异常/角色未知返回空，不默认管理员）与 `merchantMobileActionVisibility` 移动动作矩阵。
- `web/src/utils/mobileMerchantSubscription.js`：新增响应式共享状态 `mobileSubscriptionState`/`mobileSubscriptionMerchant` 与 setter；刷新成功以服务端 merchant 更新状态与缓存，刷新失败置 `error` 并删除缓存，过期缓存不再显示可写。
- `web/src/router/mobile.js`：角色改 token 判定，未知角色跳登录；店员每次导航经 `/info` 刷新订阅后按店员路径白名单放行；管理员经 `/subscription` 刷新（含订阅落地页），失败置 error 并跳订阅页。
- 页面（Home/Orders/OrderDetail/Coupons/TableBoard/Layout/Mine/Settings/Products/Stores/QuickOnboarding + LegalReconsentGate）：身份判定全部改 token，`canWrite` 改读响应式订阅状态与动作矩阵；首页去掉店员无条件可写；订单/详情拒单、退款、线下登记仅管理员；券包核销/作废分离（店员仅核销，提交函数同步校验）；桌台动作按订阅可写；Layout 到期横幅与订单提醒轮询改读响应式状态（店员到期不再以 free 伪装轮询）；Home/Mine 刷新结果同步共享状态。
- 测试：新增 `merchantMobileAccessMB1.test.js`（4 项行为测试）；`mobileMerchantCoupons.test.js` 两处源码断言更新为新接线。

## 权限矩阵（最终行为）

| 角色 \ 订阅 | active | free | expired/paused/unknown/error |
|---|---|---|---|
| 管理员 | 接单/确认收款/完成/拒单/退款/线下登记/核销/作废/桌台 | 订单与桌台可写；券包为增长功能不可写 | 无写操作（只读/待确认） |
| 店员 | 接单/确认收款/完成/核销/桌台；无拒单/退款/线下登记/作废 | 接单/确认收款/完成/桌台；券包不可写 | 无写操作 |
| 未知角色 | 无写操作，守卫跳登录 | 同左 | 同左 |

`merchant_profile.role` 被伪造不影响判定（token 为准）；订阅续费后下一次导航刷新即恢复按钮；查询失败为 error 态不冒充 active/free/expired。

## 测试与浏览器证据

- 新增测试 4/4（伪造 profile 双向、token 异常、角色×订阅矩阵、响应式刷新/失败清缓存/续费恢复、守卫与页面接线）。
- 全量 Node 548/549，唯一失败为既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致。
- `npm run build` 成功；`go test ./...` 全过（零后端改动）。
- 浏览器桩数据截图 4 张在 `docs/phase1-merchant-m-b1-screenshots-2026-12-14/`（本地接口拦截、非真实经营数据）：店员 active+伪造管理员 profile 订单页有接单/确认收款无拒单/退款；店员 expired 订单页无写按钮；管理员 active+伪造店员 profile 订单页拒单/退款正常；店员 active 券包仅手动核销无作废。四场景按钮断言均通过。

## 未解决问题与风险

- 设置页到期管理员访问（P2-1）按授权保留，待单独讨论。
- 店员日常按钮增减需部署后真机回归；旧缓存 role 与 token 不一致时以 token 为准，属预期修正。
- 订阅状态双实现口径漂移（P2-2）未在本批收敛，移动状态机语义未改。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不启动 M-B2/M-C/P1-F/AI 专项/平台 C/B2-2/A-3、不合并 main、不部署。
