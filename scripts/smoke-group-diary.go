//go:build ignore

// Run the actual command with synthetic OneBot histories and a local Summary model.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	qa "github.com/FloatTech/ZeroBot-Plugin/internal/adminqa"
)

const (
	botID          = 87654321
	summaryHistory = "活动最终改周日"
)

var beijing = time.FixedZone("北京时间", 8*60*60)

var diaryGroups = []struct {
	id                      int64
	persona, speaker, reply string
}{
	{201, "鲸鱼人设", "第一组发言者", "鲸鱼记下了，最后约周日。"},
	{202, "简短记录员", "第二组发言者", "最终约在周日。"},
}

type modelRequest struct {
	Model    string
	Messages []struct{ Role, Content string }
}

// Only issue a successful reply for the expected Summary request. The two
// diaries have the same facts but different speakers and group personas.
func fixtureAnswer(req modelRequest) string {
	if req.Model != "diary-summary" || len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
		return "unexpected model or message roles"
	}
	system, user := req.Messages[0].Content, req.Messages[1].Content
	if strings.Contains(user, summaryHistory) {
		return "活动改至周日。"
	}
	var input struct {
		Date  string                           `json:"日期"`
		Lines []struct{ Speaker, Text string } `json:"群聊文字"`
	}
	if json.Unmarshal([]byte(user), &input) != nil || input.Date != time.Now().In(beijing).Format(time.DateOnly) || len(input.Lines) != 2 {
		return "wrong diary date or material"
	}
	first, last := input.Lines[0], input.Lines[1]
	if first.Text != "原先约周六" || last.Text != "最终改周日" {
		return "wrong correction order"
	}
	answer := "missing group persona"
	for _, group := range diaryGroups {
		if !strings.Contains(system, group.persona) {
			continue
		}
		if first.Speaker != group.speaker || last.Speaker != group.speaker {
			return "mixed group personas or speakers"
		}
		answer = group.reply
	}
	return answer
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func main() {
	root, e := os.Getwd()
	must(e)
	resources := flag.String("resource-root", root, "checkout containing static test fixtures")
	flag.Parse()
	dir, e := os.MkdirTemp(filepath.Join(root, ".local"), "diary-qa-")
	must(e)
	fmt.Println("ARTIFACTS=" + dir)
	h, e := qa.NewWithIdentity(*resources, filepath.Join(root, ".local/bin/zerobot-group-diary-candidate.exe"), dir, botID)
	must(e)
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	bot, e := h.Start(ctx, "diary")
	must(e)
	defer bot.Stop()
	client := qa.NewClient(h.Address)
	_, e = client.Auth(h.AdminDir)
	must(e)
	api := func(method, path string, body any) map[string]any {
		v, e := client.Checked(method, path, body)
		must(e)
		return v
	}
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req modelRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		answer := fixtureAnswer(req)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": answer}}}})
	}))
	defer model.Close()
	for _, row := range api("GET", "/api/plugins", nil)["plugins"].([]any) {
		p := row.(map[string]any)
		if p["name"] == "aichat" {
			require(strings.Contains(p["usage"].(string), "写群日记") && strings.Contains(p["usage"].(string), "开启AI主动接话"), "missing registered commands")
			api("POST", "/api/plugin-switch", map[string]any{"name": "aichat", "groupId": "0", "mode": "enabled", "revision": p["state"].(map[string]any)["revision"]})
		}
	}
	models := api("GET", "/api/ai-models", nil)
	var profiles []map[string]any
	routes := map[string]string{}
	for _, name := range []string{"chat", "summary"} {
		profiles = append(profiles, map[string]any{"id": name, "name": "synthetic " + name, "type": 0, "model": "diary-" + name, "api": model.URL, "key": map[string]any{"action": "replace", "value": rand.Text()}})
		routes[name] = name
	}
	api("POST", "/api/ai-models", map[string]any{"revision": models["revision"], "profiles": profiles, "routes": routes})
	send := func(gid int64, cmd, history string) string {
		reply, err := h.SendGroupWithContext(ctx, qa.Owner, gid, cmd, history)
		must(err)
		return reply
	}
	// The single-message helper uses text without timestamps. Only a
	// summary can use it; a diary must never assume undated text is from today.
	require(strings.Contains(send(101, "写群日记", summaryHistory), "不足") && calls.Load() == 0, "undated history reached the model")
	require(strings.Contains(send(101, "群聊总结 10", summaryHistory), "30 秒"), "summary must share diary quota")
	require(strings.Contains(send(102, "群聊总结", summaryHistory), "活动改至周日。") && calls.Load() == 1, "wrong summary model or material")
	require(strings.Contains(send(103, "群聊总结", "设置AI聊天密钥 "+rand.Text()), "历史消息为空") && calls.Load() == 1, "credential command reached the model")
	fmt.Println("PASS: undated history, shared quota, Summary model and credential filtering")

	// A failed action can still carry seemingly usable data.
	h.FailAction("get_group_msg_history")
	for i, cmd := range []string{"写群日记", "群聊总结"} {
		require(strings.Contains(send(int64(105+i), cmd, summaryHistory), "未能读取") && calls.Load() == 1, "failed history reached model: "+cmd)
	}
	h.FailAction("")
	fmt.Println("PASS: neither command accepts a failed history response")

	// Even a 100% random chat rate must not answer an unauthorized command.
	enabled := false
	for _, raw := range api("GET", "/api/ai?group=107", nil)["groups"].([]any) {
		g := raw.(map[string]any)
		if g["service"] == "aichatcfg" {
			enabled = true
			api("POST", "/api/ai-group", map[string]any{"service": "aichatcfg", "groupId": "107", "revision": g["revision"], "useAgent": false, "voiceOutput": false, "respondAt": true, "rate": 100})
		}
	}
	require(enabled, "chat rate fixture not applied")
	reads := h.ActionCount("get_group_msg_history")
	for _, cmd := range []string{"写群日记", "群聊总结"} {
		wait, stop := context.WithTimeout(ctx, time.Second)
		_, err := h.SendGroupAs(wait, 23456789, 107, cmd, "member")
		stop()
		require(err == context.DeadlineExceeded && calls.Load() == 1 && h.ActionCount("get_group_msg_history") == reads, "member triggered history, chat or a reply: "+cmd)
	}
	reply, err := h.SendGroupAs(ctx, 34567890, 107, "写群日记", "admin")
	must(err)
	require(strings.Contains(reply, "不足") && calls.Load() == 1 && h.ActionCount("get_group_msg_history") == reads+1, "member consumed admin quota")
	fmt.Println("PASS: ordinary member stays silent at 100% chat rate and administrator retains quota")

	checkDatedDiaries(ctx, h, client, &calls)
}

