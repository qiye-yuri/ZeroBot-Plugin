//go:build ignore

// Synthetic OneBot -> embedded Node -> intercepted upload -> candidate reply.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	qa "github.com/FloatTech/ZeroBot-Plugin/internal/adminqa"
)

var binary = flag.String("binary-name", "zerobot-fishfind.exe", "candidate under .local/bin")

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	parent := filepath.Join(root, ".local/fishfind-acceptance")
	if err = os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	out, err := os.MkdirTemp(parent, "run-")
	if err != nil {
		return err
	}
	fmt.Println("ARTIFACTS=" + out)
	h, err := qa.New(root, filepath.Join(root, ".local/bin", *binary), out)
	if err != nil {
		return err
	}
	defer h.Close()
	preload := filepath.Join(out, "fake-search.mjs")
	uploads := filepath.Join(out, "uploads.jsonl")
	uploadPath, _ := json.Marshal(uploads)
	script := `import dns from 'node:dns';
import fs from 'node:fs';
dns.promises.lookup=async()=>[{address:'203.0.113.10',family:4}];
globalThis.fetch=async(url,opts={})=>{
 if(String(url)!=='https://saucenao.com/search.php'||opts.method!=='POST')throw new Error('Unexpected network operation blocked');
 const bytes=Buffer.from(await opts.body.get('file').arrayBuffer());
 if(bytes[0]!==0x89||bytes[1]!==0x50)throw new Error('fixture image missing');
 fs.appendFileSync(` + string(uploadPath) + `,JSON.stringify({bytes:bytes.length,redirect:opts.redirect,state:process.env.FISH_STATE_DIR})+'\n');
 return new Response('<div class="result"><div class="resultsimilarityinfo">99%</div>Member: <a href="https://x.com/fixture_coser">Fixture Coser</a></div>');
};`
	if err = os.WriteFile(preload, []byte(script), 0600); err != nil {
		return err
	}
	previous := os.Getenv("NODE_OPTIONS")
	defer os.Setenv("NODE_OPTIONS", previous)
	preloadURL := (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(preload)}).String()
	if err = os.Setenv("NODE_OPTIONS", "--import=\""+preloadURL+"\""); err != nil {
		return err
	}
	dir := filepath.Join(out, "data/fishfind")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err = qa.WriteJSON(filepath.Join(dir, "config.json"), map[string]any{"engines": []string{"saucenao"}, "cooldownSec": 0}); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	bot, err := h.Start(ctx, "fishfind")
	if err != nil {
		return err
	}
	defer bot.Stop()
	api := qa.NewClient(h.Address)
	if _, err = api.Auth(h.AdminDir); err != nil {
		return err
	}
	plugins, err := api.Checked("GET", "/api/plugins", nil)
	if err != nil {
		return err
	}
	found := false
	for _, raw := range plugins["plugins"].([]any) {
		p := raw.(map[string]any)
		if p["name"] == "fishfind" {
			found = true
			_, err = api.Checked("POST", "/api/plugin-switch", map[string]any{"name": "fishfind", "groupId": "0", "mode": "enabled", "revision": p["state"].(map[string]any)["revision"]})
			if err != nil {
				return err
			}
		}
	}
	if !found {
		return fmt.Errorf("plugin absent from catalog")
	}
	checks := []string{"plugin-catalog-and-switch"}
	send := func(text, want string, segments ...map[string]any) error {
		r, _, e := h.SendWithContext(ctx, qa.Owner, text, segments...)
		if e != nil {
			return e
		}
		if !strings.Contains(r, want) {
			return fmt.Errorf("unexpected reply: %s, want %s", r, want)
		}
		return nil
	}
	await := func(want string) error {
		r, e := h.AwaitReply(ctx)
		if e != nil {
			return e
		}
		if !strings.Contains(r, want) {
			return fmt.Errorf("unexpected final reply: %s, want %s", r, want)
		}
		return nil
	}
	if err = send("/鱼鱼找鸡 帮助", "候选来源账号"); err != nil {
		return err
	}
	checks = append(checks, "help")
	if err = send("/鱼鱼找鸡 C:/private.txt", "不能通过聊天指定本机文件"); err != nil {
		return err
	}
	checks = append(checks, "path-command-rejected")
	image := map[string]any{"type": "image", "data": map[string]string{"file": "base64://iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+j5ioAAAAASUVORK5CYII="}}
	text := map[string]any{"type": "text", "data": map[string]string{"text": "/鱼鱼找鸡"}}
	if err = send("/鱼鱼找鸡", "已加入搜图队列", text, image); err != nil {
		return err
	}
	if err = await("fixture_coser"); err != nil {
		return err
	}
	checks = append(checks, "attachment-through-embedded-worker")
	fixture := map[string]any{"message_id": 88001, "message_type": "private", "sender": map[string]any{"user_id": qa.Owner}, "user_id": qa.Owner, "time": time.Now().Unix(), "message": []any{image}}
	if err = h.SetMessageFixture(88001, fixture); err != nil {
		return err
	}
	reply := map[string]any{"type": "reply", "data": map[string]string{"id": "88001"}}
	if err = send("/鱼鱼找鸡", "已加入搜图队列", reply, text); err != nil {
		return err
	}
	if err = await("fixture_coser"); err != nil {
		return err
	}
	checks = append(checks, "quoted-image-through-worker")
	fixture["group_id"] = 999
	if err = h.SetMessageFixture(88001, fixture); err != nil {
		return err
	}
	if err = send("/鱼鱼找鸡", "已加入搜图队列", reply, text); err != nil {
		return err
	}
	if err = await("不能从私聊读取群图片"); err != nil {
		return err
	}
	checks = append(checks, "cross-conversation-blocked")
	delete(fixture, "group_id")
	fixture["message_id"] = 88002
	if err = h.SetMessageFixture(88002, fixture); err != nil {
		return err
	}
	if err = h.RecallMessage(qa.Owner, 0, 88002); err != nil {
		return err
	}
	time.Sleep(200 * time.Millisecond)
	reads := h.ActionCount("get_msg")
	recalled := map[string]any{"type": "reply", "data": map[string]string{"id": "88002"}}
	if err = send("/鱼鱼找鸡", "原消息已撤回", recalled, text); err != nil {
		return err
	}
	if h.ActionCount("get_msg") != reads {
		return fmt.Errorf("recalled quote reached get_msg")
	}
	checks = append(checks, "recalled-quote-blocked-before-read")
	bad := map[string]any{"type": "image", "data": map[string]string{"url": "http://127.0.0.1:12345/private"}}
	if err = send("/鱼鱼找鸡", "已加入搜图队列", text, bad); err != nil {
		return err
	}
	if err = await("禁止访问内网/本机地址"); err != nil {
		return err
	}
	checks = append(checks, "loopback-rejected-in-worker")
	if err = send("/鱼鱼找鸡", "已加入搜图队列", text); err != nil {
		return err
	}
	if err = await("请引用或附上图片"); err != nil {
		return err
	}
	checks = append(checks, "missing-image")
	daily := filepath.Join(dir, "state")
	wantStates := []string{daily, daily}
	for _, batch := range []string{"fish-a", "fish-b", ""} {
		state := daily
		if batch != "" {
			if err = send("/测试会话 开始 "+batch, "已开启"); err != nil {
				return err
			}
			state = filepath.Join(dir, "test", fmt.Sprintf("%x", batch), "state")
		}
		if err = send("/鱼鱼找鸡", "已加入搜图队列", text, image); err != nil {
			return err
		}
		if err = await("fixture_coser"); err != nil {
			return err
		}
		wantStates = append(wantStates, state)
		if batch != "" {
			if err = send("/测试会话 结束", "已结束"); err != nil {
				return err
			}
		}
	}
	data, err := os.ReadFile(uploads)
	if err != nil {
		return err
	}
	rows := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(rows) != len(wantStates) {
		return fmt.Errorf("unexpected upload count: %d", len(rows))
	}
	for i, row := range rows {
		var got struct{ State, Redirect string }
		if err = json.Unmarshal([]byte(row), &got); err != nil || got.State != wantStates[i] || got.Redirect != "error" {
			return fmt.Errorf("worker %d: unexpected state or redirect policy", i+1)
		}
	}
	checks = append(checks, "separate-test-profiles", "daily-profile-restored")
	return qa.WriteJSON(filepath.Join(out, "result.json"), map[string]any{"passed": true, "checks": checks, "isolated": true, "realQQMessagesSent": false, "realModelCalls": 0, "realImageUploads": 0, "mockUploads": len(rows)})
}
