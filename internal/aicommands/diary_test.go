package llm

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/FloatTech/zbputils/chat"
	"github.com/tidwall/gjson"
)

func TestDiaryMaterialScopeRangeAndOrder(t *testing.T) {
	now := time.Date(2026, 11, 11, 0, 1, 0, 0, beijing)
	scope := groupHistory{ids: map[string]bool{"9": true}}
	raw := fmt.Sprintf(`[
 {"time":%d,"message_id":2,"message":[{"type":"text","data":{"text":"改到周日"}}]},
 {"time":%d,"message_id":1,"raw_message":"本来约周六"},
 {"time":%d,"raw_message":"昨天"},
 {"time":%d,"raw_message":"未来"},
 {"time":%d,"message_id":9,"raw_message":"测试"},
 {"time":%d,"user_id":123,"raw_message":"机器人回复"},
 {"time":%d,"raw_message":"[CQ:record,file=test.amr]"},
 {"time":%d,"raw_message":"写群日记"}
 ]`, now.Unix(), now.Unix()-60, now.Unix()-61, now.Unix()+1, now.Unix(), now.Unix(), now.Unix(), now.Unix())
	scope.rows = recentGroupRows(gjson.Parse(raw).Array(), 101, diaryLimit)
	lines, partial := diaryMaterial(scope, now.UTC(), 123)
	if partial || len(lines) != 2 || lines[0].Text != "本来约周六" || lines[1].Text != "改到周日" {
		t.Fatal(lines, partial)
	}
	scope.run = "fixture"
	lines, _ = diaryMaterial(scope, now, 123)
	if len(lines) != 1 || lines[0].Text != "测试" {
		t.Fatal(lines)
	}
}

func TestDiaryMaterialCoverage(t *testing.T) {
	now := time.Now()
	rows := make([]map[string]any, diaryLimit)
	for i := range rows {
		rows[i] = map[string]any{"time": now.Unix(), "raw_message": "今天的消息"}
	}
	parse := func() groupHistory {
		b, _ := json.Marshal(rows)
		return groupHistory{rows: recentGroupRows(gjson.ParseBytes(b).Array(), 101, diaryLimit)}
	}
	if _, partial := diaryMaterial(parse(), now, 123); !partial {
		t.Fatal("full same-day window unlabelled")
	}
	rows[0]["time"] = now.Add(-25 * time.Hour).Unix()
	if _, partial := diaryMaterial(parse(), now, 123); partial {
		t.Fatal("window reaches yesterday")
	}
}

func TestGroupHistoryTimeLimitAndGroup(t *testing.T) {
	rows := gjson.Parse(`[
		{"time":4,"group_id":102,"raw_message":"其他群"},
		{"time":3,"group_id":"101","raw_message":"新消息"},
		{"time":1,"group_id":101,"raw_message":"超出范围"},
		{"time":2,"message":[{"type":"text","data":{"text":"先"}},{"type":"image","data":{"file":"ignored"}}]},
		{"time":2,"message":"后"}
	]`).Array()
	got := recentGroupRows(rows, 101, 3)
	if len(got) != 3 {
		t.Fatalf("unexpected group history: %v", got)
	}
	for i, want := range []string{"先", "后", "新消息"} {
		if _, text := (groupHistory{}).text(got[i]); text != want {
			t.Errorf("row %d: got %q, want %q", i, text, want)
		}
	}
}

func TestGroupHistoryScopeBoundaries(t *testing.T) {
	messages := gjson.Parse(`[
		{"time":42,"message_id":1},
		{"time":43,"message_id":2},
		{"time":44,"message_id":"3"},
		{"time":45,"message_id":4}
	]`).Array()
	for _, tc := range []struct {
		run  string
		ids  map[string]bool
		want int
	}{
		{"", map[string]bool{"2": true, "3": true}, 4},
		{"diary-a", map[string]bool{"2": true}, 2},
		{"diary-b", map[string]bool{"3": true}, 3},
		{"historical", nil, 1},
	} {
		h := groupHistory{run: tc.run, ids: tc.ids, cutoff: 42}
		for i, m := range messages {
			if h.includes(m) != (i+1 == tc.want) {
				t.Errorf("scope %q: unexpected visibility for message %d", tc.run, i+1)
			}
		}
	}
}

