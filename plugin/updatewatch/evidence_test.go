package updatewatch

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	core "github.com/FloatTech/ZeroBot-Plugin/internal/updatewatch"
	"github.com/FloatTech/zbputils/chat"
)

func TestEvidenceErrorGuidesBoundedCorrection(t *testing.T) {
	const quote = "The original release fixes a crash."
	const valid = `{"findings":[{"indices":[0],"summary":"修复","impact":"稳定性","evidence":["The original release fixes a crash."]}]}`
	const invalid = `{"findings":[{"indices":[0],"summary":"修复","impact":"稳定性","evidence":["this quotation is not in the event"]}]}`
	for _, tc := range []struct {
		name, first, second string
		wantNotice          bool
	}{
		{"second failure stops", invalid, invalid, false},
		{"corrected evidence", invalid, valid, true},
		{"missing evidence", `{"findings":[{"indices":[0],"summary":"修复","impact":"稳定性"}]}`, valid, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				var body struct{ Messages []struct{ Content string } }
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) < 2 {
					t.Error("missing messages")
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				user := body.Messages[len(body.Messages)-1].Content
				if !strings.Contains(user, quote) {
					t.Error("missing original text")
				}
				reply := tc.first
				if n == 2 {
					if !strings.Contains(user, "changes[0]") || !strings.Contains(user, "current.text") {
						t.Error("specific evidence error missing from correction")
					}
					reply = tc.second
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}}}})
			}))
			defer server.Close()
			old := loadModelConfig
			defer func() { loadModelConfig = old }()
			loadModelConfig = func() (chat.AgentConfig, error) {
				return (chat.AgentConfig{ModelProfiles: []chat.ModelProfile{{ID: "summary", Name: "总结", API: server.URL, Key: chat.ModelKey(rand.Text()), Model: "summary-model"}}, ModelRoutes: &chat.ModelRoutes{Chat: "summary", Summary: "summary"}}).ResolveModels()
			}
			notices, err := judge("Summary")(context.Background(), []core.Change{{Current: core.Event{Key: "release:test", Text: quote}}}, nil)
			if calls.Load() != 2 {
				t.Errorf("calls=%d, want 2", calls.Load())
			}
			if tc.wantNotice {
				if err != nil || len(notices) != 1 {
					t.Fatalf("correction failed: %v, %v", notices, err)
				}
			} else if err == nil || len(notices) != 0 || !strings.Contains(err.Error(), "release:test") {
				t.Fatalf("invalid evidence advanced: %v, %v", notices, err)
			}
		})
	}
}
