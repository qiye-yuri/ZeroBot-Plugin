//go:build ignore

// Exercise GIF generation through the real binary using only loopback services and synthetic data.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	qa "github.com/FloatTech/ZeroBot-Plugin/internal/adminqa"
)

func main() {
	candidate := flag.String("binary", ".local/bin/zerobot-aiimage-gif.exe", "candidate executable")
	previous := flag.String("previous-binary", "", "optional pre-GIF executable to seed isolated settings and credit")
	flag.Parse()
	if err := run(*candidate, *previous); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(candidate, previous string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	candidate, err = filepath.Abs(candidate)
	if err != nil {
		return err
	}
	initial := candidate
	if previous != "" {
		initial, err = filepath.Abs(previous)
		if err != nil {
			return err
		}
	}
	parent := filepath.Join(root, ".local/gif-acceptance")
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(parent, "run-")
	if err != nil {
		return err
	}

	animation := &gif.GIF{}
	for i := 0; i < 4; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 16, 16), color.Palette{color.White, color.Black})
		frame.SetColorIndex(i+1, 8, 1)
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 21)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, animation); err != nil {
		return err
	}
	payload := base64.StdEncoding.EncodeToString(data.Bytes())
	const model = "gpt-image-2.6-sunburst"
	var calls, invalid atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		var body map[string]any
		if r.Method != "POST" || r.URL.Path != "/v1/images/generations" ||
			r.Header.Get("Authorization") != "Bearer synthetic-key" || json.NewDecoder(r.Body).Decode(&body) != nil ||
			body["model"] != model || body["output_format"] != "gif" || body["size"] != "16x16" ||
			body["frame_count"] != 4.0 || body["frame_duration_ms"] != 210.0 || body["n"] != 1.0 ||
			body["stream"] != nil || body["partial_images"] != nil || body["output_compression"] != nil {
			invalid.Add(1)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		result := payload
		if n == 2 {
			result = base64.StdEncoding.EncodeToString(data.Bytes()[:data.Len()-1])
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": result}}})
	}))
	defer server.Close()
	h, err := qa.New(root, initial, dir)
	if err != nil {
		return err
	}
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var bot *qa.Bot
	defer func() { bot.Stop() }()
	c := qa.NewClient(h.Address)
	start := func(label string) error {
		bot.Stop()
		bot, err = h.Start(ctx, label)
		if err != nil {
			return err
		}
		c = qa.NewClient(h.Address)
		_, err = c.Auth(h.AdminDir)
		return err
	}
	if err := start("seed"); err != nil {
		return err
	}
	plugins, err := c.Checked("GET", "/api/plugins", nil)
	if err != nil {
		return err
	}
	for _, raw := range plugins["plugins"].([]any) {
		p := raw.(map[string]any)
		if p["name"] == "aiimage" {
			_, err = c.Checked("POST", "/api/plugin-switch", map[string]any{
				"name": "aiimage", "groupId": "0", "mode": "enabled", "revision": p["state"].(map[string]any)["revision"],
			})
			if err != nil {
				return err
			}
		}
	}
	const configAPI, creditAPI = "/api/ai-image", "/api/ai-image-credit"
	cfg, err := c.Checked("GET", configAPI, nil)
	if err != nil {
		return err
	}
	settings := map[string]any{
		"revision": cfg["revision"], "mode": "openai", "url": server.URL + "/v1/images/generations",
		"model": model, "quality": "high", "monthlyBudgetUSD": "1", "customCostUSD": "0.1",
		"key": map[string]any{"action": "replace", "value": "synthetic-key"},
	}
	if _, err := c.Checked("POST", configAPI, settings); err != nil {
		return err
	}
	credit, err := c.Checked("GET", creditAPI, nil)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	credit, err = c.Checked("POST", creditAPI, map[string]any{
		"revision": credit["revision"], "balanceUSD": "0.20", "confirm": true,
		"expiresAt": now.Add(24 * time.Hour).Format(time.RFC3339), "providerStartUTC": now.Format("2006-01-02"),
		"providerBaselineUSD": "0",
	})
	if err != nil {
		return err
	}
	checkBalance := func(want string) error {
		got, err := c.Checked("GET", creditAPI, nil)
		if err != nil {
			return err
		}
		if got["epoch"] != credit["epoch"] || got["remainingUSD"] != want {
			return fmt.Errorf("credit epoch or balance changed unexpectedly, want %s got %v", want, got["remainingUSD"])
		}
		return nil
	}
	h.Binary = candidate
	if err := start("candidate"); err != nil {
		return err
	}
	send := func(prompt, want string, extra ...map[string]any) error {
		segments := append(extra, map[string]any{"type": "text", "data": map[string]string{"text": prompt}})
		got, _, err := h.SendWithContext(ctx, qa.Owner, prompt, segments...)
		if err != nil {
			return err
		}
		if !strings.Contains(got, want) {
			return fmt.Errorf("%s: expected %s, got %s", prompt, want, got)
		}
		return nil
	}
	if err := send("AI画图帮助 动图", "GIF动图"); err != nil {
		return err
	}
	getMsg, getImage := h.ActionCount("get_msg"), h.ActionCount("get_image")
	for _, seg := range []map[string]any{
		{"type": "image", "data": map[string]string{"url": server.URL + "/source.png", "file": "opaque.png"}},
		{"type": "reply", "data": map[string]string{"id": "88001"}},
	} {
		if err := send("AI画图 --format=gif 小球运动", "GIF仅支持纯文字", seg); err != nil {
			return err
		}
	}
	for _, tc := range [][2]string{
		{"--frame-count=17", "2–16"}, {"--stream=true", "GIF不支持"}, {"--background=transparent", "透明背景"},
		{"--size=1024x1024", "总像素"}, {"--compression=90", "GIF不支持"},
	} {
		if err := send("AI画图 --format=gif "+tc[0]+" 小球运动", tc[1]); err != nil {
			return err
		}
	}
	if h.ActionCount("get_msg") != getMsg || h.ActionCount("get_image") != getImage || calls.Load() != 0 {
		return fmt.Errorf("rejected request accessed a reference or the provider")
	}
	if err := checkBalance("0.200000"); err != nil {
		return err
	}
	if err := send("AI画图 --format=gif --size=16x16 --frame-count=4 --frame-duration-ms=205 小球运动", "正在生成"); err != nil {
		return err
	}
	reply, err := h.AwaitReply(ctx)
	if err != nil {
		return err
	}
	if !strings.Contains(reply, "GIF动图生成完成") || !strings.Contains(reply, "4帧") ||
		!strings.Contains(reply, "0.84秒") || !strings.Contains(string(h.LastSentMessage()), payload) || calls.Load() != 1 {
		return fmt.Errorf("GIF reply or original bytes missing: %s", reply)
	}
	if err := checkBalance("0.100000"); err != nil {
		return err
	}
	cfg, err = c.Checked("GET", configAPI, nil)
	if err != nil {
		return err
	}
	opts := cfg["options"].(map[string]any)
	if opts["format"] != "png" || opts["frameCount"] != nil {
		return fmt.Errorf("one-shot GIF changed the default")
	}
	opts["format"], opts["frameCount"], opts["frameDurationMS"] = "gif", 4, 205
	settings["revision"], settings["options"], settings["size"] = cfg["revision"], opts, "16x16"
	settings["key"] = map[string]any{"action": "keep"}
	if _, err := c.Checked("POST", configAPI, settings); err != nil {
		return err
	}
	if err := start("restart"); err != nil {
		return err
	}
	if err := checkBalance("0.100000"); err != nil {
		return err
	}
	cfg, err = c.Checked("GET", configAPI, nil)
	if err != nil {
		return err
	}
	if cfg["options"].(map[string]any)["frameDurationMS"] != 210.0 {
		return fmt.Errorf("rounded frame duration did not persist")
	}
	if err := send("AI画图 小球运动", "正在生成"); err != nil {
		return err
	}
	reply, err = h.AwaitReply(ctx)
	if err != nil {
		return err
	}
	if !strings.Contains(reply, "画图失败") || !strings.Contains(reply, "预留保留") || strings.Contains(string(h.LastSentMessage()), "base64://") {
		return fmt.Errorf("truncated GIF was not rejected: %s", reply)
	}
	if err := checkBalance("0.000000"); err != nil {
		return err
	}
	if err := send("AI画图 小球运动", "额度不足"); err != nil {
		return err
	}
	if calls.Load() != 2 || invalid.Load() != 0 {
		return fmt.Errorf("unexpected synthetic requests")
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"passed": true, "isolated": true, "realQQMessagesSent": false, "realModelCalls": 0, "syntheticGIFCalls": calls.Load(),
		"previousBinaryUsed": previous != "", "originalBytesVerified": true, "referencesBlockedBeforeRead": true,
		"creditSurvivedRestart": true, "truncatedGIFBlocked": true, "savedDefaultsVerified": true,
	})
}