func TestDiaryLimitsBeforeFilteringAndKeepsLatestText(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, beijing)
	rows := []map[string]any{{"time": now.Unix() - 1, "raw_message": "第 201 条"}}
	for i := 0; i < diaryLimit; i++ {
		rows = append(rows, map[string]any{"time": now.Unix(), "raw_message": "写群日记"})
	}
	material := func() ([]diaryLine, bool) {
		b, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		return diaryMaterial(groupHistory{rows: recentGroupRows(gjson.ParseBytes(b).Array(), 101, diaryLimit)}, now, 123)
	}
	if lines, partial := material(); len(lines) != 0 || !partial {
		t.Fatalf("read beyond 200 messages: %v %v", lines, partial)
	}
	rows = []map[string]any{
		{"time": now.Unix() - 1, "raw_message": strings.Repeat("旧", diaryTextLimit)},
		{"time": now.Unix(), "raw_message": "最后更正为周日"},
	}
	lines, partial := material()
	if len(lines) != 1 || !partial || lines[0].Text != "最后更正为周日" {
		t.Fatal("lost newer correction")
	}
	rows[1]["raw_message"] = strings.Repeat("界", diaryTextLimit) + "最终更正🙂"
	lines, partial = material()
	if len(lines) != 1 || !partial || !strings.HasSuffix(lines[0].Text, "最终更正🙂") || utf8.RuneCountInString(lines[0].Speaker+lines[0].Text) != diaryTextLimit {
		t.Fatal("single overlong message must include its speaker in the rune budget")
	}
}

func TestGroupHistoryOmitsCredentialCommandsAndRedactsKeys(t *testing.T) {
	marker := rand.Text()
	h := groupHistory{cfg: chat.AgentConfig{Key: chat.ModelKey(marker)}}
	messages := gjson.Parse(strings.ReplaceAll(`[
		{"raw_message":"设置AI聊天密钥 synthetic-command"},
		{"message":[{"type":"text","data":{"text":"设置AI聊天"}},{"type":"text","data":{"text":"Agent密钥 synthetic-command"}}]},
		{"sender":{"nickname":"昵称synthetic-marker"},"raw_message":"普通消息synthetic-marker"}
	]`, "synthetic-marker", marker)).Array()
	for _, row := range messages[:2] {
		if _, text := h.text(row); text != "" {
			t.Error("credential command became history material")
		}
	}
	speaker, text := h.text(messages[2])
	if speaker != "昵称[已隐藏]" || text != "普通消息[已隐藏]" {
		t.Error("incorrect speaker or body redaction")
	}
}

func TestDiarySummaryModelAndGroupPersona(t *testing.T) {
	now := time.Date(2026, 11, 11, 0, 1, 0, 0, beijing).UTC()
	rows := gjson.Parse(fmt.Sprintf(`[
		{"time":%d,"raw_message":"最终改周日"},
		{"time":%d,"raw_message":"隔天内容"},
		{"time":%d,"raw_message":"原先约周六"}
	]`, now.Unix(), now.Unix()-61, now.Unix()-60)).Array()
	h := groupHistory{rows: recentGroupRows(rows, 101, diaryLimit)}
	lines, _ := diaryMaterial(h, now, 123)
	for _, tc := range []struct {
		gid           int64
		want, exclude string
	}{{101, "鲸鱼人设", "简短记录员"}, {102, "简短记录员", "鲸鱼人设"}} {
		t.Run(tc.want, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Model    string
					Messages []struct {
						Role    string
						Content json.RawMessage
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Model != "diary-summary" || len(req.Messages) != 2 {
					t.Error("expected a Summary request with persona and material")
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				system, user := string(req.Messages[0].Content), string(req.Messages[1].Content)
				if req.Messages[0].Role != "system" || !strings.Contains(system, tc.want) || strings.Contains(system, tc.exclude) {
					t.Error("wrong conversation persona")
				}
				i, j := strings.Index(user, "原先约周六"), strings.Index(user, "最终改周日")
				if req.Messages[1].Role != "user" || !strings.Contains(user, "2026-11-11") || strings.Contains(user, "隔天内容") || i < 0 || j <= i {
					t.Error("wrong date or correction order")
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"最后约周日。"}}]}`)
			}))
			defer server.Close()
			cfg := chat.AgentConfig{
				AgentChar: "简短记录员",
				Personas:  map[string]chat.AgentPersona{"123:101": {Character: "鲸鱼人设"}},
				ModelProfiles: []chat.ModelProfile{
					{ID: "chat", Name: "聊天", Model: "diary-chat", API: server.URL, Key: chat.ModelKey(rand.Text())},
					{ID: "summary", Name: "总结", Model: "diary-summary", API: server.URL, Key: chat.ModelKey(rand.Text())},
				},
				ModelRoutes: &chat.ModelRoutes{Chat: "chat", Summary: "summary"},
			}
			cfg, err := cfg.ResolveModels()
			if err != nil {
				t.Fatal(err)
			}
			if body, err := requestDiary(cfg, 123, tc.gid, now, lines, 0.7); err != nil || body != "最后约周日。" {
				t.Fatal("failed to generate diary", err)
			}
		})
	}
}
