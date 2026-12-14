# M-C-A 商家移动 H5 收款与桌台配置防误覆盖实施报告（2026-12-14）

基线：远端 `dev/mainline` `bcf8ad9f49c315c9894d005d9b7a228f585ff46a`，与指定基线一致，工作区实施前干净。未改后端、数据库、PC 端，未合并 main、未部署，未启动 M-C-B/C/D/E。

## 修改文件

- `web/src/mobile/merchant/MerchantQuickOnboarding.vue`：收款与桌台配置独立加载状态、编辑/上传/保存门控、失败提示与单独重试、保存后回读服务端状态。
- `web/src/utils/merchantConfigLoadGuard.js`（新增）：共用加载守卫（loading/loaded/error、请求序号防旧响应覆盖、按门店键控）与收款/桌台响应及桌数输入解析。
- `web/src/utils/merchantConfigLoadGuard.test.js`（新增）：守卫与解析行为测试及页面接线断言。
- 本报告。

## 收款配置状态流转

原问题：`load()` 用 `Promise.all` 并发拉清单/门店/收款配置，任一失败统一 catch，已成功读取的收款配置也被丢弃；表单初始为空且可编辑，保存无守卫，未知状态可整表 PUT 覆盖原配置并强制重新审核。

修复后：收款配置由 `loadPaymentConfig()` 独立加载，与清单/门店互不拖累（清单侧改 `Promise.allSettled` 分别应用）。状态三态：loading 时字段、上传、保存禁用并显示读取中；loaded 后才可编辑/上传/保存并展示真实审核状态；error 时明确提示“当前状态未知”、不显示“未配置”、保留已有表单、禁用编辑/上传/保存并提供单独重试，刷新失败时标注上次成功读取时间与可能过期。`savePayment()` 与 `uploadQr()` 函数内再次校验 `paymentGuard.canSave()`，不只靠按钮 disabled；上传中禁止保存；重复提交有在途守卫。响应 `config` 缺失或格式异常按未知处理（后端成功响应恒带 config 对象，未配置商家返回默认形状）。保存成功后回读收款配置展示服务端状态，并刷新开通清单。

## 桌台配置状态流转

原问题：`loadTableConfig()` 失败把输入清空，`Number('')=0` 通过校验可保存为 0 桌清零桌码。

修复后：桌台守卫按门店键控。loading/error 时输入与保存禁用，error 明确提示桌数未知并提供重试，同门店刷新失败保留旧值并标注上次成功读取时间；切换门店清空旧门店数值，请求序号保证旧门店响应不能覆盖新门店。成功读取的真实 0 桌正常展示且可保存；空输入经 `parseTableCountInput` 返回 null 被拒绝，不再转 0。`saveTables()` 函数内校验当前门店已成功加载、重复点击在途守卫、保存期间门店选择禁用；保存成功后回读当前门店配置并刷新清单。

## 测试

新增 7 项：未成功读取不可保存、刷新失败再阻断并保留过期标记、重试恢复、门店键控与旧响应不覆盖、收款 payload 格式校验、桌数 payload 显式整数与真实 0、空输入不转 0、页面接线（独立加载、未知提示与重试、函数内守卫、防重复、保存后回读）。定向运行 `merchantConfigLoadGuard.test.js` + `merchantQuickOnboarding.test.js` 11/11 通过。

Node 全量 585/586，唯一失败为既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致（基线 578/579，本批新增 7 项全过），无新增失败。前端生产构建成功（仅既有 chunk 体积警告）。无后端或数据库变更。

## 遗留

真机验收未做；PC 端收款页 `config || {}` 格式异常放行残留不在本批范围（预检已登记）；M-C-B/C/D/E 未启动。

下一步动作：暂停等待 ChatGPT 独立审查与正式验收，未授权不启动 M-C-B/M-C-C/M-C-D/M-C-E、不合并 main、不部署。
