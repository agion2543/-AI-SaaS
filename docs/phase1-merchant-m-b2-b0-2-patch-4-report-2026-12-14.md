# M-B2-B0-2-PATCH-4 超时错误请求发出证据一致性收口报告（2026-12-14）

## 核查与修正

- Axios 声明范围 `^1.7.2`（web/package.json）；其 XHR 超时路径以 `new AxiosError(message, ECONNABORTED, config, request)` 拒绝，即常规超时错误带 `error.request` 且无 `error.response`。但 `ECONNABORTED` 代码本身不证明请求已发出，无 `request` 证据时不得按结果未知处理。
- 仅改 `web/src/utils/aiContract.js` 的 `describeTemplateDraftError()`、其测试与本报告：删除裸 `error.code === 'ECONNABORTED'` 的未知结果分支。超时只有在 `error.request` 存在且 `error.response` 不存在时，经既有 `sentWithoutResponse` 规则归未知结果；无 request 证据（或已有明确 4xx response）按普通失败。主动取消仍优先独立归类；已发出无响应与明确 5xx 的既有规则、文案均不变。未改其他分类（含 AI 入口 `extractAIErrorCode`）、后端、数据库与页面。

## 测试

aiContract 17/17：新增无 request 的 `ECONNABORTED` 普通失败（含带明确 400 response 不误判未知），带 request、无 response 的 `ECONNABORTED` 超时回归仍为未知结果且不可立即重试；取消、4xx、5xx、ERR_NETWORK/ECONNRESET 既有用例不回归。Node 全量 577/578，唯一失败为既有 `mobileMerchantCoupons` 的 `phone: phone.value`，与基线一致；前端构建成功。

下一步动作：暂停等待 ChatGPT 独立验收，未授权不启动 A1/A2/B1/平台后端止血/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
