# 数据质量检查批次验收（2026-12-06）

- 提交：`1d53cf6 feat: read-only data quality checks for super-admin`，已推送 `dev/mainline`，`main` 未合并，未改 UI 视觉框架。
- 接口：`GET /api/v1/admin/data-quality` 与旧前缀 `/api/admin/data-quality`，权限 `system_admin`，只读。
- 检查 21 项：订单金额与明细（3）、退款与原订单（4）、订单状态与支付记录（4）、优惠券与使用订单（4）、顾客去重与档案聚合（3）、渠道来源完整性（3）。异常只报告计数与最多 20 个样本 id，不自动改数据，不返回顾客手机号。
- AI 结论卡字段一致性测试固定复购卡、异常项、活动方案的卡片字段与证据等级标注。
- 验证：Go vet + 全量测试通过（新增干净数据零异常、异常检出、无手机号泄露、只读不改数据测试）；JS 292/292；Vite build 成功（仅既有大 chunk 警告）。
- 部署：腾讯云试用机补丁传输（服务器提交哈希与仓库不同，内容为 `1d53cf6`），后端重建重启；saas-server/Nginx/MySQL active；/health、/ready、商家移动登录、顾客门店、超管登录、商家 PC 登录均 200；data-quality 双前缀未登录均 401。
- 未验证：登录态下试用机真实数据的异常计数（需超管登录查看）；MySQL 隔离集成未实跑，检查 SQL 为 MySQL/SQLite 通用写法并已在 SQLite 测试覆盖。
