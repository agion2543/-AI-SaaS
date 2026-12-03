# 订阅下单 MySQL bug 修复小结（2026-11-28）

## 根因（一句话）

`CreateSubscriptionOrder` 建订阅订单时没给 `Items` 赋值，GORM 向 MySQL 的 JSON 列 `orders.items` 写空字符串，MySQL 拒绝写入（Error 3140）；SQLite 对 JSON 列不校验，所以现有单测全过，只有 MySQL 全新安装会触发。

## 改了什么（dev/mainline，提交 1d62e5b，已推到 GitHub）

1. `internal/service/merchant_service.go`（1 处，+6 行）：`CreateSubscriptionOrder` 构造 `model.Order` 时加 `Items: "[]"`，并写了注释说明原因。
   - 依据：订阅订单本身没有商品明细，空数组是最保守的合法值；代码里已有先例——`ConfirmMerchantSubscriptionPayment`（`internal/service/order_service.go:1026-1027`）在保存订阅订单前就把空 `Items` 归一化为 `"[]"`；顾客下单链路也是把明细 marshal 成 JSON 数组字符串；`parseOrderItems` 与各处 `json.Unmarshal` 对 `"[]"` 都能正常处理。
2. `internal/service/subscription_order_mysql_integration_test.go`（新增）：`TestMySQLSubscriptionOrderCreatesValidItemsJSON`，MySQL 8.0.46 集成测试。
   - 无 `MYSQL_SUBSCRIPTION_ORDER_IT_DSN` 时跳过；DSN 安全检查与退款集成测试同款（只认 `/tmp/cue-subscription-order-mysql-*` 下的 Unix socket、只认 `cue_subscription_order_it_*` 前缀的库、校验版本 8.0.46 与 `@@skip_networking=1`）。
   - 断言三点：建单不报错；`orders.items` 列在 MySQL 上确实是 JSON 类型（否则测不到这个约束）；存入的值是 `"[]"` 且能解析为空数组。
   - 测试工具 `~/.cache/mysql-it/run-it.sh`（仓库外）新增 `subscription` 组，跑法：`bash run-it.sh subscription`。

## 验证（全部实跑，HEAD 1d62e5b）

| 检查 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./...` | 通过 |
| `go test ./...`（非 MySQL） | **328 通过 / 25 跳过 / 0 失败**（25 个跳过里多出的 1 个就是新增的 MySQL 测试，无 DSN 时跳过；P3 时是 24 个） |
| JS 测试（`node --test`） | **122 通过 / 0 失败** |
| 新增 MySQL 集成测试，修前 | **失败**，日志确认 `Error 3140 (22032): Invalid JSON text: "The document is empty." at position 0 in value for column 'orders.items'` |
| 新增 MySQL 集成测试，修后 | **通过**（2.28s，一次性 MySQL 8.0.46，跑完已停服清库，无残留） |

## 推送

已推到 GitHub：`dev/mainline` 由 f5ec830 → 1d62e5b，本地 0 提交领先。推送中途又遇到一次机器更换，`/root/.ssh/config` 与 `/root/.ssh/known_hosts` 再次被清掉（第三次），已按 AGENTS.md 的办法重建（配置 + 从 api.github.com/meta 取主机密钥），`ssh -T` 认证通过后推送成功。

## 相邻问题（本次按范围未修，留给后续）

- `CreateOrder`（用户会员订单，`internal/service/order_service.go:144`）同样构造 `model.Order` 时不设 `Items`，是同一个根因的潜伏问题——会员订单也没有商品明细，在 MySQL 全新安装上会报同样的 3140。建议下一轮用同一修法（`Items: "[]"`）处理，最好顺带补一个同款 MySQL 集成测试。
- 其余两处建单都已设 `Items` 为 JSON 数组字符串，无此问题：顾客下单（`order_service.go:267`）、桌台下单（`table_ordering.go:571`）。
- 截图验收时发现的另一点（未动）：商家 AI 文案类接口在无模型 key 时直接返回 503（无模板兜底），只有经营看板的内容脚本走模板兜底；与本次 bug 无关，记在这里。
