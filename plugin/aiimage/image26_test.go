package aiimage

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	core "github.com/FloatTech/ZeroBot-Plugin/internal/imagegen"
	sqlite "github.com/FloatTech/sqlite"
)

func TestImage26CalculatorAndRates(t *testing.T) {
	// Standard examples in https://developers.openai.com/api/docs/guides/image-generation.md#calculating-costs
	for _, tc := range []struct {
		quality           string
		square, rectangle int64
	}{
		{"low", 824, 664}, {"medium", 1449, 1132}, {"high", 1756, 1372}, {"xhigh", 3122, 2459}, {"max", 7024, 5488},
	} {
		for size, want := range map[string]int64{"1024x1024": tc.square, "1536x1024": tc.rectangle, "1024x1536": tc.rectangle} {
			got, err := imageOutputTokens("gpt-image-2.6", tc.quality, size)
			if err != nil || got != want {
				t.Fatalf("%s %s: got %d, want %d (%v)", tc.quality, size, got, want, err)
			}
		}
	}
	for _, model := range []string{"gpt-image-2.6-sunburst", "gpt-image-2.6-flare"} {
		v := defaultSettings()
		v.Quality = "high"
		c := imageConfig{APIURL: "https://api.openai.com/v1/images/generations", ModelName: model}
		price, _, e := quoteImage(c, "openai", "cat", v)
		if e != nil || price != 68351 {
			t.Fatal(price, e)
		}
		o := observedUsage(usageSample)
		o.Quality = "high"
		if got, ok := o.cost(c, "openai"); !ok || got != 61102 {
			t.Fatal(got, ok)
		}
		o.Quality = "low"
		if _, ok := o.cost(c, "openai"); ok {
			t.Fatal("unverified low billing released reserve")
		}
	}
}
func TestImage26ComplexityPayloadAndCompatibility(t *testing.T) {
	for _, edited := range []bool{false, true} {
		c := imageConfig{APIURL: "https://api.openai.com/v1/images/generations", ModelName: "gpt-image-2.6-sunburst"}
		prompt, v, e := parseImageOptions("--complexity=low --quality=high cat", defaultSettings())
		if e != nil {
			t.Fatal(e)
		}
		client := &http.Client{Transport: image25Transport(func(r *http.Request) (*http.Response, error) {
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Fatal("bad JSON")
			}
			if body["complexity"] != "low" || body["quality"] != "high" || body["model"] != c.ModelName {
				t.Fatal(body)
			}
			if edited && r.URL.Path != "/v1/images/edits" {
				t.Fatal("wrong route")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aW1hZ2U="}],"usage":` + usageSample + `}`))}, nil
		})}
		var refs []referenceImage
		if edited {
			refs = []referenceImage{{DataURL: "data:image/png;base64,aW1hZ2U=", Bytes: 5, Width: 32, Height: 32}}
		}
		o := &usageObservation{}
		if _, e = generateImageObserved(client, c, "openai", prompt, v, nil, o, refs...); e != nil {
			t.Fatal(e)
		}
		if o.Quality != "high" {
			t.Fatal("quality lost")
		}
		c.ModelName = "gpt-image-2.5-sunburst"
		if validateOptions(c, "openai", v) == nil {
			t.Fatal("old model accepted complexity")
		}
	}
}

func TestImage26ChatModelSwitchDropsIncompatibleDefault(t *testing.T) {
	s := budgetFixture(t, "1", "0.1")
	snap, err := s.admin(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	snap.Options.Complexity = "medium"
	update := core.Update{Revision: snap.Revision, Mode: "openai", Model: "gpt-image-2.6-flare", URL: "https://api.openai.com/v1/images/generations", Options: &snap.Options}
	update.Key.Action = "keep"
	if _, err = s.admin(&update, func(*sqlite.Sqlite) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = s.updateField("模型名", "gpt-image-2.6-sunburst"); err != nil {
		t.Fatal(err)
	}
	if current, err := s.admin(nil, nil); err != nil || current.Options.Complexity != "medium" {
		t.Fatal("lost compatible default", err)
	}
	if err = s.updateField("模型名", "gpt-image-2.5-flare"); err != nil {
		t.Fatal(err)
	}
	current, err := s.admin(nil, nil)
	if err != nil || current.Options.Complexity != "" || !current.PricingReady {
		t.Fatal("incompatible default after model change", current.PricingNote, err)
	}
	update.Revision = current.Revision
	if _, err = s.admin(&update, func(*sqlite.Sqlite) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = s.setProtocol("siliconflow"); err != nil {
		t.Fatal(err)
	}
	if current, err = s.admin(nil, nil); err != nil || current.Options.Complexity != "" {
		t.Fatal("incompatible default after protocol change", err)
	}
}
