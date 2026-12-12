# 1-2A 平台导航注册表与权限漂移修复——独立核查报告（2026-12-13）

只读核查，未修改业务/测试代码，未连服务器，未合并 main，未部署。核查基线：实施提交 `9facef27f9755af78f073a172721682c56c45fa6`，父提交 `db36d7088c9e8d1c6c7c13fd7dac82d8087c9679`，当前 HEAD 为实施报告提交 `7ec9e633b2670ad62787bc9a6e95ce0def38ce56`，工作区干净。实施 diff 仅 5 个前端文件（AdminLayout.vue、router/index.js、新增 adminNavigation.js 与其测试、adminSystemHealth.test.js 断言迁移），无后端/API/数据库/路由 URL 变更。

## A. 注册表完整性：通过

`adminNavigation.js` 共 39 条 entry，id 与 path 均唯一，与 router 中 `/admin` 的 39 个子路由（含空路径根重定向、`merchants/:id` 详情、subscriptions/system/platform-costs 三个重定向、limited-access）一一对应，无遗漏、无重复。匹配规则为精确/详情模式优先、`matchPrefix` 前缀兜底，前缀要求 `path + '/'` 边界，`/admin/merchantsX`、`/admin/ordersX`、`/admin/platform-costsX` 均不误匹配；未知路径返回 null 并默认拒绝（超管亦然，与旧守卫一致）；`/admin/dashboard/extra` 等精确页子路径拒绝，与旧行为一致。

## B. 菜单与守卫一致性：通过

AdminLayout 菜单（`adminVisibleSections`）、路由守卫（`adminPathAllowed`）、登录落点与无权限弹回（`adminFirstAllowedPath`）全部读同一注册表；两文件中已无残留的 `hasPermission` 硬编码权限判断（仅传 context）。菜单可见性 = 分区条件 ∧ 条目权限。前端注册表只是体验层一致性，后端 adminaccess 默认拒绝未被触碰，diff 中无任何后端文件。

## C. 新旧行为等价性：通过（两处理论差异经运行时实证无影响）

独立脚本按父提交旧守卫逻辑逐字复刻，与新 `adminPathAllowed` 做 63 路径 × 12 角色组合（超管空权限/超管全权限/operations/operations+read_only/read_only/finance/system_admin/全权限非超管/contact/未知/缺失/undefined）共 756 组对照：差异仅 `/admin` 根路径与 `/admin/dashboard/` 尾斜杠两类（旧拒绝、新对 read_only/超管放行）。用项目实际 vue-router 4.6.4 内存路由实测：导航 `/admin` 时守卫收到的 `to.path` 已是重定向后的 `/admin/dashboard`（`redirectedFrom=/admin`），尾斜杠亦被路由规范化，故两处差异在真实流程中永不触发，operations 访问 `/admin` 仍被弹回 todos，与旧行为一致。登录落点 12 角色新旧全同。菜单逐角色核对：超管六区完整（含三项漂移页、退款复核、公告/维护/账号与权限），operations 仅 todos/商家/团购/顾客，operations+read_only 多 dashboard，read_only 只读查询四项，finance 无退款复核，system_admin 系统管理六项，contact/未知/缺失无菜单——除三项漂移按决策隐藏外，与旧菜单一致，无权限扩大或收窄。

## D. 三项漂移修复：通过

`/admin/store-ops`、`/admin/platform-matrix`、`/admin/platform-report` 注册为 superOnly：超管菜单可见且可达；operations、operations+read_only、read_only、finance、system_admin、未知/缺失权限均不显示入口且直输 URL 被守卫拒绝。全仓 grep 确认三页无其他菜单/路由入口（仅 api/modules.js 的接口函数与路由定义本身），后端权限未改。

## E. 测试质量与复跑：通过，一项既有失败

独立复跑：adminNavigation + adminSystemHealth 共 10/10 通过；前端全量 node 测试 470 项 469 通过，唯一失败 `mobileMerchantCoupons.test.js`（9 项 8 过 1 败，断言期望 `phone: phone.value` 与 P0-B 店员收口后的源码不一致），该文件不在本批 diff 内，1-1 核查已证父子同败，属既有问题、与本批无关，未擅自修改。`npm run build` 成功。测试覆盖角色×页面可见必可达、三项漂移隐藏+拒绝、详情/前缀/未知路径、落点、注册表覆盖全部子路由；局限是守卫运行时行为靠注册表函数+源码正则断言，未做真实路由集成测试（本核查以 vue-router 实测补了重定向一环）。

## F. 代码质量与回退

无循环依赖（注册表零导入），未影响商家/顾客端守卫（diff 仅 admin 分支与登录落点）。回退为整体 revert 实施提交即可，无数据/接口兼容问题。

## 问题分级与结论

无 P0/P1/P2。P3 两项不阻断：①注册表 `/admin` 根条目权限在真实流程中不被评估（重定向先行），仅作登记完整性；②守卫缺少真实路由集成测试，后续批次可补。**建议正式验收**（代码+自动化层；未部署、真机未验）。下一步暂停等待 ChatGPT 审查，未授权不开始 1-2B、不合并 main、不部署。
