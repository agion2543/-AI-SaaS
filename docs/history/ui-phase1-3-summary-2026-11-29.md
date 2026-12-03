# UI 改页 Phase 1-3 第 1 批执行小结（2026-11-29）

开发主线 `dev/mainline`，本次 4 个提交，**未推送**（按任务书，留待验证工人统一推送）：

- `0632812` feat(ui-phase1-3): split system config into 3 sub-pages
- `94d4f9e` feat(ui-phase1-3): split subscription revenue into 3 sub-pages
- `25557e9` feat(ui-phase1-3): extract order anomalies into standalone page
- `db4f7df` fix(ui-phase1-3): restore missing template bindings after split

工作树干净，HEAD `db4f7df`（基线 `4b6e0e4`）。

## 1. 系统配置 A13 拆 3 子页

### 附录待核实第 5 项：区段完整清单（逐项列出后分，非编答案）

原 `SystemView.vue`（1427 行）按模板顺序共 13 个区段：

| # | 区段 | 内容 | 去向 |
|---|---|---|---|
| 1 | PageHero「运营健康中心」+ 全局状态 tag + 「重新检查」 | 健康中心页头 | 巡检与备份 |
| 2 | 健康摘要 health-summary | 当前系统状态 / 风险板块 / 需优先处理 / 配置检查（4 卡） | 巡检与备份 |
| 3 | 巡检通道 patrol-lanes | 交易闭环 / 商家运营 / 资金与收款 / 上线配置（4 通道，跳业务页） | 巡检与备份 |
| 4 | DataPanel「今日优先处理」 | 运行风险 + 配置风险合并清单，前 8 项 | 巡检与备份 |
| 5 | DataPanel「运行风险巡检」 | health_sections 卡片 | 巡检与备份 |
| 6 | DataPanel「上线与系统配置检查」 | checks 卡片 | 巡检与备份 |
| 7 | DataPanel「后续优化方向」 | 支付收款 / 部署迁移 / 商用补齐 3 张卡 | 巡检与备份（巡检结论的后续事项，非站点配置） |
| 8 | DataPanel「生产配置修复向导」 | 按 checks 的 el-collapse 修复步骤 | 巡检与备份 |
| 9 | DataPanel「数据库备份脚本入口」 | 生产上线手册 / PowerShell 备份 / Shell 备份 3 张卡 | 巡检与备份 |
| 10 | DataPanel「AI 经营模块管理（框架预留）」 | 未接入警示 + 4 个预留模块 + 开放前置顺序 | AI 模块（单独一页，纯静态） |
| 11 | DataPanel「系统配置」 | 站点名称 / 收款策略说明 / 备案信息 / 支付宝收款码 / 微信收款码 / 订阅收款状态 / 订阅收款说明 / 公告设置 + 保存配置 | 系统配置 |
| 12 | DataPanel「商家维护公告」 | 发布状态 / 标题 / 维护起止 / 预期影响 / 准备事项 + 保存公告 | 系统配置（配置类表单） |
| 13 | el-dialog 处理步骤弹窗 | 供 6/8 调用 | 巡检与备份 |

路由：`/admin/system` → 重定向 `/admin/system/config`；子页 `/admin/system/config`、`/admin/system/patrol`、`/admin/system/ai`。

注意：`loadAIStatus` / `saveAIPolicy` / `selectAIPreset` / `aiPolicyForm` / `aiStatus` / `aiUsage` 在原页模板中未被使用（onMounted 只调 loadConfigs / loadSecurityCheck / loadMaintenanceNotice；AI 面板是纯静态预留内容）——原样保留在 `useSystemConfig.js` 中，未删除、未改行为。`copyText` / `formatMoney` 同样原模板未用，原样保留。

## 2. 订阅营收 A8 拆 3 子页

- 待确认收款 `/admin/subscriptions/pending`：页头指标卡（待确认收款 / 已过期未付款笔数 / 人工核验记录）+ 口径提示 + 刚开通横幅 + 3 步流程卡 + 筛选 + 待确认表 + 已过期未付款表 + 人工核验表 + 人工复核弹窗。**待确认表操作列 250px → 160px（实测 160px）**；已过期表操作列 220px 按任务书只动待确认表，未动。
- 收入记录 `/admin/subscriptions/income`：指标卡（已确认订阅收入 / 订阅中商家 / 订阅订单数）+ 筛选 + 已确认收入表 + 订阅订单明细表。
- 到期与续费 `/admin/subscriptions/expiring`：指标卡（7 天内到期 / 订阅中商家）+ 即将到期商家表。
- 路由：`/admin/subscriptions` → 重定向 `/admin/subscriptions/pending`（重定向保留 query，订单页「去确认」带 `?status=pending&keyword=订单号` 落到待确认页已验证）。
- 快速筛选条（summary-strip）随拆页取消，导航改为左侧菜单子页；`quickFilters` 计算仍保留在 composable 中，未删除。

## 3. 订单与支付 A9：异常中心独立成页

