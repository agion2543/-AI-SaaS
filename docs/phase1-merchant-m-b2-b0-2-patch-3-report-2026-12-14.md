# M-B2-B0-2-PATCH-3 模板草稿 5xx 与请求发出证据边界修正报告（2026-12-14）

## 核查证据

- Axios `^1.7.2`（web/package.json）；全局拦截器原样透传错误，`error.request`/`error.response`/`error.code` 保留。请求已发出无响应时 `request` 有、`response` 无；服务端明确回答时 `response` 有；客户端超时 `ECONNABORTED` 的常规形态带 `request`（测试已覆盖该形态）。
- 后端 `GeneratePromotionDraft`（internal/controller/merchant_controller.go:1091）：商家上下文缺失 403、绑定失败 400（bindAIJSON）、服务错误经 `aiUnavailableHTTPStatus` 映射——`ErrAIUnavailable`→503、其余→400。本接口不调用模型，503 分支实际不可达；即 handler 自身产生的错误几乎全是 4xx。
- 服务层（internal/service/merchant_service.go:1316）唯一写操作是末尾 `promotions.Create`（repository 直接 `db.Create(promotion).Error`）。Create 返回错误不能严格保证未提交（如提交后连接中断、驱动报错）；且该错误被控制器映射为 400。4xx 因此不全是写入前失败——绑定/鉴权类 4xx 在写入前，Create 类错误以 400 呈现是既有后端映射，本批按授权分类保留 4xx 普通失败，残余风险靠服务端幂等（B1）解决，不在本批扩大。
- 客户端收到的 500/502/503/504 只能来自 panic recovery 或网关/代理，均可能发生在 Create 已提交之后（如提交后、响应前 panic，或上游已完成但网关超时）。无法凭状态码证明写入前失败，故保守归未知结果，不细分。

## 修正（仅 web/src/utils/aiContract.js + 测试 + 本报告）

`describeTemplateDraftError()` 分类顺序：主动取消优先（独立取消结果，不称已创建）→ `ECONNABORTED` 超时、已发出无响应（ERR_NETWORK/ECONNRESET 等）、或明确 5xx 响应，统一未知结果（文案：草稿可能已经创建，请先到活动列表检查，不要立即重复生成；不提模型/成本/额度，`retryable:false`）→ 明确 4xx 与无请求证据的普通错误保持普通失败。原注释中「4xx/5xx 明确响应即确定失败」的错误推断已删除并写明依据。

## 测试

aiContract 17/17：已发出无响应、ECONNABORTED（带 request 证据）、ERR_NETWORK/ECONNRESET、主动取消不误报、400/403/422 普通失败、500/502/503/504 未知且不可立即重试、无 request 证据网络错误普通失败。Node 全量 577/578，唯一失败为既有 `mobileMerchantCoupons` 的 `phone: phone.value`，与基线一致；前端构建成功。未改后端/数据库/额度/模型，未引入 request_id，未扩展 createPromotionFromAI()。

下一步动作：暂停等待 ChatGPT 独立验收，未授权不启动 A1/A2/B1/平台后端止血/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
