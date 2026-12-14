# M-B2-B0-2 商家 AI 前端契约与交互可信度收尾实施报告（2026-12-14）

## 基线与阶段提交

- 基线远端 `dev/mainline`：`36608308fc24139bb16de03728aa231cc32b1254`（含 B0-1、PATCH、PATCH-2 `b4745ca` 与剩余路线图）；`main`：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并、未部署，未改后端/数据库，未调用真实模型。
- 阶段1 统一契约 utility + ops 超时：`35cf6fabad269e4ebdcd95293108708c48662d4c`
- 阶段2 商家 PC AI 页：`a2964759f0236b0d5e3ae3c30f553d6ea33b6f3f`
- 阶段3 裂变/移动/运营看板：`43cf55eb99683abecc4e13f68a62eebda504ea08`
- 阶段4 本报告：见本提交。

实际修改 9 个前端文件（核心 6 + 2 测试 + 裂变视图按钮禁用）：`web/src/utils/aiContract.js`（新增）、`web/src/api/modules.js`、`web/src/views/merchants/MerchantAIView.vue`、`web/src/views/merchants/MerchantOpsDashboardView.vue`、`web/src/mobile/merchant/MerchantAI.vue`、`web/src/views/merchants/share/useMerchantShare.js`、`web/src/views/merchants/share/ShareReviewView.vue`、`web/src/utils/aiContract.test.js`、`web/src/utils/aiB02Pages.test.js`。无 Go、数据库、prompt、额度规则改动。

## error_code 对照表

前端只按 `data.error_code` 分支（`describeAIError`），不依赖中文 message 子串，不透传供应商原文/模型/token/成本：

| error_code | 商家提示要点 | 可立即重试 |
|---|---|---|
| `invalid_request` | 输入需要检查，确认场景/内容/长度 | 是（改输入后） |
| `ai_unavailable` | AI 暂时不可用，明示不是额度用完 | 是 |
| `ai_cancelled` | 请求已取消，未生成新内容 | 是 |
| `ai_rate_limited` | 服务繁忙稍后再试，不自动重复发送 | 是（手动） |
| `ai_rejected` | 本次被拒绝，明示不代表周额度不足 | 是 |
| `ai_empty_result` | 未生成可用内容，失败不扣周额度 | 是 |
| `ai_outcome_unknown` | 结果无法确认；周额度不按失败扣减，但平台可能已发起模型调用并产生实际成本；不要立即重复生成，先检查已有结果或稍后确认 | 否（隐藏重新生成） |

无后端 code 时：客户端主动取消（`ERR_CANCELED`/Abort）归 `ai_cancelled`；客户端超时（`ECONNABORTED`）归 `ai_outcome_unknown`（服务端可能仍在途）；其余只显示稳定兜底文案，不透传原始 message。

## 额度与重复提交保护

- 额度三态 `loading/loaded/error`：删除 `remaining_percent ?? 100` 假可用；未确认时显示“—/额度暂不可确认”、禁用生成、提供“重试额度查询”，成功后恢复；正常 0 显示已用完，正常有余额正常生成。生成失败后刷新额度失败同样进入 error 态，不保留假状态。
- 每页共享在途锁（`createAIInFlightGuard`）：商家 PC 营销/视频/草稿、裂变复盘/文案、移动活动方案/异常解释、运营内容脚本/活动方案/异常解释共用同一页内锁，不同按钮不能绕过；请求开始立即锁定，`finally` 释放，异常不永久锁；请求序号 + 卸载失效，旧请求不覆盖新状态。unknown 不自动重试、不因 loading 结束当确定失败，错误卡隐藏“重新生成”。
- 本批前端锁只减少同页重复操作，不代表跨设备/跨标签页/服务端幂等；原子预算与 request_id 仍留 M-B2-B1。

## 输入长度与 timeout

- `product_name` 120、`topic` 120、`goal` 500、`selling_points` 450：前端 `maxlength` + 字数提示，超限明确提示且不静默截断；视频组合 goal 超 500 时发送前拦截。后端实际校验为 product_name 120 / goal 500（DTO + service rune 限制），前端与之对齐。
- 运营三入口（content-scripts、anomaly-review、campaign-plan）请求超时统一 60000ms（全局默认 10000ms 不再先于后端 45s deadline 触发）；商家三入口原有 60s 不变；无前端自动重试。

## 结果来源与场景绑定

- 商家 AI 结果记录生成时 scenario 与生成时间并展示；切换 scenario 后旧结果保留原场景标签，结构化解析与活动草稿标题按生成场景，不串标；入口 scenario 写回表单。
- 硬编码草稿参数（满 50 减 8、88 折、14 天等）明确标注“默认模板值，不是 AI 根据本店数据生成的方案，请结合客单价、毛利和活动目标自行调整”，草稿 payload 带 `draft_params_source: 'default_template'`，填入/创建成功提示同步说明。
- 运营来源标签只用后端实际返回字段：内容脚本 `generated_by/fallback/source`，活动方案与异常解释的 `explanation.generated_by/fallback/source` + 顶层 `as_of_date`，PC 与移动均呈现“模型生成/模板兜底/规则生成 · 数据截至 YYYY-MM-DD”；无来源字段时不显示标签、不推断。商家文案三入口响应无来源字段，未伪造标签（缺口留 A2）。

## 测试

新增 `aiContract.test.js` 9 项 + `aiB02Pages.test.js` 6 项：七类 error_code 文案与 unknown 不重试、rejected/unavailable 不误判额度、客户端取消/超时分类、额度三态（500/未知禁生成、0 已用完、有余额可生成）、共享锁连点与异常释放、字段上限、来源标签不伪造、ops 60s 超时断言、页面三态/maxlength/场景绑定/默认模板标注源码断言。Node 全量 568/569，唯一失败为既有 `mobileMerchantCoupons.test.js:74` 的 `phone: phone.value` 断言，与基线一致、非本批回归，未声称全量通过。前端构建成功。未调用真实模型，桩/纯函数测试。

## 未解决与后端风险

- 跨设备/标签页重复生成、并发预算穿透、request_id 幂等仍需 B1 数据库级控制；前端锁不能替代。
- 商家文案响应无来源/周期/样本量字段，来源标签缺口留 A1/A2；AI 数据口径与样本门槛不在本批。
- 门禁类拒绝（额度/预算/基础版）后端未统一 error_code，前端只显示稳定兜底文案；如需区分需后端契约批次，不在本批改后端。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不启动平台后端止血（P1-7/P1-8）/M-B2-A1/M-B2-A2/M-B2-B1/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
