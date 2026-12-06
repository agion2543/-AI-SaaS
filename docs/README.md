# 商擎文档索引

本索引汇总仓库内工程、方向、验收、迭代记录与宣传材料。2026-12-03 从本地工作区精选导入 30 份方向、验收、功能小结和抖音文案/截图清单；截图二进制、个人记忆、账号隐私、令牌和临时验收数据未进仓库。历史小结是当时快照，若与当前代码或较新文档冲突，以当前代码和较新文档为准。

## 当前工程与运行

- [生产部署说明](production-deploy.md)
- [生产上线与日常巡检手册](production-runbook.md)
- [数据库迁移现状与安全边界](database-migration-status.md)
- [本地离线回归基线](local-regression.md)
- [本地数据库生命周期验证](local-schema-lifecycle-validation.md)
- [API Overview](api-overview.md)
- [指标字典（数据口径基准）](metrics-dictionary.md)
- [可观测性（轻量运行状态）](observability.md)
- [数据质量检查（只读）](data-quality.md)
- [管理员权限与超管恢复](admin-access-control.md)
- [AI 经营模块：当前状态与后续接入步骤](ai-provider-setup.md)
- [团购入口自动审核规则与异常处理（v1）](group-buy-auto-review.md)
- [个人信息与数据保留策略（产品默认）](privacy-data-retention.md)
- [密钥清单与轮换预案](secrets-and-rotation.md)
- [商家订阅权益与到期访问规则草案](merchant-subscription-entitlement-policy-draft.md)
- [AI-SaaS 安全审计清单（2026-11-28）](security-audit-2026-11-28.md)
- [真实样本与上线环境验证清单](REAL_VALIDATION_CHECKLIST.md)
- [本地生活商家 AI 运营 SaaS 项目接手说明](PROJECT_HANDOFF_2026-06-04.md)

## 产品与技术方向

- [商家自助注册基础免费版（2026-12-04）](direction/free-basic-plan-2026-12-04.md)
- [超管手机登录 + 按人设权限 + 真短信 方案](direction/admin-login-permissions-proposal-2026-12-02.md)
- [抖音收银系统帖子评论分析：对商擎定位与可行性的启示](direction/douyin-cashier-comments-analysis-2026-12-03.md)
- [AI-SaaS 优化方向 v2026-12-01](direction/optimization-direction-2026-12-01.md)
- [AI-SaaS 迭代路线（2026-11-27）](direction/priority-roadmap-2026-11-27.md)
- [产品方向 v2（2026-11-27）](direction/product-direction-v2-2026-11-27.md)
- [商擎产品与服务器方向整理](direction/product-server-direction-2026-12-03.md)
- [商擎服务器、备案合规与短信方案](direction/server-compliance-sms-roadmap-2026-12-03.md)
- [AI-SaaS UI 大改设计规范（草稿）v1.0](direction/ui-design-spec-2026-11-28.md)

## 验收与试点

- [真实商家试点准入门槛清单](pilot-admission-checklist.md)
- [试点问题追踪机制](pilot-issue-tracking.md)
- [试点商家首次配置与故障处理说明](merchant-pilot-guide.md)
- [商擎桌台试点验收一页纸（2026-12-03）](acceptance/table-pilot-acceptance-2026-12-03.md)
- [腾讯云 0 元试用：领取前核对与部署预检（2026-12-03）](acceptance/tencent-trial-checklist-2026-12-03.md)
- [两台手机扫码验收清单（真实验收记录用）](acceptance/two-phone-acceptance-checklist.md)
- [审计与高频查询性能复核验收（2026-12-06）](acceptance/audit-query-performance-2026-12-06.md)

## 功能迭代记录

- [成本中心补完小结（2026-11-28）](history/cost-center-summary-2026-11-28.md)
- [商擎订阅到期只读范围审计（2026-12-03）](history/expired-readonly-audit-2026-12-03.md)
- [商擎订阅到期只读白名单修复小结（2026-12-03）](history/expired-readonly-fix-summary-2026-12-03.md)
- [到期只读体验一致性优化小结（2026-12-03）](history/expired-readonly-ux-summary-2026-12-03.md)
- [商家登录页表单顺序修复小结（2026-11-28）](history/login-layout-fix-2026-11-28.md)
- [轻量级会员/顾客列表执行小结（2026-11-29）](history/member-list-2026-11-29.md)
- [商家端导出去除顾客标识小结（2026-12-03）](history/merchant-export-privacy-summary-2026-12-03.md)
- [商家全局待处理订单提醒小结（2026-12-03）](history/merchant-order-alert-summary-2026-12-03.md)
- [订阅下单 MySQL bug 修复小结（2026-11-28）](history/subscription-bugfix-2026-11-28.md)
- [商擎桌台看板“就餐中加菜”小结（2026-12-03）](history/table-add-dishes-summary-2026-12-03.md)
- [商擎桌台看板 MVP 小结（2026-12-03）](history/table-board-mvp-summary-2026-12-03.md)
- [UI 改页 Phase 1-3 第 1 批执行小结（2026-11-29）](history/ui-phase1-3-summary-2026-11-29.md)
- [商擎演示与试点可见缺陷清理小结（2026-12-03）](history/visible-defects-summary-2026-12-03.md)

## 宣传文案与截图清单

- [AI经营与效果展示宣传文案](marketing/douyin-ai-copy-2026-12-03.md)
- [AI 经营与效果展示截图清单](marketing/douyin-ai-showcase-screenshot-manifest-2026-12-03.md)
- [抖音个人开发记录：最终发布包](marketing/douyin-final-post-2026-12-03.md)
- [商擎抖音文案 v2：方向调整 + 真实界面](marketing/douyin-launch-copy-2026-12-03.md)
- [抖音展示截图：电脑商家端为主 + 顾客 H5](marketing/douyin-launch-pc-screenshot-manifest-2026-12-03.md)
- [抖音首发真实界面截图素材](marketing/douyin-launch-screenshot-manifest-2026-12-03.md)
