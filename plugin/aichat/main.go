// Package aichat 大模型聊天和Agent
package aichat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/RomiChan/syncx"
	"github.com/fumiama/deepinfra"
	"github.com/fumiama/deepinfra/model"
	goba "github.com/fumiama/go-onebot-agent"
	"github.com/sirupsen/logrus"

	zero "github.com/wdvxdr1123/ZeroBot"
	"github.com/wdvxdr1123/ZeroBot/message"

	"github.com/FloatTech/AnimeAPI/airecord"
	"github.com/FloatTech/ZeroBot-Plugin/internal/aicenter"
	_ "github.com/FloatTech/ZeroBot-Plugin/internal/aicommands"
	_ "github.com/FloatTech/ZeroBot-Plugin/internal/aisettings"
	"github.com/FloatTech/ZeroBot-Plugin/internal/modelrequest"
	"github.com/FloatTech/ZeroBot-Plugin/internal/modelstats"
	"github.com/FloatTech/ZeroBot-Plugin/internal/qqvoice"
	"github.com/FloatTech/ZeroBot-Plugin/internal/replystats"
	"github.com/FloatTech/floatbox/process"
	ctrl "github.com/FloatTech/zbpctrl"
	"github.com/FloatTech/zbputils/chat"
	"github.com/FloatTech/zbputils/control"
)

var en = aicenter.Engine

// Admission is atomic and keyed by both account and conversation. It also covers
// ordinary-chat fallback while an Agent task is winding down.
var conversationRuns sync.Map

var (
	fastfailnorecord atomic.Bool
)

