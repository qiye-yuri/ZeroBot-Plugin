package localadmin

import (
	core "github.com/FloatTech/ZeroBot-Plugin/internal/imagegen"
	"strings"
	"testing"
)

func TestImageSettingsAuthAndCSRF(t *testing.T) {
	s := newTestServer(t)
	calls := 0
	s.cfg.ImageGen = func(u *core.Update, b core.Backup) (core.Snapshot, error) {
		calls++
		return core.Snapshot{Revision: strings.Repeat("a", 64), Mode: "openai", KeyConfigured: true}, nil
	}
	expectStatus(t, request(s, "GET", "/api/ai-image", nil, nil, ""), 401)
	cookie, csrf := enroll(t, s)
	expectStatus(t, request(s, "GET", "/api/ai-image", nil, cookie, ""), 200)
	body := map[string]any{"revision": strings.Repeat("a", 64)}
	expectStatus(t, request(s, "POST", "/api/ai-image", body, cookie, "bad"), 403)
	expectStatus(t, request(s, "POST", "/api/ai-image", map[string]any{}, cookie, csrf), 400)
	expectStatus(t, request(s, "POST", "/api/ai-image", body, cookie, csrf), 200)
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestActualCreditRequiresOwnerSessionAndCSRF(t *testing.T) {
	s := newTestServer(t)
	calls := 0
	s.cfg.ImageCredit = func(u *core.CreditUpdate) (core.CreditStatus, error) {
		calls++
		return core.CreditStatus{Enabled: true, RemainingUSD: "3.750000"}, nil
	}
	expectStatus(t, request(s, "GET", "/api/ai-image-credit", nil, nil, ""), 401)
	cookie, csrf := enroll(t, s)
	expectStatus(t, request(s, "GET", "/api/ai-image-credit", nil, cookie, ""), 200)
	expectStatus(t, request(s, "POST", "/api/ai-image-credit", map[string]any{}, cookie, "bad"), 403)
	body := map[string]any{"revision": strings.Repeat("b", 64), "confirm": true}
	expectStatus(t, request(s, "POST", "/api/ai-image-credit", body, nil, ""), 401)
	expectStatus(t, request(s, "POST", "/api/ai-image-credit", map[string]any{"confirm": true}, cookie, csrf), 400)
	expectStatus(t, request(s, "POST", "/api/ai-image-credit", map[string]any{"revision": body["revision"]}, cookie, csrf), 400)
	expectStatus(t, request(s, "POST", "/api/ai-image-credit", map[string]any{"balanceUSD": strings.Repeat("9", 4096)}, cookie, csrf), 400)
	expectStatus(t, request(s, "POST", "/api/ai-image-credit", body, cookie, csrf), 200)
	if calls != 2 {
		t.Fatal(calls)
	}
}
