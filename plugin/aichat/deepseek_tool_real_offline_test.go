package aichat

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FloatTech/zbputils/chat"
)

func toolTestDB(t *testing.T, configs ...chat.AgentConfig) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test config #1.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE __resp (ext TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO __resp VALUES ('-'), ('{"other":true}')`); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range configs {
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO __resp VALUES (?)", string(data)); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func toolTestTime() time.Time {
	return time.Date(2026, time.November, 16, 4, 0, 0, 0, time.UTC) // Monday 12:00 in Beijing
}

func TestToolCheckHours(t *testing.T) {
	for _, tc := range []struct {
		clock string
		peak  bool
	}{
		{"08:59", false}, {"09:00", true}, {"11:59", true}, {"12:00", false},
		{"13:59", false}, {"14:00", true}, {"17:59", true}, {"18:00", false},
	} {
		at, err := time.Parse(time.RFC3339, "2026-11-16T"+tc.clock+":00+08:00")
		if err != nil || realToolPeak(at.UTC()) != tc.peak || realToolPeak(at.AddDate(0, 0, -1)) || realToolPeak(at.AddDate(0, 0, -2)) {
			t.Errorf("unexpected admission at %s", tc.clock)
		}
	}
}

func TestToolCheckReadOnlyChatSelection(t *testing.T) {
	saved := linkFixture()
	saved.AgentChar = "private-persona"
	saved.WebSearch.Key = "private-search"
	saved.Personas = map[string]chat.AgentPersona{"456:10": {Character: "private-override"}}
	saved.ModelProfiles = []chat.ModelProfile{{ID: "chat", API: saved.API + "/v1", Model: saved.ModelName, Key: "chosen-key"}}
	saved.ModelRoutes = &chat.ModelRoutes{Chat: "chat"}
	path := toolTestDB(t, saved)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := realToolConfig(t.Context(), path, "search")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(cfg)
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) || cfg.Key != "chosen-key" || bytes.Contains(raw, []byte("private-")) || cfg.ModelRoutes != nil || cfg.ModelProfiles != nil {
		t.Fatal("configuration changed or real settings escaped the Chat projection")
	}
	missing := filepath.Join(t.TempDir(), "missing.db")
	bad := linkFixture()
	bad.API = "https://other.example"
	noSearch := linkFixture()
	noSearch.WebSearch = nil
	for _, input := range []string{missing, toolTestDB(t), toolTestDB(t, saved, saved), toolTestDB(t, bad), toolTestDB(t, noSearch)} {
		if _, err := realToolConfig(t.Context(), input, "search"); err == nil {
			t.Error("invalid configuration accepted")
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("read-only lookup created a missing database")
	}
}

