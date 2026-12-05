# Phase1 核心加固复核验收（2026-12-05）

基线：dev/mainline 629b0f6 → c025f00。未改 UI，未合并 main。

## 修复的真问题
1. 曝光/订阅页埋点去重竞态：原为先查 audit_logs 再写，并发重复可双写。
   schema v23 新增 `merchant_analytics_dedupe`（主键=商家:事件:来源:北京时间日），
   埋点在同一事务内原子插入去重行（ON CONFLICT DO NOTHING），仅插入成功才写审计行。
2. 财务对账净额不一致：日净额与周期净额原逐层取 0 下限，退款跨期时日净额合计≠周期净额。
   改为真实净额（可为负），定义文案同步。

## 新增负向测试
- 并发 16 路重复曝光只落 1 条审计 + 1 条去重行（SQLite 串行化写者，生产原子性靠 MySQL 主键）。
- 订单非法转换矩阵：pending/accepted/completed/closed × 接单/完成/取消/确认收款，全部拒绝且状态不变；跨租户四动作拒绝。
- 店员跨租户订单 accept/confirm-payment/complete/close 全部非 200 且订单不变（既有店员白名单/跨租户停用测试保留）。
- 对账负净额：退款期无实收时净额为负、日合计=周期净额；非 success 退款不计。

## 验证
- Go vet + 全量测试全包通过；JS 292/292；Vite build 成功（仅既有大 chunk 警告）。
- MySQL 集成迁移测试（v22→v23）需隔离 MySQL，本机未实跑；试用机已真实迁移至 v23（账本 applied、去重表存在），三服务 active，health/ready/商家移动/顾客门店/超管/商家 PC 均 200。迁移前备份在服务器 /root/backup-pre-v23-c025f00.sql.gz（600）。
