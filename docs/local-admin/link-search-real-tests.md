# 链接阅读和深度搜索的真实服务测试

这两项 Go 测试供维护人员单独检查 DeepSeek 服务。测试只发送固定的公开材料，使用合成会话和主人权限，不登录 QQ，不读取聊天档案，不修改现有会话权限。日常命令见[链接阅读](link-reading.md)和[深度搜索](deep-search.md)。

**真实请求可能计费。** 一次只选择一项，每项最多发出一次模型 HTTP 请求。服务端可能执行多次搜索或网页抓取，脚本没有金额上限。超时或中断后也可能计费，请先核对结果和账单。

## 先做离线检查

在仓库根目录运行以下命令。使用项目指定的 Go 版本和独立测试工作区，准备好聊天包初始化所需的本机静态资源。测试进程的工作目录为 `plugin/aichat`，不要把日常运行目录用作测试目录。

```powershell
go test ./plugin/aichat -count=1 -run '^Test(ToolCheck|DeepSeekTool|Link|DeepSearch)' -v
```

这里使用临时数据库、合成身份和模拟响应。普通 `go test` 不会启用这两项真实测试，即使对应环境变量已经存在。

同一选择参数也用于[独立 TTS 语音合成测试](tts-real-test.md)。运行下文任一命令时，TTS 不会启用。

## 真实测试前的准备

1. 仅在获准使用配置和额度时执行。确认北京时间处于空闲时段。周一至周五 09:00–12:00 和 14:00–18:00 拦截，含起点、不含终点。脚本在启动和发出请求前各检查一次，工作日遇到法定节假日仍保守拦截。
2. 准备一份有权使用的独立配置库快照。以下 PowerShell 示例把它放在仓库的 `.local/manual-checks/config/plugins.db`。测试以只读方式从 `__resp` 查找唯一的 AI 配置，支持原有配置和命名模型的 Chat 路由。模型需为 DeepSeek 官方 HTTPS 接口、OpenAI 协议、`deepseek-flash`，且已保存模型密钥。深度搜索还检查是否已配置搜索密钥。两项请求都只使用 Chat 模型密钥。
3. 使用未创建或空的独立输出目录。两个示例使用不同目录。命令按项选择，不要批量执行。测试用的权限来自合成配置，不验证日常 QQ 会话开关、搜索权限或 Agent 路由。

### 链接阅读

[链接阅读脚本](../../plugin/aichat/read_link_real_test.go)询问公开的语音识别说明页，核对读取凭据、时长、大小、格式和流式识别提示。最长等待 90 秒。

```powershell
$env:LINK_REAL_CONFIG_DB = (Resolve-Path -LiteralPath '.local/manual-checks/config/plugins.db' -ErrorAction Stop).Path
$env:LINK_REAL_OUTPUT = Join-Path $PWD '.local/manual-checks/link-01'
go test ./plugin/aichat -count=1 -run '^TestRealLinkReadingOnce$' -v -args -real-deepseek-tool=link
```

### 深度搜索

[深度搜索脚本](../../plugin/aichat/deep_search_real_test.go)用固定问题比较 Europa Clipper 和 Juice 的发射与抵达木星时间。程序生成的引用清单须同时包含 NASA 和 ESA 的 HTTPS 来源。最长等待 180 秒。

```powershell
$env:DEEP_SEARCH_REAL_CONFIG_DB = (Resolve-Path -LiteralPath '.local/manual-checks/config/plugins.db' -ErrorAction Stop).Path
$env:DEEP_SEARCH_REAL_OUTPUT = Join-Path $PWD '.local/manual-checks/search-01'
go test ./plugin/aichat -count=1 -run '^TestRealDeepSearchOnce$' -v -args -real-deepseek-tool=search
```

## 如何核对结果

先看对应的测试名和 `PASS`、`FAIL` 或 `SKIP`。未选中的测试会跳过。选中后缺少配置或输出路径会失败。两项均拒绝重定向，响应上限为 2 MiB，不自动重试。

| 本机文件 | 如何判读 |
| --- | --- |
| `attempt.lock` | 写入前独占目录，失败也保留标记。仅有标记不能证明请求已经发送。不要删锁重跑或复用旧目录。 |
| `request.json` | 发送前保存的固定请求体，不含认证头。若在发送前进入高峰时段，可能已写文件但未发请求。 |
| `result.json` | 查看 `calls`、`httpStatus`、`elapsedMs`、`error`、`answer` 和 `usage`。统计包含服务端返回的输入、缓存命中和未命中、输出 token 及工具次数。`null` 表示未知，不能按 0 计算。 |

`passed` 仅表示自动检查结果。`semanticReview` 保留为 `pending`，需人工核对原网页、引用和答案，尤其是公开页面更新或计划日期变动时。只有 `SKIP` 或没有结果文件时，不能据此认定验收通过。出现中断时先确认是否已经计费。

[共用检查代码](../../plugin/aichat/deepseek_tool_real_test.go)不保存原始响应、网页签名或内部推理。配置快照和输出文件只留在本机，不要随提交、截图或故障反馈公开。

## 本次验证范围

2026-12-30 完成两项脚本及[离线回归](../../plugin/aichat/deepseek_tool_real_offline_test.go)。用合成数据检查模型选择、跨时段拦截、并发占用、失败不重试、输出隔离和来源核验。未调用真实服务或发送 QQ 消息。改动仅涉及 Go 测试和文档，无需部署或重启机器人。
