# A 阶段补充收尾：Go 1.26.12 与 Docker/CI 复核（2026-12-10）

- 官方依据：Go 官方 golang-announce 于 2026-12-08 发布 Go 1.27.5 与 Go 1.26.12（含 6 项标准库安全修复）；1.26 线最新补丁为 1.26.12，未见更高 1.26 补丁。Docker Hub 存在 `golang:1.26.12-alpine` 标签。
- 更新：1.26.11 → 1.26.12。修改 `go.mod`（go 1.26.12）、`Dockerfile`（golang:1.26.12-alpine）、`README.md`；GitHub Actions 经 `go-version-file: go.mod` 自动同步，govulncheck 保持固定 v1.10.0。代码提交 `8a494bcdbf172eb0215882d048b0bc2ae5f5bf4c`。
- 本地验证（Go 1.26.12）：`go version` 为 go1.26.12；`go build ./...`、`go vet ./...`、`go test ./...` 全部通过；govulncheck v1.10.0 `-show verbose ./...` 输出 `No vulnerabilities found.`，退出 0。原 31 项可达与 14+3 不可达在 1.26.11 已清零，1.26.12 继续清零并覆盖新增 6 项标准库修复。
- Docker：当前环境无 docker 命令，构建未验证；镜像标签存在不等于构建通过。
- CI（提交 8a494bc）：Offline regression run 48582753093 success（前端等后续步骤已执行）；Local offline regression run 48582753394 failure，仅 Isolated MySQL 8 schema lifecycle 失败，Windows PowerShell 与 Compose 成功。该失败与 v27 测试清单基线问题一致，属 B 阶段，未归因于 Go 工具链。
- 遗留：Docker 真实构建待有引擎环境验证；MySQL schema 生命周期待 B 阶段；未改 MySQL、未连服务器、未接触密钥、main 未合并、未部署。
