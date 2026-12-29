package fishfind

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/wdvxdr1123/ZeroBot/message"
)

func TestCommandAndQuotedScope(t *testing.T) {
	msg := message.ParseMessageFromString("[CQ:reply,id=42][CQ:at,qq=10000] /鱼鱼找鸡 2")
	if arg, ok := parseCommand(msg); !ok || arg != "2" {
		t.Fatal(arg, ok)
	}
	allow := func(string) (bool, error) { return true, nil }
	for _, tc := range []struct {
		name, data string
		group      int64
		ok         bool
	}{
		{"private", `{"message_id":42,"sender":{"user_id":12345678},"message":"[CQ:image,file=a.png]"}`, 0, true},
		{"other user", `{"message_id":42,"sender":{"user_id":87654321},"message":"[CQ:image,file=a.png]"}`, 0, false},
		{"sent by bot", `{"message_id":42,"sender":{"user_id":10000},"user_id":10000,"target_id":12345678,"message":"[CQ:image,file=a.png]"}`, 0, true},
		{"peer only", `{"message_id":42,"sender":{"user_id":10000},"user_id":12345678,"message":"[CQ:image,file=a.png]"}`, 0, true},
		{"wrong target", `{"message_id":42,"sender":{"user_id":10000},"user_id":12345678,"target_id":87654321,"message":"[CQ:image,file=a.png]"}`, 0, false},
		{"wrong peer", `{"message_id":42,"sender":{"user_id":10000},"user_id":87654321,"target_id":12345678,"message":"[CQ:image,file=a.png]"}`, 0, false},
		{"private with group id", `{"message_id":42,"message_type":"private","group_id":888,"message":"[CQ:image,file=a.png]"}`, 888, false},
		{"other group", `{"message_id":42,"group_id":999,"message":"[CQ:image,file=a.png]"}`, 888, false},
		{"same group", `{"message_id":42,"group_id":888,"message":"[CQ:image,file=a.png]"}`, 888, true},
		{"wrong bot", `{"message_id":42,"self_id":999,"group_id":888}`, 888, false},
		{"wrong receipt", `{"message_id":43,"group_id":888}`, 888, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sources, err := collectSources(msg, 10000, 12345678, tc.group, 0, allow, func(int64) (gjson.Result, error) { return gjson.Parse(tc.data), nil })
			if (err == nil) != tc.ok {
				t.Fatal(err)
			}
			if tc.ok && len(sources) != 1 {
				t.Fatal(sources)
			}
		})
	}
	called := false
	_, err := collectSources(msg, 10000, 12345678, 0, 0, func(string) (bool, error) { return false, nil }, func(int64) (gjson.Result, error) { called = true; return gjson.Result{}, nil })
	if err == nil || called {
		t.Fatal("test isolation must reject before get_msg")
	}
}

func TestQuotedIDAndHistoryBoundary(t *testing.T) {
	for _, id := range []string{"042", "+42", "0", "invalid"} {
		msg := message.ParseMessageFromString("[CQ:reply,id=" + id + "]")
		_, err := collectSources(msg, 10000, 123, 888, 0, func(string) (bool, error) {
			t.Fatalf("noncanonical id %q reached archive lookup", id)
			return false, nil
		}, nil)
		if err == nil {
			t.Fatal("invalid reply", id)
		}
	}
	msg := message.ParseMessageFromString("[CQ:reply,id=-42][CQ:image,file=first.png]")
	for _, stamp := range []int64{0, 99, 100, 101} {
		sources, err := collectSources(msg, 10000, 123, 888, 100, func(id string) (bool, error) {
			return id == "-42", nil
		}, func(id int64) (gjson.Result, error) {
			return gjson.Parse(fmt.Sprintf(`{"message_id":%d,"group_id":888,"time":%d,"message":"[CQ:image,file=second.png]"}`, id, stamp)), nil
		})
		if stamp <= 100 {
			if err == nil {
				t.Fatal("historical or undated quote accepted", stamp)
			}
		} else if err != nil || len(sources) != 2 || sources[0].File != "first.png" || sources[1].File != "second.png" {
			t.Fatal(sources, err)
		}
	}
}

func TestSourcesRejectUntrustedLocalFiles(t *testing.T) {
	called := false
	for _, src := range []imageSource{{File: `C:\secret.png`}, {URL: `file:///C:/secret.png`}, {File: "../../secret.png"}} {
		_, err := resolveSource(src, 10000, func(string) gjson.Result { called = true; return gjson.Result{} })
		if err == nil {
			t.Fatal("accepted arbitrary local path")
		}
	}
	if called {
		t.Fatal("untrusted path must not reach get_image")
	}
}

func TestTrustedCacheBoundaryAndFormat(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "10000", "nt_qq", "nt_data", "Pic", "fixture.png")
	if err := os.MkdirAll(filepath.Dir(cache), 0700); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cache, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(trustedCacheImage(cache, "fixture.png", 10000), "base64://") {
		t.Fatal("trusted cache unreadable")
	}
	if trustedCacheImage(cache, "fixture.png", 20000) != "" || trustedCacheImage(cache, "other.png", 10000) != "" {
		t.Fatal("cross bot/name accepted")
	}
	if err := os.WriteFile(cache, []byte("not image"), 0600); err != nil {
		t.Fatal(err)
	}
	if trustedCacheImage(cache, "fixture.png", 10000) != "" {
		t.Fatal("invalid image accepted")
	}
	if !sameImageName("0123456789abcdef0123456789abcdef.png", "{01234567-89ab-cdef-0123-456789abcdef}.png") {
		t.Fatal("QQ UUID normalization lost")
	}
}

func TestConfigAndEmbeddedWorker(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"strictConsensus":false,"sendOnMiss":false,"engines":["saucenao"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(dir)
	if err != nil || cfg.StrictConsensus || cfg.SendOnMiss {
		t.Fatal(cfg, err)
	}
	_, err = runSearch(context.Background(), dir, "C:/not-a-chat-image.png", cfg)
	if err == nil || !strings.Contains(err.Error(), "不能指定本机文件") {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"engines":["bad"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = loadConfig(dir); err == nil {
		t.Fatal("invalid engines accepted")
	}
}

func TestRuntimePackagingAndDefaults(t *testing.T) {
	dir := t.TempDir()
	root, err := installRuntime(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"worker.mjs", "src/input.js", "adapters/onebot.mjs", "bin/fish.mjs", "LICENSE"} {
		if info, err := os.Stat(filepath.Join(root, name)); err != nil || info.Size() == 0 {
			t.Fatalf("missing runtime asset %s: %v", name, err)
		}
	}
	for _, name := range []string{"config.json", "state", "node_modules"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected runtime asset %s: %v", name, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "config.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sample config
	if err := json.Unmarshal(data, &sample); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(dir)
	if err != nil || cfg.AllowPublicUpload || !reflect.DeepEqual(cfg, sample) {
		t.Fatal("example and runtime defaults disagree", err)
	}
}
