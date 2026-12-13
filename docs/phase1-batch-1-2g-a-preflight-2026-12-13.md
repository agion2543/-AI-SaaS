# 1-2G-A 状态可信度与导航基础——只读实施预检（2026-12-13）

基线 HEAD `2d120cf9b6f655cea0f180e491a8cd8edaf59ba2`，远端 dev/mainline 回读一致，工作区干净（本地 origin 跟踪引用滞后系 SSH 代理重置、HTTPS 推送所致，非未推送）。本轮只读：未改代码/数据库/接口/配置/菜单/权限，未合并 main、未部署、未启动 A-3。

## 结论先行

本批四件事**全部可纯前端完成**，不需要后端改造、不需要新组件库：三态靠各页补 error 状态与重试（复用 el-alert/el-empty 现有件）、导航靠 AdminLayout 加 default-openeds 与详情 active 映射、订阅深链靠 router 重定向函数保 query、公告/维护分页靠后端已有 page/page_size（但无 total，只能做「上一页/下一页」式分页并标注当前页，拿不到总记录数——要总数须后端补字段，登记后续、不在本批）。不做全站 CSS/token、不做总览重构。

## 一、三态逐项核实（实际 vs 预期）

| 页面 | 位置 | loading | 空态 | 失败实际行为 | 判定 |
|---|---|---|---|---|---|
| 平台总览主请求 | `DashboardView.vue:361-375` load() | 有骨架（:19） | 各表 empty-text | 主请求失败置 loadError（已有错误态）；但漏斗子请求 catch 清空数组（:368）、平台销售 catch 置 null（:379），子块失败冒充「暂无数据/加载中或暂不可用」（:106/:113），部分失败不可分别反馈、无子块重试 | 主请求合格，子块不合格 |
| 待办中心 | `FollowUpTodosView.vue:151-160` load() | v-loading 有 | 「暂无待办记录」 | try/finally 无 catch：失败 rows 保持 []，显示暂无待办 + 汇总计数全 0，且异常向上抛（控制台未捕获）；无重试入口（仅刷新按钮可手动再点） | 不合格 |
| 平台套餐 | `PackagesView.vue:155-158` load() | 无 | 空卡片区 | 无 try/catch、无 loading：失败即空列表、最低月成本显示「-」，与真无套餐不可区分 | 不合格 |
| 卡密工具 | `CardsView.vue:103-110` load() | 无 | 「暂无卡密」 | Promise.all 无 catch：任一接口失败整页空 + 计数 0；部分成功也全丢 | 不合格 |
| 系统配置 | `useSystemConfig.js:212-230` loadConfigs/loadMaintenanceNotice/loadSecurityCheck | 仅 checking/aiChecking | 空表单 | loadConfigs、loadMaintenanceNotice 无 catch：失败以默认空表单呈现，保存有覆盖真实配置风险（最高危）；安全检查/AI 状态有 finally 但无错误态 | 不合格（P0） |
| 运营日报/月报 | `PlatformReportView.vue:87` load() | 有 loading | data 为 null 时整页仅页头（:11 v-if=data） | catch 只弹 ElMessage，页面空白、无错误态无重试；刷新失败保留旧 data 无提示（旧数据冒充新数据） | 不合格 |

统一修法（不强行同一组件）：每页加 `loadError` ref，失败时在内容区显示 el-alert 错误条 + 重试按钮（调用原 load），且失败时不渲染空态/零值汇总；总览子块（漏斗、平台销售）各加独立 error 标记与块内重试；卡密改 allSettled 分别反馈；系统配置加载失败时禁用保存按钮直至成功加载（防覆盖）。空态文案保留现有口径说明。

## 二、导航定位核实

