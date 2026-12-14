# M-B2-B0-1-PATCH-2 长数字分隔格式脱敏边界补修报告（2026-12-14）

基线远端 `dev/mainline`：`665711c4093e1e265787693a8bdf40943cd3176c`；`main` 未合并、未部署，未调用真实模型。仅修改授权两文件与本报告：`internal/service/ai_service.go`、`internal/service/ai_b0_test.go`。

问题复现：先加测试 `TestB0Patch2LongDigitGroupNotSliced` 并确认失败——空格分组 20 位 `4000 0000 0000 0000 006 7` 的前 19 位被脱敏，传给 Provider 的 Prompt 变成 `[疑似银行卡号已脱敏] 7`，与“20 位以上数字串不切片脱敏”规则不一致。

修复：`maskSuspectedBankCardNumbers` 不再只看匹配前后紧邻字符，新增 `digitGroupExtent` 按“数字可由单个空格/连字符连接”扩展出完整数字组范围；完整组与正则匹配不一致（即组长超过 19 位）时整体保留、不切片。15–19 位且符合现有窄启发式与 Luhn 的号码仍局部脱敏；前缀规则未扩大、不维护 BIN 名单、不整单拒绝；手机号/邮箱/身份证逻辑未动。

测试（验证最终传给 Provider 的 Prompt）：连续 20 位、空格分组 20 位、连字符分组 20 位、前 19 位 Luhn 通过再追加第 20 位、末组 4 位的分组 20 位均整体保留；19 位有效、连字符分组 16 位、Amex 分组 15 位仍脱敏；价格/日期/规格/短编号不误伤。原银行卡矩阵与 PII 测试全过。

回归：`go vet ./...` 通过，`go test ./...` 全过；前端构建成功；Node 553/554，唯一既有 `mobileMerchantCoupons` 的 `phone: phone.value` 失败与基线一致。六入口仍统一走 `callAIAndRecord`，无 `_ = recordAIUsage`、无记账盲重试残留；Context 传递与 nonce 逻辑未改。

下一步动作：暂停等待 ChatGPT 再次独立复核，未授权不启动 B0-2/A1/A2/B1/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
