# 试用机备份、恢复演练与健康监控

适用：腾讯云试用机内部验收（systemd + Nginx + MySQL），不接真实收款/短信。

## 已落地

- `shangqing-backup.timer`：每日 03:17 生成 age 加密数据库备份和 uploads 加密归档，保留 14 天且至少保留最新一份，文件权限 600；同时生成 `backup-manifest-*.txt` 与 `backup-manifest-latest.txt` 清单（文件名、字节数、SHA-256、创建时间，不含私钥/凭据），可与密文一起导出核对。
- `shangqing-restore-drill.timer`：每周日 04:17 解密最新备份，导入隔离临时库，校验表数、商家数、订单数后删除临时库；结果追加写入 `/var/lib/shangqing-ops/restore-drill.log`，最新一次写入 `restore-drill-latest.txt`（含通过/失败、备份名、耗时 `duration_seconds` 与计数），可导出核对。
- `shangqing-healthcheck.timer`：每 5 分钟检查 `/health`、`/ready`、后端/Nginx/MySQL、磁盘 85% 阈值、备份 36 小时新鲜度。失败与恢复写入本机 `/var/lib/shangqing-ops/alert.log` 和 journal，`ALERT` 文件保留当前失败；同一失败签名不重复写日志、不重复发 webhook，签名变化或恢复才再记一条。
- 可选告警：在服务器 `/etc/shangqing-ops.env`（600）设置 `ALERT_WEBHOOK_URL` 后，失败签名变化和恢复各发一条。日志明确标注 `webhook=not_configured`（未配置，不算外部告警）、`sent` 或 `send_failed`；配置了地址不等于送达，须实测接收端收到。

## 机外保管步骤（脚本不自动上传）

1. 每次备份后，把 `.sql.age`、`uploads-*.tar.age`、对应 `.sha256` 与 `backup-manifest-*.txt` 一起复制到机外位置（另一台主机、对象存储或离线介质）；不要传到未经批准的第三方。
2. 在机外侧按清单重新计算 SHA-256 并核对字节数，确认一致后再计入保留窗口；复制或核对失败按备份失败处理。
3. age identity 私钥单独离线保管，不与机外备份同位置/同账号；`AES_SECRET`、JWT 与数据库凭据另行保存在密码管理器或离线介质，不随备份存放。
4. 定期从机外副本取回一份，在隔离环境解密导入并记录演练结果；只验证本机最新备份不等于机外副本可用。

## 边界

- 备份和 age identity 都在试用机时，只能防备份文件被单独拿走，不能防整机攻陷或实例释放。接真实商家前必须完成上面的机外保管。
- 每日备份 RPO 为 24 小时；验收期可接受，正式试点前需按数据重要性重新定。
- 恢复演练只证明最新加密备份能导入隔离库并读到核心表计数，不等于完整业务恢复或异地容灾。
- 订单提醒为页面打开时轮询加切回前台/联网/聚焦立即补拉，不是系统推送；关闭页面仍可能漏提醒。
- 小票为浏览器打印，打印前校验核对码、桌号（桌台订单）、商品与金额完整性；热敏/云打印真机尚未验证，不作已验证承诺。
