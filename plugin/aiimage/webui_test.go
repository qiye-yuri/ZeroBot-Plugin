package aiimage

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/FloatTech/zbputils/chat"
)

func TestLocalImageCommand(t *testing.T) {
	for _, tc := range []struct {
		text, run    string
		owner, match bool
	}{
		{"本地画图 cat", "", false, true},
		{"本地画图 cat", "", true, true},
		{"AI画图 cat", "", false, false},
		{"/测试消息 sd01 本地画图 cat", "sd01", true, true},
		{"/测试消息 sd01 本地画图 cat", "sd01", false, false},
		{"/测试消息 sd01 本地画图 cat", "", true, false},
		{"/测试消息 sd01 本地画图 cat", "sd02", true, false},
	} {
		if arg, ok := localImageCommand(tc.text, tc.run, tc.owner); ok != tc.match || (ok && arg != "cat") {
			t.Errorf("%q: %q %t", tc.text, arg, ok)
		}
	}
}

func TestSDParameters(t *testing.T) {
	o, e := parseSDOptions("--模型=WAI --步数=29 --尺寸=832×1216 --翻译 --种子=0 --重绘=0.4 猫 <lora:x:0.7> --负面=low quality, blurry")
	if e != nil || o.prompt != "猫 <lora:x:0.7>" || o.model != "WAI" || o.seed != 0 || o.steps != 29 || o.strength != 0.4 || o.width != 832 || o.height != 1216 || !o.translate || o.negative != "low quality, blurry" {
		t.Fatal(o, e)
	}
	for _, f := range []string{"--步数=51 cat", "--重绘=NaN cat", "--size=1536x1536 cat", "--尺寸=501x1024 cat", "--n=2 cat", "--seed=-2 cat", "--模型=WAI", "--翻译=false cat", "--负面=bad", "cat --负面=bad --翻译"} {
		if _, e := parseSDOptions(f); e == nil {
			t.Error(f)
		}
	}
}

func TestSDRoutes(t *testing.T) {
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1024, 1024))); e != nil {
		t.Fatal(e)
	}
	m := sdModel{"SDXL\\waiIllustriousSDXL_v170.safetensors [1122334455]", "112233445566"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected credential")
		}
		if r.URL.Path == "/sd-models" {
			json.NewEncoder(w).Encode([]sdModel{m})
			return
		}
		var body map[string]any
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body["save_images"] != false || body["send_images"] != true || body["prompt"] != "cat" || body["batch_size"] != float64(1) {
			t.Error("invalid request")
		}
		switch r.URL.Path {
		case "/txt2img":
			settings, _ := body["override_settings"].(map[string]any)
			if settings["sd_model_checkpoint"] != m.Title || body["override_settings_restore_afterwards"] != true || body["init_images"] != nil {
				t.Error("temporary model selection")
			}
		case "/img2img":
			images, _ := body["init_images"].([]any)
			if len(images) != 1 || images[0] != "data:image/png;base64,AAAA" || body["denoising_strength"] != 0.55 || body["override_settings"] != nil {
				t.Error("redraw")
			}
		default:
			t.Error(r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{"images": [][]byte{b.Bytes()}, "info": `{"sd_model_name":"waiIllustriousSDXL_v170","sd_model_hash":"1122334455","seed":32}`})
	}))
	defer server.Close()
	s := newSDWebUI(server.URL + "/")
	ctx := context.Background()
	for _, key := range []string{"WAI", "waiIllustriousSDXL_v170", "1122334455"} {
		if got, e := s.resolve(ctx, key); e != nil || got != m {
			t.Fatal(key, got, e)
		}
	}
	if _, e := s.resolve(ctx, "wrong"); e == nil {
		t.Fatal("unknown model accepted")
	}
	o, _ := parseSDOptions("cat")
	if o.translate || o.steps != 28 || o.width != 1024 || o.seed != -1 {
		t.Fatal(o)
	}
	if data, title, e := s.generate(ctx, o, m, nil); e != nil || len(data) == 0 || !strings.Contains(title, "种子 32") {
		t.Fatal(title, e)
	}
	if _, _, e := s.generate(ctx, o, sdModel{}, []referenceImage{{DataURL: "data:image/png;base64,AAAA"}}); e != nil {
		t.Fatal(e)
	}
	m.SHA256 = "deadbeef1122"
	if _, _, e := s.generate(ctx, o, m, nil); e == nil || !strings.Contains(e.Error(), "不符") {
		t.Fatal("model mismatch")
	}
}

func TestSDPrivacy(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sd-models":
			json.NewEncoder(w).Encode([]sdModel{{Title: "WAI1.safetensors"}, {Title: "WAI2.safetensors"}})
		case "/txt2img":
			http.Redirect(w, r, "/forbidden", 307)
		case "/forbidden":
			t.Error("followed redirect")
		default:
			http.Error(w, "private prompt", 500)
		}
	}))
	defer s.Close()
	ui := newSDWebUI(s.URL + "/")
	if _, e := ui.resolve(context.Background(), "WAI"); e == nil {
		t.Fatal("ambiguous model")
	}
	for _, endpoint := range []string{"txt2img", "img2img"} {
		if e := ui.request(context.Background(), endpoint, map[string]string{"prompt": "private prompt"}, &struct{}{}); e == nil || strings.Contains(e.Error(), "private prompt") {
			t.Fatal(e)
		}
	}
}

func TestSDTranslation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !bytes.Contains(b, []byte("海边灯塔")) || bytes.Contains(b, []byte("private history")) || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Error("unexpected input")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"index":0,"message":{"role":"assistant","content":"lighthouse, ocean"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	cfg := chat.AgentConfig{API: srv.URL, Key: "synthetic", ModelName: "synthetic", SystemP: "private history", TopP: 1}
	got, e := translateSDPrompt(cfg, "海边灯塔", 3*time.Second)
	if e != nil || got != "lighthouse, ocean" {
		t.Fatal(got, e)
	}
}

func TestSDResultMetadata(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 512, 512))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, info string
		valid      bool
	}{
		{"windows", `{"sd_model_name":"private\\models\\test.v2","seed":0}`, true},
		{"unix", `{"sd_model_name":"/private/models/test.v2","seed":0}`, true},
		{"missing seed", `{"sd_model_name":"test.v2"}`, false},
		{"missing model", `{"sd_model_name":" ","seed":0}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(map[string]any{"images": [][]byte{b.Bytes()}, "info": tc.info})
			}))
			defer srv.Close()
			o, _ := parseSDOptions("--尺寸=512x512 cat")
			data, title, err := newSDWebUI(srv.URL+"/").generate(context.Background(), o, sdModel{}, nil)
			if !tc.valid {
				if err == nil || len(data) != 0 || title != "" {
					t.Fatal("accepted incomplete model information")
				}
				return
			}
			if err != nil || title != "本地画图完成 · test.v2\n512×512 · 28 步 · 种子 0" {
				t.Fatalf("unexpected image caption %q, error %v", title, err)
			}
		})
	}
}
