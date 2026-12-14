# M-C-B-PATCH-1 到期设置页隐藏第三方授权操作报告（2026-12-15）

基线远端 `dev/mainline`：`650d74a96a4717a3a25da35e762d1745a1a07cca`，工作区开始时干净。

## 问题与调用位置检查

`MerchantSettings.vue` 到期管理员显示 `<DataExitRequestPanel />`，其内部无条件渲染 `<AuthorizationPanel />`（第三方与营销授权撤销），超出本批批准的账户自助、改密、通知、退登与数据退出申请范围。全部调用位置仅两处：移动设置页 `web/src/mobile/merchant/MerchantSettings.vue:117` 与 PC 商家资料页 `web/src/views/merchants/MerchantProfileView.vue:83`。

## 修改

- `web/src/components/DataExitRequestPanel.vue`：新增可选属性 `showAuthorizationPanel`（Boolean，默认 `true` 保持原行为），`<AuthorizationPanel v-if="showAuthorizationPanel" />`。数据退出申请的接口、类型、流程、权限未改。
- `web/src/utils/merchantSettingsAccess.js`：权限矩阵新增 `showAuthorizationPanel`，仅 active/free 管理员为 true；expired 管理员、pending/paused/unknown/error 管理员、店员均为 false（店员原本就不显示整个数据退出面板，行为不变）。
- `web/src/mobile/merchant/MerchantSettings.vue`：传入 `:show-authorization-panel="access.showAuthorizationPanel"`。到期管理员保留完整数据退出申请，看不到第三方授权撤销入口；active/free 保持原有授权面板。
- PC 资料页不传属性，默认 true，原行为不回归。未改后端、数据库、接口、订阅中间件与 M-B1。

## 测试

项目无组件挂载测试环境（devDependencies 仅 vite 与 @vitejs/plugin-vue，无 @vue/test-utils/jsdom），故以权限矩阵行为断言加组件接线断言验证：expired 管理员 `showDataExit=true` 且 `showAuthorizationPanel=false`；active/free 两者均 true；店员与 pending/paused/unknown/error 授权面板均 false；面板属性默认值 true 且条件渲染；移动设置页透传矩阵值；PC 调用位置不传属性。定向 `merchantSettingsAccess.test.js` + `complianceFlows.test.js` 14/14 通过。Node 全量 594/595，唯一既有 `mobileMerchantCoupons` 的 `phone: phone.value` 失败与基线一致。前端生产构建成功。

下一步动作：暂停等待 ChatGPT 再次独立审查，未授权不启动 M-C-C/M-C-D/M-C-E、不合并 main、不部署。
