# M-B2-B0-2-PATCH-2 规则模板草稿网络未知结果保护报告（2026-12-14）

基线远端 `dev/mainline`：`4bd8fd46363c404ae5acaba4822b16972e4ddc3f`；`main` 未合并、未部署，未改后端/数据库，未调用真实模型。

## 核查依据

- 全局请求封装 `web/src/api/http.js` 响应拦截器以 `Promise.reject(error)` 原样透传 Axios 错误，`error.code`、`error.request`、`error.response` 均保留到页面层。
- Axios 语义：请求已发出但未收到响应时设置 `error.request` 且无 `error.response`；服务端明确应答时设置 `error.response`。
- 后端 `GeneratePromotionDraft`（`internal/service/merchant_service.go:1316`）唯一写操作是末尾 `promotions.Create`，创建后无后续步骤；因此明确 HTTP 响应（4xx/5xx）是确定结果，不归为网络未知。请求已发出、无响应（超时/断网/连接重置）则草稿可能已创建。

## 修改

仅 `web/src/utils/aiContract.js` 的 `describeTemplateDraftError()` 与其测试：

| 情形 | 分类 | 文案/行为 |
|---|---|---|
| `ECONNABORTED` 客户端超时 | 未知（保留原处理） | 草稿可能已经创建，先到活动列表检查，不要立即重复生成；`retryable:false` |
| 已发出、无 response（`ERR_NETWORK`、连接重置等） | 未知 | 同上，不提 AI 模型成本或额度 |
| 用户主动取消（`ERR_CANCELED`/`CanceledError`/`AbortError`） | 单独取消类（新增 `cancelled:true`） | 已取消，可重新生成；不称草稿已创建 |
| 明确 HTTP 响应 4xx/5xx | 普通明确失败 | 模板活动草稿生成失败，请稍后再试 |
| 网络 code 但无已发出请求证据 | 普通失败 | 不误报未知 |

未引入 `request_id`/服务端幂等，不解决服务端重复提交；未扩大到 `createPromotionFromAI()`。

## 测试

新增 Axios 形状错误对象用例（`isAxiosError/code/request/response/config`）：已发出无响应 `ERR_NETWORK`/`ECONNRESET`/`ECONNABORTED` 均未知；取消单独归类；400/403/422/500 明确响应不误判；无 request 的 `ERR_NETWORK` 保持普通失败。相关测试 23/23；Node 全量 576/577，唯一既有 `mobileMerchantCoupons` 的 `phone: phone.value` 失败与基线一致；前端构建成功。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不启动 A1/A2/B1/平台后端止血/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
