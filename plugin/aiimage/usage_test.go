package aiimage

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const usageSample = `{"input_tokens":1070,"input_tokens_details":{"text_tokens":46,"image_tokens":1024},"output_tokens":1756,"total_tokens":2826}`

func observedUsage(raw string) *usageObservation {
	o := &usageObservation{}
	o.capture(json.RawMessage(raw))
	return o
}

func TestUsageCostAndUnknownCases(t *testing.T) {
	c := imageConfig{APIURL: "https://api.openai.com/v1/images/generations", ModelName: "gpt-image-2.5-sunburst"}
	o := observedUsage(usageSample)
	if cost, ok := o.cost(c, "openai"); !ok || cost != 61102 {
		t.Fatal(cost, ok)
	}
	for _, raw := range []string{`{}`, `{"input_tokens":0,"output_tokens":0,"total_tokens":0}`, strings.Replace(usageSample, `"total_tokens":2826`, `"total_tokens":1`, 1), strings.Replace(usageSample, `"text_tokens":46`, `"text_tokens":-1`, 1)} {
		o = observedUsage(raw)
		if _, ok := o.cost(c, "openai"); ok {
			t.Fatal("invalid usage accepted", raw)
		}
	}
	o = observedUsage(usageSample)
	o.Stream = true
	o.Count = 2
	if _, ok := o.cost(c, "openai"); ok {
		t.Fatal("ambiguous stream settled")
	}
	o.Stream = false
	c.APIURL = "http://localhost/v1/images/generations"
	if _, ok := o.cost(c, "openai"); ok {
		t.Fatal("custom endpoint priced as official")
	}
}
func TestUsageSettlementKeepsReservationAndIsIdempotent(t *testing.T) {
	s := budgetFixture(t, "1", "0.1")
	_, _, _, _, entry, e := s.reserve("test", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	c := imageConfig{APIURL: "https://api.openai.com/v1/images/generations", ModelName: "gpt-image-2.5-sunburst"}
	o := observedUsage(usageSample)
	o.RequestID = "req_test"
	note, e := s.finishUsage(entry, true, c, "openai", o)
	if e != nil || !strings.Contains(note, "0.061102") {
		t.Fatal(note, e)
	}
	if _, e = s.finishUsage(entry, true, c, "openai", o); e == nil {
		t.Fatal("duplicate settlement")
	}
	db, e := s.ledger()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var reserved, charged, calc int64
	if e = db.QueryRow(`SELECT u.reserved,b.amount,u.calculated FROM image_budget b JOIN image_usage u ON u.id=b.id WHERE b.id=?`, entry.ID).Scan(&reserved, &charged, &calc); e != nil || reserved != entry.Amount || charged != 61102 || calc != 61102 {
		t.Fatal(reserved, charged, calc, e)
	}
	view, e := s.admin(nil, nil)
	if e != nil || view.Budget.UsageCostUSD != "0.061102" || view.Budget.UsageRequests != 1 {
		t.Fatal(view, e)
	}
	_, _, _, _, failed, e := s.reserve("test", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.finishUsage(failed, false, c, "openai", o); e != nil {
		t.Fatal(e)
	}
	if e = db.QueryRow(`SELECT amount FROM image_budget WHERE id=?`, failed.ID).Scan(&charged); e != nil || charged != failed.Amount {
		t.Fatal("failure released reserve", e)
	}
}
func TestUsageCapturedFromJSONAndStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-request-id", "req_test")
		w.Write([]byte(`{"data":[{"b64_json":"aW1hZ2U="}],"usage":` + usageSample + `}`))
	}))
	defer server.Close()
	o := &usageObservation{}
	_, e := generateImageObserved(server.Client(), imageConfig{APIURL: server.URL}, "openai", "test", defaultSettings(), nil, o)
	if e != nil || len(o.Counters) != 1 || o.RequestID != "req_test" {
		t.Fatal(e, o)
	}
	o = &usageObservation{}
	_, e = readImageStreamObserved(strings.NewReader("data: {\"type\":\"image_edit.completed\",\"b64_json\":\"aW1hZ2U=\",\"usage\":"+usageSample+"}\n\n"), 1, 0, nil, o)
	if e != nil || len(o.Counters) != 1 {
		t.Fatal(e, o)
	}
}

