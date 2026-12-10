# M2-1 manifest v3 公共解析与数据结构（2026-12-10）

基线：M1 定版 `316b4d21a54a7c685f9d23a6c524dbfd78e6ce1e`，分支 `dev/mainline`，执行前工作区干净。本子任务只做执行前检查与 M2-1，未连服务器、未接触 age identity/密钥/`.env`、未执行真实备份/解密/恢复、未合并 main、未部署，未进入 M2-2。

## 执行前映射（M1 设计 → 现有代码）

| M1 要求 | 现状 | 本子任务处置 |
|---|---|---|
| 2.1 严格 KV 语法 | `parse_kv_file` 已实现（ASCII/LF/无 BOM/CR/NUL/键唯一/64KiB/单行 512） | 沿用不改 |
| v1/v2 独立解析、未知版本退出码 2 | `validate_manifest` 只认 v1/v2，未知 format 退出码 2 | 保留语义，拆为 `_validate_v1/_validate_v2/_validate_v3` 分流 |
| v3 字段表 2.2 | 无 | 新增 `MANIFEST_V3_FIELDS` 常量与 `_validate_v3` |
| v3 未知键一律拒绝（含 pause_* 与旧时间戳名） | v1/v2 未知键字符集校验后丢弃、未知 `rows_*` 拒绝 | v3 全未知键拒绝；v1/v2 维持现状（含未知 `cross_*` 丢弃） |
| `key_tables_version=1` 对应现 12 表 | `KEY_TABLES` 硬编码 | 新增 `KEY_TABLES_VERSION`/`KEY_TABLES_BY_VERSION`，未知版本拒绝 |
| 时间戳顺序与 `snapshot_window_seconds` 复算、≤3600 | v2 仅正则校验 | v3 真实日历校验、顺序校验、窗口复算与上限 |
| 密文字节数 >0 | v2 允许 0 | v3 拒绝 0，v2 不变 |
| `orphan_total` 必填、可非 0 | 期望值汇总产出 13 类 orphan，v2 manifest 不含合计 | v3 必填规范整数，非零可解析（报告项语义在演练侧，后续子任务） |
| 固定提示文本 | 生产者写死两行 | v3 解析器按固定文本精确校验 |
| 演练按版本显式分流（2.3） | 演练脚本多处 `==2` 分支，v3 会落入非 v2 路径 | **不在 M2-1 范围**；当前生产者仍只产 v2，无 v3 批次产生，中间提交不宣称可用，须在后续子任务完成分流后才可产 v3 |
| 旧自动接管机制清理 | failsafe/state 子命令仍在 | 不在 M2-1 范围，按 M1 第 7 节顺序后续子任务删除 |

未发现 M1 设计与现有代码无法直接兼容的冲突，无需修订 M1。

## 实际变更

- `scripts/shangqing-backup-common.py`：新增 `MANIFEST_FORMATS`、`KEY_TABLES_VERSION`、`KEY_TABLES_BY_VERSION`、`V3_CONSISTENCY`、`V3_SNAPSHOT_WINDOW_MAX_SECONDS`、固定提示文本常量、`MANIFEST_V3_FIELDS`；`validate_manifest` 拆分三版本校验，v1/v2 规则逐字保留；`_known_keys(3)` 供解析输出与未知键判定；`parse-manifest` 对 v3 输出全部已知字段与 `manifest_version=3`。
- `scripts/test-backup-common.py`：新增 `v3_manifest` 夹具与 10 项 v3 测试。
- 本报告。

未修改：备份/演练 shell 脚本、systemd unit、安装脚本、Go 代码、failsafe/state 机制。

## 测试

`python3 scripts/test-backup-common.py`：74 项全部通过（原 64 项 + 新增 10 项），失败 0。新增覆盖：v3 正常解析与 CLI 输出 `manifest_version=3`、`orphan_total` 非零可解析；未知版本（v4/v3x）退出码 2；未知键与 pause_*/旧时间戳名/未知 rows_/cross_ 拒绝；13 类必填字段缺失拒绝；consistency 与固定提示文本精确校验；密文字节 0 拒绝；窗口复算不一致、>3600 拒绝、=3600 允许；时间戳逆序、created_at 过早、非法日历日期、24 时、带时区偏移拒绝；`key_tables_version` 未知/前导零、负数、超上限、table_count=0、non_applied 非零、大写 SHA 拒绝；batch 格式与文件名派生。

## 未覆盖与风险

- 合成测试不证明真实环境；无真实 v3 批次、未做演练分流与 passed 判定（后续子任务）。
- v3 生产者尚未实现，`dump_parameters_sha256` 的参数清单摘要生成在 M2-2/M2-4 落地；本子任务只校验其格式。
- healthcheck/observability 对 format 已知三值的校验属 M3，未在本子任务处理。
- 已知 P0/P1：无（本子任务范围内）。

下一步动作：暂停等待审阅，未授权不开始 M2-2、不进入真实环境验证、不部署。
