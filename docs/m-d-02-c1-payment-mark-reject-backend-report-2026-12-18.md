# M-D-02-C1 付款标记驳回后端实施报告（2026-12-18）

基线：`dev/mainline` `506e7b2c3590b43513c7e7a5a6a7734cbc9a444b`（M-D-02-B 冻结），`main` `315b80ff3f0612c0bf22287914e90ebb2a5c7b76` 未合并、未部署。未启动 C2/C3/02-D，未改前端，未改 P0 资金关单门禁本体、02-A、02-B，未实施合规清理或历史回填。

## 实施内容（白名单内）

- v28 迁移 `internal/schema/v28_payment_mark_events.go`：只追加事件表 `order_payment_mark_events`（唯一键 `(order_id,cycle,event_type)`、FK RESTRICT、CHECK 约束、无 `updated_at`），订单三列投影 `payment_mark_previous_status`/`payment_mark_deadline_at`/`payment_mark_cycle`（单调水位）与过期复合索引。版本串 `schema-v28-payment-mark-events-20261218`，校验和钉死；新装经 `ApplyLatest` 逐级链、v27 升级走同一份定义，迁移锁、源指纹、账本 `applying→applied`、已是 v28 返回 already、中途失败 fail-closed 人工核查，无 down 迁移，历史不回填。
- `internal/bootstrap/app.go` 仅 AutoMigrate 清单加事件模型一行：启动不执行受管迁移，`DB_AUTO_MIGRATE` 默认关且非开发环境配置层拒绝，生产不经 bootstrap 建表，不存在第二套 schema 定义，正式路径仍 `cmd/schema-migrate → ApplyLatest`；AutoMigrate 建表形态不等于受管 v28。
- 顾客标记改订单行锁事务：cycle+1、写 `marked` 事件与投影、重复标记幂等、已有成功/处理中/未知支付或退款事实时拒绝标记。
- 商家驳回端点双前缀 `PUT /orders/:id/reject-payment-mark {reason_code, reason_note}`，基础版与店员白名单与确认收款同档；恢复来源状态，pending 来源重给 10 分钟窗口，不写 PaidAt/支付/退款记录，不释放券与桌台，重复驳回幂等，审计同事务（数值白名单加 `payment_mark_cycle`/`payment_mark_event_id`，自由文本仍丢弃）。
- pending 受限确认：不放宽白名单，行锁内当前周期恰为 `[marked,rejected]` 且商家三方、来源、迁移、金额、deadline、merchant_qr、无退款/未核实支付事实全一致才可确认；仅凭投影拒绝。confirmed 事件覆盖 payment_confirming 正常确认、pending 受限确认、submitted/preparing 驳回后直接确认；cycle=0 从未标记与存量 payment_confirming 不写事件、不伪造历史、走原确认出口；畸形链 fail-closed。事件、PaymentRecord、订单、审计、券核销同事务。
- 过期五类入口（worker、查单/重试/回调内联、桌台重开与清台）统一 deadline 优先（`payment_mark_deadline_at` 非空优先，否则 CreatedAt+10 分钟）与共享资金守卫；资金不明或链畸形跳过关闭留待人工，回调成功强制 `paid_review_required`，重试返回资金待核实错误。
- 两条取消路径（顾客取消、通用取消）加同一共享资金守卫与行锁，通用取消补 `paid_at IS NULL`；资金不明拒绝且券/桌台不释放，正常未付款取消不变；不调用不修改 P0 门禁。
- reason_note 不设订单投影列，当前原因由后端按当前 cycle 派生（`CurrentPaymentMarkRejection`），旧 cycle 原因自动退出，异常安全降级；C1 不新增前端可见字段（三列 `json:"-"`）。

## 测试证据（本地）

- 新增 `TestPaymentMark*` 9 项（pending 驳回/受限确认、第二周期旧驳回不授权、submitted/preparing 恢复、正常确认与存量与普通 pending、驳回守卫、取消守卫、驳回窗口过期、资金不明阻断过期、并发驳回/确认一致性）全过，`-count=3` 稳定。并发测试在 SQLite 下以单连接模拟行锁串行，MySQL 真实并发仍待部署前验证。
- `internal/router` 全包通过（含店员可驳回本商家订单、跨商家驳回拒绝）。
- `go build ./...`、`go vet ./...` 通过；前端 `npm run build` 通过（仅既有 chunk 体积警告）。
- 扩围授权后全仓 `go test ./...` 全绿（全部包 ok）。

## 测试白名单扩围（ChatGPT 已批准，8 行机械更新）

以下 8 个既有测试文件经扩围授权各改一行，未改 Fatalf 文案及其他断言：

1. `internal/service/order_boundary_test.go`：测试 helper AutoMigrate 清单加一行 `&model.OrderPaymentMarkEvent{}`，修复 7 项既有测试缺事件表失败。
2. `internal/schema/v21_login_lock_test.go`、`v22_coupon_lock_channel_test.go`、`v23_analytics_dedupe_test.go`、`v24_query_indexes_test.go`、`v25_dynamic_payment_test.go`、`v26_platform_matrix_test.go`、`v27_suggestion_action_test.go`：各一行 `LatestVersion` 断言更新为 `PaymentMarkEventsV28Version`。

扩围 diff 已核对恰为 8 个文件、8 行授权修改；复跑全仓测试全绿。

## 部署前验证清单（未完成）

- 存量 `payment_confirming`（cycle=0）数量/年龄/卡住时长统计，逐单核实真实付款并先确认到账，无法核实者定人工方案（责任人/时限/证据，不得批量关单或确认），低峰部署；安全拒绝不等于存量已解决。
- MySQL 新装与 v27 升级指纹一致、重复执行 already、applying 残留 fail-closed（集成测试已更新表数 61 与 v28 账本/列断言，本地无 MySQL 未跑；既有 Local 基线红——建议列数等陈旧断言——未借机修复）。
- MySQL 真实并发（驳回/确认/标记/过期/取消）、真实收款码到账时序、真机 H5。
- reason_note 个人信息单列脱敏登记为部署前合规待办，C1 未实施。
- 过期阻断单目前仅日志计数、无可见告警面，登记后续批次。

下一步动作：提交推送 `dev/mainline` 后暂停等待 ChatGPT 独立验收，不合并 main、不部署、不启动 C2/C3/02-D。
