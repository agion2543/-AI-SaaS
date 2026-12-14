# M-A2 商家 PC 财务、收款、订阅、门店状态可信度修复——实施报告（2026-12-14）

## 基线与提交

- 基线：远端 `dev/mainline` HEAD `2df65fc27236c559f3d27fd03b81ade670f31d90`（M-A1 已验收提交），GitHub API 回读一致，工作区干净。
- 代码提交：`729e42776b68d09d0f062f5305942087b5973ae6`。仅改授权范围 7 文件：四页视图、`internal/service/merchant_service.go`、新增前端测试 `web/src/utils/merchantStateMA2.test.js`、新增服务测试 `internal/service/merchant_payment_mode_ma2_test.go`。未改金额/退款/净额公式、数据库、权限、菜单路由；无迁移。`main` 未合并、未部署。

## 修复内容

- **财务**：汇总/收入/异常/退款/结算/门店筛选六模块独立状态（`Promise.allSettled` + 逐模块 `runModule`），单模块失败不清空其他模块；首次失败汇总显“—”、简报门控为“财务汇总暂不可用”不据零数据下结论；刷新失败保留旧数据并标注上次成功时间；各模块独立重试；响应格式异常（list 非数组/total 非数字、summary 非对象）走错误态不转空。真实零值成功后正常显示。分页失败回退页码。
- **导出**：三类导出均加失败提示（未生成文件明示）；收入导出同源重查汇总+明细（同一筛选参数快照），不再旧汇总配新明细；结算导出按页面日期筛选（结算周期重叠），结算记录无门店维度、选门店时明确警告未按门店筛选并标注导出范围，结算页签同步注明；对账导出失败提示。
- **收款**：首次加载失败错误横幅+重试、表单与保存禁用，不冒充未配置；刷新失败保留旧配置标注且保存禁用至重试成功，防覆盖；`platform`/`service_provider` 前端选项禁用标“尚未开放”；后端 `SavePaymentConfig` 同步拒绝非 `direct` 新保存（未开放模式返回“该收款模式尚未开放，请调整为商家收款码模式后保存”，非法值返回“收款模式无效”）。存量非 direct 配置可正常读取展示，页面明示需调整为 direct 后保存，再保存被后端拒绝且原配置不被覆盖；改回 direct 可保存。DTO `oneof` 未动，未开放模式可达服务层得到明确业务错误。
- **订阅**：首次查询失败显“订阅状态暂不可用/加载失败”+重试，当前订阅各字段显“—”，不冒充未开通；兑换/生成付款单在未加载成功时禁用；轮询失败标“状态查询失败，正在重试”，与真实等待到账严格区分，轮询成功后详情刷新失败明示“订阅已开通，但详情刷新失败，当前展示可能不是最新状态”；刷新失败保留旧数据标注。
- **门店**：首次失败错误横幅+重试、汇总显“—”、空态文案区分加载失败与真实零门店；刷新失败保留旧数据标注；分页失败回退页码；重试成功清错误。

## 测试

- 新增前端测试 5/5（源码断言为主，状态行为由浏览器实证补齐，报告中如实区分）；新增 Go 服务测试 `TestMerchantPaymentConfigModeMA2` 覆盖 direct 成功、platform/service_provider 拒绝、非法值拒绝、存量非 direct 读取不受影响、再保存拒绝且不覆盖、改回 direct 成功。
- 全量 Node：543/544，唯一失败为既有 `mobileMerchantCoupons.test.js:74` 的 `phone: phone.value` 断言，与基线一致（基线 538/539，本批 +5）。
- 前端 `npm run build` 成功；Go 全量 `go test ./...` 全过。

## 浏览器实证（本地桩数据，非真实经营数据）

`docs/phase1-merchant-m-a2-screenshots-2026-12-14/` 十一张 1440px，CDP 拦截接口：finance-first-fail（五模块错误横幅、汇总“—”、简报门控）、finance-partial-fail（仅收入失败、其余正常）、finance-real-zero（真实零正常空态）、finance-refresh-fail-keeps-old（汇总刷新失败保留旧值+上次成功标注，DOM 断言 true）、payment-first-fail（保存按钮 disabled 实测 true）、payment-legacy-mode（存量 platform 警示+保存 disabled 实测 true）、subscription-first-fail（暂不可用非未开通）、subscription-waiting-arrival（真实等待到账）、subscription-poll-fail（状态查询失败文案，DOM 断言 true）、stores-first-fail、stores-retry-real-zero（实点重试：失败→真实零门店，DOM 断言 true）。商家登录后真实页面仍为部署前真机条件，不冒充通过。

## 遗留风险与回滚

- 存量非 direct 商家保存时必须改回 direct（前后端均明示），不静默改写历史配置；若存量商家依赖假模式经营，部署前需运营确认——本批未连接服务器核查存量数据。
- 财务导出范围：结算无门店维度为数据模型事实，已明示未按门店筛选；如需门店维度结算需后端模型变更，不在本批。
- 回滚：revert 代码提交 `729e427` 即可，无数据库迁移、无配置变更；后端模式拒绝随 revert 一并恢复旧行为。

下一步动作：暂停等待 ChatGPT 独立验收，未授权不启动 M-B/M-C/P1-F/AI 专项/平台 C/B2-2/A-3、不合并 main、不部署。
