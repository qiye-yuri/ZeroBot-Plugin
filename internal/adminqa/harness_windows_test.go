package adminqa

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureAuthenticationKeepsCustomAndDefaultPasswordsSeparate(t *testing.T) {
	for _, setup := range []bool{true, false} {
		for _, custom := range []bool{true, false} {
			dir := t.TempDir()
			if setup {
				if err := os.WriteFile(filepath.Join(dir, "setup-code.txt"), []byte(" synthetic-code\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			wantPassword := Password
			if custom {
				wantPassword = "QA-synthetic-random-password-only"
			}
			called := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				wantPath := "/api/login"
				if setup {
					wantPath = "/api/setup"
				}
				var body map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if r.Method != "POST" || r.URL.Path != wantPath || body["password"] != wantPassword {
					t.Error("incorrect fixture authentication request")
				}
				if setup && body["setupCode"] != "synthetic-code" {
					t.Error("setup code not trimmed")
				}
				if r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-Local-Request") != "1" {
					t.Error("local authentication headers missing")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"csrfToken":"synthetic-session"}`))
			}))
			client := NewClient(strings.TrimPrefix(server.URL, "http://"))
			var err error
			if custom {
				_, err = client.AuthWithPassword(dir, wantPassword)
			} else {
				_, err = client.Auth(dir)
			}
			server.Close()
			if err != nil || !called || client.CSRF != "synthetic-session" {
				t.Fatalf("fixture authentication did not establish a session: %v", err)
			}
		}
	}
}

func TestFixtureAuthenticationRejectsUnconfirmedSessions(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"synthetic rejection"}`))
		}))
		client := NewClient(strings.TrimPrefix(server.URL, "http://"))
		_, err := client.AuthWithPassword(t.TempDir(), "QA-custom-password-only")
		server.Close()
		if err == nil || client.CSRF != "" {
			t.Fatal("unconfirmed fixture session was accepted")
		}
	}
}

func TestGroupHistoryRowsAreSnapshotsByGroup(t *testing.T) {
	var h Harness
	row := map[string]any{"time": int64(123), "raw_message": "第一组"}
	if err := h.SetGroupHistoryRows(201, []map[string]any{row}); err != nil {
		t.Fatal(err)
	}
	row["raw_message"] = "第二组"
	if err := h.SetGroupHistoryRows(202, []map[string]any{row}); err != nil {
		t.Fatal(err)
	}
	if err := h.SetGroupHistoryRows(201, []map[string]any{{"bad": make(chan int)}}); err == nil {
		t.Fatal("invalid history was accepted")
	}
	for group, want := range map[int64]string{201: "第一组", 202: "第二组"} {
		var rows []struct {
			Time int64
			Text string `json:"raw_message"`
		}
		if err := json.Unmarshal(h.groupHistoryRows[group], &rows); err != nil || len(rows) != 1 || rows[0].Time != 123 || rows[0].Text != want {
			t.Fatalf("group %d did not retain its original row: %+v, %v", group, rows, err)
		}
	}
	if err := h.SetGroupHistoryRows(201, nil); err != nil {
		t.Fatal(err)
	}
	if string(h.groupHistoryRows[201]) != "[]" || !strings.Contains(string(h.groupHistoryRows[202]), "第二组") {
		t.Fatal("clearing history should only affect the requested group")
	}
}
