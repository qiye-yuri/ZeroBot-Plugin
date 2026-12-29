package aiimage

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	core "github.com/FloatTech/ZeroBot-Plugin/internal/imagegen"
	sqlite "github.com/FloatTech/sqlite"
)

func syntheticGIF(t *testing.T, frames int) []byte {
	t.Helper()
	g := &gif.GIF{LoopCount: 0}
	for i := 0; i < frames; i++ {
		f := image.NewPaletted(image.Rect(0, 0, 16, 16), color.Palette{color.Black, color.White})
		f.SetColorIndex(i%16, 1, 1)
		g.Image = append(g.Image, f)
		g.Delay = append(g.Delay, 20)
	}
	var b bytes.Buffer
	if e := gif.EncodeAll(&b, g); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func TestGIFParametersAndPreflight(t *testing.T) {
	c := imageConfig{ModelName: "gpt-image-2.6-sunburst", APIURL: "https://api.openai.com/v1/images/generations"}
	_, v, e := parseImageOptions("--format=gif cat", defaultSettings())
	if e != nil || v.Size != "auto" {
		t.Fatal(v, e)
	}
	if e = validateOptions(c, "openai", v); e != nil {
		t.Fatal(e)
	}
	for _, prompt := range []string{"--format=gif --frame-count=1 cat", "--format=gif --frame-count=65 cat", "--format=gif --frame-duration-ms=19 cat", "--format=gif --frame-duration-ms=2001 cat", "--format=gif --stream=true cat", "--format=gif --compression=100 cat", "--frame-count=4 cat", "--format=gif --size=1024x1024 --frame-count=9 cat"} {
		_, v, e := parseImageOptions(prompt, defaultSettings())
		if e == nil {
			e = validateOptions(c, "openai", v)
		}
		if e == nil {
			t.Fatal("invalid admitted", prompt)
		}
	}
	_, v, e = parseImageOptions("--format=gif --size=512x512 --frame-count=4 --frame-duration-ms=205 cat", defaultSettings())
	if e != nil {
		t.Fatal(e)
	}
	o, _ := optionsFor(v)
	f, ms := gifOptions(o)
	if f != 4 || ms != 210 {
		t.Fatal(f, ms)
	}
	if _, e = referenceBudget(c, "openai", v, []referenceImage{{}}); e == nil {
		t.Fatal("GIF reference admitted")
	}
	c.ModelName = "gpt-image-2.5-sunburst"
	if validateOptions(c, "openai", v) == nil {
		t.Fatal("old model GIF")
	}
}

func TestGIFFramesAffectReserve(t *testing.T) {
	c := imageConfig{ModelName: "gpt-image-2.6-sunburst", APIURL: "https://api.openai.com/v1/images/generations"}
	var costs []int64
	for _, n := range []string{"2", "4"} {
		_, v, _ := parseImageOptions("--format=gif --quality=high --size=512x512 --frame-count="+n+" cat", defaultSettings())
		cost, _, e := quoteImage(c, "openai", "cat", v)
		if e != nil {
			t.Fatal(e)
		}
		costs = append(costs, cost)
	}
	if costs[0] <= 68351 || costs[1] <= costs[0] {
		t.Fatal("GIF used static quote", costs)
	}
}

func TestGIFDecodeAndPayloadPreserveAnimation(t *testing.T) {
	data := syntheticGIF(t, 4)
	info, e := inspectGIF(data, 4)
	if e != nil || info.Frames != 4 || info.DurationMS != 800 {
		t.Fatal(info, e)
	}
	if _, e = inspectGIF(data[:len(data)-1], 4); e == nil {
		t.Fatal("truncated GIF")
	}
	if _, e = inspectGIF(syntheticGIF(t, 1), 1); e == nil {
		t.Fatal("static GIF")
	}
	bomb := append([]byte{}, data...)
	bomb[6] = 255
	bomb[7] = 255
	if _, e = inspectGIF(bomb, 4); e == nil {
		t.Fatal("oversized GIF")
	}
	c := imageConfig{ModelName: "gpt-image-2.6-sunburst", APIURL: "https://api.openai.com/v1/images/generations"}
	_, v, _ := parseImageOptions("--format=gif --size=16x16 --frame-count=4 cat", defaultSettings())
	client := &http.Client{Transport: image25Transport(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["output_format"] != "gif" || body["frame_count"] != float64(4) || body["frame_duration_ms"] != float64(200) || body["output_compression"] != nil || body["stream"] != nil {
			t.Fatal(body)
		}
		raw, _ := json.Marshal(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(data)}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}
	o := &usageObservation{}
	images, e := generateImageObserved(client, c, "openai", "cat", v, nil, o)
	if e != nil || len(images) != 1 || len(o.GIFs) != 1 {
		t.Fatal(images, e)
	}
	out, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(images[0], "base64://"))
	if e != nil || !bytes.Equal(out, data) {
		t.Fatal("GIF bytes changed")
	}
}

func TestGIFFrameLimitAndStaticEstimate(t *testing.T) {
	cfg := imageConfig{APIURL: "https://api.openai.com/v1/images/generations", ModelName: "gpt-image-2.6-flare"}
	for _, prompt := range []string{"--frame-count=17", "--frame-count=64", "--background=transparent", "--size=+16x016"} {
		_, v, err := parseImageOptions("--format=gif "+prompt+" test", defaultSettings())
		if err == nil {
			err = validateOptions(cfg, "openai", v)
		}
		if err == nil {
			t.Errorf("invalid option accepted: %s", prompt)
		}
	}
	for _, q := range []string{"low", "medium", "high", "xhigh", "max", "auto"} {
		_, v, err := parseImageOptions("--format=gif --frame-count=4 --size=1024x1024 --quality="+q+" test", defaultSettings())
		if err != nil {
			t.Fatal(err)
		}
		opts, _ := optionsFor(v)
		per, err := imageOutputTokens("gpt-image-2.6", q, v.Size)
		if err != nil {
			t.Fatal(err)
		}
		reserved, err := gifOutputReserve(v, opts)
		if err != nil || reserved != per*4 {
			t.Errorf("%s: 4 frames cost %d tokens, expected %d (%v)", q, reserved, per*4, err)
		}
		if q == "low" && reserved != 3296 {
			t.Errorf("low estimate = %d", reserved)
		}
	}
}

func TestGIFRejectsTrailingBytesAndUnsupportedCanvas(t *testing.T) {
	data := syntheticGIF(t, 4)
	if _, err := inspectGIF(append(data, 0), 4); err == nil {
		t.Error("trailing data accepted")
	}
	outOfRange := append([]byte(nil), data...)
	outOfRange[6] = 17
	if _, err := inspectGIF(outOfRange, 4); err == nil {
		t.Error("non-aligned canvas accepted")
	}
	if _, _, err := decodeGIFItem(imageItem{URL: "https://example.invalid/finished.gif"}, 4); err == nil {
		t.Error("URL-only result accepted")
	}
}

func TestGIFDefaultsSwitchAndReferenceRules(t *testing.T) {
	s := budgetFixture(t, "2", "0.1")
	previous, err := s.admin(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	options := previous.Options
	options.Format = "gif"
	options.FrameCount = 17
	options.FrameDurationMS = 205
	u := core.Update{Revision: previous.Revision, Mode: "openai", Model: "gpt-image-2.6-sunburst", URL: "https://api.openai.com/v1/images/generations", Size: "512x512", Options: &options}
	u.Key.Action = "keep"
	backups := 0
	backup := func(*sqlite.Sqlite) error { backups++; return nil }
	if _, err = s.admin(&u, backup); err == nil || backups != 0 {
		t.Fatal("invalid GIF saved")
	}
	options.FrameCount = 16
	saved, err := s.admin(&u, backup)
	if err != nil || saved.Options.FrameCount != 16 || saved.Options.FrameDurationMS != 210 || saved.Size != "512x512" || !saved.PricingReady || backups != 1 {
		t.Fatalf("stored GIF options: %v (%s)", err, saved.PricingNote)
	}
	if err = s.checkReferenceFormat("draw"); err == nil {
		t.Fatal("reference on default GIF")
	}
	if err = s.checkReferenceFormat("--format=png draw"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, _, err = s.reserve("draw", time.Now(), referenceImage{}); err == nil {
		t.Fatal("reference admitted at reservation")
	}
	again, err := s.admin(nil, nil)
	if err != nil || again.Revision != saved.Revision || again.Budget.Requests != 0 {
		t.Fatal("preflight modified budget or settings", err)
	}
	_, _, v, _, entry, err := s.reserve("--format=png draw", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	override, _ := optionsFor(v)
	if override.Format != "png" || override.FrameCount != 0 || override.FrameDurationMS != 0 || v.Size != "auto" {
		t.Fatal("stale animation settings", override, v.Size)
	}
	if err = s.finish(entry, true); err != nil {
		t.Fatal(err)
	}
	if err = s.updateField("模型名", "gpt-image-2.6-flare"); err != nil {
		t.Fatal(err)
	}
	current, err := s.admin(nil, nil)
	if err != nil || current.Options.Format != "gif" || current.Options.FrameCount != 16 {
		t.Fatal("compatible model lost GIF", err)
	}
	if err = s.updateField("模型名", "gpt-image-2.5-flare"); err != nil {
		t.Fatal(err)
	}
	current, err = s.admin(nil, nil)
	if err != nil || current.Options.Format != "png" || current.Options.FrameCount != 0 || current.Options.FrameDurationMS != 0 || current.Size != "1024x1024" || !current.PricingReady {
		t.Fatal("incompatible defaults after switch", err)
	}
	u.Revision = current.Revision
	if _, err = s.admin(&u, backup); err != nil {
		t.Fatal(err)
	}
	if err = s.setProtocol("siliconflow"); err != nil {
		t.Fatal(err)
	}
	current, err = s.admin(nil, nil)
	if err != nil || current.Options.Format != "png" || current.Options.FrameCount != 0 || current.Size != "1024x1024" {
		t.Fatal("animation survived protocol change", err)
	}
}

func TestGIFMultiOutputUsageSettlesOnce(t *testing.T) {
	for _, q := range []string{"low", "medium", "high", "xhigh", "max", "auto"} {
		t.Run(q, func(t *testing.T) {
			s := budgetFixture(t, "10", "0.1")
			initial, err := s.admin(nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			update := core.Update{Revision: initial.Revision, Mode: "openai", Model: "gpt-image-2.6-flare", URL: "https://api.openai.com/v1/images/generations"}
			update.Key.Action = "keep"
			if _, err = s.admin(&update, func(*sqlite.Sqlite) error { return nil }); err != nil {
				t.Fatal(err)
			}
			tm := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			cfg, mode, v, prompt, reserved, err := s.reserve("--format=gif --size=16x16 --frame-count=4 --frame-duration-ms=205 --n=2 --quality="+q+" star", tm)
			if err != nil {
				t.Fatal(err)
			}
			data := base64.StdEncoding.EncodeToString(syntheticGIF(t, 4))
			client := &http.Client{Transport: image25Transport(func(r *http.Request) (*http.Response, error) {
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if payload["n"] != float64(2) || payload["frame_count"] != float64(4) || payload["frame_duration_ms"] != float64(210) || payload["prompt"] != "star" || payload["partial_images"] != nil || payload["output_compression"] != nil || payload["stream"] != nil {
					t.Fatal(payload)
				}
				raw, _ := json.Marshal(map[string]any{"data": []imageItem{{Base64: data}, {Base64: data}}, "usage": json.RawMessage(usageSample)})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			})}
			usage := &usageObservation{}
			images, err := generateImageObserved(client, cfg, mode, prompt, v, nil, usage)
			if err != nil || len(images) != 2 || len(usage.GIFs) != 2 {
				t.Fatal(err, len(images))
			}
			if _, err = s.finishUsage(reserved, true, cfg, mode, usage); err != nil {
				t.Fatal(err)
			}
			summary, err := s.budgetLocked(tm, 10*usd)
			if err != nil || summary.Requests != 1 {
				t.Fatal(summary, err)
			}
			if q == "low" || q == "medium" || q == "auto" {
				if summary.UsageRequests != 0 || summary.ChargedUSD != dollars(reserved.Amount) {
					t.Fatal("should retain full reservation", summary)
				}
			} else if summary.UsageRequests != 1 || summary.ChargedUSD != "0.061102" {
				t.Fatal("usage multiplied by frame or animation count", summary)
			}
		})
	}
}

func TestGIFIncompleteBatchIsNotSent(t *testing.T) {
	cfg := imageConfig{ModelName: "gpt-image-2.6-sunburst", APIURL: "https://api.openai.com/v1/images/generations"}
	_, v, err := parseImageOptions("--format=gif --frame-count=2 --size=16x16 --n=2 star", defaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	good := imageItem{Base64: base64.StdEncoding.EncodeToString(syntheticGIF(t, 2))}
	wrong := imageItem{Base64: base64.StdEncoding.EncodeToString(syntheticGIF(t, 3))}
	for name, items := range map[string][]imageItem{
		"missing": {good}, "extra": {good, good, good}, "wrong frames": {good, wrong}, "bad base64": {good, {Base64: "!!!!!"}}, "remote only": {good, {URL: "https://example.invalid/second.gif"}},
	} {
		t.Run(name, func(t *testing.T) {
			client := &http.Client{Transport: image25Transport(func(*http.Request) (*http.Response, error) {
				raw, _ := json.Marshal(map[string]any{"data": items, "usage": json.RawMessage(usageSample)})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			})}
			images, err := generateImageObserved(client, cfg, "openai", "star", v, nil, &usageObservation{})
			if err == nil || len(images) != 0 {
				t.Fatal("partial animation batch accepted", err)
			}
		})
	}
}

func TestGIFBatchPixelLimitAndCompatiblePrice(t *testing.T) {
	cfg := imageConfig{APIURL: "https://example.invalid/v1/images/generations", ModelName: "gpt-image-2.6-flare"}
	settings := defaultSettings()
	settings.CustomCost = "0.15"
	parse := func(size string) renderSettings {
		t.Helper()
		_, v, err := parseImageOptions("--format=gif --size="+size+" --frame-count=2 --n=2 orbit", settings)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// 1440 * 1440 * 2 frames * 2 animations is exactly the local cap.
	atLimit := parse("1440x1440")
	amount, _, err := quoteImage(cfg, "openai", "orbit", atLimit)
	if err != nil || amount != 300000 {
		t.Fatal("custom price must cover one complete animation", amount, err)
	}
	if _, _, err := quoteImage(cfg, "openai", "orbit", parse("1456x1456")); err == nil {
		t.Fatal("oversized batch accepted before reservation")
	}
	for _, tc := range []struct {
		size string
		side uint16
		want int
	}{
		{"auto", 1440, 2}, {"auto", 1456, 0}, {"1440x1440", 16, 0},
	} {
		// Change just the logical canvas. The small moving squares remain inside it.
		b := syntheticGIF(t, 2)
		binary.LittleEndian.PutUint16(b[6:8], tc.side)
		binary.LittleEndian.PutUint16(b[8:10], tc.side)
		item := imageItem{Base64: base64.StdEncoding.EncodeToString(b)}
		client := &http.Client{Transport: image25Transport(func(*http.Request) (*http.Response, error) {
			raw, _ := json.Marshal(map[string]any{"data": []imageItem{item, item}})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
		})}
		images, err := generateImageObserved(client, cfg, "openai", "orbit", parse(tc.size), nil, nil)
		if len(images) != tc.want || (err == nil) != (tc.want > 0) {
			t.Errorf("size %s returned side %d, got %d images: %v", tc.size, tc.side, len(images), err)
		}
	}
}
