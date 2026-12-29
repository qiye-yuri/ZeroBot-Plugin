//go:build ignore

// Isolated OneBot, reference images, recalls, cost credentials and credit limits.
// All provider responses are synthetic. Never query the real billing endpoint.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"time"

	qa "github.com/FloatTech/ZeroBot-Plugin/internal/adminqa"
)

var candidateBinary = flag.String("binary", ".local/bin/zerobot-recall.exe", "isolated candidate executable")
var acceptanceDir = flag.String("out", ".local/recall-acceptance", "isolated evidence directory")

func main() {
	flag.Parse()
	absolute, err := filepath.Abs(*candidateBinary)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	*candidateBinary = absolute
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
	if strings.TrimSpace(*acceptanceDir) == "" {
		return fmt.Errorf("-out requires an evidence directory")
	}
	parent, err := filepath.Abs(*acceptanceDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	out, err := os.MkdirTemp(parent, "run-")
	if err != nil {
		return err
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var source bytes.Buffer
	if err = png.Encode(&source, img); err != nil {
		return err
	}
	expected := sha256.Sum256(source.Bytes())
	var gets, edits, generations, bad, diagnostics atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			gets.Add(1)
			if r.Header.Get("Authorization") != "" {
				bad.Add(1)
			}
			if r.URL.Path != "/source.png" {
				http.Error(w, "missing", 404)
				return
			}
			w.Write(source.Bytes())
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer synthetic-key" {
			bad.Add(1)
		}
		var body struct {
			Model, Prompt string
			Images        []struct {
				URL string `json:"image_url"`
			} `json:"images"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			bad.Add(1)
			http.Error(w, "bad", 400)
			return
		}
		if strings.Contains(body.Prompt, "DIAGNOSTIC_400") {
			diagnostics.Add(1)
			w.Header().Set("x-request-id", "req_synthetic_diagnostic")
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Invalid image parameter synthetic-key", "type": "invalid_image", "code": json.Number("9007199254740993"), "param": "images"}})
			return
		}
		if r.URL.Path == "/v1/images/edits" {
			edits.Add(1)
			if len(body.Images) != 1 {
				bad.Add(1)
			} else {
				_, b64, ok := strings.Cut(body.Images[0].URL, ",")
				data, e := base64.StdEncoding.DecodeString(b64)
				if !ok || e != nil || sha256.Sum256(data) != expected {
					bad.Add(1)
				}
			}
		} else if r.URL.Path == "/v1/images/generations" {
			generations.Add(1)
			if len(body.Images) != 0 {
				bad.Add(1)
			}
		} else {
			bad.Add(1)
		}
		if strings.Contains(body.Prompt, "RECALL_IN_FLIGHT") {
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(source.Bytes())}},
			"usage": map[string]any{
				"input_tokens": 1070, "output_tokens": 1756, "total_tokens": 2826,
				"input_tokens_details": map[string]any{"text_tokens": 46, "image_tokens": 1024},
			},
		})
	}))
	defer server.Close()
	h, err := qa.New(root, *candidateBinary, out)
	if err != nil {
		return err
	}
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	bot, err := h.Start(ctx, "reference")
	if err != nil {
		return err
	}
	defer bot.Stop()
	c := qa.NewClient(h.Address)
	if _, err = c.Auth(h.AdminDir); err != nil {
		return err
	}
	plugins, err := c.Checked("GET", "/api/plugins", nil)
	if err != nil {
		return err
	}
	for _, raw := range plugins["plugins"].([]any) {
		p := raw.(map[string]any)
		if p["name"] == "aiimage" {
			_, err = c.Checked("POST", "/api/plugin-switch", map[string]any{"name": "aiimage", "groupId": "0", "mode": "enabled", "revision": p["state"].(map[string]any)["revision"]})
			if err != nil {
				return err
			}
		}
	}
	cfg, err := c.Checked("GET", "/api/ai-image", nil)
	if err != nil {
		return err
	}
	_, err = c.Checked("POST", "/api/ai-image", map[string]any{"revision": cfg["revision"], "mode": "openai", "url": server.URL + "/v1/images/generations", "model": "gpt-image-2.5-sunburst", "quality": "high", "monthlyBudgetUSD": "0.2", "customCostUSD": "0.1", "key": map[string]any{"action": "replace", "value": "synthetic-key"}})
	if err != nil {
		return err
	}
	send := func(prompt, url, want string) error {
		segments := []map[string]any{{"type": "text", "data": map[string]string{"text": prompt}}}
		if url != "" {
			segments = append(segments, map[string]any{"type": "image", "data": map[string]string{"url": url, "file": "opaque.png"}})
		}
		reply, _, e := h.SendWithContext(ctx, qa.Owner, prompt, segments...)
		if e != nil {
			return e
		}
		if !strings.Contains(reply, want) {
			return fmt.Errorf("unexpected reply: %s", reply)
		}
		return nil
	}
	if err = send("AI画图帮助 参考图", "", "参考图 / 带图绘制"); err != nil {
		return err
	}
	if err = send("AI画图 帮我改图", server.URL+"/missing", "无法读取"); err != nil {
		return err
	}
	if err = checkBudget(c, 0, "0.000000", "0.000000"); err != nil {
		return err
	}
	if edits.Load() != 0 || generations.Load() != 0 {
		return fmt.Errorf("invalid image caused a model call")
	}
	fixture := map[string]any{"message_id": 88001, "message_type": "private", "sender": map[string]any{"user_id": qa.Owner}, "user_id": qa.Owner, "time": time.Now().Unix(), "message": []any{map[string]any{"type": "image", "data": map[string]string{"url": server.URL + "/source.png"}}}}
	if err = h.SetMessageFixture(88001, fixture); err != nil {
		return err
	}
	replyFirst, _, err := h.SendWithContext(ctx, qa.Owner, "AI画图 保留主体，把背景换成蓝色", map[string]any{"type": "reply", "data": map[string]string{"id": "88001"}}, map[string]any{"type": "text", "data": map[string]string{"text": "AI画图 保留主体，把背景换成蓝色"}})
	if err != nil || !strings.Contains(replyFirst, "已读取1张参考图") {
		return fmt.Errorf("quoted image not admitted: %s %v", replyFirst, err)
	}
	reply, err := h.AwaitReply(ctx)
	if err != nil || !strings.Contains(reply, "参考图: 1张") || !strings.Contains(reply, "保留预算预留 $0.100000") {
		return fmt.Errorf("reference result missing: %s %v", reply, err)
	}
	fixture["message_id"] = 88002
	fixture["sender"] = map[string]any{"user_id": qa.Owner + 1}
	if err = h.SetMessageFixture(88002, fixture); err != nil {
		return err
	}
	rejected, _, err := h.SendWithContext(ctx, qa.Owner, "AI画图 修改", map[string]any{"type": "reply", "data": map[string]string{"id": "88002"}}, map[string]any{"type": "text", "data": map[string]string{"text": "AI画图 修改"}})
	if err != nil || !strings.Contains(rejected, "当前私聊") {
		return fmt.Errorf("cross-session reference not rejected: %s %v", rejected, err)
	}
	if edits.Load() != 1 {
		return fmt.Errorf("rejected reference called edit API")
	}
	// Save the independent cost key before generating with the original drawing key.
	if err = checkCostSettings(c); err != nil {
		return err
	}
	if err = send("AI画图 画一朵花", "", "正在生成"); err != nil {
		return err
	}
	reply, err = h.AwaitReply(ctx)
	if err != nil || !strings.Contains(reply, "图片生成完成") || !strings.Contains(reply, "保留预算预留 $0.100000") {
		return fmt.Errorf("missing compatible generation or retained reserve: %s %v", reply, err)
	}
	if err = send("AI画图 再修改一次", server.URL+"/source.png", "本月画图预算不足"); err != nil {
		return err
	}
	if edits.Load() != 1 || generations.Load() != 1 || bad.Load() != 0 {
		return fmt.Errorf("wrong routing/pixels: edits=%d generations=%d bad=%d", edits.Load(), generations.Load(), bad.Load())
	}
	if err = checkBudget(c, 2, "0.200000", "0.000000"); err != nil {
		return err
	}
	// A cached platform message must not bypass a known withdrawal.
	fixture["message_id"] = 88003
	fixture["sender"] = map[string]any{"user_id": qa.Owner}
	if err = h.SetMessageFixture(88003, fixture); err != nil {
		return err
	}
	if err = h.RecallMessage(qa.Owner, 0, 88003); err != nil {
		return err
	}
	time.Sleep(200 * time.Millisecond)
	fetches, downloads := h.ActionCount("get_msg"), gets.Load()
	rejected, _, err = h.SendWithContext(ctx, qa.Owner, "AI画图 修改", map[string]any{"type": "reply", "data": map[string]string{"id": "88003"}}, map[string]any{"type": "text", "data": map[string]string{"text": "AI画图 修改"}})
	if err != nil || !strings.Contains(rejected, "已撤回") {
		return fmt.Errorf("recalled cached quote admitted: %s %v", rejected, err)
	}
	if h.ActionCount("get_msg") != fetches || gets.Load() != downloads || edits.Load() != 1 || generations.Load() != 1 {
		return fmt.Errorf("recalled quote caused a reference read or model call")
	}
	cfg, err = c.Checked("GET", "/api/ai-image", nil)
	if err != nil {
		return err
	}
	_, err = c.Checked("POST", "/api/ai-image", map[string]any{"revision": cfg["revision"], "mode": "openai", "url": server.URL + "/v1/images/generations", "model": "gpt-image-2.5-sunburst", "quality": "high", "monthlyBudgetUSD": "1", "customCostUSD": "0.1", "key": map[string]any{"action": "keep"}})
	if err != nil {
		return err
	}
	if err = send("AI画图 RECALL_IN_FLIGHT", "", "正在生成"); err != nil {
		return err
	}
	select {
	case <-started:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err = checkBudget(c, 3, "0.300000", "0.100000"); err != nil {
		close(release)
		return err
	}
	if err = h.RecallMessage(qa.Owner, 0, 0); err != nil {
		close(release)
		return err
	}
	time.Sleep(300 * time.Millisecond)
	close(release)
	quiet, stop := context.WithTimeout(ctx, 2*time.Second)
	unexpected, e := h.AwaitReply(quiet)
	stop()
	if e == nil {
		return fmt.Errorf("recalled in-flight task delivered: %s", unexpected)
	}
	if err = checkBudget(c, 3, "0.300000", "0.000000"); err != nil {
		return err
	}
	if err = send("AI画图 DIAGNOSTIC_400", "", "正在生成"); err != nil {
		return err
	}
	failed, err := h.AwaitReply(ctx)
	if err != nil {
		return err
	}
	for _, value := range []string{"HTTP 400", "Invalid image parameter", "invalid_image", "9007199254740993", "req_synthetic_diagnostic", "预算预留保留"} {
		if !strings.Contains(failed, value) {
			return fmt.Errorf("missing diagnostic field: %s", value)
		}
	}
	if strings.Contains(failed, "synthetic-key") {
		return fmt.Errorf("diagnostic exposed synthetic key")
	}
	if err = checkBudget(c, 4, "0.400000", "0.100000"); err != nil {
		return err
	}
	if diagnostics.Load() != 1 {
		return fmt.Errorf("unexpected diagnostic request count: %d", diagnostics.Load())
	}
	// The monthly budget still has room. Only the new credit limit should block this request.
	const creditAPI = "/api/ai-image-credit"
	creditView, err := c.Checked("GET", creditAPI, nil)
	if err != nil {
		return err
	}
	if creditView["enabled"] != false {
		return fmt.Errorf("credit was enabled before confirmation")
	}
	now := time.Now().UTC()
	creditSaved, err := c.Checked("POST", creditAPI, map[string]any{
		"revision": creditView["revision"], "balanceUSD": "0.05", "confirm": true,
		"expiresAt":        now.Add(24 * time.Hour).Format(time.RFC3339),
		"providerStartUTC": now.Format("2006-01-02"), "providerBaselineUSD": "0.4",
	})
	if err != nil {
		return err
	}
	if creditSaved["enabled"] != true || creditSaved["remainingUSD"] != "0.050000" {
		return fmt.Errorf("actual balance was not adopted")
	}
	if err = send("AI画图 海上灯塔", "", "画图额度不足，已停止生成"); err != nil {
		return err
	}
	creditAfter, err := c.Checked("GET", creditAPI, nil)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(creditSaved, creditAfter) || generations.Load() != 2 || edits.Load() != 1 || diagnostics.Load() != 1 || bad.Load() != 0 {
		return fmt.Errorf("unexpected requests or balance after credit rejection: generations=%d edits=%d diagnostics=%d invalid=%d",
			generations.Load(), edits.Load(), diagnostics.Load(), bad.Load())
	}
	result := map[string]any{
		"actualCreditStopsGeneration": true, "independentCostConfigVerified": true, "compatibleUsageKeepsReserve": true,
		"syntheticErrorCalls": diagnostics.Load(), "diagnosticReplyVerified": true, "diagnosticBudgetRetained": true,
		"inFlightOutputSuppressed": true, "inFlightBudgetRetained": true, "recalledQuoteRejected": true,
		"passed": true, "isolated": true, "realQQMessagesSent": false, "realModelCalls": 0,
		"referenceBytesVerified": true, "referenceHelpVerified": true, "quotedImageVerified": true,
		"crossSessionRejected": true, "referenceRoutingVerified": true, "invalidImageNoCharge": true,
		"budgetStopVerified": true, "syntheticEditCalls": edits.Load(), "syntheticGenerationCalls": generations.Load(),
	}
	b, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(parent, "integration-result.json"), b, 0600); err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

// Compatibility endpoints can send complete usage without using official prices.
// Check how much remains occupied, including unresolved requests, at each stage.
func checkBudget(c *qa.Client, requests int, charged, uncertain string) error {
	view, err := c.Checked("GET", "/api/ai-image", nil)
	if err != nil {
		return err
	}
	b, ok := view["budget"].(map[string]any)
	if !ok || b["requests"] != float64(requests) || b["chargedUSD"] != charged ||
		b["uncertainUSD"] != uncertain || b["usageRequests"] != float64(0) || b["usageCostUSD"] != "0.000000" {
		return fmt.Errorf("compatible budget: want %d requests, $%s occupied, $%s unresolved, none usage-priced; got %v, %v, %v, %v for %v",
			requests, charged, uncertain, b["requests"], b["chargedUSD"], b["uncertainUSD"], b["usageRequests"], b["usageCostUSD"])
	}
	return nil
}

func checkCostSettings(c *qa.Client) error {
	const endpoint = "/api/ai-image-costs"
	const costKey = "synthetic-admin-key"
	before, err := c.Checked("GET", "/api/ai-image", nil)
	if err != nil {
		return err
	}
	initial, err := c.Checked("GET", endpoint, nil)
	if err != nil {
		return err
	}
	if initial["keyConfigured"] != false {
		return fmt.Errorf("cost settings inherited the drawing credential")
	}
	saved, err := c.Checked("POST", endpoint, map[string]any{
		"revision": initial["revision"], "projectID": "proj_synthetic",
		"key": map[string]any{"action": "replace", "value": costKey},
	})
	if err != nil {
		return err
	}
	reloaded, err := c.Checked("GET", endpoint, nil)
	if err != nil {
		return err
	}
	for _, view := range []map[string]any{saved, reloaded} {
		raw, err := json.Marshal(view)
		if err != nil || bytes.Contains(raw, []byte(costKey)) || bytes.Contains(raw, []byte("synthetic-key")) {
			return fmt.Errorf("cost settings returned a credential or unreadable response")
		}
		if view["keyConfigured"] != true || view["projectID"] != "proj_synthetic" {
			return fmt.Errorf("cost key or project was not persisted")
		}
	}
	if saved["revision"] == initial["revision"] || saved["revision"] != reloaded["revision"] {
		return fmt.Errorf("cost revision did not persist")
	}
	after, err := c.Checked("GET", "/api/ai-image", nil)
	if err != nil {
		return err
	}
	if before["keyConfigured"] != true || !reflect.DeepEqual(before, after) {
		return fmt.Errorf("cost settings changed drawing configuration or budget")
	}
	return nil
}
