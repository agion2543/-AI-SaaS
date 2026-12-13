# 1-2G-B-1 全局 Token 与 Element Plus 主题映射实施报告（2026-12-13）

基线：远端 `dev/mainline` HEAD `aa5250aa6be4edc4d16f0cd09f1c74e821642294`，与本地一致，工作区实施前干净（本地 tracking ahead 44 为 SSH 推送失败历史残留，远端已核实）。Element Plus 锁定版 2.14.9，变量名逐项对照 `node_modules/element-plus/theme-chalk/base.css`，未凭记忆编造。未合并 main、未部署、未启动 A-3/1-2G-B-2/1-2G-C。

## 修改文件（仅 2 个）

- `web/src/styles/main.css`：新增 `html:root` 主题映射块；删除输入框 `!important` 强压。
- `web/src/utils/interactionUiV1.test.js`：扩展既有样式断言，新增主题映射防回退测试。

## Token 映射表

主色/语义色直接引用既有 token，不另立同义定义：`--el-color-primary: var(--brand)`（#2563eb）、success→`--success`（#22c55e）、warning→`--warning`（#f97316）、danger/error→`--danger`（#ef4444）、info→`--muted`（#64748b）。每色含 rgb 与 light-3/5/7/8/9、dark-2 阶梯，按 EP 官方混色比例（向白 30/50/70/80/90%、向黑 20%）由 token 色值预混，Tag/Alert/Message/禁用态不再回落 EP 默认绿橙红浅蓝。

文字色与状态色分开：primary→`--text`、regular #334155（现行表头色）、secondary→`--muted`、placeholder #94a3b8、disabled #b6c2d2。边框：`--el-border-color: var(--border)` 及 light/lighter/extra-light/dark/darker/hover 同色系阶梯。填充/背景：fill 系列浅蓝灰阶梯，blank/bg/overlay→`--panel`，page→`--bg`。禁用三件套引用 fill-light/placeholder/border-light。圆角 `--el-border-radius-base: 12px` 与全站卡片/输入框既有值对齐，small 6px 供 Tag 等小件。字体族与 body 一致。阴影引用 `--shadow-soft` 及同色系轻档，不加重。

关键接线发现：打包后 `main.css` 排在 EP 基础样式之前（dist 中 main.css 进 preload-helper chunk、EP base 在 main chunk），同特异性 `:root` 映射会被 EP 默认值覆盖——首轮截图实证商家登录仍为 EP 浅蓝。故映射挂 `html:root` 提高特异性，顺序无关；断言测试钉住该选择器。输入框原 `border-radius/box-shadow !important` 强压随映射承接而删除，聚焦外圈保留（无 !important）。

## 组件覆盖

经全局变量统一：Button、Input、Select、DatePicker、Table（边框/文字/填充）、Pagination、Dialog、Drawer、Tabs、Dropdown、Tag、Alert、Empty、Message、Notification、Tooltip、Link、Switch、Checkbox、Segmented。组件级变量（如 `--el-table-header-bg-color`）定义在组件类上、根映射够不到，既有表头覆盖保留未动，登记后续批次。

## 商家端共用回归

`main.css` 为平台与商家 PC 共用入口。修改前后同桩数据、同视口对比平台登录、商家登录与组件样张三宽（1440/1280/1024）共 18 张，见 `docs/phase1-1-2g-b1-screenshots-2026-12-13/{before,after}/`，标注非真实经营数据。商家登录修改后主按钮/分段控件由 EP 浅蓝统一为品牌蓝、输入框圆角保持 12px，无布局错乱或明显回归；组件样张成功/警告/危险/标签/提示/页签/分页/开关/复选全部脱离 EP 默认色系。未做登录后业务页真机验证。

## 测试

- 样式断言：`interactionUiV1.test.js` 5/5，含映射引用既有 token、阶梯齐全、无 EP 默认色残留、`html:root` 特异性、输入框无 !important。
- 全量 Node：526 项 525 过、1 败，唯一失败为既有 `mobileMerchantCoupons.test.js` 的 `phone: phone.value` 断言，与基线一致、非本批回归。
- `npm run build` 成功（仅既有 chunk 体积警告）。`go test ./...` 全过。

## 遗留与回滚

历史硬编码颜色（约 2405 处）与字号层级未动，按计划留 B-2 以后分批迁移；组件级变量覆盖（表头等）保留现状。回滚：单提交 revert 本批代码提交即可，无数据/接口影响。
