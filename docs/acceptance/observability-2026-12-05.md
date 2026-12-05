# 可观测性批次验收（2026-12-05）

基线：dev/mainline 2027c0a。代码提交 `c474d2a` 已推送并部署腾讯云试用机，
未合并 main，未改 UI 视觉。说明见 `docs/observability.md`。

## 交付
- 内存指标聚合：总请求、2xx/3xx/4xx/5xx、错误率（5xx 占比，4xx 单列）、
  慢请求（`SLOW_REQUEST_THRESHOLD_MS` 默认 1000ms）、平均/最大响应时间、
  延迟直方图、Top 路由（仅模板，上限 256 条防膨胀）。进程重启清零并明示。
- 超管只读接口 `GET /api/v1/admin/runtime-status`（旧前缀同步），权限
  `system_admin`：请求指标 + 数据库 ping/连接池 + 备份清单/恢复演练/
  健康检查状态文件白名单汇总。文件缺失如实 `unavailable`；不返回文件名、
  校验和、告警原文、DSN 或驱动错误。机外复制与 webhook 送达不在证明范围。
- 日志脱敏：访问日志客户端 IP 脱敏（IPv4 /24、IPv6 /48），慢请求 `[SLOW]`
  标记；只写路由模板、团购跳转不写日志（既有）；GORM 参数化日志与
  500ms 慢 SQL 阈值（既有）复核无变化。日志中间件移至 Recovery 外层，
  panic 转 500 也计入指标。

## 验证
- Go vet + 全量测试通过（新增 observability 与 logger 脱敏/慢标记测试）；
  JS 292/292；Vite build 成功（仅既有大 chunk 警告）。
- 试用机部署 `c474d2a`，schema v23 迁移 no-op；saas-server/Nginx/MySQL
  active；/health、/ready、商家移动登录、顾客门店、超管登录、商家 PC
  登录均 200；runtime-status 双前缀未登录均 401。
- 本批无前端改动，试用机仅重建后端并重启，前端产物未动。
