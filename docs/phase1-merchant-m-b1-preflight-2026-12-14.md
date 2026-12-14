# M-B1 商家移动 H5 权限与订阅一致性——只读预检报告（2026-12-14）

## 基线与边界

- 分支 `dev/mainline`，本地与远端回读 HEAD 均为 `7e30d3750ab2380913610eac91029c2650a20e39`（M-A2 补修），工作区干净（本地 ahead 为 SSH 历史残留，远端已核实）。M-A1 `0d3783f`+补修 `2df65fc`、M-A2 `729e427`+补修 `7e30d37` 均在历史内。
- 本轮只读：未改代码/测试/数据库/配置，未合并 main，未部署，未启动 M-B2/M-C/P1-F/AI 专项/平台 C/B2-2/A-3。仅新增本报告。

## 权限链路（现状）

```
登录 MerchantLogin.vue:345-347 写 localStorage: merchant_token / merchant_profile(user) / merchant_current(merchant)
→ 移动守卫 router/mobile.js:92-126：有 token 即过第一关；
   isMerchantStaff(localStorage) 为真 → 只查 merchantStaffMobileAllowed 路径白名单，直接放行，不查订阅；
   否则 fetchMerchantSubscription() 以服务端 merchant 刷新 merchant_current，再按订阅状态+路由 meta 放行/跳订阅页
→ 页面权限：isMerchantStaff(window.localStorage)（读 merchant_profile.role）+ cachedMobileMerchantSubscriptionState()（读 merchant_current）
→ API：api/http.js 以 merchant_token 发 Bearer
→ 后端：middleware/auth.go Auth 验 JWT 签名、回查 DB 用户状态/角色/凭证版本（claims.role 必须等于 DB 当前角色）
   → MerchantStaffMiddleware 店员路由白名单默认拒绝（auth.go:95-118）
   → MerchantSubscriptionMiddleware 以 DB merchant 判 suspended/paused/增长版/基础免费白名单/到期只读 GET 白名单
```

可信字段：后端以 JWT+DB 为准，`merchant_id` 取自 claims，店员/订阅均服务端判定。不可信（仅展示缓存）：`merchant_profile.role`、`merchant_current` 全部字段，均可被客户端改写。PC 端 A-1 已改用 `merchantRoleFromToken(authStore.token)`（merchantSubscriptionState.js:88-99，解 JWT claims.role）判角色，移动端未跟进，仍读 profile 缓存——这是两端不一致的根源。

## 问题清单

### P1-1 移动身份判定可伪造（展示层，非后端越权）
`utils/merchantStaff.js:3-10` `isMerchantStaff` 读 `merchant_profile.role`。店员把缓存 role 改成 `merchant_admin` 后：守卫不再走店员白名单、改走订阅校验，可进入财务/门店/商品/设置/AI 等页面壳，页面按管理员展示按钮；但后端 `MerchantStaffMiddleware` 白名单仍按 DB 角色拒绝，接口 403，不构成数据越权。反之管理员缓存被改成 staff 会被误限。影响：按钮可点必 403、页面空态/报错误导、与 PC 判定依据不一致。涉及：router/mobile.js:96、MerchantLayout.vue:65、MerchantHome.vue:203、MerchantMine.vue:43、MerchantCoupons.vue:136、MerchantSettings.vue:243、MerchantOrders.vue:128、LegalReconsentGate.vue:37。

### P1-2 订单/详情/券包写操作不分店员权限
- `MerchantOrders.vue:126`、`MerchantOrderDetail.vue:271` 的 `canWrite` 只看缓存订阅（active/free），不看角色。拒单（走 `closeMerchantOrder`）、处理退款在店员白名单外（后端仅 accept/confirm-payment/complete），店员在 active/free 时看得到拒单/退款按钮，点击必 403。详情页退款、线下退款登记同理。PC 端 `merchantPcActionVisibility`（merchantStaff.js:76-128）已正确区分，移动端未复用。
- `MerchantCoupons.vue:140` `canWrite=canUseGrowth`（仅 active），核销与作废共用同一开关：后端店员仅可 redeem、不可 void，店员在 active 时看得到作废按钮必 403；且基础免费版后端白名单不含 coupons，页面靠路由 meta（无 allowBasicFree）拦截，与按钮口径勉强一致但依赖缓存。
- 首页 `MerchantHome.vue:286` `canWrite = isStaff || 订阅可写`：店员无论订阅到期/暂停都显示确认收款/接单，后端到期只读/暂停必 403；与订单页口径相反（订单页店员到期时按钮消失、首页仍在）。

### P1-3 店员绕过订阅守卫 + 缓存订阅不刷新
守卫对店员直接放行（mobile.js:96-98），不调 `fetchMerchantSubscription`，`merchant_current` 只靠登录响应与首页/我的页顺带写入（MerchantHome.vue:432、MerchantMine.vue:83）。订阅到期/暂停/续费后，订单/详情/桌台/券包的 `canWrite` 仍按旧缓存：到期后按钮仍在点后 403，续费后按钮不恢复。且 `computed(() => cachedMobileMerchantSubscriptionState())` 无响应式依赖、只算一次（Orders/OrderDetail/Coupons/TableBoard/Layout 多处）；Products/Stores/QuickOnboarding 更是 setup 时取一次的普通 const（MerchantProducts.vue:238、MerchantStores.vue:142、MerchantQuickOnboarding.vue:144）。Layout 到期横幅靠 `void route.fullPath` 在路由变化时重读缓存（MerchantLayout.vue:67-70），属补丁式刷新。