func TestUsageSettlementLimitsAndConservativeFallback(t *testing.T) {
	for _, tc := range []struct {
		quality        string
		stream         bool
		count, partial int
		settle         bool
	}{
		{"low", false, 1, 0, false}, {"medium", false, 1, 0, false}, {"auto", false, 1, 0, false},
		{"high", false, 2, 0, true}, {"xhigh", false, 1, 0, true}, {"max", true, 1, 0, true},
		{"high", true, 1, 1, false}, {"high", true, 2, 0, false},
	} {
		c := imageConfig{ModelName: "gpt-image-2.6-flare", APIURL: "https://api.openai.com/v1/images/generations"}
		usage := observedUsage(usageSample)
		usage.Quality, usage.Stream, usage.Count, usage.Partial = tc.quality, tc.stream, tc.count, tc.partial
		got, ok := usage.cost(c, "openai")
		if ok != tc.settle || ok && got != 61102 {
			t.Fatalf("%+v: %d, %t", tc, got, ok)
		}
	}
	c := imageConfig{ModelName: "gpt-image-2", APIURL: "https://api.openai.com/v1/images/generations"}
	for _, bad := range []string{
		"null", `{"input_tokens":"broken"}`,
		strings.Replace(usageSample, `"image_tokens":1024`, `"image_tokens":1023`, 1),
		strings.Replace(usageSample, `"output_tokens":1756,"total_tokens":2826`, `"output_tokens":0,"total_tokens":1070`, 1),
		strings.TrimSuffix(usageSample, "}") + `,"output_tokens_details":{"text_tokens":1,"image_tokens":1755}}`,
	} {
		if _, ok := observedUsage(bad).cost(c, "openai"); ok {
			t.Fatal("accepted unreliable usage", bad)
		}
	}
}

func TestUsageExcessRecordedAndPrivateFieldsExcluded(t *testing.T) {
	s := budgetFixture(t, "0.05", "0.01")
	now := time.Now()
	_, _, _, _, entry, err := s.reserve("synthetic", now)
	if err != nil {
		t.Fatal(err)
	}
	cfg := imageConfig{APIKey: "synthetic-private", APIURL: "https://api.openai.com/v1/images/generations", ModelName: "gpt-image-2"}
	usage := observedUsage(strings.TrimSuffix(usageSample, "}") + `,"prompt":"synthetic-private","token":"synthetic-private"}`)
	usage.RequestID = "req_" + cfg.APIKey
	if _, err = s.finishUsage(entry, true, cfg, "openai", usage); err != nil {
		t.Fatal(err)
	}
	view, err := s.budgetLocked(now, 50000)
	if err != nil || view.ChargedUSD != "0.061102" || !view.Stopped || view.RemainingUSD != "0.000000" {
		t.Fatal(view, err)
	}
	if _, _, _, _, _, err = s.reserve("blocked", now); err == nil {
		t.Fatal("admitted after exceeding budget")
	}
	db, err := s.ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var raw, id string
	if err = db.QueryRow("SELECT usage_json,request_id FROM image_usage WHERE id=?", entry.ID).Scan(&raw, &id); err != nil || strings.Contains(raw, cfg.APIKey) || id != "" || !strings.Contains(raw, "1756") {
		t.Fatal("stored non-counter data or missing usage", err)
	}
}

func TestUsageWriteFailureRollsBackReservation(t *testing.T) {
	s := budgetFixture(t, "1", "0.1")
	_, _, _, _, entry, err := s.reserve("test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	db, err := s.ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TRIGGER reject_usage BEFORE INSERT ON image_usage BEGIN SELECT RAISE(ABORT,'simulated'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.finishUsage(entry, true, imageConfig{}, "", nil); err == nil {
		t.Fatal("unexpected settlement")
	}
	var amount int64
	var state string
	if err = db.QueryRow("SELECT amount,state FROM image_budget WHERE id=?", entry.ID).Scan(&amount, &state); err != nil || amount != entry.Amount || state != "reserved" {
		t.Fatal(amount, state, err)
	}
}
