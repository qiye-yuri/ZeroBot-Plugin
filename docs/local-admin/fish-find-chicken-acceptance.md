# 鱼鱼找鸡接入与复验

[使用与配置](fish-find-chicken.md) · [独立工具说明](../../plugin/fishfind/runtime/README.md) · [MIT 许可证](../../plugin/fishfind/runtime/LICENSE)

## 合并与复验

2026-12-29 [PR #76](https://github.com/qiye-yuri/ZeroBot-Plugin/pull/76) 已合入 `master`，共 2 个提交、26 份文件。[合并提交 `e1eeb310`](https://github.com/qiye-yuri/ZeroBot-Plugin/commit/e1eeb310ad324f9edd17b76fa73ce88a2df18823) 的两个父提交依次为 `0ba0bb67` 和 `4ecf984a`，完整文件树与复验版本一致。GitHub 未返回 CI 检查项，未发现待处理的审查意见。

合并前从送审提交重建，候选程序与上传前的程序逐字节一致。下文的 178 项 Go 测试、17 项 Node 测试、11 项插件进程检查、153 项整机隔离检查和 7 次本地模拟模型请求均已复跑通过。插件的 6 项 Go 测试另做 5 轮乱序复跑。静态检查及本地文档链接检查通过。

首次复查时，Windows 上启动空 Node 子进程就用了约 8.4 秒，命令行和文件拒绝测试多次触发 10 秒上限。第二个提交仅修改离线测试，给子进程留出 30 秒启动与运行时间，并显式检查进程错误。预期退出码和错误内容仍须匹配。代理检查的连接超时仍为 3 秒。原始换行和 Windows 换行两份副本各通过 17 项 Node 测试。

用旧版留存程序和从合并前主分支重建的程序分别做一轮隔离部署。每轮在独立 OneBot 环境里停止旧程序，备份并核对 21 份程序、配置与合成数据文件，完成升级、重启、回退和再次升级的 25 项检查。跨群和目标冲突的私聊引用均被拒绝，合法引用和多图选择可查询。运行中关闭查询立即生效，重启后冷却生效。仅恢复旧程序时，原配置和浏览器资料保持不变，再次升级后仍能查询。

插件进程复验拦截了 5 次模拟上传，两轮升级复验各拦截 10 次，共 25 次。没有向外部引擎或图床发送图片，未调用真实模型或收发真实 QQ 消息。日常程序、配置和插件开关保持原样。线上搜图效果和真实 QQ 收件仍未验证。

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
