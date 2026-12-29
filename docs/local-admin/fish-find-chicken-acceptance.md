# 鱼鱼找鸡接入与复验

[使用与配置](fish-find-chicken.md) · [独立工具说明](../../plugin/fishfind/runtime/README.md) · [MIT 许可证](../../plugin/fishfind/runtime/LICENSE)

## 本次交付范围

2026-12-29 从 `master` 的 `0ba0bb67` 单独整理。接入 `fishfind` 插件和内嵌的 Node.js 工具，保留独立 CLI、OneBot 适配器、示例配置和原 MIT 许可。启动入口只增加插件导入。真实配置、浏览器资料、临时缓存及验收数据留在本机。

| 问题 | 复验结果 |
| --- | --- |
| 原 Base64 校验在 5 MiB 和 20 MiB 样本上触发正则栈溢出 | 分开检查长度、字符和末尾填充。上限内样本可解码，超过 20 MiB 一字节及无效填充均被拒绝 |
| 引用回执中接收目标与私聊对象矛盾，或消息类型与群号不一致 | Go 入口和独立适配器均拒绝冲突回执，仍接受可核对的机器人发出消息。引用编号按一致的十进制形式检查，保留负编号兼容性 |
| 独立适配器的回送目标可能与事件不一致，失败回执中的图片仍可进入查询 | 在回复与读图前核对会话，失败回执不再触发模拟上传 |
| 撤回与测试批次边界 | 宿主先提示引用已撤回，不再调用 `get_msg`。两个批次分别使用独立状态目录，结束后普通请求恢复原目录 |

## 自动化与隔离检查

- Go 顶层测试共 178 项通过，含插件 6 项、验收工具 2 项和聊天组件 170 项。4 项重点测试各复跑 5 次。相关包和独立验收脚本通过 `go vet`。
- 17 项 Node 离线测试通过。默认配置与示例一致，普通目录和两个测试批次各释放 12 份资源，逐文件与源码核对通过。另一个副本放入模拟配置和浏览器资料后重建，程序与干净副本逐字节一致。命令行环境检查通过。
- Windows 候选程序通过 11 项插件进程检查。独立 OneBot 和本地模拟搜图接口覆盖插件开关、命令、附图、引用、跨会话限制、撤回、内网地址拒绝和测试目录切换。5 次模拟上传均由本地代码拦截。
- 整机隔离的 153 项检查通过。另用 7 次本地模拟模型请求检查测试记忆、批次隔离、凭据指令过滤和测试结束后的普通会话。
- 本次未向外部引擎或图床上传图片，未调用真实模型，未发送真实 QQ 消息，未替换日常程序。真实搜图可用性、候选结果质量和 QQ 收件仍未验证。

## 复验方法

在准备好项目固定资源的独立 Windows 副本中执行。使用 Go 项目要求的工具链、Node.js 22+，浏览器自检需要安装 Edge 或 Chrome。不要复用日常机器人的配置、数据、浏览器目录或登录连接。

```powershell
go test -count=1 -shuffle=on -skip '^TestReal' ./plugin/fishfind ./internal/adminqa github.com/FloatTech/zbputils/chat
go vet ./plugin/fishfind ./internal/adminqa github.com/FloatTech/zbputils/chat
go vet ./scripts/smoke-fishfind.go
node --test ./plugin/fishfind/runtime_test.mjs
node plugin/fishfind/runtime/bin/fish.mjs --check --config plugin/fishfind/runtime/config.example.json
go generate main.go
go build -trimpath -o .local/bin/zerobot-fishfind.exe .
go run ./scripts/smoke-fishfind.go
go run ./scripts/smoke-test-isolation.go -binary-name zerobot-fishfind.exe
go run ./scripts/smoke-local-admin.go -binary-name zerobot-fishfind.exe
```

## 历史版本

2026-11-02 的旧候选曾完成备份部署和独立检查。当时只用合成色块做过一次在线查询，Lens 返回来源候选但没有账号，SauceNAO 和 trace.moe 当次解析超时。旧候选的部署及在线记录仅适用于当时版本。本次按独立分支交付，未重复进行在线查询或日常部署。
