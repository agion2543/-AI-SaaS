# 试用机备份、恢复演练与健康监控

适用：腾讯云试用机内部验收（systemd + Nginx + MySQL），不接真实收款/短信。

## 已落地

- `shangqing-backup.timer`：每日 03:17 生成 age 加密数据库备份和 uploads 加密归档，保留 14 天且至少保留最新一份，文件权限 600。
- `shangqing-restore-drill.timer`：每周日 04:17 解密最新备份，导入隔离临时库，校验表数、商家数、订单数后删除临时库。
- `shangqing-healthcheck.timer`：每 5 分钟检查 `/health`、`/ready`、后端/Nginx/MySQL、磁盘 85% 阈值、备份 36 小时新鲜度；状态变化写入 journal 和 `/var/lib/shangqing-ops/ALERT`。
- 可选告警：在服务器 `/etc/shangqing-ops.env`（600）设置 `ALERT_WEBHOOK_URL` 后，失败和恢复各发一条纯文本状态消息。未设置时只有本机日志，不算外部告警。
- 日志脱敏：GORM 只记警告/错误且 SQL 参数化；Gin 默认 release；Nginx 访问日志不记 URI、query、Referer、UA，健康探针不记访问日志。

## 边界

- 备份和 age identity 都在试用机时，只能防备份文件被单独拿走，不能防整机攻陷或实例释放。接真实商家前必须把 identity 和备份定期拉到机外离线保管，并单独备份 `AES_SECRET` 等恢复必需配置。
- 每日备份 RPO 为 24 小时；验收期可接受，正式试点前需按数据重要性重新定。
- 恢复演练只证明最新加密备份能导入隔离库并读到核心表计数，不等于完整业务恢复或异地容灾。
