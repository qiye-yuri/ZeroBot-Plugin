package aiimage

import (
	"embed"
	"strings"
)

//go:embed help/*.txt
var imageHelpFiles embed.FS

// Shared by /服务列表, /用法 aiimage and the admin plugin view.
const imagePluginHelp = `本地画图（SD WebUI）
所有能使用本插件的用户均可绘图。群内按响应规则 @机器人。
本地画图 orange cat, sunset
本地画图 --模型=WAI white cat
附上或引用一张图即可重绘。
加 --翻译 会调用聊天模型，可能计费。
本地画图帮助  /  本地画图模型  /  本地画图状态

AI画图（云端或兼容接口）
AI画图 --size=4k --quality=high 海边日落
AI画图帮助 / AI画图帮助 参考图
AI画图帮助 动图 / AI画图帮助 全部

仅主人私聊可管理 AI画图 配置
AI画图帮助 配置
查看AI画图配置
设置AI画图接口类型 openai（或 siliconflow）
设置AI画图接口地址 完整生成接口URL
设置AI画图模型名 模型ID
设置AI画图密钥 密钥值  /  清除AI画图密钥`

// Resolve help before configuration lookup and before budget/model operations.
func imageHelp(args string) ([]string, bool) {
	args = strings.TrimSpace(args)
	topic := ""
	switch {
	case args == "":
	case strings.HasPrefix(args, "帮助"):
		topic = strings.TrimSpace(strings.TrimPrefix(args, "帮助"))
	case args == "--help" || args == "help" || args == "说明":
	case strings.HasPrefix(args, "--help "):
		topic = strings.TrimSpace(strings.TrimPrefix(args, "--help"))
	case strings.HasPrefix(args, "help "):
		topic = strings.TrimSpace(strings.TrimPrefix(args, "help"))
	case args == "参数":
		topic = "参数"
	default:
		return nil, false
	}
	files := map[string]string{"": "overview", "总览": "overview", "参数": "parameters", "尺寸": "size", "质量": "quality", "输出": "output", "流式": "stream", "配置": "config", "预算": "budget", "示例": "examples", "参考图": "reference", "带图": "reference", "改图": "reference", "动图": "gif", "GIF": "gif", "gif": "gif"}
	read := func(name string) string {
		b, _ := imageHelpFiles.ReadFile("help/" + name + ".txt")
		return strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
	}
	if topic == "本地" || topic == "本地画图" {
		return []string{sdHelp}, true
	}
	if topic == "全部" {
		pages := []string{}
		for _, name := range []string{"overview", "parameters", "size", "quality", "output", "stream", "config", "budget", "reference", "gif", "examples"} {
			pages = append(pages, read(name))
		}
		return append(pages, sdHelp), true
	}
	if name, ok := files[topic]; ok {
		return []string{read(name)}, true
	}
	return []string{"未找到该帮助主题。请从以下入口选择：\n\n" + read("overview")}, true
}