- 新路由 `/admin/orders/anomalies`（`OrdersAnomaliesView.vue`）：页头 + 异常快筛条 + 筛选 + 异常订单表 + 退款弹窗。
- 原页 `/admin/orders` 保留 4 页签：订阅收款待确认 / 订单列表 / 支付记录 / 退款记录（冒烟实测 4 个页签，无异常中心）。
- 共享逻辑 `useOrders.js`（原脚本原样迁移），共享样式 `orders.css`。

## 4. 路由与菜单

- `web/src/router/index.js`：新增 7 条子路由 + 2 条旧路由重定向。守卫未动：现有前缀正则（`subscriptions|orders`、`system`）已覆盖全部新子路由。
- `web/src/layout/AdminLayout.vue`：`item()` 增加可选 `children`；平铺分组内支持单项二级子菜单（`el-sub-menu`，沿用成本中心写法）。订阅营收、订单与支付、系统配置各挂二级子菜单，菜单项一律标题 + 一句话说明。权限逻辑未动。

## 5. 附录待核实第 3 项：分页位置核对

三页原文 `grep el-pagination` 均为 0 命中：系统配置页无表格；订阅营收与订单页的表格均为全量列表展示、无分页组件。**无物可移**，本次无分页改动。

## 6. 共享模式（沿用上一批成本中心做法）

- `web/src/views/system/system-config/useSystemConfig.js` + `system-config.css`
- `web/src/views/orders/subscription-revenue/useSubscriptionRevenue.js` + `subscription-revenue.css`
- `web/src/views/orders/useOrders.js` + `orders.css`
- 样式以 `<style scoped src="./*.css"></style>` 共享；各子页 onMounted 只加载自己需要的数据；旧文件 `SystemView.vue`、`SubscriptionRevenueView.vue` 已删除，无死文件残留。

## 7. 验证结果

| 项 | 结果 |
|---|---|
| go build / go vet | 通过 |
| go test `./...` | **404 通过 / 32 跳过 / 0 失败**（与上一批基线一致；跳过均为无 DSN 的 MySQL 集成测试） |
| MySQL 集成测试 | **未运行**（本批无新增迁移，如实记录） |
| JS 测试（33 文件全量） | **142 通过 / 0 失败** |
| vite build | 通过（仅既有 chunk 体积警告） |
| 真实浏览器冒烟（一次性 MySQL 8.0.46 + 全新迁移 + 后端 + vite + Playwright） | **30 项检查全过，两遍重跑均通过；零 pageerror、零失败请求、零 400+ 响应** |

冒烟覆盖（种子：1 笔待确认订阅单 MSUB…、3 天订阅商家、1 笔待支付异常单）：
超管登录 → `/admin/system` 重定向到 config、3 子页可达、菜单子菜单点击进巡检页 → `/admin/subscriptions` 重定向到 pending、待确认单行可见、操作列实测 160px、收入页可达、到期页含种子商家 → 订单页 4 页签、「去确认」带 query 落到 pending → 异常中心独立页含种子异常单与「待支付」标签 → 菜单订阅营收子菜单点击进收入页。

### 冒烟抓到的真 bug（已修，提交 db4f7df）

拆页时两处模板绑定漏解构：巡检页模板用 `report.overall_status` 但未从 composable 解构 `report`（页内 TypeError）；待确认页 workflow 面板用 `workflowCards` 但未解构。冒烟第一遍 4 项失败定位到该问题，修后两遍全过。另修了构建期两个迁移失误：多行 `import {` 被拆散、子目录加深一层后相对路径少一个 `../`（vite build 报错定位）。

## 8. 截图（`本地工作区文件（未进仓库）`）

- `ui-phase2-system-config.png`、`ui-phase2-system-patrol.png`、`ui-phase2-system-ai.png`
- `ui-phase2-sub-pending.png`、`ui-phase2-sub-expiring.png`
- `ui-phase2-orders.png`、`ui-phase2-orders-anomalies.png`

## 9. 遗留问题

- 已过期未付款表操作列仍为 220px（任务书只要求待确认表收敛，未动；如需统一可后续顺手收敛）。
- 快速筛选条取消后，待确认页不再有一键切「即将到期」统计入口（该入口在菜单「到期与续费」子页）。
- 验证目录 `本地工作区文件（未进仓库）`（start-mysql.sh、seed.mjs、smoke.mjs、backend-env.sh 等）已保留；验证环境已停止并清理（后端/vite/mysqld 均停、端口已关、一次性数据目录已删、无 bind mount 残留）。注意：本次 `start-mysql.sh` 复制时 DIR 仍指向上一批目录，backend-env 写到 `ai-saas-ui-phase1-final-verify/` 去了一次（该目录的 backend-env.sh、mysql-*.txt 现指向已失效的 phase2 socket；纯 scratch 目录，无业务影响）。另：phase2 的 start-mysql.sh 已修掉上一批遗留的 AES_SECRET 37 字符问题（现生成 32 位 hex）。
- 本批只做 A13/A8/A9；商家详情 A4 与运营总览 A1（Phase 1-3 剩余项）未动，等下一批。
