package fishfind

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Explicit assets: never embed a developer's browser profile or local config.
//
//go:embed runtime/src/*.js runtime/bin/*.mjs runtime/adapters/*.mjs runtime/worker.mjs runtime/package.json runtime/config.example.json runtime/LICENSE runtime/README.md
var runtimeFiles embed.FS

type config struct {
	Enabled           bool     `json:"enabled"`
	Engines           []string `json:"engines"`
	TimeoutMS         int      `json:"timeoutMs"`
	MaxAccounts       int      `json:"maxAccounts"`
	StrictConsensus   bool     `json:"strictConsensus"`
	Proxy             string   `json:"proxy"`
	BrowserExe        string   `json:"browserExe"`
	FoundImage        string   `json:"foundImage"`
	SendOnMiss        bool     `json:"sendOnMiss"`
	CooldownSec       int      `json:"cooldownSec"`
	AllowPublicUpload bool     `json:"allowPublicUpload"`
	NodeExe           string   `json:"nodeExe"`
}

func defaultConfig() config {
	return config{Enabled: true, Engines: []string{"lens", "saucenao", "tracemoe"}, TimeoutMS: 45000, MaxAccounts: 3, StrictConsensus: true, SendOnMiss: true, CooldownSec: 30, NodeExe: "node"}
}

func loadConfig(dir string) (config, error) {
	c := defaultConfig()
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil && !os.IsNotExist(err) {
		return c, fmt.Errorf("无法读取找鸡配置")
	}
	if err == nil && json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &c) != nil {
		return c, fmt.Errorf("找鸡配置JSON格式无效")
	}
	known := map[string]bool{"lens": true, "saucenao": true, "tracemoe": true, "iqdb": true, "baidu": true, "bing": true, "yandex": true, "google": true}
	if len(c.Engines) == 0 {
		return c, fmt.Errorf("至少需要一个搜图引擎")
	}
	for _, id := range c.Engines {
		if !known[id] {
			return c, fmt.Errorf("未知搜图引擎：%s", id)
		}
	}
	if c.TimeoutMS < 1000 || c.TimeoutMS > 120000 || c.MaxAccounts < 1 || c.MaxAccounts > 10 || c.CooldownSec < 0 || c.CooldownSec > 3600 {
		return c, fmt.Errorf("找鸡配置超出允许范围")
	}
	if strings.TrimSpace(c.NodeExe) == "" {
		return c, fmt.Errorf("nodeExe不能为空")
	}
	return c, nil
}

type searchResult struct {
	Text        string            `json:"text"`
	Error       string            `json:"error"`
	Accounts    []json.RawMessage `json:"accounts"`
	EnginesUsed []string          `json:"enginesUsed"`
}

// Versioned extraction keeps old deployments intact and bundles the exact reviewed runtime.
func installRuntime(dir string) (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(runtimeFiles, "runtime", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := runtimeFiles.ReadFile(name)
		if err != nil {
			return err
		}
		hash.Write([]byte(name))
		hash.Write(data)
		return nil
	})
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(filepath.Join(dir, fmt.Sprintf("runtime-%x", hash.Sum(nil)[:8])))
	if err != nil {
		return "", err
	}
	err = fs.WalkDir(runtimeFiles, "runtime", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := runtimeFiles.ReadFile(name)
		if err != nil {
			return err
		}
		file := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(name, "runtime/")))
		if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, data) {
			return nil
		}
		if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return err
		}
		return os.WriteFile(file, data, 0600)
	})
	return root, err
}

type cappedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := b.limit - b.Len()
	if remaining > 0 {
		b.Buffer.Write(p[:min(remaining, n)])
	}
	return n, nil
}

func runSearch(ctx context.Context, dir, source string, cfg config) (searchResult, error) {
	var result searchResult
	root, err := installRuntime(dir)
	if err != nil {
		return result, fmt.Errorf("搜图组件释放失败")
	}
	request, err := json.Marshal(map[string]any{"source": source, "config": cfg})
	if err != nil {
		return result, err
	}
	deadline, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(deadline, cfg.NodeExe, filepath.Join(root, "worker.mjs"))
	prepareCommand(cmd)
	cmd.Dir = root
	state, err := filepath.Abs(filepath.Join(dir, "state"))
	if err != nil {
		return result, err
	}
	cmd.Env = append(os.Environ(), "FISH_STATE_DIR="+state)
	cmd.Stdin = bytes.NewReader(request)
	stdout := &cappedBuffer{limit: 1024 * 1024}
	stderr := &cappedBuffer{limit: 4096}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err = cmd.Run()
	if deadline.Err() != nil {
		return result, fmt.Errorf("搜图超过5分钟或已取消，请稍后重试")
	}
	if json.Unmarshal(stdout.Bytes(), &result) != nil {
		return result, fmt.Errorf("搜图组件启动失败或回执无效，请检查Node.js 22+与配置")
	}
	if result.Error != "" {
		return result, fmt.Errorf("%s", result.Error)
	}
	if err != nil {
		return result, fmt.Errorf("搜图组件异常退出")
	}
	if strings.TrimSpace(result.Text) == "" {
		return result, fmt.Errorf("搜图组件未返回结果")
	}
	return result, nil
}
