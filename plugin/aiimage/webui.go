package aiimage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"math"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// Dedicated loopback client. Never inherit the cloud key, proxy or redirects.
type sdWebUI struct {
	base       string
	client     *http.Client
	slots, gpu chan struct{}
}

func newSDWebUI(base string) *sdWebUI {
	return &sdWebUI{
		base: base,
		client: &http.Client{
			Transport:     &http.Transport{IdleConnTimeout: 30 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		slots: make(chan struct{}, 4), gpu: make(chan struct{}, 1),
	}
}

var localSD = newSDWebUI("http://127.0.0.1:7860/sdapi/v1/")

type sdOptions struct {
	prompt, negative, model string
	width, height, steps    int
	seed                    int64
	strength                float64
	translate               bool
}

func parseSDOptions(text string) (sdOptions, error) {
	o := sdOptions{width: 1024, height: 1024, steps: 28, seed: -1}
	var prompt []string
	fields := strings.Fields(text)
	for i, f := range fields {
		if !strings.HasPrefix(f, "--") {
			prompt = append(prompt, f)
			continue
		}
		k, v, has := strings.Cut(f, "=")
		switch k {
		case "--翻译":
			if has {
				return o, fmt.Errorf("使用 --翻译，无需赋值")
			}
			o.translate = true
		case "--模型", "--model":
			if v == "" {
				return o, fmt.Errorf("请指定模型，例如 --模型=WAI")
			}
			o.model = v
		case "--步数", "--steps":
			n, e := strconv.Atoi(v)
			if e != nil || n < 1 || n > 50 {
				return o, fmt.Errorf("步数须为1–50")
			}
			o.steps = n
		case "--种子", "--seed":
			n, e := strconv.ParseInt(v, 10, 64)
			if e != nil || n < -1 || n > 4294967295 {
				return o, fmt.Errorf("种子须为-1或0–4294967295")
			}
			o.seed = n
		case "--重绘", "--denoise":
			n, e := strconv.ParseFloat(v, 64)
			if e != nil || math.IsNaN(n) || n < 0.05 || n > 1 {
				return o, fmt.Errorf("重绘幅度须为0.05–1")
			}
			o.strength = n
		case "--尺寸", "--size":
			w, h, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(v), "×", "x"), "x")
			x, _ := strconv.Atoi(w)
			y, _ := strconv.Atoi(h)
			if x < 512 || x > 1536 || y < 512 || y > 1536 || x%64 != 0 || y%64 != 0 || x*y > 1024*1024 {
				return o, fmt.Errorf("宽高须为512–1536的64倍数，总像素不超过1024×1024")
			}
			o.width, o.height = x, y
		case "--负面", "--negative":
			o.negative = strings.TrimSpace(v + " " + strings.Join(fields[i+1:], " "))
			if !has || o.negative == "" || strings.Contains(o.negative, "--") {
				return o, fmt.Errorf("请将 --负面=模糊 等负面提示词放在最后")
			}
			o.prompt = strings.Join(prompt, " ")
			if o.prompt == "" {
				return o, fmt.Errorf("请在负面提示词前填写描述")
			}
			return o, nil
		default:
			return o, fmt.Errorf("未知参数，请发送 本地画图帮助")
		}
	}
	o.prompt = strings.Join(prompt, " ")
	if o.prompt == "" {
		return o, fmt.Errorf("请输入图片描述")
	}
	return o, nil
}

func (s *sdWebUI) request(ctx context.Context, route string, params, result any) error {
	method := http.MethodGet
	var body io.Reader
	limit := int64(2 << 20)
	if params != nil {
		data, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("绘图参数无法编码")
		}
		method, body, limit = http.MethodPost, bytes.NewReader(data), 24<<20
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+route, body)
	if err != nil {
		return fmt.Errorf("本机地址无效")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("等待 WebUI 超时，请查看本地画图状态后再试")
		}
		return fmt.Errorf("无法连接本机 SD WebUI，请确认已开启 --api 和 7860 端口")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("WebUI %s 返回 HTTP %d，请查看本机控制台", strings.Split(route, "?")[0], resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit || json.Unmarshal(data, result) != nil {
		return fmt.Errorf("WebUI 返回数据无效或过大")
	}
	return nil
}

type sdModel struct {
	Title  string
	SHA256 string
}