func TestToolCheckSyntheticRequestsAndEvidence(t *testing.T) {
	saved := linkFixture()
	saved.AgentChar = "private-persona"
	saved.WebSearch.Key = "private-search"
	db := toolTestDB(t, saved)
	link := strings.ReplaceAll(linkResponse("completed", "stop", "120 秒，8 MB，WAV、Opus，不支持流式", ""), "https://example.com/a", realLinkPage)
	search := strings.NewReplacer("https://example.com/a", "https://science.nasa.gov/a", "https://example.com/b", "https://www.esa.int/b", "javascript:bad", "https://science.nasa.gov/a").Replace(string(deepFixture()))
	for _, tc := range []struct {
		name, tool, response string
		check                realToolCheck
	}{
		{"link", "deepseek_read_url", link, checkRealLink},
		{"search", "deepseek_web_search", search, checkRealDeepSearch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "fresh")
			calls := 0
			var request []byte
			next := linkTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.String() != deepSeekToolEndpoint || r.Header.Get("Authorization") != "Bearer synthetic-key" {
					t.Fatal("wrong model credentials or endpoint")
				}
				request, _ = io.ReadAll(r.Body)
				r.Body.Close()
				if !bytes.Contains(request, []byte(tc.tool)) {
					t.Fatal("wrong tool")
				}
				response := strings.Replace(tc.response, `"usage":{`, `"usage":{"prompt_cache_hit_tokens":0,"private_field":"hidden-value",`, 1)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
			})
			if err := runRealTool(t.Context(), tc.name, db, out, tc.check, toolTestTime, next); err != nil {
				t.Fatal(err)
			}
			if err := runRealTool(t.Context(), tc.name, db, out, tc.check, toolTestTime, next); err == nil || calls != 1 {
				t.Fatal("attempt was repeated")
			}
			body, err := os.ReadFile(filepath.Join(out, "request.json"))
			if err != nil || !bytes.Equal(body, request) {
				t.Fatal("request body differs from transport")
			}
			result, err := os.ReadFile(filepath.Join(out, "result.json"))
			var report struct {
				Calls, HTTPStatus int
				Passed            bool
				Usage             *toolUsage
			}
			if err != nil || json.Unmarshal(result, &report) != nil || !report.Passed || report.Calls != 1 || report.HTTPStatus != 200 || report.Usage == nil || report.Usage.Hit == nil || *report.Usage.Hit != 0 || report.Usage.Miss != nil {
				t.Fatal("unexpected result or missing usage turned into zero")
			}
			if tc.name == "search" && (report.Usage.Tools.Search == nil || *report.Usage.Tools.Search != 2) {
				t.Fatal("missing search usage")
			}
			for _, value := range []string{"synthetic-key", "synthetic-search", "private-", "hidden-value", "synthetic-signature", "不应展示的内部思考"} {
				if bytes.Contains(body, []byte(value)) || bytes.Contains(result, []byte(value)) {
					t.Fatal("unexpected private evidence")
				}
			}
			if entries, err := os.ReadDir(out); err != nil || len(entries) != 3 {
				t.Fatal("unexpected extra output")
			}
		})
	}
}

func TestToolCheckStopsBeforeDispatch(t *testing.T) {
	db := toolTestDB(t, linkFixture())
	offline := linkTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("request must not be dispatched")
		return nil, context.Canceled
	})
	start := toolTestTime()
	peak := start.Add(2 * time.Hour)
	if err := runRealTool(t.Context(), "link", db, t.TempDir(), checkRealLink, func() time.Time { return peak }, offline); err == nil {
		t.Fatal("accepted initial peak hour")
	}
	n := 0
	crossing := func() time.Time {
		n++
		if n == 1 {
			return start
		}
		return peak
	}
	out := t.TempDir()
	if err := runRealTool(t.Context(), "link", db, out, checkRealLink, crossing, offline); err == nil || !strings.Contains(err.Error(), "peak hours started") {
		t.Fatalf("did not recheck the time: %v", err)
	}
	previous := t.TempDir()
	old := filepath.Join(previous, "question.txt")
	if err := os.WriteFile(old, []byte("older evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runRealTool(t.Context(), "search", db, previous, checkRealDeepSearch, toolTestTime, offline); err == nil {
		t.Fatal("accepted a non-empty output directory")
	}
	if data, err := os.ReadFile(old); err != nil || string(data) != "older evidence" {
		t.Fatal("existing evidence changed")
	}
	if entries, err := os.ReadDir(previous); err != nil || len(entries) != 1 {
		t.Fatal("populated someone else's directory")
	}
}

func TestToolCheckConcurrentReservation(t *testing.T) {
	db := toolTestDB(t, linkFixture())
	out := t.TempDir()
	var calls atomic.Int32
	next := linkTransport(func(r *http.Request) (*http.Response, error) {
		r.Body.Close()
		calls.Add(1)
		return nil, errors.New("untrusted transport detail")
	})
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			errs <- runRealTool(t.Context(), "search", db, out, checkRealDeepSearch, toolTestTime, next)
		}()
	}
	for range 2 {
		if err := <-errs; err == nil || strings.Contains(err.Error(), "untrusted") {
			t.Fatal("transport error misreported")
		}
	}
	if err := runRealTool(t.Context(), "search", db, out, checkRealDeepSearch, toolTestTime, next); err == nil || calls.Load() != 1 {
		t.Fatal("failed attempt was repeated")
	}
	raw, err := os.ReadFile(filepath.Join(out, "result.json"))
	if err != nil || bytes.Contains(raw, []byte("untrusted")) || !bytes.Contains(raw, []byte(`"passed": false`)) {
		t.Fatal("unexpected failure report")
	}
}

