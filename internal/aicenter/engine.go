// Package aicenter owns the single user-facing AI service and legacy data.
package aicenter

import (
	ctrl "github.com/FloatTech/zbpctrl"
	"github.com/FloatTech/zbputils/control"
	zero "github.com/wdvxdr1123/ZeroBot"
)

var Engine = control.Register("aichat", &ctrl.Options[*zero.Ctx]{
	Extra: control.ExtraFromString("aichat"),
	Brief: "AI中心：聊天、总结与主动接话",
	Help: "私聊直接发文字，群内请@机器人。\n" +
		"- /gpt [问题]（支持引用消息）\n" +
		"机器人主人可用\n" +
		"- 查看AI聊天配置\n- 设置AI聊天(不)使用Agent模式\n" +
		"群管理员或主人可用\n" +
		"- 群聊总结 [消息数目]\n- 写群日记（北京时间当天）\n- 设置AI聊天触发概率[0-100]\n" +
		"- 开启AI主动接话 / 关闭AI主动接话\n" +
		"- 设置AI主动接话间隔10（分钟）\n" +
		"- 设置AI续聊窗口2（分钟）\n" +
		"开启后替代非@触发概率。\n" +
		"间隔到后有新消息才由模型判断是否接话。\n" +
		"只@其他成员时跳过。测试时请@机器人。\n" +
		"模型、接口和人物可在后台AI设置中管理。",
	PrivateDataFolder: "aichat",
})

// These controls preserve existing settings without registering old plugins.
var SettingsEngine, Settings = Engine.Component("aichatcfg", &ctrl.Options[*zero.Ctx]{Extra: control.ExtraFromString("aichat")})
var CommandsEngine, Commands = Engine.Component("llm", nil)
