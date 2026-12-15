# M-C-B-PATCH-2A 后端授权撤销显式校验与幂等报告

基线 dev/mainline 682551b5446b240751d094ce47008f04384dabb9。仅后端，未改 PC/H5、订阅中间件、数据退出流程，无迁移、无外部平台调用，未合并 main、未部署。

## 规则与调用链

商家管理员 active/free/expired/pending/paused/suspended 均可撤销自身授权；店员、未认证、身份或商家归属无法确认拒绝；跨商家不可达；重复提交幂等。

调用链：Auth（JWT 验签、DB 回查用户状态/角色/凭证版本）→ 店员白名单中间件 → 控制器 `merchantAdminContext` 显式校验 role=merchant_admin、user_id>0、merchant_id>0（只取认证上下文，请求体无归属入参，塞入 merchant_id 被忽略）→ 服务层再次校验 actor 类型/ID 与 merchantID，事务内商家行锁后按 merchant_id+channel+enabled 停用链接并同事务写审计。列表接口同门控且校验商家存在。

## 幂等与并发

事务内商家行 `FOR UPDATE` 锁串行化同商家并发撤销；锁内查启用链接数与既有撤销审计（detail JSON 精确匹配 channel，不再 LIKE 子串）：已有撤销且无启用链接则直接返回既有状态，不停用、不写审计、RevokedAt 不变；撤销后重新启用属新授权，再撤销停用并写新审计。结果在事务内回读，消除提交成功后列表失败误报。审计 detail `sync_stopped` 改为 false（渠道从未数据接入，不宣称已停外部同步）。错误映射：无权 403、请求无效 400、内部错误通用 500，不透传数据库错误。

## 修改文件

- internal/controller/compliance_controller.go：显式管理员门控与错误映射。
- internal/service/compliance_execution.go：服务层校验、幂等、精确审计匹配、事务内回读。
- internal/service/authorization_revoke_test.go：六状态、重复幂等、店员/零商家拒绝、商家不存在、重新启用再撤销、营销渠道幂等、8 并发只一条审计。
- internal/router/merchant_authorization_auth_test.go：六状态管理员双前缀撤销与重复、注入 merchant_id 无效、未认证 401、店员双前缀 GET/POST 403 且无审计。

## 测试

定向 service 与 router 测试通过；go vet ./... 通过；go test ./... 全包通过（含既有数据退出执行测试，无回归）；go build ./... 通过。并发测试在 SQLite 下以单连接串行化验证逻辑，MySQL 行锁为生产串行化机制，未做 MySQL 并发实测。

## 遗留风险

PC/H5 入口一致性（移动端 expired 隐藏、pending/paused 入口）属 PATCH-2B，未在本批处理；真实第三方授权接入时需另行设计平台侧撤销与凭证清理；团购链接重新启用无再授权确认，语义已按新授权处理。
