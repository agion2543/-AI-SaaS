# 依赖审计、机外备份与告警实测（2026-12-08）

## 前端依赖审计

- OSV 批量查询分批完成：`web/package-lock.json` 去重 145 条（含传递依赖）全部查完，查询时无 OSV 记录命中当前锁定版本。整批一次查询曾超时，改 15/5 条分批后补齐。
- `npm audit` 同日重试仍被 registry 403 `policy_denied` 拦截，未跑通。
- 口径：OSV 无命中不等于无漏洞保证，不对外宣称无漏洞。

## 机外备份

- 2026-12-08 17:34 手动触发试用机备份服务，生成 `saas_billing-20261208-173411.sql.age`（210276 字节）与 `uploads-saas_billing-20261208-173411.tar.age`（10440 字节）。
- 密文、`.sha256` sidecar 与 manifest 已复制到本机 workspace 机外目录（权限 700/600，不含明文密钥、不含 age identity）。
- 机外侧重算 SHA-256 与 manifest 一致：数据库密文 `acaf0236…aafc`，uploads 密文 `836ff59d…345c5b1`（完整值见 manifest）。sidecar 内为服务器绝对路径，机外校验以 manifest 对照为准。
- 边界：age identity 仍只在试用机，未离线单独保管；整机丢失时密文在、但无 identity 不能解密。接真实商家前必须把 identity 单独离线保管，且不要与机外备份同位置。
- 最近恢复演练：2026-12-06 通过（56 表、4 商家、25 订单，隔离库已删）；下一次 timer 2026-12-13。

## 告警实测

- `/etc/shangqing-ops.env`（600）未配置 `ALERT_WEBHOOK_URL`，外部告警仍未通，需人工提供 webhook 地址后写入并实测接收端收到。
- 本机告警链路已隔离实测：临时状态目录 + 不可达健康地址触发 `ALERT … webhook=not_configured`（exit 1），恢复后 `RECOVERED … webhook=not_configured`（exit 0），日志落盘正确，临时目录已清理，未影响生产状态。
- 三个 timer 均 active：健康检查每 5 分钟、每日备份、每周恢复演练；实测时 health/ready 与商家移动/PC 登录、顾客门店、超管登录均 200，三服务 active。

## 基础运营巡检

- Go vet 与全量测试通过，前端 413 项测试通过；本批无代码改动、无需部署，`main` 未合并。
