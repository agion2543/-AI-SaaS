# 商家登录页表单顺序修复小结（2026-11-28）

开发主线 `dev/mainline`，1 个提交 `4b6e0e4`，已推到 GitHub，0 ahead，工作树干净。

## 改了什么（只改布局）
- `web/src/views/merchants/MerchantLoginView.vue`：切换按钮（密码登录 / 验证码登录）从手机号与密码输入框之间挪到输入框上方；顺序现为标题 → 切换按钮 → 手机号 → 密码/验证码 → 登录按钮 → 注册/忘记密码。
- `web/src/mobile/merchant/MerchantLogin.vue`：切换按钮从输入框下方挪到输入框上方（logo 区之下、手机号字段之上）；`.mode-switch` 的 padding 由 `16px 16px 0` 改为 `0 16px 16px`（朝向输入框一侧留白）。
- 平台超管 `LoginView.vue` 顺手看过：没有切换按钮，只有账号+密码两个输入框收在一起，不存在同样问题，未动。
- 保留：开发验证码固定码 123456 的标注、未注册手机号引导弹窗、注册与忘记密码入口；未改任何逻辑、接口、权限。

## 验证
- `go build`、`go vet` 通过；`go test ./...` 通过（与 e53f403 一致，404 通过 / 32 跳过 / 0 失败）；JS 全量 142 通过；`vite build` 通过（仅既有 chunk 体积警告）。
- 真实浏览器验证（一次性 MySQL 8.0.46 + 全新迁移到 v18 + 后端 + vite + Playwright）：PC 与移动端各 21 项检查里本页相关项全过——DOM 顺序断言切换按钮在手机号输入框之前（两种模式下均测）、密码/验证码模式切换后对应输入框正常显示与隐藏、开发固定码标注、注册/忘记密码入口可见；零 pageerror。验证中发现并绕过两个环境问题（非产品 bug）：`/tmp/start-verify.sh` 的受限 PATH 里没有 npm，vite 需手动启动；移动端入口是 `mobile.html` + hash 路由（`/m/merchant/login` 在主入口会被重定向到超管登录）。
- 验证环境已全部停止并清理（mysqld、后端、vite、无残留进程与数据目录）。

## 截图（`本地工作区文件（未进仓库）`，只拍重点页）
- `login-fix-pc-password.png`（PC 密码模式）、`login-fix-pc-code.png`（PC 验证码模式）
- `login-fix-mobile-password.png`（移动端密码模式）、`login-fix-mobile-code.png`（移动端验证码模式）

## 遗留
无新增遗留。验证码仍是开发固定码 123456，未接真实短信。
