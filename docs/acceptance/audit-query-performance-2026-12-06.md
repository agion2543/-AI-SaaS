# 审计与高频查询性能复核验收（2026-12-06）

基线：`dev/mainline` ee876a6。未改 UI，未合并 main。

## 复核发现与修复

1. **审计日志无时间过滤**：`AuditService.List` 只有 action/actor_type/target_type/review_status/merchant_id/keyword 过滤，排序 `created_at desc, id desc` 无对应索引。新增 `start_date`/`end_date`（YYYY-MM-DD，本地时区，end 含当天、内部转 `[start, end+1天)`），非法格式与 end 早于 start 返回 400；分页仍由 `NormalizePage` 钳制（page_size 上限 100）。
2. **顾客沉睡筛选全量拉取**：商家顾客列表按沉睡档过滤时把全部档案拉回 Go 过滤分页；经营看板沉睡分层同样全量扫描。沉睡档边界是北京时间自然日区间，现下推 SQL（`applyDormantTierFilter`），计数、抽样（最近 10 个打码手机号）、分页都在数据库完成。区间与 Go 派生 `dormantTierForPaidAt` 的等价性有边界测试（-1..120 天 × 3 个时点）。
3. **超管顾客 status 全量拉取**：`status` 实为物化列 `last_status`，现下推 SQL；只有派生的 `ai_tag` 过滤仍走 Go 过滤（已在代码注释标明）。
4. **券统计多次 COUNT**：分享统计与券管理统计原为每状态一次 COUNT（共 11 次），合并为单次 `GROUP BY status`。
5. **订单/券列表 N+1 复核**：商家订单列表的桌号富化、券列表的来源订单富化均为批量 IN 查询，无逐行查询，未改。

## schema v24（query indexes）

只追加十个复合索引，不新增表/列：

- `audit_logs`：`(created_at,id)`、`(merchant_id,created_at,id)`、`(action,created_at,id)`、`(review_status,created_at,id)`
- `orders`：`(merchant_id,order_type,status,id)`、`(merchant_id,order_type,paid_at)`
- `referral_coupons`：`(merchant_id,status,id)`、`(store_id,owner_phone,status)`
- `customer_profiles`：`(merchant_id,last_paid_at)`
- `payment_records`：`(order_id,status)`

指纹校验：v23 历史指纹通过排除这十个索引复算（`schemaFingerprintExcludingIndexes`），旧版本指纹算法不变。

## 验证

- 新增测试：审计时间范围过滤（闭开区间、开边）、沉睡区间等价性、v24 定义 checksum 钉住与 MySQL 迁移用例（需隔离 MySQL，本机未实跑时按既有规则跳过）。
- Go vet + 全量测试、JS 全量测试、Vite build：见提交记录。
- 部署后试用机 schema 迁移至 v24，health/ready 与三端登录页核对：见提交记录。

## 未验证

- 真实大表量级下的执行计划（EXPLAIN）未在生产数据上验证；索引按查询形状设计，试用机数据量小。
- `ai_tag` 过滤仍全量拉取（派生标签），商家量大时需再评估。
- 关键词 LIKE `%kw%`（审计 detail、订单 items、券标题）无法走索引，属既有行为，未改。
