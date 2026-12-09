# 试用机备份、恢复演练与健康监控

适用：腾讯云试用机内部验收（systemd + Nginx + MySQL），不接真实收款/短信。

## 已落地

- `shangqing-backup.timer`：每日 03:17 以写入暂停方式（停应用 + `super_read_only` 屏障 + 全程复核，失效保护 transient timer 与看门狗兜底恢复，存在非终态旧批次时新备份拒绝进入暂停）生成 age 加密数据库备份和 uploads 加密归档，保留 14 天且至少保留最新一份，文件权限 600；生成 manifest v2（批次、一致性、期望行数、schema 账本/表/触发器摘要、uploads 聚合清单，不含私钥/凭据），manifest 最终文件名出现为唯一提交点，latest 原子切换。备份期间应用短暂停机，健康检查会告警，属预期噪声。
- `shangqing-restore-drill.timer`：每周日 04:17 按 latest manifest 演练（无机外锚，最高 `incomplete`，只是结构健康检查）；带锚人工演练用 `--manifest` + `--manifest-sha256`（机外独立保存的 manifest 摘要）。`passed` 要求 manifest v2、锚一致、密文 SHA/大小、解密导入、schema 摘要、关键表期望行数、孤儿为零、跨租户计数相等、uploads 聚合三方相等、清理复查全部通过；旧 v1 最高 `incomplete`，清理失败强制 `failed`。dump 只以一次性受限用户（仅本演练库授权）导入，manifest 与密文先快照到私有目录再校验解密，uploads 解压有展开上限且先与 manifest 比对；定时无锚演练退出码 3（`incomplete`）为预期结果，unit 以 `SuccessExitStatus=3` 接受。结果三态 `failed`/`incomplete`/`passed` 写入 `restore-drill.log` 与 `restore-drill-latest.txt`，开始即覆盖旧记录。
- `shangqing-healthcheck.timer`：每 5 分钟检查 `/health`、`/ready`、后端/Nginx/MySQL、磁盘 85% 阈值、备份 36 小时新鲜度。失败与恢复写入本机 `/var/lib/shangqing-ops/alert.log` 和 journal，`ALERT` 文件保留当前失败；同一失败签名不重复写日志、不重复发 webhook，签名变化或恢复才再记一条。
- 可选告警：在服务器 `/etc/shangqing-ops.env`（600）设置 `ALERT_WEBHOOK_URL` 后，失败签名变化和恢复各发一条。日志明确标注 `webhook=not_configured`（未配置，不算外部告警）、`sent` 或 `send_failed`；配置了地址不等于送达，须实测接收端收到。

## 机外保管步骤（脚本不自动上传）

1. 每次备份后，把 `.sql.age`、`uploads-*.tar.age`、对应 `.sha256` 与 `backup-manifest-*.txt` 一起复制到机外位置（另一台主机、对象存储或离线介质）；不要传到未经批准的第三方。
2. 在机外侧按清单重新计算 SHA-256 并核对字节数，并把 manifest 自身的 SHA-256 记在与备份文件分离的位置（密码管理器或离线记录）作为信任锚；同目录 SHA 校验只防意外损坏，不防整套替换。复制或核对失败按备份失败处理。
3. age identity 私钥单独离线保管，不与机外备份同位置/同账号；`AES_SECRET`、JWT 与数据库凭据另行保存在密码管理器或离线介质，不随备份存放。
4. 定期从机外副本取回一份，在隔离环境解密导入并记录演练结果；只验证本机最新备份不等于机外副本可用。

## 边界

- 备份和 age identity 都在试用机时，只能防备份文件被单独拿走，不能防整机攻陷或实例释放。接真实商家前必须完成上面的机外保管。
- 每日备份 RPO 为 24 小时；验收期可接受，正式试点前需按数据重要性重新定。
- 带锚 `passed` 证明该批次数据库与 uploads 可完整恢复到隔离环境，不等于完整业务恢复或异地容灾；无锚定时演练最高 `incomplete`，不得称为完整恢复证明。脚本代码层已用合成环境测试，真实服务器环境（systemd transient timer、MySQL 只读屏障、python3）仍须实测后才可讨论解除部署阻断。
- 订单提醒为页面打开时轮询加切回前台/联网/聚焦立即补拉，不是系统推送；关闭页面仍可能漏提醒。
- 小票为浏览器打印，打印前校验核对码、桌号（桌台订单）、商品与金额完整性；热敏/云打印真机尚未验证，不作已验证承诺。