`AdminLayout.vue:11-21` el-menu 只有 `:default-active="$route.path"`，**无 default-openeds**：刷新/深链进入时当前域子菜单不自动展开，用户看不到自己在哪。商家详情 `/admin/merchants/:id` 非叶子（注册表 `adminNavigation.js:29` kind=detail），default-active 无匹配项、无高亮。父子同名（订单与支付）index 同为 path，父 sub-menu 与子 item 同时 is-active 双高亮。菜单每项带 description（:28/:34/:46/:52/:60）致侧栏超一屏且截断；PageHeader 已有 description 副标题承接位（`PageHeader.vue:13`），但并非每页都传——去描述前须逐页确认副标题已承接，缺的补传（纯前端文案，不改注册表结构；description 数据保留在注册表仅侧栏不渲染）。收起态 64px 只显图标、定位靠高亮色，修 active 映射后同步受益。修法：由注册表按当前 path（含 detail 模式匹配父叶子）计算 openeds 与 activePath，传 `:default-openeds` 与 `:default-active="activePath"`；父子同名时父级 index 改唯一键（如 path+'#parent'）消除双高亮。不动注册表权限与守卫。

## 三、订阅深链 query 丢失

`router/index.js:119` `{ path:'subscriptions', redirect:'/admin/subscriptions/pending' }` 字符串重定向丢 query。调用方实证：`AuditLogsView.vue:249` push `?status=pending`、:422 push `{query:{keyword}}`，到达后参数全丢；且目标页 SubscriptionPendingView 未读 route.query（无 keyword 承接），即使保住 query 也需目标页初始化筛选。修法纯前端两处：重定向改函数 `redirect: to => ({ path:'/admin/subscriptions/pending', query: to.query })`；目标页 onMounted 读 query.keyword/status 初始化筛选。刷新/返回由 URL 本身保参，无需额外存储。不改订阅业务与权限。

## 四、固定 20 条截断

公告 `AnnouncementsView.vue:152`、维护 `MaintenancePlansView.vue:142` 均写死 `page:1,page_size:20`，无分页控件、无总数提示，超 20 条静默截断。后端已支持分页：`admin_announcements_controller.go:39-45/:122-128` NormalizePage + Limit/Offset，但响应只有 rows/page/page_size，**无 total**。故本批纯前端可做：页码状态 + 上一页/下一页（本页满 20 条才允许下一页）、标注「第 N 页 · 本页 X 条（总数未知）」；要准确总数与跳页须后端补 total_count，登记为后续小批、不擅自改后端。两页现有失败已有 ElMessage（:154/:144）但仍显示空表，三态修法同上顺带补错误条。

## 五、涉及文件与范围（建议实施清单，待授权）

纯前端 10 文件：`layout/AdminLayout.vue`（openeds/active/去描述）、`router/index.js`（重定向保 query，1 行）、`views/dashboard/DashboardView.vue`（子块三态）、`views/system/FollowUpTodosView.vue`、`views/packages/PackagesView.vue`、`views/cards/CardsView.vue`、`views/system/system-config/useSystemConfig.js` + `SystemConfigView.vue`（错误态+保存禁用）、`views/platform/PlatformReportView.vue`、`views/system/AnnouncementsView.vue`、`views/system/MaintenancePlansView.vue`（三态+翻页）、`views/orders/subscription-revenue/SubscriptionPendingView.vue`（query 承接）。另加对应 Node 测试（导航 active/openeds 纯函数、重定向保参、三态断言）2–3 份。触及共享件仅 AdminLayout 与 router（全站外壳），回归面靠导航权限矩阵测试兜底；不触共享业务组件、不改注册表与权限映射。

## 六、测试与截图方案

Node：adminNavigation 矩阵全过 + 新增 active/openeds/detail 映射与重定向保 query 断言 + 各页三态字符串/逻辑断言；全量 Node 对照既有优惠券 1 失败基线；构建；Go 全量（本批零后端，作无回归证明）。桩数据截图 1440/1024 两档：每页成功/空/失败三态、总览子块部分失败、系统配置失败禁用保存、深链刷新导航展开与详情高亮、订阅深链关键词落筛选、公告翻页。截图标注桩数据。

## 七、风险与回滚

风险中低：外壳改动影响全站定位（以矩阵测试+截图覆盖六域各一页）；去菜单描述若副标题未承接会丢信息（逐页核对清单前置）；系统配置禁用保存须确保成功加载后恢复。回滚为单提交 revert。纯前端可修：上述全部。须后续批次：公告/维护 total_count（后端）、队列角标（需计数接口或复用待办数据，另议）、token/EP 主题映射（1-2G 后续批）。

## 边界

只读预检，未实施。完成后暂停，等待 ChatGPT 独立审查与用户正式授权；未授权不实施、不合并 main、不部署、不启动 A-3。
