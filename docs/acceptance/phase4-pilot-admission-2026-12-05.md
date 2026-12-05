# Phase4 试点准入复核验收（2026-12-05）

基线：dev/mainline 1146022。代码/文档提交 `19298b7` 已推送并部署腾讯云试用机，
未合并 main，未改 UI 视觉。

## 交付
- `docs/pilot-admission-checklist.md`：技术/产品/商业三类门槛逐项核对。
  结论：内部验收可继续；1–2 家受控试点须先完成四项人工动作（机外备份、告警实测
  或书面记录、真机五项回报、与商家书面确认边界）；公开收费未准入，商业类全部未验证。
- `docs/pilot-issue-tracking.md`：记录格式（编号/现象/影响/分类/负责人/状态/修复版本/
  商家复测）、分级时限、每周复盘指标。
- `docs/merchant-pilot-guide.md`：首次配置四项必须（门店/商品/桌码/收款审核）与
  自测一单流程、日常节奏、九类常见故障处理、边界明示。
- 恢复演练脚本新增 `duration_seconds` 记录（日志与 latest 文件），合成测试同步断言。
- 桌台试点一页纸过时版本口径已修正为指针；文档索引已挂三份新文档。

## 复核结论（未改代码的部分）
- 生产迁移：受管 v1→v23 支持矩阵与 fail-closed 行为与文档一致，部署迁移 no-op 验证。
- 备份/恢复/回滚：预案在 `production-runbook.md` 第 5 节完整；缺口仍是机外复制未执行、
  age 私钥同机、webhook 未配置，均已列入准入清单「试点前必须」，不假装完成。
- 商家首次配置：快速开通清单按真实配置判定，与指南四项一致。

## 验证
- Go vet + 全量测试通过；JS 292/292；Vite build 成功（仅既有大 chunk 警告）；
  `scripts/test-trial-ops.sh` 合成测试通过。
- 试用机恢复演练重跑：passed，备份 `saas_billing-20261205-211331.sql.age`，
  tables=55 merchants=4 orders=25，`duration_seconds=5`，隔离演练库已删除。
  只证明本机最新备份可导入，不等于机外副本或异地容灾。
- 部署后三服务与三 timer active；/health、/ready、商家移动登录、顾客门店、
  超管登录、商家 PC 登录均 200；schema v23。
