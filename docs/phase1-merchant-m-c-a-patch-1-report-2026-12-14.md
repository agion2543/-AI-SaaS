# M-C-A-PATCH-1 收款配置格式校验与上传并发保护报告（2026-12-14）

基线：远端 `dev/mainline` `1215366bc842844912d0463bf93bf32f597cb065`，工作区干净。仅改授权三文件与本报告，未改后端/数据库/接口/PC，未合并 main、未部署。

## 问题一：收款配置响应格式校验

后端核对：`GET /merchant/payment-config` 返回完整 `MerchantPaymentConfig`（`internal/model/merchant.go:60`、`internal/controller/merchant_controller.go:580`）；无保存记录时 service 返回默认形配置（`internal/service/merchant_service.go:742-750`：`merchant_id` 已设、`channel=alipay`、`mode=direct`、`status=disabled`、`audit_status=pending`、账号与收款码字段为空）。

修复前 `parsePaymentConfigResponse()` 只判断 config 为普通对象，`{ config: {} }` 会通过并被当作成功读取。修复后校验：`merchant_id` 为正整数；`id` 若存在为非负整数；`channel`/`mode` 为非空字符串；`status` ∈ {enabled, disabled}；`audit_status` ∈ {pending, approved, rejected}；账号/收款码/app_id/备注/联系电话等字段若存在必须为字符串。空账号、空收款码的合法未配置默认响应仍通过。校验失败返回 null，页面进入 error 状态，禁止编辑、上传与保存（沿用 M-C-A 三态门控）。

## 问题二：收款码上传并发保护

修复前 `uploadingKey` 为单一字符串，两渠道可同时上传，先完成者清空状态使保存按钮提前恢复。修复后新增 `createQrUploadGuard()` 单飞守卫：同一时间只允许一个上传；上传期间两个上传入口与保存按钮均禁用；`uploadQr()` 函数内 `begin(key)` 再次校验、第二个上传直接拒绝；`savePayment()` 函数内继续检查 `uploadGuard.busy`；`end(key)` 只释放自己持有的上传，成功/失败均在 finally 释放，不会误清另一个仍在执行的上传。上传接口与后端逻辑未改。

## 测试

- 定向 `merchantConfigLoadGuard.test.js` 8/8：正常已配置/未配置默认响应通过；空 config、缺 merchant_id/channel/mode/status/audit_status、类型异常、非法状态值、数组/null/缺 config 均返回 null；上传守卫异步模拟覆盖第二上传被拒、上传中 busy 阻断保存、异渠道 end 不误清、成功与失败后释放、释放后可再上传；页面接线断言覆盖三处 busy 禁用与函数内守卫。
- Node 全量 586/587，唯一失败为既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致（基线 585/586，本批新增 1 项测试）。
- 前端生产构建成功（仅既有 chunk 体积警告）。

下一步动作：暂停等待 ChatGPT 重新独立审查，未授权不启动 M-C-B/M-C-C/M-C-D/M-C-E、不合并 main、不部署。
