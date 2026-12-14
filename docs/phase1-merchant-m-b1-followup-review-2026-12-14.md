# M-B1 补充审查：店员订阅刷新失败与异常状态路由处理（2026-12-14）

只读核查，未改代码。基线：远端 `dev/mainline` HEAD `8e0ef1318d193e7de02c1e6f5efa7203353bae36`（M-B1 实施报告，含代码提交 `4ad5d4645dc4429e8843e2b7ae9535208b0ff3d2`），工作区核查前干净，本地与远端回读一致。浏览器证据为本地桩数据接口拦截截图（`docs/phase1-merchant-m-b1-followup-screenshots-2026-12-14/`，14 张，390×844），非真实商家环境。

## 一、/info 真实接口权限（后端证据）

- 注册位置：`GET /info` 在 legacy（`/api/merchant/info`）与 v1（`/api/v1/merchant/info`，前端 `baseURL=/api/v1`）两组中均注册于 `merchantProtected` 子组**之外**（`internal/router/router.go`），只经过 `Auth(cfg,"merchant",db)` + `MerchantStaffMiddleware()`，**不经过 `MerchantSubscriptionMiddleware`**。
- 店员白名单：`merchantStaffRoutes`（`internal/middleware/auth.go`）含 `GET /info`；不含 `GET /subscription`（店员调用必 403，M-B1 改走 /info 的原因成立）。
- 过期只读白名单 `expiredMerchantReadOnlyRoutes` 与基础免费白名单 `basicFreeMerchantRoutes` 均不含 `GET /info`，但因 /info 不在订阅中间件保护组内，这两份名单对 /info 不生效；基础免费名单中的 `PUT /info` 同理为冗余登记。
- 处理函数 `Info` → `GetInfo` 仅按 merchant_id 查商家，不校验商家状态与订阅状态；店员返回只读摘要（id/name/status/subscription_status/subscription_plan/subscription_expire_at）。
- 因此 active、free、expired、paused、suspended、pending 六种商家/订阅状态下，店员 `GET /info` **均成功返回**并带真实状态字段；失败只来自鉴权层（token 无效/过期、用户被禁用、角色与 DB 不一致 → 401/403）、商家不存在（400）或网络/服务端异常。**不需要、也不应为让 /info 成功而放宽后端授权——它本来就可达。**

## 二、订阅中间件对业务接口的实际顺序

`MerchantSubscriptionMiddleware`（仅作用于 `merchantProtected` 业务接口）顺序：角色校验 → merchant_id 上下文 → 查商家 → `status=suspended` 403「商家已被禁用」→ `status!=active`（含 pending）403「商家账号当前不可用」→ `subscription_status=paused` 403「订阅已被平台暂停」→ 有效期内 active 放行 → basic-free 仅白名单路由放行（订单/桌台/门店等基础路由可写，券包不在名单内）→ 已过期（active 且到期时间已过）仅 GET 只读白名单放行（订单/桌台看板/券包/门店等可读，写操作 403）→ 其余 403「订阅当前不可用」。

即：paused/suspended/pending 时店员所有业务接口必 403；expired 时可读不可写；free 时基础业务可写、券包接口 403；active 全开（仍受店员白名单约束）。

## 三、前端守卫现状与桩数据实证

守卫（`web/src/router/mobile.js`）店员分支：每次导航调 `/info` 刷新响应式订阅状态，失败置 `error` 并清缓存；随后**不看状态**，仅按 `merchantStaffMobileAllowed(to.path)` 放行（home/orders/详情/table-board/coupons/mine/settings/notifications）。写按钮由动作矩阵按状态控制（active/free 可写，expired/paused/unknown/error 无写操作）。桩验证结果（订单页 + 首页）：

