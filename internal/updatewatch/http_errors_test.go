package updatewatch

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestGitHubCooldownPersistsAndExpires(t *testing.T) {
	now := time.Date(2026, 11, 3, 19, 0, 0, 0, time.UTC)
	reset := now.Add(10 * time.Minute)
	calls := 0
	dir := t.TempDir()
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		h := make(http.Header)
		status := 200
		body := "[]"
		if calls == 1 {
			status = 403
			body = `{"message":"API rate limit exceeded"}`
			h.Set("X-RateLimit-Remaining", "0")
			h.Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	f := &Fetcher{Client: client, CacheDir: dir, Now: func() time.Time { return now }}
	if _, e := f.get(context.Background(), "https://api.github.com/repos/FTBTeam/x/releases"); e == nil || !strings.Contains(e.Error(), "GitHub限流") {
		t.Fatal(e)
	}
	f = &Fetcher{Client: client, CacheDir: dir, Now: func() time.Time { return now }}
	if _, e := f.get(context.Background(), "https://api.github.com/repos/FTBTeam/y/commits"); e == nil || calls != 1 {
		t.Fatalf("request during cooldown: %v %d", e, calls)
	}
	now = reset.Add(time.Second)
	if _, e := f.get(context.Background(), "https://api.github.com/repos/FTBTeam/x/releases"); e != nil || calls != 2 {
		t.Fatalf("did not resume: %v %d", e, calls)
	}
}

func TestCurseForgeChallengeSkippedAndOtherSourceContinues(t *testing.T) {
	calls := 0
	f := &Fetcher{Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		h := make(http.Header)
		status := 200
		body := `{"versions":[{"id":1,"name":"1.0.0","type":"release"}]}`
		if strings.HasSuffix(r.URL.Path, "changelog") {
			body = `{"content":"## 1.0.0\nVerified release content"}`
		}
		if r.URL.Host == "www.curseforge.com" {
			status = 403
			h.Set("Cf-Mitigated", "challenge")
			h.Set("Cf-Ray", "test-ray")
			body = "Just a moment..."
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	c := DefaultConfig()
	c.GitHub = false
	result, failures := f.Collect(context.Background(), c)
	if len(result["ftb"]) != 1 || result["curseforge"] != nil || !strings.Contains(failures["curseforge"], "Cloudflare验证页") || calls != 3 {
		t.Fatalf("%v %v calls=%d", result, failures, calls)
	}
}

func TestGitHubSecondaryAndOrdinaryForbidden(t *testing.T) {
	now := time.Now()
	f := &Fetcher{Now: func() time.Time { return now }}
	u, _ := http.NewRequest("GET", "https://api.github.com/repos/FTBTeam/x", nil)
	h := make(http.Header)
	h.Set("Retry-After", "120")
	h.Set("X-GitHub-Request-Id", "test-request")
	e := f.responseError(&http.Response{StatusCode: 429, Header: h, Body: io.NopCloser(strings.NewReader(`{"message":"secondary rate limit"}`))}, u.URL)
	if e == nil || f.githubWait.Until.Sub(now) != 2*time.Minute || !strings.Contains(e.Error(), "request-id=test-request") || strings.Contains(e.Error(), "limit=") {
		t.Fatal(e, f.githubWait)
	}
	f.githubWait = githubCooldown{}
	e = f.responseError(&http.Response{StatusCode: 403, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"message":"Resource not accessible"}`))}, u.URL)
	if e == nil || !strings.Contains(e.Error(), "Resource not accessible") || !f.githubWait.Until.IsZero() {
		t.Fatal(e)
	}
}

func TestLastSuccessfulGitHubRequestExhaustsQuota(t *testing.T) {
	now := time.Now()
	calls := 0
	f := &Fetcher{Now: func() time.Time { return now }, Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		h := make(http.Header)
		h.Set("X-RateLimit-Remaining", "0")
		h.Set("X-RateLimit-Reset", strconv.FormatInt(now.Add(time.Hour).Unix(), 10))
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader("[]"))}, nil
	})}}
	if _, e := f.get(context.Background(), "https://api.github.com/repos/FTBTeam/x"); e != nil {
		t.Fatal(e)
	}
	if _, e := f.get(context.Background(), "https://api.github.com/repos/FTBTeam/y"); e == nil || calls != 1 {
		t.Fatal(e, calls)
	}
}

func TestGitHubCooldownDeadlines(t *testing.T) {
	now := time.Date(2026, 11, 3, 19, 0, 0, 0, time.UTC)
	reset := strconv.FormatInt(now.Add(2*time.Minute).Unix(), 10)
	for _, tc := range []struct {
		name, reset, retry string
		wait               time.Duration
	}{
		{"no hints", "", "", time.Minute},
		{"seconds", "", "25", 25 * time.Second},
		{"reset later", reset, "35", 2*time.Minute + time.Second},
		{"HTTP date later", reset, now.Add(3 * time.Minute).Format(http.TimeFormat), 3 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			f := &Fetcher{Now: func() time.Time { return now }, Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				h := make(http.Header)
				if tc.reset != "" {
					h.Set("X-RateLimit-Remaining", "0")
					h.Set("X-RateLimit-Reset", tc.reset)
				}
				if tc.retry != "" {
					h.Set("Retry-After", tc.retry)
				}
				return &http.Response{StatusCode: 429, Header: h, Body: io.NopCloser(strings.NewReader("Too Many Requests"))}, nil
			})}}
			for _, path := range []string{"issues", "releases"} {
				if _, err := f.get(context.Background(), "https://api.github.com/repos/FTBTeam/x/"+path); err == nil {
					t.Fatal("expected rate limit")
				}
			}
			if calls != 1 || !f.githubWait.Until.Equal(now.Add(tc.wait)) {
				t.Fatalf("calls=%d, retry at %v; want one request, retry at %v", calls, f.githubWait.Until, now.Add(tc.wait))
			}
		})
	}
}

func TestRedirectRespectsGitHubCooldown(t *testing.T) {
	f := NewFetcher()
	f.CacheDir = t.TempDir()
	apiCalls := 0
	f.Client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		status := http.StatusFound
		if strings.EqualFold(r.URL.Hostname(), "api.github.com") {
			apiCalls++
			status = http.StatusTooManyRequests
			h.Set("Retry-After", "120")
		} else {
			h.Set("Location", "https://API.GitHub.com/repos/FTBTeam/x/releases")
		}
		return &http.Response{Request: r, StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	for i := 0; i < 2; i++ {
		if _, err := f.get(context.Background(), "https://github.com/FTBTeam/x"); err == nil || !strings.Contains(err.Error(), "GitHub") {
			t.Errorf("redirect %d: %v", i, err)
		}
	}
	if apiCalls != 1 {
		t.Fatalf("redirected API calls: %d", apiCalls)
	}
}

func TestGitHubCooldownAllowsOtherSources(t *testing.T) {
	f := NewFetcher()
	f.CacheDir = t.TempDir()
	if err := Save(filepath.Join(f.CacheDir, "github-cooldown.json"), githubCooldown{Until: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	requests := 0
	f.Client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Hostname() != "www.feed-the-beast.com" {
			t.Errorf("unexpected request: %s", r.URL.Hostname())
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`<article><time datetime="2026-11-03"></time>Verified release notes.</article>`))}, nil
	})
	c := DefaultConfig()
	c.FTB = false
	c.CurseForge = false
	c.Announcements = []string{"https://www.feed-the-beast.com/news"}
	v, errs := f.Collect(context.Background(), c)
	if requests != 1 || len(v[c.Announcements[0]]) != 1 || len(errs) != 2 {
		t.Fatalf("requests=%d, results=%v errors=%v", requests, v, errs)
	}
}

func TestCooldownCacheDoesNotAllowEarlyRequest(t *testing.T) {
	f := NewFetcher()
	f.CacheDir = t.TempDir()
	file := filepath.Join(f.CacheDir, "github-cooldown.json")
	for _, bad := range []string{"{", "{}", "null"} {
		if err := os.WriteFile(file, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := f.checkGitHubCooldown(); err == nil {
			t.Errorf("accepted invalid cooldown: %s", bad)
		}
	}
	// An old on-disk deadline must not cancel a new limit if saving it failed.
	if err := Save(file, githubCooldown{Until: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	f.githubWait = githubCooldown{Until: time.Now().Add(time.Hour)}
	if err := f.checkGitHubCooldown(); err == nil {
		t.Fatal("forgot a newer in-memory limit")
	}
}

func TestCurseForgeChallengeWithSuccessStatus(t *testing.T) {
	f := &Fetcher{Client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		h := make(http.Header)
		h.Set("Cf-Mitigated", "challenge")
		return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(strings.NewReader("<html>Check your browser</html>"))}, nil
	})}}
	if _, err := f.curseforge(context.Background()); err == nil || !strings.Contains(err.Error(), "Cloudflare验证页") {
		t.Fatalf("expected explicit challenge report, got %v", err)
	}
}
