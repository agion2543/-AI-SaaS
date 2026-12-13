# 1-2G-B2-1 全局组件主题两项定向修复实施报告（2026-12-13）

基线远端 dev/mainline `cee61afc3343ac73b7c57f4f369ec1c856d71b36`，工作区干净（本地 ahead 为 SSH 历史残留，远端已核实）。仅改授权两文件：`web/src/styles/main.css`、`web/src/utils/interactionUiV1.test.js`。未改后端/业务/布局，未合并 main，未部署，未启动 A-3/B2-2/1-2G-C。

## 修复一：弹窗阴影接入 --shadow-soft

核实锁定版 element-plus 2.14.9 theme-chalk：`el-dialog.css` 组件级变量 `--el-dialog-box-shadow: var(--el-box-shadow)`，`el-message-box.css` 为 `--el-messagebox-box-shadow: var(--el-box-shadow)`；Drawer 用 `--el-box-shadow-dark`，不在本批、未动。原 `.el-dialog,.el-message-box{box-shadow:none}` 因打包顺序（main.css 在 EP 基础样式之前）同特异性被覆盖、从未生效，实际阴影一直是 `--el-box-shadow` 映射的 shadow-soft。现改为 `html:root .el-dialog{--el-dialog-box-shadow:var(--shadow-soft);border-radius:12px;box-shadow:var(--el-dialog-box-shadow)}`，message-box 同理显式接线，提高特异性防覆盖；尺寸/圆角/遮罩/层级未动。

## 修复二：Placeholder 对比度

`--el-text-color-placeholder` 由 `#94a3b8`（对白底 2.56:1）改为 `var(--muted)` 即 `#64748b`（4.76:1，≥4.5:1），不新建色值。连带保护：`--el-disabled-text-color` 原引用 placeholder 变量，若不处理禁用文字会同步加深，违反“不改变 disabled”；现固定为原有效值 `#94a3b8`，`--el-text-color-disabled:#b6c2d2` 未动。Select/DatePicker 的 placeholder 同走该根变量，一并受益；非白背景（如浅灰填充）下 muted 对比略降，登记不扩围。

## 浏览器 computed style 验证（无头 Chromium，按打包顺序 main.css 在 EP 之前）

桩数据样张（非真实经营数据），前后截图 `docs/phase1-1-2g-b2-1-screenshots-2026-12-13/before.png|after.png`：

- dialog/message-box boxShadow 前后均为 `rgba(15,39,71,0.08) 0px 18px 48px 0px`（即 shadow-soft），圆角 12px——视觉无变化，变化是接线从“靠覆盖巧合”变为显式组件变量。
- placeholder 变量 `#94a3b8`→`#64748b`，`::placeholder` 计算色 `rgb(148,163,184)`→`rgb(100,116,139)`。
- disabled 变量前后均 `#94a3b8`。

平台/商家共用 main.css：样张含弹窗+输入框共用组件，无布局错乱；商家登录后业务页无登录态桩环境，未验证，部署前真机补（沿 B1 条件）。

## 测试

- interactionUiV1.test.js 5/5（含新增 dialog/message-box 阴影接线、placeholder 引用 muted、disabled 保持原色断言）。
- 全量 Node 526 项 525 通过，唯一失败既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致，非本批回归。
- `npm run build` 成功（仅 chunk 体积警告）；`go test ./...` 全过。

## 遗留与回滚

遗留：分页圆角 2px、表头 !important、硬编码色与字号档位均按预检保留，未扩围。回滚：revert 本批代码提交即可（纯 CSS+测试，无数据影响）。