| 场景 | /info | 守卫 | 订单页实证 | 首页实证 | 判定 |
|---|---|---|---|---|---|
| active | 成功 | 放行 | 接单/详情可见，无拒单/退款 | 「服务中」，接单可见 | 正常 |
| free | 成功 | 放行 | 接单/详情可见 | 「基础免费版·基础功能已开通」，接单可见 | 基础业务正常；券包入口仍在但后端接口 403（增长功能），页面将显加载失败 |
| expired | 成功 | 放行 | 只读横幅「订阅已到期，当前为只读模式，请联系老板续费」，仅详情 | 「已到期」，无接单 | 符合只读预期，标注明确 |
| paused | 成功 | 放行 | 订单接口 403 →「订单加载失败/点击重试」，无按钮 | 「已暂停」+「订单摘要加载失败/重试」，无写操作 | 不伪装营业、无可写；但业务页只给通用加载失败，未说明暂停原因 |
| pending（订阅 inactive） | 成功 | 放行 | 同上加载失败，无按钮 | 「未开通套餐·未开通」+摘要加载失败 | 状态文案误导：实为账号待审核，非未开通 |
| pending（订阅 active 未到期） | 成功 | 放行 | 加载失败，无按钮（列表为空故无按钮可显） | 「月付增长版·服务中」+摘要加载失败 | **状态判定错误**：前端 `mobileMerchantSubscriptionState` 对 pending+active 订阅返回 `active`，内部 canWrite=true，与后端全量 403 不一致；当前靠业务接口 403 使列表为空才未暴露写按钮，属侥幸而非设计 |
| /info 网络失败（500，订单接口桩为成功以隔离守卫行为） | 失败 | 放行，状态 error | 订单只读展示，仅详情，无接单；但无「状态无法确认」横幅 | 「未开通套餐·状态待确认」，无接单 | 不显可写、不冒充正常订阅，达标；但订单页无明确状态说明，首页套餐文案「未开通套餐」易误读 |
| suspended | 成功（代码推导，未单独截图） | 放行 | 业务接口 403，表现同 paused | 状态判定为 paused 显示「已暂停」 | 同 paused |

桌台/券包页同理：写动作按矩阵禁用/隐藏，数据接口在 paused/pending/suspended 下 403 后分别显加载失败态（桌台有错误态+重试、券包有 loadError 空态文案），不冒充正常数据。

## 四、问题分级

- P0/P1：无。后端授权可靠，异常状态下无写操作实际可达，未发现越权或伪装营业。
- P2-1：pending 商家店员被守卫放行进业务页且状态文案错误（未开通/服务中），与管理员分支的 pending 限定（仅 home/mine/subscription/tickets/notifications）不一致；pending+active 订阅时前端内部状态为 active/canWrite=true，仅靠后端 403 兜底。
- P2-2：/info 鉴权类失败（401/403，如 token 失效、店员被禁用）与网络失败不区分，守卫一律放行进业务页靠各页加载失败兜底，不回登录页。
- P3-1：paused/suspended/pending/error 时业务页只有通用「加载失败」，无状态原因横幅；error 时首页套餐文案显「未开通套餐」。
- P3-2：free 店员可见券包入口但接口必 403（增长功能），与「按钮可见必可达」原则不一致（入口层问题，非本批按钮矩阵范围）。

## 五、最小修复建议（纯前端，不改后端）

1. `mobileMerchantSubscriptionState` 增加 merchant.status 判定：`pending` 返回独立 `pending`（或 unknown），`suspended` 维持 paused；pending 不得返回 active/free。
2. 守卫店员分支按刷新结果分流：/info 成功且状态为 paused/pending（及 suspended）时，业务页（orders/详情/table-board/coupons）重定向到 mine 或 home 并带状态提示，仅放行 mine/notifications/settings；expired 维持只读放行；error 维持放行只读（无写操作）但页面加「订阅状态无法确认」横幅与重试。
3. 守卫区分失败类型：401/403 鉴权失败清 token 跳登录；网络/5xx 才置 error 放行只读。
4. 首页状态文案：error/pending 不显「未开通套餐」，改「状态待确认/账号待审核」。
5. 可选：free 店员隐藏券包入口或标注增长功能（与 P3-2 一并评估）。

预计改动：`web/src/router/mobile.js`、`web/src/utils/mobileMerchantSubscription.js`、首页文案与一处状态横幅、对应测试；不涉及后端、数据库、订阅状态机、店员白名单与到期管理员设置入口（P2-1 旧项继续保留）。

## 六、剩余风险

- 桩数据验证隔离了 /info 失败与业务接口成功；真实网络故障时业务接口通常同失败，页面为加载失败态，无写操作，风险低。
- 店员真机回归仍待部署后验证；本报告不构成真实商家验收。

下一步动作：暂停等待 ChatGPT 审查，未授权不实施上述修复、不启动 M-B2/M-C/P1-F/AI 专项/平台 C/B2-2/A-3、不合并 main、不部署。
