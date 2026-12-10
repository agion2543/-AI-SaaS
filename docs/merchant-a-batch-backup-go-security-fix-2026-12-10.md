# A 阶段：Go 安全基线修复实施报告（2026-12-10）

依据诊断报告 `docs/merchant-a-batch-backup-ci-baseline-diagnosis-2026-12-10.md`（`834901a32acb4b5b74ffcc4ebf85a54229a66988`）。仅 A 阶段，未改 MySQL schema/测试，未开始 B/M2-3，未连服务器、未接触密钥、未真实备份恢复，main 未合并、未部署。

## 版本核实（实施前）

- Go 1.26.11 已由官方发布（2026-11-10，含 net/http 等安全修复）；go.dev 下载 JSON 含 go1.26.11。核实时 1.26 线另有更高补丁 1.26.12，本次按任务采用修复 31 项可达漏洞的最低版本 1.26.11，后续补丁升级另行决定。
- Docker Hub 官方镜像存在 `golang:1.26.11-alpine` 标签（标签 API 返回 200）。
- govulncheck 最新版为 v1.10.0（2026-11-17），本次固定该版本，不再用 `@latest`。
- setup-go 三处均为 `go-version-file: go.mod`，改 go.mod 即统一 CI 版本来源；CI 实跑已证明能解析补丁号（见下）。

## 修改文件（提交 `21d140354045dd614c13a3a59e209b988214d65e`）

| 文件 | 修改 |
|---|---|
| `go.mod` | `go 1.26.0` → `go 1.26.11` |
| `Dockerfile` | `golang:1.26-alpine` → `golang:1.26.11-alpine` |
| `.github/workflows/offline-regression.yml` | govulncheck `@latest` → `@v1.10.0`（扫描保留，未改参数、未忽略漏洞） |
| `README.md` | 技术栈 Go 1.26 → Go 1.26.11 |

`go mod tidy` 后无依赖变化（go.sum 未动），未升级任何第三方依赖。

## 漏洞修复验证

- 原 31 项可达标准库漏洞（旧 CI run 48572870888，最高 GO-2026-6859 需 1.26.11、次高 GO-2026-6809 需 1.26.10）：本地 Go 1.26.11 + govulncheck v1.10.0 `-show verbose ./...` 退出 0，输出 `No vulnerabilities found.`（扫描 32 个模块与 go1.26.11 标准库）。
- 原 14 项导入包 + 3 项模块不可达漏洞：同次 verbose 扫描与 `-scan package ./...` 均无任何漏洞报告，证明该 17 项同属旧标准库、已随工具链升级一并消除，无需单独升级第三方依赖；未发现需要另行记录的依赖升级项。

## 测试结果（本地，Go 1.26.11）

- `go build ./...` 通过；`go vet ./...` 通过；`go test ./...` 退出 0（11 个包 ok）。
- 前端导航测试 `node --test web/src/utils/navigation.test.js`：11/11 通过。
- 前端依赖审计本地 `npm audit` 因 registry 403（policy_denied）未执行成功，不计通过；CI 中该步已实际执行并通过（见下）。
- Docker 构建：本地无 docker，未执行，不计通过；镜像标签存在性已核实，构建验证待有 docker 的环境或 CI 补充。

## CI 结果（提交 21d1403）

- Offline regression run 48578157529：completed/success。全部步骤实际执行并通过，包括此前因 govulncheck 失败被跳过的 Set up Node.js、Run frontend navigation tests、Frontend dependency audit。
- Local offline regression run 48578157694：completed/failure。Offline regression baseline、Windows PowerShell synthetic backup、Isolated Compose config validation 均 success；Isolated MySQL 8 schema lifecycle failure，为 B 阶段已知问题（测试清单冻结 v24），与本次改动无关，未在本阶段处理。

## 未解决与风险

- B 阶段 MySQL schema 测试清单问题仍阻断 Local workflow 全绿，待单独授权。
- Go 1.26.12 已发布；govulncheck 已钉 v1.10.0，两者需约定定期升级，否则可复现性与时效性再次脱节。
- 生产/部署环境实际 Go 版本未验证（未连服务器）；Docker 构建未实测。
- CI 注解：actions/checkout、setup-go、setup-node 目标 Node 20 已弃用、被强制 Node 24 运行，与本次无关，后续可单独升级 action 版本。

下一步动作：暂停等待审阅，未授权不开始 B 阶段、不开始 M2-3、不进入真实环境验证、不部署。
