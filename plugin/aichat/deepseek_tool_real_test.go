package aichat

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FloatTech/zbputils/chat"
)

var realDeepSeekTool = flag.String("real-deepseek-tool", "", "run one billable DeepSeek tool check: link or search")

type realToolCheck func(context.Context, chat.AgentConfig, *http.Client) (string, bool, error)

func testRealTool(t *testing.T, name, prefix string, check realToolCheck) {
	t.Helper()
	if *realDeepSeekTool != "" && *realDeepSeekTool != "link" && *realDeepSeekTool != "search" {
		t.Fatal("-real-deepseek-tool accepts link or search")
	}
	if *realDeepSeekTool != name {
		t.Skipf("real %s check disabled; requires -real-deepseek-tool=%s", name, name)
	}
	db, out := os.Getenv(prefix+"_REAL_CONFIG_DB"), os.Getenv(prefix+"_REAL_OUTPUT")
	if strings.TrimSpace(db) == "" || strings.TrimSpace(out) == "" {
		t.Fatalf("set %s_REAL_CONFIG_DB and %s_REAL_OUTPUT", prefix, prefix)
	}
	if err := runRealTool(t.Context(), name, db, out, check, time.Now, http.DefaultTransport); err != nil {
		t.Fatal(err)
	}
}

// Treat weekdays conservatively. Check again immediately before the paid request.
func realToolPeak(at time.Time) bool {
	at = at.In(time.FixedZone("Asia/Shanghai", 8*60*60))
	if at.Weekday() == time.Saturday || at.Weekday() == time.Sunday {
		return false
	}
	h := at.Hour()
	return h >= 9 && h < 12 || h >= 14 && h < 18
}

