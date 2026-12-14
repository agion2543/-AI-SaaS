# M-C-B 到期商家管理员设置入口实施报告（2026-12-15）

基线：远端 `dev/mainline` `6c01e67a4f6ec8ea8e22ea4488f638e0fdf5b76f`（与预检基线一致，工作区干净）；`main` `315b80ff3f0612c0bf22287914e90ebb2a5c7b76` 未合并、未部署。纯前端，无后端/数据库/接口变更。

## 修改文件

- `web/src/router/mobile.js`：settings 路由 meta 新增 `allowExpiredReadOnly: true`（保留 `allowBasicFree`，不加 `allowNoSubscription`）。守卫与订阅状态判定未改，pending 硬编码白名单仍不含 settings，店员分支未改。
- `web/src/utils/merchantMobileIA.js`：Mine 设置组无条件保留「账户与设置」入口（此前 expired 时剔除）；其他状态菜单不变，首页入口未改。
- `web/src/utils/merchantSettingsAccess.js`（新增）：设置页分区矩阵 util。角色取 token claims、状态取守卫刷新的服务端共享订阅状态，不读可篡改的 localStorage profile。
- `web/src/mobile/merchant/MerchantSettings.vue`：按矩阵门控分区；联系字段改用后端真实响应字段 `contact_phone`/`contact_email`（此前误读 `phone`/`email` 恒显「未绑定」）。
- `web/src/utils/merchantSettingsAccess.test.js`（新增）：矩阵与接线测试 7 项。

## 行为对照

| 角色/状态 | 设置页 | 店员管理 | 名称/资料编辑 | 收款入口 | 改密/通知/退登 | 数据退出 |
|---|---|---|---|---|---|---|
| 管理员 active/free | 原行为 | 原权限 | 原权限 | 显示 | 允许 | 显示 |
| 管理员 expired | 新增可达 | 隐藏且不请求接口 | 只读展示 | 隐藏 | 允许 | 显示 |
| 管理员 pending/paused/unknown/error | 不新增权限（守卫仍拒绝） | 隐藏且不请求 | 禁止 | 隐藏 | 后端规则不变 | — |
| 店员（各状态） | M-B1 原行为 | 禁止 | 禁止 | 隐藏 | 保持原行为 | 隐藏 |

到期管理员进入设置页时 `loadStaff()` 在函数内即返回，不发出店员管理请求；新建/启停/重置店员与保存名称函数内同样二次校验，不只依赖 UI 隐藏。前端隐藏不替代后端授权：业务写、店员管理、资料修改仍由后端订阅中间件与店员白名单最终拒绝，本批未扩大任何后端权限。

## 测试

- 定向：`merchantSettingsAccess` + `merchantMobileIA` + `merchantMobileAccessMB1` + `merchantSubscriptionState` 共 33/33 通过，覆盖 expired 可达路由与 Mine 入口、expired 分区、active/free 不回归、店员各状态不变、pending/paused/unknown/error 不扩权、联系字段名与不请求店员接口接线。
- Node 全量（web/src 全部 *.test.js）：593/594，唯一失败为既有 `mobileMerchantCoupons` 的 `phone: phone.value` 断言，与基线一致（基线 586/587，本批新增 7 项全过）。
- 前端生产构建成功。

## 遗留

pending/paused 管理员同样无法在移动端退登/改密，是否放行账户页需单独口径决策，本批未扩大。名称编辑 payload 既有缺陷（只传 name、后端要求 contact_phone）未顺手修复。真机验收未做。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不启动 M-C-C/M-C-D/M-C-E、不合并 main、不部署。
