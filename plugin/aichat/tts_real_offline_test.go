package aichat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func ttsCheckFile(t *testing.T, out, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTTSCheckSynthesisAndEvidence(t *testing.T) {
	saved := linkFixture()
	saved.Key, saved.API, saved.ModelName = "private-chat", "https://chat.invalid", "other-model"
	saved.AgentChar = "private-character"
	saved.WebSearch.Key, saved.WebSearch.Enabled, saved.WebSearch.Scopes = "private-speech", false, nil
	db := toolTestDB(t, saved)
	before, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "tts #1")
	calls := 0
	pcm := ttsPCM()
	next := linkTransport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		calls++
		if r.Method != http.MethodPost || r.URL.String() != ttsEndpoint || r.Header.Get("Authorization") != "Bearer private-speech" {
			t.Fatal("wrong TTS endpoint or credential")
		}
		if string(ttsCheckFile(t, out, "attempt.lock")) != "tts" {
			t.Fatal("request not reserved")
		}
		body, err := io.ReadAll(r.Body)
		var payload map[string]any
		if err != nil || !bytes.Equal(body, ttsCheckFile(t, out, "request.json")) || json.Unmarshal(body, &payload) != nil ||
			len(payload) != 4 || payload["text"] != realTTSText || payload["voice_id"] != "stella" ||
			payload["format"] != "pcm" || payload["filter_markdown"] != true {
			t.Fatal("unexpected TTS request or evidence")
		}
		headers := http.Header{"Content-Type": {"audio/pcm"}, "X-Request-Id": {"private-request"}, "X-Billing-Detail": {"private-header"}}
		return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(bytes.NewReader(pcm)), ContentLength: int64(len(pcm))}, nil
	})
	if err := runRealTTS(t.Context(), db, out, toolTestTime, next); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(db)
	if err != nil || !bytes.Equal(before, after) || calls != 1 {
		t.Fatal("database changed or unexpected request count")
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 4 {
		t.Fatal("unexpected extra evidence")
	}
	wav := ttsCheckFile(t, out, "tts.wav")
	info, err := inspectASRWAV(wav)
	if err != nil || info.Milliseconds != 1000 || info.Channels != 1 || !bytes.Equal(wav[44:], pcm) {
		t.Fatal("invalid saved audio")
	}
	raw := ttsCheckFile(t, out, "result.json")
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"tool": "tts", "voice": "stella", "passed": true, "calls": 1.0, "httpStatus": 200.0,
		"inputUnicodeCharacters": 46.0, "locallyCalculatedBillingCharacters": 87.0,
		"providerBillingCharacters": nil, "providerChargeAmount": nil, "audioNonzero": true,
		"audioPCMBytes": 48000.0, "audioWAVBytes": 48044.0, "audioDurationMs": 1000.0,
		"wavSHA256": fmt.Sprintf("%x", sha256.Sum256(wav)), "semanticListeningVerified": false,
		"realQQMessagesSent": false, "realChatDataSent": false, "chatModelCalls": 0.0, "legacyQQVoiceCalls": 0.0,
	} {
		if got, ok := result[key]; !ok || got != want {
			t.Errorf("wrong or missing %s", key)
		}
	}
	for _, filename := range []string{"attempt.lock", "request.json", "result.json"} {
		content := ttsCheckFile(t, out, filename)
		if bytes.Contains(content, []byte("private-")) || bytes.Contains(content, []byte("Bearer")) {
			t.Fatal("sensitive data retained")
		}
	}
}

func TestTTSCheckPreflight(t *testing.T) {
	cfg := linkFixture()
	db := toolTestDB(t, cfg)
	out := filepath.Join(t.TempDir(), "unused")
	deny := linkTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("request must not leave the test")
		return nil, context.Canceled
	})
	blank, missing := linkFixture(), linkFixture()
	blank.WebSearch.Key = "  "
	missing.WebSearch = nil
	for _, bad := range []string{toolTestDB(t, blank), toolTestDB(t, missing), toolTestDB(t, cfg, cfg)} {
		if runRealTTS(t.Context(), bad, out, toolTestTime, deny) == nil {
			t.Fatal("missing or ambiguous search key accepted")
		}
	}
	peak := func() time.Time { return toolTestTime().Add(2 * time.Hour) }
	if runRealTTS(t.Context(), db, out, peak, deny) == nil {
		t.Fatal("started at peak time")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("failed preflight created output")
	}
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, "input.txt"), []byte("prior input"), 0600); err != nil {
		t.Fatal(err)
	}
	if runRealTTS(t.Context(), db, old, toolTestTime, deny) == nil || string(ttsCheckFile(t, old, "input.txt")) != "prior input" {
		t.Fatal("reused output or overwrote earlier evidence")
	}
	n := 0
	crossing := func() time.Time {
		n++
		if n == 1 {
			return toolTestTime()
		}
		return peak()
	}
	if err := runRealTTS(t.Context(), db, out, crossing, deny); err == nil || !strings.Contains(err.Error(), "peak hours started") {
		t.Fatal("failed to check time at dispatch")
	}
	var result map[string]any
	if json.Unmarshal(ttsCheckFile(t, out, "result.json"), &result) != nil || result["passed"] != false || result["calls"] != 0.0 {
		t.Fatal("blocked request counted as sent")
	}
}

