# M2-2 定向修复：数据库凭据环境变量隔离（2026-12-10）

## 基线与范围

- M1.4：`316b4d21a54a7c685f9d23a6c524dbfd78e6ce1e`
- M2-1：`533708d72d58278a53d690103bf404f0fb8c7fa0`
- M2-2：`a7cacfe6e3dfb91eda41d703f6d587141dfb62e4`（实施前 HEAD，分支 `dev/mainline`，工作区干净）
- 本次提交：见文末（提交后回填完整 SHA 的提交即本文件所在提交，以汇报 SHA 为准）
- 范围：仅修复 `scripts/backup-mysql.sh` 中 `run_db_client()` 的环境变量隔离缺口并补测试。未改 M1 设计、非 InnoDB 门禁、mysqldump 参数与参数摘要、导出完整性规则、uploads/manifest/latest 状态机、systemd unit、安装脚本、failsafe/自动接管机制；未连服务器、未接触 age identity/密钥/真实凭据、未真实备份/恢复、main 未合并、未部署。

## 问题与修复

修复前：

```bash
run_db_client() {
  if [[ -n "$DB_PASSWORD" ]]; then
    MYSQL_PWD="$DB_PASSWORD" "$@"
  else
    env -u MYSQL_PWD "$@"
  fi
}
```

`DB_PASSWORD` 本身若是调用方导出的环境变量，bash 赋值保留其导出属性，mysql/mysqldump 子进程仍可继承读取原始密码变量；无密码分支也未移除 `DB_PASSWORD`。

修复后：

```bash
run_db_client() {
  if [[ -n "$DB_PASSWORD" ]]; then
    env -u DB_PASSWORD MYSQL_PWD="$DB_PASSWORD" "$@"
  else
    env -u MYSQL_PWD -u DB_PASSWORD "$@"
  fi
}
```

安全性质：有密码时 mysql/mysqldump 仅经 `MYSQL_PWD` 收到密码、`DB_PASSWORD` 在子进程中未设置、密码不进命令行参数；无密码时子进程既不继承残留 `MYSQL_PWD` 也不继承 `DB_PASSWORD`，不会误用父环境遗留密码。连接参数、命令参数、退出码传递与失败关闭行为不变。age 子进程原有 `env -u MYSQL_PWD -u DB_PASSWORD` 保持不变。

## 修改文件

| 文件 | 修改原因 |
|---|---|
| `scripts/backup-mysql.sh` | `run_db_client()` 两分支均 `env -u DB_PASSWORD`，无密码分支同时移除残留 `MYSQL_PWD`；注释同步说明 |
| `scripts/test-backup-mysql.sh` | mock mysql/mysqldump 记录子进程实际环境中 `DB_PASSWORD`/`MYSQL_PWD` 的 set/unset 状态；新增无密码隔离场景；成功场景增加隔离与泄露断言 |
| `docs/merchant-a-batch-backup-m2-2-credential-isolation-fix-2026-12-10.md` | 本报告 |

## 测试（合成 mock，非真实 MySQL）

测试实际执行子进程并由 mock 检查自身环境，不以源码字符串存在为据；报告与日志不打印合成密码明文。

- A mysql 凭据隔离：父环境导出合成 `DB_PASSWORD` 且带旧 `MYSQL_PWD`；mock mysql 实测 `MYSQL_PWD` 等于预期密码、`DB_PASSWORD` 未设置。通过。
- B mysqldump 凭据隔离：同上条件，mock mysqldump 实测 `MYSQL_PWD` 等于预期密码、`DB_PASSWORD` 未设置。通过。
- C 无密码环境：父环境带合成 `DB_PASSWORD` 与残留 `MYSQL_PWD`，以显式空 `DB_PASSWORD` 调用；mock mysql/mysqldump 实测两变量均未设置。通过。
- D age 环境隔离：有密码与无密码两场景下 age 均实测两变量未设置（保留并扩展原断言）。通过。
- E 泄露检查：stdout、stderr、mysql/mysqldump/age 参数记录与环境状态记录中均无合成密码明文，也无残留旧密码明文。通过。
- 回归证明：将新测试对修复前 `backup-mysql.sh`（M2-2 版本）运行，失败于 `mysql child could read DB_PASSWORD`，证明测试能捕获原缺口。

回归结果：

- `scripts/test-backup-mysql.sh`：26 个 mock 场景全部通过（原 24 + 新增隔离场景 2），失败 0。
- `scripts/test-backup-common.py`：74 项 OK。
- `scripts/test-restore-drill.sh` 合成集成：284/284 通过（passed=284 failed=0）。
- `scripts/test-backup-integrity.sh`、`test-backup-retention.sh`、`test-backup-mysql-reflection.py`：均 PASS（退出码 0）。
- `bash -n` 两脚本通过；ShellCheck 未安装，未运行。
- `test-backup-restore-age.sh` 需本地 age/MySQL，本次未执行（与 M2-2 相同）。

以上均为合成/mock 测试，不构成真实 MySQL 或真实环境验证。

## 未验证事项与后续

- 真实 MySQL 客户端在真实账号/权限下的行为、对象可见性与最小权限矩阵仍为 M7 验证项，本次未宣称通过。
- 调用方 `shangqing-backup.sh` 向 `backup-mysql.sh` 传递 `DB_PASSWORD` 的方式未在本次范围修改；其自身期望值采集子进程的环境隔离不在本次定向修复范围内，后续子任务改造调用方时一并核对。
- 无已知未解决 P0/P1（本定向范围）。

## 提交

- 提交信息：`fix(backup): isolate database password environment`
- 完整 SHA：以本次独立提交汇报为准（本文件随该提交一同推送 `dev/mainline`）。
- 完成后暂停等待独立审阅，不自动进入 M2-3、不进入真实环境验证、不部署。
