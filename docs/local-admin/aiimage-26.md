# GPT Image 2.6 静态画图

## 选择模型

后台管理员在 **AI 设置 → AI画图 · 独立配置 → 读取画图配置** 中选择 OpenAI 类型，填写图片生成接口和对应模型名。使用官方接口时填写 `https://api.openai.com/v1/images/generations`，使用画图专用密钥，每张自定义价格留空。点击“备份并保存画图配置”，下一次画图生效。

| 模型 ID | 适用场景 |
| --- | --- |
| `gpt-image-2.6-sunburst` | 精细画面、参考图编辑 |
| `gpt-image-2.6-flare` | 快速试图、比较多个方案 |

升级保留原模型、密钥、质量、尺寸和账本。新配置的质量默认 `medium`，分辨率默认 1024×1024。模型能否调用取决于账户权限。兼容接口只有在服务商支持相应参数时才能使用，需单独设置每张最高总价。

## 单次调整

群聊按当前响应规则提及机器人，私聊直接发送。只影响本次请求。下面第三条需同时附上图片或回复当前会话里可读取的图片。

```text
AI画图 --complexity=medium 海边日落，水彩插画风格
AI画图 --complexity=high --quality=high 设计一张三栏活动海报
AI画图 --complexity=low --quality=high 只把背景换成蓝色，保留人物
```

`complexity` 控制生成前的规划程度。局部改动可选 `low`，一般场景用 `medium`，复杂排版和多物体关系可选 `high`。`quality` 单独控制渲染质量。命令省略复杂度时沿用后台设置，后台也留空时不发送此字段，官方 2.6 模型默认为 `high`。详见 [OpenAI 绘图指南](https://developers.openai.com/api/docs/guides/image-generation#gpt-image-26)。

后台切换到不支持复杂度的模型或协议时，会清空并停用该选项。主人私聊切换到不支持的模型或协议也会清掉原复杂度，两款 2.6 模型间用私聊切换会保留原值。2.5 等旧模型不能使用 `--complexity`，参数不兼容时会在预留和请求前停止。静态图支持 PNG、JPEG 和 WebP。使用 `--format=gif` 可以纯文字生成[动图](aiimage-gif.md)，帧数、像素限制和预算另见动图说明。更多用法见[可选项](aiimage-options.md)、[参考图](aiimage-reference.md)和[QQ 帮助](aiimage-qq-help.md)。

## 预留与结算

下表只列单张 1024×1024 的输出估价，不含输入、预览和预留余量。示例已于 2026-12-29 对照 [OpenAI 图像输出估价表](https://developers.openai.com/api/docs/guides/image-generation.md#calculating-costs)。

| 质量 | 2.5 估算输出 Token | 2.6 估算输出 Token | 2.6 输出估价（美元） |
| --- | ---: | ---: | ---: |
| low | 196 | 824 | 0.02472 |
| medium | 439 | 1449 | 0.04347 |
| high | 1756 | 1756 | 0.05268 |
| xhigh | 3122 | 3122 | 0.09366 |
| max | 7024 | 7024 | 0.21072 |

本地预留在 2.5 的网格估算基础上，对 2.6 的 low 和 medium 分别乘 4.2、3.3，向上取整。其他三档沿用基础估算。质量 auto 按最高档预留，尺寸 auto 按最大方图预留。自定义尺寸属于估算，实际账单可能有差异。

**2.6 的 low、medium 和 auto 画质暂时保留预留。** 对这三档，尚未用实际账单核实返回的输出 Token 与计费 Token 的对应关系。high、xhigh 和 max 也只有在请求成功、用量完整且能归属到该请求时才按用量估算。复杂度不会改变这条规则。详见[绘图用量、额度和对账](aiimage-usage-costs.md)。
