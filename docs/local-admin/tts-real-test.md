# 独立 TTS 语音合成的真实服务测试

维护人员可用[单次合成测试](../../plugin/aichat/tts_real_test.go)检查配置、请求和 WAV 文件。日常在 QQ 里朗读文字请看[独立 TTS 用法](tts.md)。这里只测试合成，不连接 QQ，不调用聊天模型、QQ 音色或语音识别。

**真实请求可能计费。** 默认跳过。即使已有环境变量，也要显式选择 `-real-deepseek-tool=tts` 才会启用。每次最多发出一次 TTS 请求，不跟随重定向，不自动重试。超时或未保存音频也可能计费。

## 先做离线检查

在独立测试工作区的仓库根目录打开 PowerShell，使用项目指定的 Go 版本。先准备好聊天包初始化需要的本机静态资源。测试进程在 `plugin/aichat` 下运行，请与日常服务的数据目录分开。

```powershell
go test ./plugin/aichat -count=1 -run '^Test(TTS|ToolCheck)' -v
```

这条命令运行[语音合成回归](../../plugin/aichat/tts_test.go)、[脚本离线回归](../../plugin/aichat/tts_real_offline_test.go)和共用检查。使用合成身份、临时数据库和模拟响应，不需要真实密钥或音频样本。

## 单次真实合成

1. 确认有权使用配置和额度。按北京时间，周一至周五 09:00–12:00、14:00–18:00 禁止发起，含起点、不含终点。工作日遇到法定节假日仍保守拦截。启动时和发出请求前各检查一次。
2. 在 `.local/manual-checks/config/plugins.db` 准备一份独立配置库快照。脚本以只读模式从 `__resp` 查找唯一的 AI 配置，只取已保存的 DeepSeek 搜索密钥 `WebSearch.Key`。无需另配聊天模型。使用合成会话和主人权限，不能据此确认日常会话的开关和角色授权。
3. 选择尚未创建或为空的独立目录。以下示例用 `.local/manual-checks/tts-01`。缺少配置或输出路径时，已选中的测试会失败。切勿删除旧锁重复请求。

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $env:TTS_REAL_CONFIG_DB = (Resolve-Path -LiteralPath '.local/manual-checks/config/plugins.db' -ErrorAction Stop).Path
    $env:TTS_REAL_OUTPUT = Join-Path $PWD '.local/manual-checks/tts-01'
    go test ./plugin/aichat -count=1 -run '^TestRealTTSOnce$' -v -args -real-deepseek-tool=tts
}
```

脚本固定使用 `stella` 音色和以下中文样本。请求只发往 DeepSeek 官方 `/v1/tools/tts`，最长等待 120 秒。[链接阅读和深度搜索](link-search-real-tests.md)共用同一个选择参数，每次只选其中一项。

> 这是一段独立语音合成测试。明天上午九点开会，请带十二个传感器。测试总额五百五十元，尚未付款。

## 如何核对结果

先看 `TestRealTTSOnce` 的状态。`SKIP` 表示未运行。即使显示 `PASS`，也需要人工听取音频，并按服务商账单核对费用。

| 本机文件 | 核对内容 |
| --- | --- |
| `attempt.lock` | 先独占目录再写入其他文件。即使失败也保留锁。仅有锁不能证明请求已发送。 |
| `request.json` | 固定朗读文本和合成参数，不含认证头。若准备期间进入高峰时段，可能已写文件但未发请求。 |
| `result.json` | 查看 `calls`、`httpStatus`、`elapsedMs`、`passed`、`error`。成功时检查 `audioDurationMs`、`audioNonzero` 和 `wavSHA256`。 |
| `tts.wav` | 通过音频检查后保存的 24 kHz、16 位单声道 WAV，最长 120 秒。试听时核对时间、数量、金额和未付款等内容。 |

样本有 46 个 Unicode 字符。项目按汉字计 2 个、其他字符计 1 个，`locallyCalculatedBillingCharacters` 为 87。脚本未从账单取数，`providerBillingCharacters` 和 `providerChargeAmount` 保持 `null`，实际金额未知。自动检查会拒绝全零音频，音质和朗读内容仍需人工判断，`semanticListeningVerified` 保持 `false`。

如果测试中断或文件不完整，先查本机结果和账单。配置快照和测试输出只留本机，勿公开。脚本不另存原始 PCM、响应头或服务商错误正文。不要把本次中文音频当作英文语音识别样本。

## 验证范围

2026-12-30 完成脚本和[共用请求检查](../../plugin/aichat/deepseek_tool_real_test.go)的离线回归，覆盖只读配置、跨时段拦截、并发占用、异常响应、音频保存和费用字段。未调用真实服务，未试听真实音频，未验证实际费用或 QQ 收件。仅涉及 Go 测试及文档，无需部署或重启机器人。
