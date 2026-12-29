//go:build ignore

// Synthetic OneBot and data, real loopback WebUI only with -draw.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	qa "github.com/FloatTech/ZeroBot-Plugin/internal/adminqa"
)

func main() {
	binary := flag.String("binary", ".local/bin/zerobot-sd-webui.exe", "candidate")
	draw := flag.Bool("draw", false, "generate one local text image and one local redraw")
	model := flag.String("model", "", "optional WebUI checkpoint for the first draw")
	flag.Parse()
	if err := verify(*binary, *draw, *model); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func verify(binary string, draw bool, model string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	exe, err := filepath.Abs(binary)
	if err != nil {
		return err
	}
	out, err := os.MkdirTemp(filepath.Join(root, ".local"), "sd-isolated-")
	if err != nil {
		return err
	}
	fmt.Println(filepath.Base(out))
	h, err := qa.New(root, exe, out)
	if err != nil {
		return err
	}
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	bot, err := h.Start(ctx, "sd")
	if err != nil {
		return err
	}
	defer bot.Stop()
	c := qa.NewClient(h.Address)
	if _, err = c.Auth(h.AdminDir); err != nil {
		return err
	}
	before, err := c.Checked("GET", "/api/ai-image", nil)
	if err != nil {
		return err
	}
	for _, tc := range []struct {
		uid       int64
		cmd, want string
	}{
		{qa.Owner, "本地画图帮助", "SD WebUI"},
		{qa.Owner + 1, "本地画图帮助", "SD WebUI"},
		{qa.Owner + 1, "本地画图 --步数=500 cat", "步数须"},
		{qa.Owner + 1, "/测试消息 sdtest 本地画图帮助", "仅限机器人主人"},
		{qa.Owner, "/测试消息 sdtest 本地画图帮助", "SD WebUI"},
		{qa.Owner, "本地画图 --步数=500 cat", "步数须"},
		{qa.Owner, "本地画图 --重绘=0.5 cat", "只用于图生图"},
		{qa.Owner, "AI画图帮助", "AI画图使用帮助"},
	} {
		reply, _, err := h.SendWithContext(ctx, tc.uid, tc.cmd)
		if err != nil || !strings.Contains(reply, tc.want) {
			return fmt.Errorf("%s: %q %v", tc.cmd, reply, err)
		}
	}
	// Reject before decoding either attachment. A bad reference must never
	// turn into a text-only request, even when the user asks for translation.
	const edit = "本地画图 --翻译 lighthouse"
	text := map[string]any{"type": "text", "data": map[string]string{"text": edit}}
	badImage := map[string]any{"type": "image", "data": map[string]string{"file": "base64://!"}}
	other := map[string]any{"message_id": 88220, "message_type": "private", "sender": map[string]any{"user_id": qa.Owner}, "user_id": qa.Owner, "time": time.Now().Unix(), "message": []any{badImage}}
	if err := h.SetMessageFixture(88220, other); err != nil {
		return err
	}
	quote := map[string]any{"type": "reply", "data": map[string]string{"id": "88220"}}
	for _, tc := range []struct {
		want string
		msg  []map[string]any
	}{
		{"一张底图", []map[string]any{text, badImage, badImage}},
		{"无法读取", []map[string]any{text, badImage}},
		{"当前私聊", []map[string]any{quote, text}},
	} {
		got, _, err := h.SendWithContext(ctx, qa.Owner+1, edit, tc.msg...)
		if err != nil || !strings.Contains(got, tc.want) {
			return fmt.Errorf("reference check %s: %.100s %v", tc.want, got, err)
		}
	}
	group, err := h.SendGroupAs(ctx, qa.Owner+1, 123456789, "本地画图帮助", "member")
	if err != nil || !strings.Contains(group, "SD WebUI") {
		return fmt.Errorf("member group help: %.100s %v", group, err)
	}
	fmt.Println("owner, non-owner private and group, test scope, invalid options, reference rejection and cloud entry OK")
	if draw {
		for _, tc := range []struct{ cmd, want string }{{"本地画图状态", "当前模型"}, {"本地画图模型", "可用简称"}} {
			reply, _, err := h.SendWithContext(ctx, qa.Owner+1, tc.cmd)
			if err != nil || !strings.Contains(reply, tc.want) {
				return fmt.Errorf("WebUI check: %s %v", reply, err)
			}
		}
		for i, cmd := range []string{"/测试消息 sdtrial 本地画图 --种子=31415 lighthouse on a rocky island, blue ocean, landscape, no humans", "本地画图 --重绘=0.45 --种子=31415 lighthouse, pink sunset, landscape, no humans"} {
			if i == 0 && model != "" {
				cmd += " --模型=" + model
			}
			msg := []map[string]any{{"type": "text", "data": map[string]string{"text": cmd}}}
			if i == 1 {
				msg = append([]map[string]any{{"type": "reply", "data": map[string]string{"id": "88221"}}}, msg...)
			}
			start := time.Now()
			first, _, err := h.SendWithContext(ctx, qa.Owner+int64(i), cmd, msg...)
			if err != nil || !strings.Contains(first, []string{"文生图", "图生图"}[i]) {
				return fmt.Errorf("admission: %.150s %v", first, err)
			}
			reply, err := h.AwaitReply(ctx)
			if err != nil || !strings.Contains(reply, "本地画图完成") {
				return fmt.Errorf("generation: %.160s %v", reply, err)
			}
			var segments []struct {
				Type string
				Data map[string]string
			}
			if json.Unmarshal(h.LastSentMessage(), &segments) != nil || len(segments) != 2 || segments[1].Type != "image" {
				return fmt.Errorf("image segment missing")
			}
			file := segments[1].Data["file"]
			b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(file, "base64://"))
			if err != nil {
				return err
			}
			im, err := png.Decode(bytes.NewReader(b))
			if err != nil || im.Bounds().Dx() != 1024 || im.Bounds().Dy() != 1024 {
				return fmt.Errorf("invalid output")
			}
			fmt.Printf("%d: %s, %d bytes, %v\n", i, reply, len(b), time.Since(start))
			if i == 0 {
				// Keep the owner's isolated test output out of the ordinary user's fixture.
				var source bytes.Buffer
				if err := png.Encode(&source, image.NewGray(image.Rect(0, 0, 128, 128))); err != nil {
					return err
				}
				file = "base64://" + base64.StdEncoding.EncodeToString(source.Bytes())
				fixture := map[string]any{"message_id": 88221, "message_type": "private", "sender": map[string]any{"user_id": qa.Owner + 1}, "user_id": qa.Owner + 1, "time": time.Now().Unix(), "message": []any{map[string]any{"type": "image", "data": map[string]string{"file": file}}}}
				if err = h.SetMessageFixture(88221, fixture); err != nil {
					return err
				}
			}
		}
	}
	after, err := c.Checked("GET", "/api/ai-image", nil)
	if err != nil {
		return err
	}
	if before["revision"] != after["revision"] || before["budget"].(map[string]any)["chargedUSD"] != after["budget"].(map[string]any)["chargedUSD"] {
		return fmt.Errorf("cloud config or budget changed")
	}
	fmt.Println("PASS: isolated bot; cloud config and budget unchanged; no QQ delivery")
	return nil
}