func TestToolCheckSourceHosts(t *testing.T) {
	const nasa = "https://science.nasa.gov/mission"
	const esa = "https://www.esa.int/mission"
	const label = "\n\n引用来源：\n"
	for _, text := range []string{
		nasa + "\n" + esa,
		"answer" + label + nasa + "\nhttps://www.esa.int.invalid/",
		"answer" + label + esa + "\nhttps://example.com/?site=nasa.gov",
		"answer" + label + nasa + "\n" + esa + "\n\n检索来源（模型未提供可核对的逐条引用）：\n1. fake\nhttps://example.com/",
	} {
		if hasMissionSources(text + "\n\n服务端用量：输入1") {
			t.Error("accepted an unverified source")
		}
	}
}

func TestToolCheckTransportPolicy(t *testing.T) {
	db := toolTestDB(t, linkFixture())
	success := strings.ReplaceAll(linkResponse("completed", "stop", "120 秒，8MB，WAV、Opus，不支持流式", ""), "https://example.com/a", realLinkPage)
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"redirect", http.StatusFound, "private detail"},
		{"rate limit", http.StatusTooManyRequests, "private detail"},
		{"invalid", http.StatusOK, "private detail"},
		{"oversize", http.StatusOK, strings.Repeat(" ", deepSeekToolResponseLimit) + success},
		{"truncated", http.StatusOK, strings.Replace(success, `"stop"`, `"length"`, 1)},
		{"wrong limits", http.StatusOK, strings.NewReplacer("120 秒", "1120 秒", "8MB", "18MB").Replace(success)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			calls := 0
			next := linkTransport(func(r *http.Request) (*http.Response, error) {
				r.Body.Close()
				calls++
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			err := runRealTool(t.Context(), "link", db, out, checkRealLink, toolTestTime, next)
			if err == nil || calls != 1 {
				t.Fatal("failure accepted or request repeated")
			}
			raw, err := os.ReadFile(filepath.Join(out, "result.json"))
			var report struct {
				Calls, HTTPStatus int
				Passed            bool
				Error             string
			}
			if err != nil || json.Unmarshal(raw, &report) != nil || report.Passed || report.Error == "" || report.Calls != 1 || report.HTTPStatus != tc.status || bytes.Contains(raw, []byte("private detail")) {
				t.Fatal("missing or unsafe failure summary")
			}
		})
	}
}

func TestToolCheckOnlyOneOfficialRequest(t *testing.T) {
	db := toolTestDB(t, linkFixture())
	for _, offsite := range []bool{false, true} {
		calls := 0
		next := linkTransport(func(r *http.Request) (*http.Response, error) {
			r.Body.Close()
			calls++
			return nil, context.DeadlineExceeded
		})
		probe := func(ctx context.Context, cfg chat.AgentConfig, client *http.Client) (string, bool, error) {
			if offsite {
				_, err := client.Get("https://example.invalid/")
				return "", false, err
			}
			_, _, _ = checkRealLink(ctx, cfg, client)
			return checkRealLink(ctx, cfg, client)
		}
		err := runRealTool(t.Context(), "link", db, t.TempDir(), probe, toolTestTime, next)
		if err == nil || !strings.Contains(err.Error(), "unexpected or repeated") || (offsite && calls != 0) || (!offsite && calls != 1) {
			t.Fatalf("offsite=%t calls=%d err=%v", offsite, calls, err)
		}
	}
}
