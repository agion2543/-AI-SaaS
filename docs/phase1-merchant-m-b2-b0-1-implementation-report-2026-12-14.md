# M-B2-B0-1 后端止血实施报告（2026-12-14）

## 基线与阶段提交

- 基线远端 `dev/mainline`：`efc86fa3b0a1c0eed557a9d3b687460e2854d5e8`；`main`：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并、未部署，未调用真实模型。
- 阶段1共用底层：`ff577ba8b3be2acee938bf80219f273a5ade4555`
- 阶段2商家三入口：`ef3b859a7b4aadad2047ce9a84b3f0c69ee49ca3`
- 阶段3运营三入口：`06dba910bbe2fb44e8cce21deddb2b902d8d9090`
- 阶段4输入/限流：`f90b2863f3984bf169065b66d061a194888c8a18`
- 阶段5测试与本报告：见本提交。

## 实施内容

两层结构：六入口保留数据查询、prompt、缓存/singleflight、结构化解析与模板兜底；共用 `callAIAndRecord` 只做 provider 调用、结果分类、记账与日志。分类为 `not_sent/rejected/unknown/empty/success`，商家只见稳定 `error_code` 与友好文案，供应商原文不透传。

| 类别 | 商家周额度 | 平台成本账 | 记账 |
|---|---|---|---|
| 输入/门禁/预算拒绝、not_sent | 0 | 0 | 不记 |
| rejected（含429最终失败） | 0 | 0 | 失败行，分类标记 |
| unknown | 0 | usage优先；无usage按prompt估算输入侧成本下限 | 失败行，`ai_outcome_unknown_estimated_input_cost_lower_bound` |
| empty | 0 | usage优先；无usage估算输入侧下限 | 失败行，不得记成功 |
| success非空 | 实际total；usage缺失估算；全零4000兜底 | usage/价格表估算 | 成功行 |
| 成功但记账失败 | 内容照常交付 | ERROR日志待对账 | 一次短重试后仍失败只打日志 |

周额度聚合加 `success=true`，历史失败行退出。unknown估算只是输入侧估算/成本下限，不是完整成本或真实供应商账单；现表无字段区分估算与真实usage，靠Error标记，超管对账须注明。记账失败ERROR日志含merchant/scenario/outcome/provider/model/token/估算成本/时长/错误，不含prompt、生成内容或密钥。

重试：仅429可识别明确限流、无usage时最多一次，服从Retry-After（上限5s）与整体deadline剩余时间；429额度耗尽/不可识别、400/401/403/404、5xx、超时、网络、坏JSON、error payload、空内容均不重试。

输入：四POST绑定错误400 `invalid_request`（空body容忍EOF）；scenario/customer_tag白名单与中文别名归一化、canonical落库；字段rune上限、日期严格校验且在门禁前、playbook聚合前校验、explain白名单、user prompt≤4000 rune超限拒绝、商家数据结构化隔离；AI POST请求体64KiB，内容脚本GET入ai-generation限流。PII在通用层：手机号（含+86/分隔）与邮箱脱敏；身份证校验位+出生日期、银行卡BIN+Luhn可靠识别后拒绝；价格/日期/规格/短数字不误伤。不声称覆盖全部个人信息。

## 并发与遗留限制

B0保留事前预算检查，不解决并发/多实例预算穿透；unknown成本记账后后续请求可读最新记录。真实收费模型启用前必须完成B1数据库级原子预算控制。账本、request_id幂等、unknown落库状态、熔断、前端error_code对齐分别留B1/B0-2。

## 测试

Fake Provider/httptest/故障注入，未调用真实模型：新增分类记账矩阵、记账失败仍交付、PII与误伤、prompt上限、429/503重试矩阵、输入校验、绑定错误、AI请求体与内容脚本限流；更新旧503重试与Disabled记账断言。`go test ./...`全过；前端build成功；Node 553/554，唯一既有`mobileMerchantCoupons`的`phone: phone.value`失败与基线一致。

下一步动作：暂停等待ChatGPT独立审查，未授权不启动B0-2/M-B2-A1/M-B2-A2/M-B2-B1/M-C/P1-F/平台C/B2-2/A-3、不合并main、不部署。