// A checkpoint may include a local path. A result name may also contain
// version dots without a file extension, so only strip directories here.
func sdModelBase(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	return name[strings.LastIndexByte(name, '/')+1:]
}

func (m sdModel) name() string {
	f := sdModelBase(m.Title)
	if i := strings.LastIndex(f, " ["); i > 0 {
		f = f[:i]
	}
	return strings.TrimSuffix(f, path.Ext(f))
}

func (m sdModel) shortHash() string {
	return m.SHA256[:min(len(m.SHA256), 10)]
}

func (m sdModel) alias() string {
	n := m.name()
	for _, a := range []string{"WAI", "NoobAI", "Animagine", "Anything"} {
		if strings.HasPrefix(strings.ToLower(n), strings.ToLower(a)) {
			return a
		}
	}
	return n
}

func (s *sdWebUI) models(ctx context.Context) ([]sdModel, error) {
	var models []sdModel
	if err := s.request(ctx, "sd-models", nil, &models); err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("WebUI 未发现模型")
	}
	return models, nil
}

func (s *sdWebUI) resolve(ctx context.Context, want string) (sdModel, error) {
	if want == "" {
		return sdModel{}, nil
	}
	models, err := s.models(ctx)
	if err != nil {
		return sdModel{}, err
	}
	var found sdModel
	for _, m := range models {
		if strings.EqualFold(want, m.name()) || strings.EqualFold(want, m.alias()) || strings.EqualFold(want, m.shortHash()) {
			if found.Title != "" {
				return sdModel{}, fmt.Errorf("模型名重复，请用 本地画图模型 列出的哈希选择")
			}
			found = m
		}
	}
	if found.Title == "" {
		return found, fmt.Errorf("未找到指定模型，请发送 本地画图模型")
	}
	return found, nil
}

func (s *sdWebUI) generate(ctx context.Context, o sdOptions, m sdModel, refs []referenceImage) ([]byte, string, error) {
	route := "txt2img"
	params := map[string]any{"prompt": o.prompt, "negative_prompt": o.negative, "width": o.width, "height": o.height, "steps": o.steps,
		"seed": o.seed, "batch_size": 1, "n_iter": 1, "sampler_name": "Euler a", "cfg_scale": 5.5, "save_images": false, "send_images": true}
	if m.Title != "" {
		params["override_settings"] = map[string]string{"sd_model_checkpoint": m.Title}
		params["override_settings_restore_afterwards"] = true
	}
	if len(refs) == 1 {
		route = "img2img"
		if o.strength == 0 {
			o.strength = 0.55
		}
		params["init_images"] = []string{refs[0].DataURL}
		params["denoising_strength"] = o.strength
		params["resize_mode"] = 1
	}
	var reply struct {
		Images [][]byte
		Info   string
	}
	if err := s.request(ctx, route, params, &reply); err != nil {
		return nil, "", err
	}
	var info struct {
		Model string `json:"sd_model_name"`
		Hash  string `json:"sd_model_hash"`
		Seed  *int64
	}
	if len(reply.Images) != 1 || json.Unmarshal([]byte(reply.Info), &info) != nil || info.Seed == nil {
		return nil, "", fmt.Errorf("WebUI 未返回完整的单张图片和参数")
	}
	info.Model = sdModelBase(info.Model)
	if info.Model == "" {
		return nil, "", fmt.Errorf("WebUI 未返回完整的单张图片和参数")
	}
	if m.Title != "" {
		match := strings.EqualFold(m.name(), info.Model)
		if m.SHA256 != "" {
			match = len(info.Hash) >= 8 && strings.HasPrefix(strings.ToLower(m.SHA256), strings.ToLower(info.Hash))
		}
		if !match {
			return nil, "", fmt.Errorf("WebUI 实际模型与所选模型不符，已停止发送")
		}
	}
	data := reply.Images[0]
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != o.width || cfg.Height != o.height {
		return nil, "", fmt.Errorf("图片格式或尺寸不符，请将 WebUI 保存格式设为 PNG")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("WebUI 图片损坏")
	}
	// Drop WebUI metadata, including embedded prompts, before sending to QQ.
	var clean bytes.Buffer
	if png.Encode(&clean, img) != nil {
		return nil, "", fmt.Errorf("图片编码失败")
	}
	return clean.Bytes(), fmt.Sprintf("本地画图完成 · %s\n%d×%d · %d 步 · 种子 %d", info.Model, o.width, o.height, o.steps, *info.Seed), nil
}