func realToolConfig(ctx context.Context, path string, search bool) (chat.AgentConfig, error) {
	var empty chat.AgentConfig
	abs, err := filepath.Abs(path)
	if err != nil {
		return empty, errors.New("invalid configuration path")
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "mode=ro"}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return empty, errors.New("read-only configuration unavailable")
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT ext FROM __resp WHERE ext IS NOT NULL AND ext NOT IN ('','-')`)
	if err != nil {
		return empty, errors.New("configuration lookup failed")
	}
	defer rows.Close()
	var found json.RawMessage
	for rows.Next() {
		var raw []byte
		if rows.Scan(&raw) != nil {
			return empty, errors.New("configuration scan failed")
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || (fields["ModelName"] == nil && fields["ModelRoutes"] == nil && fields["ModelProfiles"] == nil) {
			continue
		}
		if found != nil {
			return empty, errors.New("ambiguous AI configuration")
		}
		found = raw
	}
	var cfg chat.AgentConfig
	if rows.Err() != nil || json.Unmarshal(found, &cfg) != nil {
		return empty, errors.New("missing or invalid AI configuration")
	}
	if search && (cfg.WebSearch == nil || strings.TrimSpace(string(cfg.WebSearch.Key)) == "") {
		return empty, errors.New("deep search configuration missing")
	}
	cfg, err = cfg.ResolveModels()
	if err != nil {
		return empty, errors.New("invalid model selection")
	}
	selected, _, ok := selectDeepSeekToolModel(cfg, false)
	if !ok || strings.TrimSpace(string(selected.Key)) == "" {
		return empty, errors.New("expected official DeepSeek deepseek-flash Chat model")
	}
	// Keep synthetic scope and owner permissions. Never import real personas,
	// session IDs, search credentials or alternative model routes.
	isolated := linkFixture()
	isolated.API, isolated.Key, isolated.Type, isolated.ModelName = selected.API, selected.Key, selected.Type, selected.ModelName
	return isolated, nil
}

func writeToolFile(out, name string, data []byte) error {
	f, err := os.OpenFile(filepath.Join(out, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("cannot create %s; use a fresh output directory", name)
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return fmt.Errorf("cannot save %s", name)
	}
	return nil
}

// Only retain numeric usage from the response. Missing counters stay unknown.
type toolUsage struct {
	Input  *int64 `json:"prompt_tokens"`
	Hit    *int64 `json:"prompt_cache_hit_tokens"`
	Miss   *int64 `json:"prompt_cache_miss_tokens"`
	Output *int64 `json:"completion_tokens"`
	Tools  struct {
		Search *int64 `json:"tool_search"`
		Fetch  *int64 `json:"tool_fetch"`
		Image  *int64 `json:"tool_image_search"`
	} `json:"server_tool_use"`
}

func runRealTool(ctx context.Context, name, db, out string, check realToolCheck, now func() time.Time, next http.RoundTripper) error {
	start := now()
	if realToolPeak(start) {
		return errors.New("real tool checks require off-peak hours in Beijing")
	}
	cfg, err := realToolConfig(ctx, db, name == "search")
	if err != nil {
		return err
	}
	if os.MkdirAll(out, 0700) != nil {
		return errors.New("cannot create test output directory")
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		return errors.New("use an empty output directory for each check")
	}
	// The lock survives failed attempts. Reserve before writing any evidence.
	if err := writeToolFile(out, "attempt.lock", []byte(name)); err != nil {
		return err
	}

	var response bytes.Buffer
	var blocked error
	calls := 0
	var status *int
	client := &http.Client{Transport: linkTransport(func(req *http.Request) (*http.Response, error) {
		if calls != 0 || req.Method != http.MethodPost || req.URL.String() != deepSeekToolEndpoint {
			blocked = errors.New("unexpected or repeated tool request")
		} else {
			blocked = saveToolRequest(out, req)
		}
		if blocked == nil {
			blocked = req.Context().Err()
		}
		if blocked == nil && realToolPeak(now()) {
			blocked = errors.New("peak hours started before the request")
		}
		if blocked != nil {
			if req.Body != nil {
				req.Body.Close()
			}
			return nil, blocked
		}
		calls++
		resp, err := next.RoundTrip(req)
		if err == nil {
			status = &resp.StatusCode
			// Observe only what the production path reads, including its 2 MiB bound.
			resp.Body = struct {
				io.Reader
				io.Closer
			}{io.TeeReader(resp.Body, &response), resp.Body}
		}
		return resp, err
	})}
	answer, matched, checkErr := check(ctx, cfg, client)
	var resultBody struct {
		Usage   *toolUsage
		Choices []struct {
			Finish string `json:"finish_reason"`
		}
	}
	complete := response.Len() <= deepSeekToolResponseLimit && json.Unmarshal(response.Bytes(), &resultBody) == nil
	if !complete {
		resultBody.Usage = nil
	}
	failure := ""
	switch {
	case blocked != nil:
		failure = "dispatch blocked"
	case checkErr != nil || calls != 1 || status == nil || *status != http.StatusOK:
		failure = "request or response validation failed"
	case !complete || len(resultBody.Choices) != 1 || resultBody.Choices[0].Finish != "stop" || !matched:
		failure = "incomplete answer or sample expectations not met"
	}
	result := map[string]any{
		"tool": name, "model": cfg.ModelName, "at": start, "elapsedMs": now().Sub(start).Milliseconds(),
		"calls": calls, "httpStatus": status, "answer": cfg.Redact(answer), "usage": resultBody.Usage,
		"passed": failure == "", "error": failure, "semanticReview": "pending",
		"realQQMessagesSent": false, "realChatDataSent": false,
	}
	b, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return errors.New("cannot encode test result")
	}
	if err := writeToolFile(out, "result.json", b); err != nil {
		return err
	}
	if blocked != nil {
		return blocked
	}
	if failure != "" {
		return errors.New("single tool check failed; inspect local result before any new attempt")
	}
	return nil
}

func saveToolRequest(out string, req *http.Request) error {
	if req.GetBody == nil {
		return errors.New("missing tool request body")
	}
	body, err := req.GetBody()
	if err != nil {
		return errors.New("cannot copy tool request")
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		return errors.New("cannot read tool request")
	}
	return writeToolFile(out, "request.json", data)
}
