# 第一阶段 1-2A：平台超管端导航注册表与权限漂移修复——实施报告

日期：2026-12-13。基线 `db36d7088c9e8d1c6c7c13fd7dac82d8087c9679`（1-2 预检，工作区干净，预检结论与代码一致），代码提交 `9facef27f9755af78f073a172721682c56c45fa6`。未改后端权限/API/数据库/路由 URL，未重排菜单，未合并 main，未部署，未连服务器。

## 修改文件

- 新增 `web/src/utils/adminNavigation.js`：平台导航注册表。`adminNavEntries` 39 条（页面/重定向/详情子路由，含路径、名称、所属区域、所需权限或超管独占、前缀匹配标记）；`adminMenuSections` 保留原分区顺序、标题、描述与子项结构；导出 `adminVisibleSections`（菜单）、`adminPathAllowed`（守卫）、`adminFirstAllowedPath`（登录/弹回落点）、`adminNavEntryForPath`。
- `web/src/layout/AdminLayout.vue`：删除硬编码 `visibleSections` 拼装（约 100 行），改为注册表派生；模板、图标、样式未动。
- `web/src/router/index.js`：删除守卫内硬编码路径→权限分支与重复落点逻辑，改为查注册表；会话拉取、401/403 处理、商家/顾客/门户守卫未动。
- 新增 `web/src/utils/adminNavigation.test.js`：角色×页面矩阵 6 项。
- `web/src/utils/adminSystemHealth.test.js`：菜单入口断言由旧硬编码位置更新为注册表（断言不减弱：布局须用注册表且注册表含系统健康路径）。

## 新旧权限关系对照

菜单可见性 = 分区条件（原 `has()` 语义，超管计为持有全部权限）∧ 注册表条目权限；守卫 = 注册表条目权限。两者同源，可见必可达。条目权限逐条沿用原守卫：dashboard=read_only；todos=operations；merchants（含详情）/group-buy-links/users=read_only|operations；packages/subscriptions/orders/refund-reconciliations/cards=finance；audit-logs/system=system_admin；access/platform-costs/announcements/maintenance-plans/refund-reviews/merchant-reviews/support-tickets 及三项漂移页=超管独占；limited-access=任意已登录；未知路径/未知权限默认拒绝并弹回首个可达页（落点顺序不变）。等价性脚本核对 47 条路径×8 种角色组合，新旧守卫判定仅 `/admin` 根重定向条目一处理论差异（旧守卫若直接见到 `/admin` 会弹回落点；实际路由重定向先于守卫解析，守卫见到的是 `/admin/dashboard`，用户行为无差异）。原菜单中不可达的「超管且无 system_admin」兜底分区为死代码（超管 `has('system_admin')` 恒真），注册表未保留，行为等价。

## 三项可见不可达修复证据

门店运营总览 `/admin/store-ops`、平台矩阵 `/admin/platform-matrix`、平台运营日报/月报 `/admin/platform-report` 条目定为超管独占：operations（含 operations+read_only）菜单不再显示、直输 URL 守卫拒绝；read_only/finance/system_admin/未知权限同样隐藏且拒绝；超管菜单与访问不变。未放宽任何路由或后端权限。矩阵测试逐角色断言三项的可见性与可达性，并对全部角色断言「每个可见菜单叶子守卫必放行」。

## 角色×页面矩阵（摘要，测试全量覆盖）

| 角色 | 菜单分区 | 落点 |
|---|---|---|
| super_admin | 平台总览/商家管理/财务/成本与经营/审核与服务/系统管理 | dashboard |
| operations | 平台总览（待办）/商家管理（商家、团购、顾客） | todos |
| operations+read_only | 同上+运营总览 | dashboard |
| read_only | 只读查询四项（原改名保留） | dashboard |
| finance | 财务（无退款复核） | packages |
| system_admin | 系统管理（审计+系统四子项，无公告/维护/账号） | audit-logs |
| 仅 customer_contact_view/export、未知、缺失权限 | 无菜单 | limited-access |

## 测试与构建

- 新增矩阵测试 6/6 通过；相关既有测试（adminSystemHealth/navigation/merchantMobileIA/merchantAiSlim）27/27 通过。
- 前端全量 node 测试 470 项 469 通过，唯一失败 `mobileMerchantCoupons.test.js` 1 项，与本批文件无交集，1-1 独立核查已证父/子提交同败，属既有问题，未擅自修改优惠券业务。
- `npm run build` 成功（仅既有 chunk 体积警告）。
- 未部署、未真机；后端未改，无 Go 测试需要。

## 遗留与回退

遗留（不在本批）：菜单六域归位与同入口改名（1-2B）、工单/历史待处理下放与角色模板（1-2C，需决策）、商家详情混档局部 403（1-2D）、详情页金额裸称（1-2B 顺带）。前端注册表只是体验层一致性，后端 `adminaccess` 默认拒绝仍是真边界。回退：还原 `AdminLayout.vue`、`router/index.js` 两文件并删除注册表与矩阵测试（或整批 revert 代码提交），无数据与接口影响。

下一步动作：暂停等待 ChatGPT 独立审查和验收授权，未授权不开始 1-2B、不合并 main、不部署。
