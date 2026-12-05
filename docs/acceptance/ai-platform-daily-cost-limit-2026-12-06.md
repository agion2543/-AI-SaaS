# 平台每日 AI 成本硬闸验收（2026-12-06）

- 范围：六个 AI 生成入口共用的 `MerchantService.checkAIAccess`。基础版门控在前，紧急关闭与单商家预算/超额策略之后、次数配额之前，增加平台当日成本硬闸；未改 UI，未合并 `main`。
- 口径：`ai_policy_daily_cost_limit_cents` 默认 5000 分，0 表示不限。大于 0 时按服务器本地自然日汇总全平台 `MerchantAIUsageLog.estimated_cost_cents`，达到或超过即拒绝；不写用量、不消耗次数配额。
- 入口行为：ops 入口被拒回落模板；直接生成入口返回明确的平台今日成本上限错误。
- 测试：新增达上限（跨商家累计）被拒且无新增用量/不耗配额、未达上限放行、昨日成本不计、0 不限，以及 ops 模板回落与直接入口报错覆盖。
- 验证：Go vet + 全量测试通过；JS 292/292；Vite build 成功（仅既有大 chunk 警告）。
- 提交与部署：`0118fc7 feat: enforce platform daily AI cost limit` 已推送 `dev/mainline`；腾讯云试用机补丁传输部署同内容（服务器提交 `a336154`，哈希与仓库不同），后端重建重启；saas-server/Nginx/MySQL active，`/health`、`/ready` 均 200，未登录接口 401。
- 边界：检查读取已落库估算成本，生成成本在调用后记录；并发在途调用可能使当日累计小幅超过上限，不是原子预留。估算成本不是供应商真实账单。