func init() {
	registerDocumentInputs()
	en.OnMessage(chat.EnsureConfig, func(ctx *zero.Ctx) bool {
		if ctx.Event.UserID == ctx.Event.SelfID {
			return false
		}
		if !chat.ConfigOf(ctx).Ready() {
			return false
		}
		stor, ok := ctx.State[zero.StateKeyPrefixKeep+"aichatcfg_stor__"].(chat.Storage)
		if !ok {
			logrus.Warnln("ERROR: cannot get stor")
			return false
		}
		mp := ctx.State[control.StateKeySyncxState].(*syncx.Map[string, any])
		if _, ok := mp.Load(chat.StateKeyAgentHooked); !ok && !stor.NoAgent() {
			logrus.Infoln("[aichat] skip agent for ctx has not been hooked by agent")
			return false
		}
		direct := mentioned(ctx)
		ctx.State["aichat_direct"] = direct
		if ctx.Event.GroupID != 0 && stor.Proactive() {
			if ctx.ExtractPlainText() == "" {
				return false
			}
			// Test replies are excluded from the daily tracker. Test inputs must
			// also stay out of its context and cannot reserve a daily attempt.
			if !direct && (chat.IsTestEvent(ctx) || addressedElsewhere(ctx)) {
				return false
			}
			if direct {
				ctx.Block()
			}
			return true
		}
		if !(ctx.ExtractPlainText() != "" &&
			(!stor.NoReplyAt() || (stor.NoReplyAt() && !ctx.Event.IsToMe))) {
			return false
		}
		rate := stor.Rate()
		if !ctx.Event.IsToMe && rand.Intn(100) >= int(rate) {
			return false
		}
		if ctx.Event.IsToMe {
			ctx.Block()
		}
		return true
	}).SetBlock(false).Handle(func(ctx *zero.Ctx) {
		conversation := ctx.Event.GroupID
		if conversation == 0 {
			conversation = -ctx.Event.UserID
		}
		key := [2]int64{ctx.Event.SelfID, conversation}
		if _, busy := conversationRuns.LoadOrStore(key, struct{}{}); busy {
			if ctx.State["aichat_direct"] == true {
				ctx.SendChain(message.Text("当前机器人会话正在处理上一条请求，请稍后再试。"))
			}
			return
		}
		defer conversationRuns.Delete(key)
		cfg := chat.ConfigOf(ctx)
		storage := ctx.State[zero.StateKeyPrefixKeep+"aichatcfg_stor__"].(chat.Storage)
		if _, isDocument := documentCommand(ctx.ExtractPlainText()); isDocument && !linkAddressed(ctx.Event) {
			return
		}
		if _, _, isTTS := ttsCommand(ctx.ExtractPlainText()); isTTS && !linkAddressed(ctx.Event) {
			return
		}
		if _, isDeep := deepSearchCommand(ctx.ExtractPlainText()); isDeep && !linkAddressed(ctx.Event) {
			return
		}
		if asrCommand(ctx.ExtractPlainText()) && !linkAddressed(ctx.Event) {
			return
		}
		if ocrCommand(ctx.ExtractPlainText()) && !linkAddressed(ctx.Event) {
			return
		}
		if _, isLink := linkCommand(ctx.ExtractPlainText()); isLink && !linkAddressed(ctx.Event) {
			return
		}
		if ctx.Event.GroupID != 0 && storage.Proactive() && ctx.State["aichat_direct"] != true {
			due, turns := proactive.plan(proactiveKey{ctx.Event.SelfID, ctx.Event.GroupID}, time.Now(),
				time.Duration(storage.ProactiveMinutes())*time.Minute, time.Duration(storage.FollowupMinutes())*time.Minute)
			if (!due && len(turns) == 0) || !relatedContext(cfg, turns, ctx.ExtractPlainText(), due) {
				return
			}
			// Configuration/response switches may have changed while judging.
			c, ok := control.Lookup("aichat")
			if !ok || !c.Handler(ctx.Event.GroupID, ctx.Event.UserID) ||
				!chat.Storage(aicenter.Settings.GetData(ctx.Event.GroupID)).Proactive() {
				return
			}
		}
		kind := replystats.Chat
		if !ctx.State[zero.StateKeyPrefixKeep+"aichatcfg_stor__"].(chat.Storage).NoAgent() && cfg.AgentAPI != "" && cfg.AgentModelName != "" && (cfg.AgentKey != "" || cfg.AgentType == 1) {
			kind = replystats.Agent
		}
		task := replystats.Default.Begin(ctx, kind)
		defer task.End()
		if question, isDocument := documentCommand(ctx.ExtractPlainText()); isDocument {
			text, err := runDocumentQA(context.Background(), cfg, ctx.Event, documentScope(ctx), agentRole(ctx), kind == replystats.Agent, question, nil, ctx.CallActionWithContext)
			if err != nil {
				task.Fail()
				text = err.Error()
			}
			ctx.SendChain(message.Text(text))
			return
		}
		if voice, text, isTTS := ttsCommand(ctx.ExtractPlainText()); isTTS {
			audio, err := runTTS(context.Background(), cfg, ctx.Event, agentRole(ctx), voice, text, nil)
			if err == nil {
				err = sendTTSAudio(context.Background(), ctx.Event, audio, func(c context.Context, action string, p zero.Params) zero.APIResponse {
					return task.Call(action, p, func(a string, params zero.Params) zero.APIResponse { return ctx.CallActionWithContext(c, a, params) })
				})
			}
			if err != nil {
				task.Fail()
				ctx.SendChain(message.Text(err.Error()))
			}
			return
		}
		if question, isDeep := deepSearchCommand(ctx.ExtractPlainText()); isDeep {
			text, err := runDeepSearch(context.Background(), cfg, ctx.Event, agentRole(ctx), kind == replystats.Agent, question, nil)
			if err != nil {
				task.Fail()
				text = err.Error()
			}
			ctx.SendChain(message.Text(text))
			return
		}
		if asrCommand(ctx.ExtractPlainText()) {
			text, err := runASR(context.Background(), cfg, ctx.Event, agentRole(ctx), nil, ctx.CallActionWithContext)
			if err != nil {
				task.Fail()
				text = err.Error()
			}
			ctx.SendChain(message.Text(text))
			return
		}
		if ocrCommand(ctx.ExtractPlainText()) {
			generation := chat.AgentGeneration()
			text, err := runOCR(context.Background(), cfg, ctx.Event, agentRole(ctx), nil, ctx.CallActionWithContext)
			if generation != chat.AgentGeneration() {
				task.Fail()
				return
			}
			if err != nil {
				task.Fail()
				text = err.Error()
			}
			ctx.SendChain(message.Text(text))
			return
		}
		if input, isLink := linkCommand(ctx.ExtractPlainText()); isLink {
			linkGeneration := chat.AgentGeneration()
			text, err := readLink(context.Background(), cfg, kind == replystats.Agent, ctx.Event.SelfID, conversation, agentRole(ctx), input, nil)
			if chat.AgentGeneration() != linkGeneration {
				task.Fail()
				return
			}
			if err != nil {
				task.Fail()
				text = err.Error()
			}
			ctx.SendChain(message.Text(text))
			return
		}
		if id, ok := mentionedReplyID(ctx.Event); ok {
			text, voice, err := readQuotedVoice(ctx.Event.GroupID, id, ctx.CallActionWithContext)
			if err == nil && voice && !transcriptOnly(ctx.ExtractPlainText()) {
				text, err = answerQuotedVoice(cfg, kind == replystats.Agent, ctx.Event.SelfID, ctx.Event.GroupID, storage.Temp(), ctx.ExtractPlainText(), text)
			}
			if err != nil {
				task.Fail()
				ctx.SendChain(message.Text(err.Error()))
				return
			}
			if voice {
				ctx.SendChain(message.Text(text))
				return
			}
		}
		var activeRun *chat.AgentTask
		var runError error
		generation := chat.AgentGeneration()
		defer func() {
			p := recover()
			if p != nil {
				runError = errors.New("任务异常退出")
			}
			if activeRun != nil {
				if activeRun.Finish(runError) != nil {
					task.Fail()
				}
			}
			if p != nil {
				panic(p)
			}
		}()
		gid := ctx.Event.GroupID
		if gid == 0 {
			gid = -ctx.Event.UserID
		}
		stor := ctx.State[zero.StateKeyPrefixKeep+"aichatcfg_stor__"].(chat.Storage)
		temperature := stor.Temp()
		params := cfg.RequestParams("")
		mp := ctx.State[control.StateKeySyncxState].(*syncx.Map[string, any])

		logrus.Debugln("[aichat] agent mode test: noagent", stor.NoAgent(), "hasapi", cfg.AgentAPI != "", "hasmodel", cfg.AgentModelName != "")
		if !stor.NoAgent() && cfg.AgentAPI != "" && cfg.AgentModelName != "" && (cfg.AgentKey != "" || cfg.AgentType == 1) {
			store, taskErr := chat.AgentTasks(ctx.Event.SelfID)
			if taskErr != nil {
				task.Fail()
				return
			}
			sourceSeq := chat.AgentEventSequence(ctx)
			if chat.IsTestEvent(ctx) && sourceSeq == 0 {
				task.Fail()
				return
			}
			run, taskErr := store.BeginFrom(gid, sourceSeq)
			if taskErr != nil {
				task.Fail()
				return
			}
			activeRun = run
			runError = errors.New("任务提前结束")
			logrus.Debugln("[aichat] enter agent mode")
			x := deepinfra.NewAPI(cfg.AgentAPI, string(cfg.AgentKey))
			x.SetHTTPClient(modelstats.Default.Client(boundedAgentClient(&http.Client{Timeout: 30 * time.Second}), modelstats.Agent, modelstats.Labels{Model: cfg.AgentModelName, Session: fmt.Sprint(ctx.Event.SelfID, ":", gid), Task: run.TelemetryID()}))
			agentParams := cfg.RequestParams("Agent")
			mod, err := cfg.AgentType.ProtocolForAPI(cfg.AgentAPI, cfg.AgentModelName, temperature, agentParams.TopP, agentParams.MaxN, agentParams.ReasoningEffort, cfg.Separator)
			if err != nil {
				task.Fail()
				logrus.Warnln("ERROR: ", err)
				return
			}
			role := agentRole(ctx)
			webSearch := chat.NewTaskWebSearch(cfg, ctx.Event.SelfID, gid, role, run)
			c, ok := ctx.State["manager"].(*ctrl.Control[*zero.Ctx])
			if !ok {
				logrus.Warnln("ERROR: cannot get ctrl mamager")
			}
			ag := chat.AgentOf(ctx.Event.SelfID, c.Service)
			persona, _ := cfg.Persona(ctx.Event.SelfID, gid)
			character := goba.Config{Nickname: strings.Join(zero.BotConfig.NickName, "/"), Chars: persona.Character, Sex: persona.Sex, WebSearch: webSearch.Allowed(), MemoryLayers: true}
			character.TestRun, _ = ctx.State[chat.StateKeyTestRun].(string)
			logrus.Debugln("[aichat] got agent")
			if cfg.ImageAPI != "" && !ag.CanViewImage() {
				imageParams := cfg.RequestParams("Image")
				mod, err := cfg.ImageType.ProtocolForAPI(cfg.ImageAPI, cfg.ImageModelName, temperature, imageParams.TopP, imageParams.MaxN, imageParams.ReasoningEffort, cfg.Separator)
				if err != nil {
					task.Fail()
					logrus.Warnln("ERROR: ", err)
					return
				}
				imageAPI := deepinfra.NewAPI(cfg.ImageAPI, string(cfg.ImageKey))
				imageAPI.SetHTTPClient(modelstats.Default.Client(boundedVisionClient(&http.Client{Timeout: 30 * time.Second}), modelstats.Vision, modelstats.Labels{Model: cfg.ImageModelName, Session: fmt.Sprint(ctx.Event.SelfID, ":", gid)}))
				ag.SetViewImageAPI(imageAPI, mod)
				logrus.Debugln("[aichat] agent set img")
			}
			ctx.NoTimeout()
			logrus.Debugln("[aichat] agent set no timeout")
			hasresp := false
			search, err := chat.NewTaskHistorySearch(ctx.Event.SelfID, gid, run)
			if err != nil {
				runError = err
				task.Fail()
				return
			}
			next := func(iter int) ([]zero.APIRequest, bool, error) {
				if e := run.Model(); e != nil {
					return nil, false, e
				}
				chat.ScheduleAgentSummary(ctx.Event.SelfID, gid, summaryModel(cfg, ctx.Event.SelfID, gid))
				reqs, ended, e := chat.NextAgentActionsChecked(ag, zero.SuperUserPermission(ctx), iter, x, mod.Clone(), gid, role, func() error {
					if generation != chat.AgentGeneration() {
						return chat.ErrAgentReloaded
					}
					return run.Check()
				}, character)
				if errors.Is(e, errAgentResponseLimit) {
					e = goba.ErrActionOutputLimit
				}
				if stopped := run.Check(); stopped != nil {
					return nil, false, stopped
				}
				return reqs, ended, e
			}
			execute := func(req zero.APIRequest) (actionErr error) {
				if e := run.Action(req.Action); e != nil {
					return e
				}
				outcome := "local_error"
				defer func() {
					if e := run.Result(outcome); e != nil {
						actionErr = e
					}
				}()
				mp.Store(chat.StateKeyAgentTriggered, struct{}{})
				if req.Action == goba.SearchWeb {
					e := webSearch.Execute(ag, req, func() error {
						if generation != chat.AgentGeneration() {
							return chat.ErrAgentReloaded
						}
						return run.Check()
					})
					outcome = webSearch.Outcome()
					return e
				}
				if req.Action == goba.SearchHistory || req.Action == goba.ReadHistory || req.Action == goba.SearchMemory || req.Action == goba.ReadMemory {
					e := search.Execute(ag, req)
					outcome = search.Outcome()
					return e
				}
				if req.Action == goba.SVM {
					if err := ag.AddRequest(gid, &req); err != nil {
						return err
					}
					text, ok := req.Params["text"].(string)
					if !ok {
						return chat.ErrMemoryInput
					}
					spec, err := parseMemorySpec(req.Params)
					if err != nil {
						return err
					}
					store, err := chat.AgentMemories(ctx.Event.SelfID)
					if err != nil {
						return err
					}
					saved, err := store.SaveLayered(gid, text, sourceSeq, spec, zero.SuperUserPermission(ctx))
					if err != nil {
						return err
					}
					data, err := json.Marshal(saved)
					if err != nil {
						return err
					}
					if err = ag.AddResponse(gid, &goba.APIResponse{Status: "ok", Data: data}); err != nil {
						return err
					}
					outcome = "ok"
					return nil
				}
				req = webSearch.WithSources(req)
				if req.Action == "get_msg" {
					allowed, e := chat.TestMessageReadAllowed(ctx.Event.SelfID, gid, fmt.Sprint(req.Params["message_id"]), character.TestRun)
					if e != nil {
						return e
					}
					if !allowed {
						return errors.New("消息属于其他测试范围，不能读入当前上下文")
					}
				}
				logrus.Debugln("[chat] agent triggered", gid, "add requ:", &req)
				if err := ag.AddRequest(gid, &req); err != nil {
					return err
				}
				hasresp = true
				outcome = "unknown"
				rsp := task.Call(req.Action, req.Params, ctx.CallAction)
				if req.Action == "get_msg" {
					if e := chat.MessageRecallCheck(ctx.Event.SelfID, gid, fmt.Sprint(req.Params["message_id"]), character.TestRun); e != nil {
						return e
					}
				}
				if req.Action == "get_msg" && character.TestRun == "" {
					cutoff, e := chat.TestIsolationCutoff(ctx.Event.SelfID)
					if e != nil || (cutoff > 0 && rsp.Data.Get("time").Int() > 0 && rsp.Data.Get("time").Int() <= cutoff) {
						return errors.New("历史测试消息不得注入日常上下文")
					}
				}
				recordProactiveDelivery(ctx, req.Action, req.Params, rsp)
				outcome = "unknown"
				if rsp.Status == "ok" && rsp.RetCode == 0 {
					outcome = "ok"
				} else if rsp.Status == "failed" {
					outcome = "rejected"
				}
				if rsp.Status != "ok" || rsp.RetCode != 0 {
					task.Fail()
				}
				logrus.Debugln("[chat] agent triggered", gid, "add resp:", &rsp)
				if e := ag.AddResponse(gid, &goba.APIResponse{
					Status:  rsp.Status,
					Data:    json.RawMessage(rsp.Data.Raw),
					Message: rsp.Message,
					Wording: rsp.Wording,
					RetCode: rsp.RetCode,
				}); e != nil {
					return e
				}
				if outcome != "ok" {
					return errors.New("平台动作未成功或结果未知")
				}
				return nil
			}
			err = chat.RunAgent(next, execute, func() bool { return generation == chat.AgentGeneration() })
			if stopped := run.Check(); stopped != nil {
				err = stopped
			}
			runError = err
			if err != nil {
				task.Fail()
				logrus.Warnln("[aichat] Agent 本次任务已停止，检查结束动作、记录存储或重复动作。")
				return
			}
			if hasresp {
				return
			}
			if text := webSearch.ReplyIfUnsent(); text != "" {
				if generation != chat.AgentGeneration() {
					runError = chat.ErrAgentReloaded
					return
				}
				req := zero.APIRequest{Action: "send_private_msg", Params: zero.Params{"user_id": ctx.Event.UserID, "message": message.Message{message.Text(text)}}}
				if ctx.Event.GroupID != 0 {
					req = zero.APIRequest{Action: "send_group_msg", Params: zero.Params{"group_id": ctx.Event.GroupID, "message": message.Message{message.Text(text)}}}
				}
				runError = execute(req)
				if runError != nil {
					task.Fail()
				}
				return
			}
			// no response, fall back to normal chat
			logrus.Debugln("[aichat] agent fell back to normal chat")
		}
		checkRun := func() error {
			if activeRun == nil {
				return nil
			}
			if generation != chat.AgentGeneration() {
				return chat.ErrAgentReloaded
			}
			return activeRun.Check()
		}
		fallbackCall := func(action string, params zero.Params) zero.APIResponse {
			if activeRun != nil {
				if runError != nil {
					return zero.APIResponse{}
				}
				if runError = checkRun(); runError != nil {
					return zero.APIResponse{}
				}
				if runError = activeRun.Action(action); runError != nil {
					return zero.APIResponse{}
				}
			}
			rsp := task.Call(action, params, ctx.CallAction)
			recordProactiveDelivery(ctx, action, params, rsp)
			if activeRun != nil {
				outcome := "unknown"
				if rsp.Status == "ok" && rsp.RetCode == 0 {
					outcome = "ok"
				} else if rsp.Status == "failed" {
					outcome = "rejected"
				}
				runError = activeRun.Result(outcome)
				if runError == nil && outcome != "ok" {
					runError = errors.New("回复结果未成功或未知")
				}
			}
			return rsp
		}
		if activeRun != nil {
			if runError = checkRun(); runError != nil {
				return
			}
			if runError = activeRun.FallbackModel(); runError != nil {
				return
			}
			runError = errors.New("聊天兜底提前结束")
		}

		x := deepinfra.NewAPI(cfg.API, string(cfg.Key))
		x.SetHTTPClient(modelstats.Default.Client(&http.Client{Timeout: 30 * time.Second}, modelstats.Chat, modelstats.Labels{Model: cfg.ModelName, Session: fmt.Sprint(ctx.Event.SelfID, ":", gid)}))
		mod, err := cfg.Type.ProtocolForAPI(cfg.API, cfg.ModelName, temperature, params.TopP, params.MaxN, params.ReasoningEffort, cfg.Separator)
		if err != nil {
			task.Fail()
			logrus.Warnln("ERROR: ", err)
			return
		}
		var input deepinfra.Model
		if chat.IsTestEvent(ctx) {
			mod.System(cfg.SystemP)
			input = mod.User(model.NewContentText(ctx.ExtractPlainText()))
		} else {
			input = chat.GetChatContext(mod, gid, cfg.SystemP, bool(cfg.NoSystemP))
		}
		data, err := modelrequest.Request(x, input)
		if err != nil {
			task.Fail()
			logrus.Warnln("[aichat] 模型请求失败，请检查接口、密钥及网络。")
			return
		}
		if activeRun != nil {
			runError = checkRun()
			if runError != nil {
				return
			}
		}

		txt := chat.Sanitize(strings.Trim(data, "\n 　"))
		if len(txt) > 0 {
			if !chat.IsTestEvent(ctx) {
				chat.AddChatReply(gid, txt)
			}
			nick := zero.BotConfig.NickName[rand.Intn(len(zero.BotConfig.NickName))]
			txt = strings.ReplaceAll(txt, "{name}", ctx.CardOrNickName(ctx.Event.UserID))
			txt = strings.ReplaceAll(txt, "{me}", nick)
			id := any(nil)
			if ctx.Event.IsToMe {
				id = ctx.Event.MessageID
			}
			segments := strings.Split(txt, "{segment}")
			for segmentIndex, t := range segments {
				if t == "" {
					continue
				}
				if activeRun != nil {
					runError = checkRun()
					if runError != nil {
						return
					}
				}
				logrus.Debugln("[aichat] 回复内容:", t)
				recCfg := airecord.GetConfig()
				if ctx.Event.GroupID > 0 && !fastfailnorecord.Load() && !stor.NoRecord() {
					if qqvoice.Deliver(t, recCfg.ModelID, ctx.Event.GroupID, func(action string, params zero.Params) zero.APIResponse {
						return fallbackCall(action, params)
					}) == "" {
						continue
					}
					if activeRun != nil && runError != nil {
						return
					}
					fastfailnorecord.Store(true)
				}
				if activeRun != nil {
					msg := message.Message{message.Text(t)}
					if id != nil {
						msg = append(message.Message{message.Reply(id)}, msg...)
					}
					action := "send_private_msg"
					params := zero.Params{"user_id": ctx.Event.UserID, "message": msg}
					if ctx.Event.GroupID != 0 {
						action = "send_group_msg"
						params = zero.Params{"group_id": ctx.Event.GroupID, "message": msg}
					}
					rsp := fallbackCall(action, params)
					if runError != nil {
						return
					}
					id = message.NewMessageIDFromInteger(rsp.Data.Get("message_id").Int())
				} else {
					msg := message.Message{message.Text(t)}
					if id != nil {
						msg = append(message.Message{message.Reply(id)}, msg...)
					}
					action := "send_private_msg"
					params := zero.Params{"user_id": ctx.Event.UserID, "message": msg}
					if ctx.Event.GroupID != 0 {
						action = "send_group_msg"
						params = zero.Params{"group_id": ctx.Event.GroupID, "message": msg}
					}
					rsp := fallbackCall(action, params)
					id = message.NewMessageIDFromInteger(rsp.Data.Get("message_id").Int())
				}
				if segmentIndex < len(segments)-1 {
					process.SleepAbout1sTo2s()
				}
			}
		}
	})
}
