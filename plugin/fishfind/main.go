package fishfind

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	ctrl "github.com/FloatTech/zbpctrl"
	"github.com/FloatTech/zbputils/chat"
	"github.com/FloatTech/zbputils/control"
	"github.com/tidwall/gjson"
	zero "github.com/wdvxdr1123/ZeroBot"
	"github.com/wdvxdr1123/ZeroBot/message"
)

const help = "鱼鱼找鸡：引用一张图片发送 /鱼鱼找鸡，或将指令和图片一起发送。多图可加1、2、3选择，默认第一张。\n/鱼鱼找鸡 帮助：查看用法。\n图片会上传至所选搜图服务；返回的是候选来源账号，不能保证为图片中人物本人。\n不接受聊天指定本机路径。默认每人每会话冷却30秒，最多3项查询正在处理/等待；单次执行最多5分钟。"

var engine = control.AutoRegister(&ctrl.Options[*zero.Ctx]{Brief: "鱼鱼找鸡", Help: help, PrivateDataFolder: "fishfind", DisableOnDefault: false})
var queue = make(chan struct{}, 3)
var searchLock sync.Mutex
var cooldownLock sync.Mutex
var lastUse = map[string]time.Time{}
var search = runSearch

func fmtPID(pid int) string { return strconv.Itoa(pid) }

func parseCommand(msg message.Message) (string, bool) {
	text := strings.TrimSpace(msg.ExtractPlainText())
	if text == "/鱼鱼找鸡" {
		return "", true
	}
	if strings.HasPrefix(text, "/鱼鱼找鸡 ") || strings.HasPrefix(text, "/鱼鱼找鸡\n") {
		return strings.TrimSpace(strings.TrimPrefix(text, "/鱼鱼找鸡")), true
	}
	return "", false
}

func init() {
	engine.OnMessage(func(ctx *zero.Ctx) bool {
		arg, ok := parseCommand(ctx.Event.Message)
		if ok {
			ctx.State["fishfind_arg"] = arg
		}
		return ok
	}).SetBlock(true).Handle(handle)
}

func handle(ctx *zero.Ctx) {
	arg, _ := ctx.State["fishfind_arg"].(string)
	if arg == "帮助" || arg == "help" {
		ctx.SendChain(message.Text(help))
		return
	}
	index := 1
	if arg != "" {
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 || n > 3 {
			ctx.SendChain(message.Text("仅支持 /鱼鱼找鸡 [1-3]，不能通过聊天指定本机文件。\n", help))
			return
		}
		index = n
	}
	dir := engine.DataFolder()
	cfg, err := loadConfig(dir)
	if err != nil {
		ctx.SendChain(message.Text(err))
		return
	}
	if !cfg.Enabled {
		ctx.SendChain(message.Text("鱼鱼找鸡已关闭"))
		return
	}
	conversation := ctx.Event.GroupID
	if conversation == 0 {
		conversation = -ctx.Event.UserID
	}
	run, _ := ctx.State[chat.StateKeyTestRun].(string)
	check := func() error {
		if err := chat.MessageRecallCheck(ctx.Event.SelfID, conversation, fmt.Sprint(ctx.Event.MessageID), run); err != nil {
			return err
		}
		for _, seg := range ctx.Event.Message {
			if seg.Type == "reply" {
				if err := chat.MessageRecallCheck(ctx.Event.SelfID, conversation, seg.Data["id"], run); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if check() != nil {
		return
	}
	select {
	case queue <- struct{}{}:
	default:
		ctx.SendChain(message.Text("搜图队列已满，请稍后再试"))
		return
	}
	defer func() { <-queue }()
	key := fmt.Sprintf("%d/%d/%d/%s", ctx.Event.SelfID, conversation, ctx.Event.UserID, run)
	cooldownLock.Lock()
	now := time.Now()
	for k, at := range lastUse {
		if now.Sub(at) > time.Hour {
			delete(lastUse, k)
		}
	}
	blocked := now.Sub(lastUse[key]) < time.Duration(cfg.CooldownSec)*time.Second
	if !blocked {
		lastUse[key] = now
	}
	cooldownLock.Unlock()
	if blocked {
		ctx.SendChain(message.Text("刚查过，请稍后再试"))
		return
	}
	ctx.SendChain(message.Text("收到，已加入搜图队列；图片将发送到所选搜图服务"))
	searchLock.Lock()
	defer searchLock.Unlock()
	if check() != nil {
		return
	}
	cutoff, err := chat.TestIsolationCutoff(ctx.Event.SelfID)
	if err != nil {
		ctx.SendChain(message.Text("引用隔离状态读取失败，未上传图片"))
		return
	}
	sources, err := collectSources(ctx.Event.Message, ctx.Event.SelfID, ctx.Event.UserID, ctx.Event.GroupID, cutoff,
		func(id string) (bool, error) {
			return chat.TestMessageReadAllowed(ctx.Event.SelfID, conversation, id, run)
		},
		func(id int64) (gjson.Result, error) {
			rsp := ctx.CallAction("get_msg", zero.Params{"message_id": id})
			if rsp.Status != "ok" || rsp.RetCode != 0 {
				return gjson.Result{}, fmt.Errorf("引用消息读取失败")
			}
			return rsp.Data, nil
		})
	if err != nil {
		ctx.SendChain(message.Text("找鸡未开始：", err))
		return
	}
	if index > len(sources) {
		ctx.SendChain(message.Text("没有第", index, "张图片，请引用或附上图片"))
		return
	}
	source, err := resolveSource(sources[index-1], ctx.Event.SelfID, func(file string) gjson.Result {
		rsp := ctx.CallAction("get_image", zero.Params{"file": file})
		if rsp.Status != "ok" || rsp.RetCode != 0 {
			return gjson.Result{}
		}
		return rsp.Data
	})
	if err != nil {
		ctx.SendChain(message.Text("找鸡未开始：", err))
		return
	}
	if check() != nil {
		return
	}
	// Test profiles and cookies never share the daily runtime directory.
	runtimeDir := dir
	if run != "" {
		runtimeDir = filepath.Join(dir, "test", safeRunID(run))
	}
	result, err := search(context.Background(), runtimeDir, source, cfg)
	if check() != nil {
		return
	}
	if err != nil {
		ctx.SendChain(message.Text("鱼鱼找鸡失败：", err))
		return
	}
	if len(result.Accounts) == 0 && !cfg.SendOnMiss && len(result.EnginesUsed) > 0 {
		return
	}
	msg := message.Message{message.Text(result.Text)}
	if len(result.Accounts) > 0 && cfg.FoundImage != "" {
		if image, err := readLocalImage(cfg.FoundImage); err == nil {
			msg = append(message.Message{message.ImageBytes(image)}, msg...)
		}
	}
	if ctx.Send(msg).ID() == 0 && len(msg) > 1 {
		ctx.SendChain(message.Text(result.Text))
	}
}

func safeRunID(run string) string {
	// Host run IDs are validated; encode anyway to keep this storage boundary independent.
	return fmt.Sprintf("%x", []byte(run))
}

// Used only with an administrator-configured sticker path, never chat input.
func readLocalImage(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readCheckedImage(f)
}