func TestTTSCheckConcurrentReservation(t *testing.T) {
	db, out := toolTestDB(t, linkFixture()), t.TempDir()
	var calls atomic.Int32
	next := linkTransport(func(r *http.Request) (*http.Response, error) {
		r.Body.Close()
		calls.Add(1)
		return nil, context.DeadlineExceeded
	})
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- runRealTTS(t.Context(), db, out, toolTestTime, next) }()
	}
	for range 2 {
		if <-errs == nil {
			t.Fatal("timeout or concurrent reservation reported success")
		}
	}
	if runRealTTS(t.Context(), db, out, toolTestTime, next) == nil || calls.Load() != 1 {
		t.Fatal("concurrent or failed attempt was repeated")
	}
	if string(ttsCheckFile(t, out, "attempt.lock")) != "tts" {
		t.Fatal("failure lost reservation")
	}
}

func TestTTSCheckAudioFileGuard(t *testing.T) {
	wav, ms, err := ttsPCMToWAV(ttsPCM())
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	for _, audio := range []ttsAudio{
		{WAV: wav[:12], Milliseconds: ms, Units: 87},
		{WAV: wav, Milliseconds: ms + 1, Units: 87},
		{WAV: wav, Milliseconds: ms, Units: 86},
	} {
		if saveTTSSample(out, audio, 87, map[string]any{}) == "" {
			t.Fatal("invalid synthesis accepted")
		}
	}
	// An unrelated file can appear between directory reservation and delivery.
	if err := writeToolFile(out, "tts.wav", []byte("existing")); err != nil {
		t.Fatal(err)
	}
	result := map[string]any{}
	audio := ttsAudio{WAV: wav, Milliseconds: ms, Units: 87}
	if saveTTSSample(out, audio, 87, result) == "" || result["wavSHA256"] != nil || string(ttsCheckFile(t, out, "tts.wav")) != "existing" {
		t.Fatal("overwrote or claimed an existing file")
	}
}

func TestTTSCheckFailures(t *testing.T) {
	db := toolTestDB(t, linkFixture())
	for _, tc := range []struct {
		name, media string
		status      int
		body        []byte
		length      int64
	}{
		{"redirect", "audio/pcm", 302, nil, 0},
		{"rate limited", "application/json", 429, []byte("private-detail"), -1},
		{"bad media", "application/json", 200, []byte("private-detail"), -1},
		{"empty", "audio/pcm", 200, nil, 0},
		{"odd length", "audio/pcm", 200, []byte{1}, 1},
		{"short body", "audio/pcm", 200, []byte{1, 2}, 4},
		{"oversize", "audio/pcm", 200, nil, ttsPCMLimit + 2},
		{"silent", "audio/pcm", 200, make([]byte, 48000), -1},
		{"transport error", "", 0, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			calls := 0
			next := linkTransport(func(r *http.Request) (*http.Response, error) {
				r.Body.Close()
				calls++
				if tc.status == 0 {
					return nil, errors.New("private-detail")
				}
				headers := http.Header{"Content-Type": {tc.media}, "Location": {"https://example.invalid/"}}
				return &http.Response{StatusCode: tc.status, Header: headers, Body: io.NopCloser(bytes.NewReader(tc.body)), ContentLength: tc.length}, nil
			})
			err := runRealTTS(t.Context(), db, out, toolTestTime, next)
			if err == nil || strings.Contains(err.Error(), "private-detail") || calls != 1 {
				t.Fatal("unexpected success, leaked error or repeated request")
			}
			raw := ttsCheckFile(t, out, "result.json")
			var result map[string]any
			if json.Unmarshal(raw, &result) != nil || result["passed"] != false || result["calls"] != 1.0 ||
				result["wavSHA256"] != nil || bytes.Contains(raw, []byte("private-detail")) {
				t.Fatal("unsafe or inaccurate failure report")
			}
			if _, err := os.Stat(filepath.Join(out, "tts.wav")); !os.IsNotExist(err) {
				t.Fatal("failed request left audio")
			}
		})
	}
}
