# M-B2-B0-2-PATCH-1 PC 活动草稿入口补修报告（2026-12-14）

## 接口性质核查结论：规则模板，不是 AI 生成入口

`POST /merchant/promotions/ai-draft` 不调用模型、不走 B0-1 统一记账、后端无 AI 额度检查，证据：

- 控制器 `internal/controller/merchant_controller.go:1091` `GeneratePromotionDraft` 只做商家上下文、JSON 绑定（`customer_tag` 上限 60）后调用 service，错误不带 `error_code`。
- 服务 `internal/service/merchant_service.go:1316` `GeneratePromotionDraft` 按线索状态计数（new/contacted/converted/invalid）与 `customer_tag` 分支，从硬编码标题/门槛/优惠（满 50 减 8、满 100 减 15、满 30 减 10、14 天有效期等）中选一套，`s.promotions.Create` 落一条 `status=draft` 活动。函数内无 provider 调用、无 `callAIAndRecord`、无 `recordAIUsage`、无周额度/预算检查。
- 该路径仅在 `internal/middleware/security.go` 被纳入 64KiB 请求体限制与 `ai-generation` 限流桶（20/分钟级），属防滥用归类，不产生模型成本。
- 前端唯一调用方为 `MerchantAIView.vue` 的 `generateDraft()`（`web/src/api/modules.js:129`）。

因此按授权第 2 条的反向分支处理：**不加 `canUseAI` 额度门禁**。若按 AI 入口门禁，额度 loading/error/为 0 会误拦一个不消耗额度、不产生平台成本的免费规则模板，并向商家暗示它消耗 AI 额度，与 B0-2「默认模板不冒充 AI 生成」目标相悖。

## 真实风险与本次修复

该入口的真实风险不是额度，而是每次成功 POST 都新建一条草稿行，重复点击/超时后盲目重试会产生重复草稿；且原失败路径误用 AI 错误处理（刷新额度、AI 错误卡、文案暗示模型成本）。本次最小修复：

1. 保留并明确共享在途锁：按钮 `:disabled="aiBusy"`，`generateDraft()` 经 `beginAIGeneration('draft')` 复用 `createAIInFlightGuard`，`finally` 中 `endAIGeneration('draft')` 释放；与其他生成入口互斥，连点只发一次，异常后锁可释放（原有行为，补注释说明不加额度门禁的原因）。
2. 模板标注：按钮改为「生成模板活动草稿」，成功提示明示「规则模板，未消耗 AI 额度；请结合客单价与毛利调整后发布」。
3. 失败处理与 AI 入口分离：新增 `describeTemplateDraftError()`（`web/src/utils/aiContract.js`）。客户端超时（`ECONNABORTED`，服务端可能已创建草稿）按结果未知处理，警告先到活动列表检查、不要立即重复生成，不提模型成本/额度；普通失败为可手动重试的模板失败提示。不再调用 `handleAIError`，不刷新额度、不弹 AI 错误卡（其重试按钮实际重试的是文案/视频而非草稿，原为误导）。

未改 Go、数据库、Prompt、额度算法；未启动 A1/A2/B1 等其他批次。

## 修改文件

- `web/src/views/merchants/MerchantAIView.vue`：按钮标注、成功文案、失败处理、注释。
- `web/src/utils/aiContract.js`：新增 `describeTemplateDraftError()` 及接口性质注释。
- `web/src/utils/aiContract.test.js`：新增 3 项行为测试（超时未知、普通失败、连点只发一次且异常后锁释放）。
- `web/src/utils/aiB02Pages.test.js`：新增 1 项页面契约测试（模板标注、按钮只绑 `aiBusy` 不绑 `canUseAI`、`generateDraft` 不走 `handleAIError`/额度刷新、`finally` 释放锁）。

## 测试结果

- 相关测试 `aiContract.test.js` + `aiB02Pages.test.js`：19/19 通过。
- Node 全量（`web/src` 全部 `*.test.js`）：572/573 通过，唯一失败为既有 `mobileMerchantCoupons.test.js:74` 的 `phone: phone.value` 断言，与基线一致（B0-2 时 568/569，本批新增 4 项全过），非本批回归。
- 前端构建 `npm run build` 成功（仅既有 chunk 体积警告）。
- 未调用真实模型，未改后端。

## 遗留观察（本批未扩范围）

同页 `createPromotionFromAI()`（两处「一键生成活动草稿」按钮）同样每次新建草稿行，但只绑 `generating` loading、未接入共享在途锁，连点防护弱于 `generateDraft()`。它走普通活动创建接口、非本次审查发现项，未在本批修改，建议后续小批统一接入同一 guard。

下一步动作：暂停等待 ChatGPT 再次独立审查，未授权不启动平台后端止血（P1-7/P1-8）/M-B2-A1/M-B2-A2/M-B2-B1/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
