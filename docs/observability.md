# 可观测性（轻量）

不引入重型监控栈。进程内内存聚合 + 超管只读接口 + 本机状态文件汇总。

## 接口

`GET /api/v1/admin/runtime-status`（旧前缀 `/api/admin/runtime-status` 同步），
权限 `system_admin`（超管全通），未登录 401、无权限 403。

返回四部分：

- `requests`：进程启动以来总请求、2xx/3xx/4xx/5xx、错误率（5xx 占比，4xx
  单独统计）、慢请求数（阈值 `SLOW_REQUEST_THRESHOLD_MS`，默认 1000ms）、
  平均/最大响应时间、延迟直方图、最近 5xx 与慢请求时间、Top 路由
  （仅路由模板）。内存聚合，进程重启清零，`process_started_at` 明示口径。
- `database`：连接 ping 结果与耗时、连接池 open/in-use/idle/wait 统计。
  不返回驱动错误、DSN 或主机名。
- `backup` / `restore_drill` / `healthcheck`：汇总运维脚本状态文件的
  白名单字段（备份清单生成时间/密文字节数/是否超 36h、演练结果/时间/耗时、
  健康检查状态/告警文件是否存在）。文件缺失或不可读时如实返回
  `unavailable`，不编造。不返回文件名、校验和、告警原文或密钥；
  机外复制与 webhook 送达不在此证明范围内。

状态文件路径可用 `OPS_BACKUP_MANIFEST_PATH`、`OPS_RESTORE_DRILL_PATH`、
`OPS_HEALTH_STATE_PATH`、`OPS_ALERT_ACTIVE_PATH` 覆盖，默认指向试用机
运维脚本的既有位置。

## 日志

- 访问日志只写路由模板，不写原始路径/查询串；团购跳转不写访问日志。
- 客户端 IP 脱敏：IPv4 只留 /24、IPv6 只留 /48。
- 达到慢阈值的请求日志行以 `[SLOW]` 标记。
- GORM 日志参数化（不落绑定值），慢 SQL 阈值 500ms。
- panic 由 Recovery 转 500 并计入指标（日志中间件在 Recovery 外层）。

## 边界

这是单机进程内指标：多实例不聚合、重启清零、无历史曲线。需要跨机聚合、
长期保留或告警规则时再评估外部监控，不提前引入。