### P2-1 到期管理员进不了设置、店员反而能进
`settings` 路由 meta 仅 `allowBasicFree`（mobile.js:66），到期管理员被守卫跳订阅页，无法进设置改密码/提示音/退出等基础项；店员因绕过订阅守卫且 settings 在店员白名单内（merchantStaff.js:17），到期也能进。PC 端设置抽屉对到期管理员的口径需实施时一并核对，不在本批擅自改订阅规则——先登记为一致性问题，建议最小修法是给 settings 加 `allowExpiredReadOnly`（页面内管理员专属区块已有 isStaff 分隔，到期写操作仍由后端订阅中间件拒绝），需 ChatGPT 确认口径。

### P2-2 订阅状态双实现口径漂移
移动 `mobileMerchantSubscriptionState`（mobileMerchantSubscription.js:5-17）与 PC `merchantSubscriptionAccessState`（merchantSubscriptionState.js:17-29）重复实现且不完全一致：移动把 suspended 归 paused、inactive/pending 归 unknown；PC 把 suspended 且订阅 active 判 active（靠后端拦截）、pending 由上层单独处理。`mobileSubscriptionActions` 与 `merchantSubscriptionActions` 亦重复。待支付/待确认在移动状态机里没有独立态（归 unknown→跳订阅页），与 PC displayState 的 pending 文案不一致。建议实施批只做收敛复用、不改状态机语义。

### P2-3 页面级失败与权限态混杂
店员伪造管理员进入财务等页时，接口 403 后各页表现不一（空态/报错/零值），与 M-A 状态可信度原则冲突；本批修身份判定后此路径基本消失，不单独扩修各页。财务入口 `canViewFinance`（MerchantOrders.vue:128）同样依赖 profile 缓存+缓存订阅。

### P3
- Layout `accessState: isStaff ? 'free' : ...`（MerchantLayout.vue:87）把店员伪装成 free 驱动订单提醒轮询，到期/暂停时仍轮询、接口 403 静默。
- LegalReconsentGate 以 profile 判店员跳过再同意，伪造缓存可绕过展示（后端同意记录仍为准）。
- 桌台页 `canWrite` 只看缓存订阅，店员桌台操作后端在白名单内，问题同 P1-3 的缓存过期。

## 后端核查结论
未发现后端授权缺陷：Auth 回查 DB 角色/状态/凭证版本，店员白名单默认拒绝，订阅中间件以 DB 为准，基础免费/到期只读均为白名单。前端问题全部是展示与入口一致性，不构成越权；不建议为本批改后端。店员门店范围（P1-F）仍未实施，与本批无关、继续冻结。

## 最小实施方案（建议 M-B1 一批，纯前端）
1. 身份统一：移动端角色改由 `merchantRoleFromToken(merchant_token)` 判定（复用 PC 已验收函数），替换上述 8 处 `isMerchantStaff(localStorage)` 调用点；profile 仅作展示缓存。约改 `utils/merchantStaff.js`（新增 token 版 helper 或改签名）+ 调用方小改。
2. 动作可见性复用：订单/详情/券包/桌台按角色×订阅计算，复用或抽取 `merchantPcActionVisibility` 的移动等价矩阵：店员仅确认收款/接单/完成/核销/桌台操作，拒单/退款/线下登记/作废仅管理员且订阅可写；首页去掉 `isStaff ||` 无条件可写。
3. 订阅缓存可信化：守卫对店员也刷新订阅缓存（或页面进入时以服务端 merchant 刷新 `merchant_current`），`canWrite` 改为依赖响应式订阅状态而非一次性缓存读；不改订阅状态机与套餐规则。
4. settings 路由 meta 是否加 `allowExpiredReadOnly` 单独确认后纳入或登记。
预计文件：`web/src/router/mobile.js`、`web/src/utils/merchantStaff.js`、移动 MerchantLayout/Home/Orders/OrderDetail/Coupons/TableBoard/Mine/Settings 若干页 + 1 个测试文件；不涉后端/数据库/接口。风险：店员日常操作按钮增减需真机回归；伪造缓存路径关闭后，旧缓存 role 与 token 不一致的用户以 token 为准，属预期修正。

## 测试计划
- 行为测试：token 角色解析（admin/staff/伪造 profile 不影响判定）、角色×订阅（active/free/expired/paused/unknown）动作矩阵、守卫店员订阅刷新与 settings 到期口径。
- 浏览器桩数据截图：店员订单页无拒单/退款、券包无作废、到期店员首页无写按钮、续费后按钮恢复、伪造 profile 仍按 token 展示；标注桩数据。
- 回归：全量 Node 对照既有 `mobileMerchantCoupons` 失败、build、Go 全量（确认零后端改动）。

## 禁止事项（本轮已遵守，实施批同样适用）
不改后端授权/订阅状态机/套餐规则，不启动 M-B2/M-C/P1-F/AI 专项/平台 C/B2-2/A-3，不合并 main，不部署。

下一步动作：暂停等待 ChatGPT 独立审查与下一步实施授权，未授权不实施 M-B1、不合并 main、不部署。
