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
	h, e := qa.NewWithIdentity(*resources, filepath.Join(root, ".local/bin/zerobot-group-diary-candidate.exe"), dir, 87654321)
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
		var req struct {
			Model    string
			Messages []struct{ Content json.RawMessage }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		answer := "fixture invalid"
		if req.Model == "diary-summary" && len(req.Messages) > 0 {
			data := req.Messages[len(req.Messages)-1].Content
			if strings.Contains(string(data), "最终改周日") {
				answer = "活动改至周日。"
			}
		}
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
	// The standard OneBot fixture supplies text without timestamps. Only a
	// summary can use it; a diary must never assume undated text is from today.
	const history = "活动最终改周日"
	require(strings.Contains(send(101, "写群日记", history), "不足") && calls.Load() == 0, "undated history reached the model")
	require(strings.Contains(send(101, "群聊总结 10", history), "30 秒"), "summary must share diary quota")
	require(strings.Contains(send(102, "群聊总结", history), "活动改至周日。") && calls.Load() == 1, "wrong summary model or material")
	require(strings.Contains(send(103, "群聊总结", "设置AI聊天密钥 "+rand.Text()), "历史消息为空") && calls.Load() == 1, "credential command reached the model")
	fmt.Println("PASS: undated history, shared quota, Summary model and credential filtering")

	// A failed action can still carry seemingly usable data.
	h.FailAction("get_group_msg_history")
	for i, cmd := range []string{"写群日记", "群聊总结"} {
		require(strings.Contains(send(int64(105+i), cmd, history), "未能读取") && calls.Load() == 1, "failed history reached model: "+cmd)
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
}
