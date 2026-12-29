# 云端画图与额度核对记录

2026-12-29，从 `master` 的 [7a5cfef7](https://github.com/qiye-yuri/ZeroBot-Plugin/commit/7a5cfef7d8ff58412be56181829933564b3fae34) 单独整理。使用步骤见 [GPT Image 2.6](aiimage-26.md) 和[用量、额度与对账](aiimage-usage-costs.md)。本批包含静态画图、确认额度、组织对账及必要的命令和后台接入。动图与本地 SD WebUI 功能单独处理。

## 合并与复验

2026-12-29，[PR #77](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/77) 已合入 `master`，共 1 个提交、46 份文件。[合并提交 `30a9d59a`](https://github.com/qiye-yuri/ZeroBot-Plugin/commit/30a9d59a84d7a47246ee3f9f42bdacce21d6dc9f) 的两个父提交依次为 `7a5cfef7` 和 [`4c5faeb8`](https://github.com/qiye-yuri/ZeroBot-Plugin/commit/4c5faeb8bd53f27fb2f844234c73276efc073483)。合并文件树与送审版本完全一致。GitHub 未返回 CI 检查项，未发现待处理的审查意见。

合并前从送审提交重新构建，程序与上传时留存的候选逐字节一致。下文的 215 项 Go 顶层测试、独立对账命令测试、47 项界面检查、153 项后台整机检查和 24 种模拟响应组合均复跑通过。29 项定向测试另做 5 轮乱序复跑。通过两个独立数据库连接模拟确认额度和写入对账记录失败，连续 5 轮验证事务回滚、跨年、到期边界与迟到的低额账单。

隔离升级后，两笔旧记录逐字段未变。另取用完额度后的账本副本，恢复升级前的配置，暂停画图后回退程序，再次升级。三个阶段的账本文件均逐字节不变，旧程序仍读取原月预算，再次升级后仍使用原额度周期，剩余金额为零。此演练没有更换日常程序，也未访问真实账户。

## 本批修正

| 核对项 | 结果 |
| --- | --- |
| 2.6 的低画质方图 | 原估价为 823 个输出 Token。[官方示例](https://developers.openai.com/api/docs/guides/image-generation.md#calculating-costs)给出 824 个。预留按整 Token 向上取整，核对了五档质量和三种标准尺寸 |
| 旧额度表单 | 原实现会接受绘图完成前打开的表单，将 0.90 美元错误恢复为 1 美元。现在首次启用和再次确认均核对绘图记录版本，在途任务也会阻止替换 |
| 配置切换 | 私聊切回旧模型会留下不兼容的复杂度，现已清除。2.6 两款模型之间私聊切换保留原设置。后台质量选项移除重复的版本号 |
| 额度和用量写入 | 放行检查和预留在同一事务中。结算与用量同时写入，模拟写入失败时整笔回滚，重复结算不记第二次 |
| 两种费用范围 | 项目查询与组织对账共用固定地址、代理校验、分页和精确金额解析。测试覆盖跨页金额、异常响应、只读预览、显式应用及查询期间更换凭据 |

## 隔离验证

使用独立数据目录、合成身份、本机 OneBot 和模拟图像接口。两种换行副本各自构建，重复执行的检查只列一次。

- Git 原始换行副本通过 215 项 Go 顶层测试，其中绘图插件 46 项、计价与费用 4 项、后台 165 项。独立对账命令另有 1 项测试。相关包和脚本通过 `go vet`，本批 24 份 Go 文件通过格式检查。
- Windows 换行副本对 29 项定向测试乱序运行 3 轮。两份副本各通过 47 项离线浏览器测试，其中绘图设置 16 项、共用草稿和其他设置 31 项。
- 两份候选各自验证了月预算、实际额度、2.5 向后兼容、2.6 复杂度、流式预览、帮助及引用撤回。预算专项通过 3 次本机模拟请求确认用尽后停止、拒绝旧表单、重启不恢复金额。测试隔离专项使用 7 次本地模拟模型请求，覆盖跨批次隔离和测试结束后的普通请求。
- 两份候选各通过 153 项后台整机隔离检查。另用本机模拟接口回放两款 2.6 模型、六档画质和普通／流式响应共 24 种组合，逐项核对请求参数、预留、结算及后台余额。
- 从上版留存程序生成两笔合成历史记录，停止程序并备份配置与账本后，换用 Git 原始换行候选启动。旧配置版本不变，已占用 0.20 美元、其中未确认的 0.10 美元保持不变。两行历史数据逐字段一致，未补算旧用量。切换实际额度后再重启，余额限制仍生效，SQLite 完整性检查通过。

## 复跑入口

在备有项目固定资源的独立 Windows 副本中执行。使用项目指定的 Go 工具链、Node.js 22 及以上版本、Playwright 和 Chrome。终端从项目根目录启动。Go 测试会以各包目录为工作目录，离线复跑前按 [PrepareFixture](../../internal/adminqa/harness_windows.go) 的清单，在副本根目录及 `plugin/aiimage`、`internal/localadmin` 下分别准备固定资源，避免初始化时尝试联网获取图片和字体。不要把日常服务的数据、配置、浏览器资料或登录连接复制到测试目录。

```powershell
go test -count=1 -shuffle=on -skip '^TestReal' ./internal/imagegen ./plugin/aiimage ./internal/localadmin
go test -count=1 ./scripts/audit-image-credit.go ./scripts/audit-image-credit_test.go
go vet ./internal/imagegen ./plugin/aiimage ./internal/localadmin
go vet ./scripts/audit-image-credit.go ./scripts/audit-image-credit_test.go
go vet ./scripts/smoke-aiimage-budget.go
node --test --test-concurrency=1 scripts/test-ai-image-ui.mjs scripts/test-ai-discard-ui.mjs scripts/test-ai-draft-fields-ui.mjs scripts/test-ai-draft-ui.mjs
go generate main.go
go build -trimpath -o .local/bin/zerobot-image-credit.exe .
go run ./scripts/smoke-aiimage-budget.go -binary .local/bin/zerobot-image-credit.exe
go run ./scripts/smoke-aiimage25.go -binary .local/bin/zerobot-image-credit.exe
go run ./scripts/smoke-aiimage-options.go -binary .local/bin/zerobot-image-credit.exe
go run ./scripts/smoke-aiimage-help.go -binary .local/bin/zerobot-image-credit.exe
go run ./scripts/smoke-recall.go -binary .local/bin/zerobot-image-credit.exe
go run ./scripts/smoke-test-isolation.go -binary-name zerobot-image-credit.exe
go run ./scripts/smoke-local-admin.go -binary-name zerobot-image-credit.exe
```

## 验证边界

上述命令只针对隔离环境。实际账户对账命令不属于自测步骤。本次没有替换日常程序、修改真实账本、调用付费模型、查询真实组织费用或收发真实 QQ 消息。2.6 的 low、medium 和 auto 仍保留预留。标准尺寸的估价示例不能证明实际扣费方式，也不验证所有自定义尺寸的最终价格。分支交付与合入、日常部署分别记录。
