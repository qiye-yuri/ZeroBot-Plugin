# 鱼鱼找鸡 1.0.1

基于 1.0.0 源码修订，保留 [MIT 许可证](LICENSE)。工具从相似图片的来源页面、链接和标题提取候选账号，结果仅供核对来源，不能确认人物身份。

## 环境与命令行

需要Node.js 22+；浏览器引擎需要Edge/Chrome。无需安装npm依赖。自动定位Windows常见安装路径，其他系统或自定义安装位置通过`browserExe`指定。

复制`config.example.json`为`config.json`，按实际网络填写`proxy`和`browserExe`。

```sh
node bin/fish.mjs --check
node bin/fish.mjs image.png
node bin/fish.mjs https://example.com/image.png --json
node bin/fish.mjs image.png --engines saucenao,tracemoe
node bin/fish.mjs image.png --no-strict
```

`--check`验证Node版本、所需浏览器文件和代理端口，不上传图片，也不保证远程服务可用。`--help`列出完整参数。查询完成或异常后关闭本次浏览器。`timeoutMs`为网络请求/浏览器阶段等待值，不是所有引擎总时长。

## 引擎与结果

- 默认`lens,saucenao,tracemoe`；也支持`iqdb,baidu,bing,yandex,google`。
- Lens/百度直接上传图片；SauceNAO/IQDB/trace.moe使用固定HTTP接口。
- Bing/Yandex/google需要可公开访问的图片URL。输入为公网网址时直接传递该URL；本机或缓存图片必须由管理员明确设置`allowPublicUpload:true`，才会额外上传至Litterbox临时图床，申请1小时有效期。图床实际保存行为由服务商决定。
- 账号提取支持X/Twitter、微博、B站、Instagram、Pixiv。trace.moe主要返回动画来源，未必能提供人物账号。
- `strictConsensus`在结果中出现重复名字时进行过滤；没有重复名字时仍保留候选。视觉相似结果标记未核实。低于80%相似度的Pixiv候选被剔除，过滤后再截取`maxAccounts`。
- 标题、转载、同名账号仍可能误导结果，不能保证账号属于图片中的人物。

## OneBot适配器

导入 `adapters/onebot.mjs` 的 `handleFishCommand`，传入 `{text,key,event,onebot,config}`。用收到的事件构造 `key`，群聊取 `group:群号`，私聊取 `private:用户号`。目标与事件不一致时，适配器会在读图或发消息前抛出异常。调用方应捕获异常，避免向来源不明的会话回送信息。`onebot(action,params)` 返回 OneBot 回执。支持数组及 CQ 码消息，引用消息须能核对编号和会话归属。取图或引用回执失败时，即使附带了图片也不会使用。

直接发送或引用图片后使用`/鱼鱼找鸡`。输入图片最大20MiB，下载阻止内网/本机地址并逐跳检查重定向；不信任Content-Type。配置`foundImage`保留成功配图功能，图片发送失败仍回退文字。

默认不允许聊天指定本机文件。独立适配器若确需管理员文件查询，宿主须从可信权限系统传入`isOwner:true`且配置`allowLocalFiles:true`；不能从用户消息取这两个值。ZeroBot入口不开放路径参数，管理员仍可使用本机CLI。

`sendOnMiss:false`时不发送正常无匹配的最终结果；启动确认与引擎全部失败的错误仍发送。默认true。`cooldownSec`默认30。最多3项核心查询在处理/等待，同一浏览器串行使用。长驻宿主退出前调用导出的`closeBrowser()`。

## ZeroBot接入

Go插件`fishfind`已嵌入本目录，运行时释放到`data/fishfind/runtime-版本摘要/`。配置使用`data/fishfind/config.json`，每次命令重读。额外`nodeExe`可填Node程序绝对路径；其余参数与独立工具一致。

在群聊或私聊中发送 `/鱼鱼找鸡 [1-3]`。附图排前，经校验的引用图排后，默认第一张。发送 `/鱼鱼找鸡 帮助` 查看说明。使用已有插件管理控制全局和群开关。全局最多容纳 3 项排队或执行的查询，每次 Node 子进程运行上限为 5 分钟。可信 OneBot 图片缓存只读取当前机器人的 Pic 目录中名称匹配、通过完整解码的图片。测试批次使用独立浏览器目录。撤回后无法收回已经发给引擎的图片，宿主检测到撤回后会停止后续处理。

## 数据与附带能力

当前CLI、OneBot和Go入口不调用大模型、不读取DSH密钥、不自动管理系统代理。所选图片会发给搜图引擎，公网URL模式会将图片URL交给相关引擎。浏览器会加载服务页面及其资源，上传白名单不是浏览器所有网络请求的防火墙。

原核心中DeepSeek补搜、VPN管理、临时图床、缓存/配额等辅助导出仍保留。外部自行调用这些函数可能读取配置凭据、访问额外服务或修改系统代理；不属于上述入口的默认查询流程。图床仅在明确开启时由查询流程使用。`proxy`只传给浏览器，不会修改系统代理，也不会自动用于Node直连接口。