// Use separate groups so the shared summary quota from earlier checks cannot
// suppress a diary. Load all three histories before requesting any of them.
func checkDatedDiaries(ctx context.Context, h *qa.Harness, client *qa.Client, calls *atomic.Int32) {
	day := time.Now().In(beijing)
	midnight := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, beijing)
	// The correction must be one second later than the first message.
	if wait := time.Until(midnight.Add(time.Second)); wait > 0 {
		time.Sleep(wait)
	}
	const path = "/api/ai-persona"
	bot := fmt.Sprint(botID)
	start := midnight.Unix()
	yesterday := map[string]any{"time": start - 1, "message_id": 1, "raw_message": "隔天内容"}
	for _, group := range diaryGroups {
		id := fmt.Sprint(group.id)
		p, err := client.Checked("GET", path+"?botId="+bot+"&type=group&id="+id, nil)
		must(err)
		_, err = client.Checked("POST", path, map[string]any{
			"botId": bot, "type": "group", "id": id, "mode": "custom", "character": group.persona, "revision": p["revision"],
		})
		must(err)
		sender := map[string]string{"nickname": group.speaker}
		// Deliberately put the correction first in the OneBot response.
		must(h.SetGroupHistoryRows(group.id, []map[string]any{
			{"time": start + 1, "message_id": 3, "group_id": group.id, "sender": sender, "raw_message": "最终改周日"},
			yesterday,
			{"time": start, "message_id": 2, "group_id": group.id, "sender": sender, "raw_message": "原先约周六"},
			{"time": start, "message_id": 4, "group_id": 299, "raw_message": "其他群内容"},
			{"time": midnight.AddDate(0, 0, 1).Unix(), "message_id": 5, "raw_message": "明天的内容"},
		}))
	}
	must(h.SetGroupHistoryRows(203, []map[string]any{yesterday}))
	reads := h.ActionCount("get_group_msg_history")
	before := calls.Load()
	for i, group := range diaryGroups {
		reply, err := h.SendGroupAs(ctx, qa.Owner, group.id, "写群日记", "owner")
		must(err)
		want := day.Format("1月2日") + " 群日记\n" + group.reply
		require(reply == want && calls.Load() == before+int32(i+1), fmt.Sprintf("unexpected diary for group %d: %q", group.id, reply))
	}
	reply, err := h.SendGroupAs(ctx, qa.Owner, 203, "写群日记", "owner")
	must(err)
	require(strings.Contains(reply, "今天可读取的群聊文字不足") && calls.Load() == before+int32(len(diaryGroups)), "history without today's material reached model")
	require(h.ActionCount("get_group_msg_history") == reads+len(diaryGroups)+1, "wrong number of dated history reads")
	fmt.Println("PASS: dated histories, group personas, Summary route, correction order and empty day")
}
