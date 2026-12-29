package updatewatch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type githubCooldown struct {
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
}

func (f *Fetcher) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

func (f *Fetcher) checkGitHubCooldown() error {
	if f.CacheDir != "" {
		b, err := os.ReadFile(filepath.Join(f.CacheDir, "github-cooldown.json"))
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("GitHub限流状态读取失败：%w", err)
		}
		if err == nil {
			var saved githubCooldown
			if json.Unmarshal(b, &saved) != nil || saved.Until.IsZero() {
				return fmt.Errorf("GitHub限流状态损坏，停止请求")
			}
			if saved.Until.After(f.githubWait.Until) {
				f.githubWait = saved
			}
		}
	}
	if f.now().Before(f.githubWait.Until) {
		return fmt.Errorf("GitHub等待额度恢复至%s；本次未发送请求；%s", f.githubWait.Until.In(beijing).Format("2006-01-02 15:04:05 -07:00"), f.githubWait.Reason)
	}
	return nil
}

func (f *Fetcher) rememberGitHubLimit(r *http.Response) error {
	now := f.now()
	until := now
	if reset, err := strconv.ParseInt(r.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && r.Header.Get("X-RateLimit-Remaining") == "0" {
		t := time.Unix(reset, 0).Add(time.Second)
		if t.After(now) {
			until = t
		}
	}
	if retry := r.Header.Get("Retry-After"); retry != "" {
		if seconds, err := strconv.ParseInt(retry, 10, 32); err == nil && seconds > 0 {
			t := now.Add(time.Duration(seconds) * time.Second)
			if t.After(until) {
				until = t
			}
		} else if t, err := http.ParseTime(retry); err == nil && t.After(until) {
			until = t
		}
	}
	if !until.After(now) {
		until = now.Add(time.Minute)
	}
	reason := fmt.Sprintf("HTTP %d", r.StatusCode)
	for _, h := range []string{"Resource", "Limit", "Remaining", "Used"} {
		if v := r.Header.Get("X-RateLimit-" + h); v != "" {
			reason += "，" + strings.ToLower(h) + "=" + v
		}
	}
	if id := r.Header.Get("X-GitHub-Request-Id"); id != "" {
		reason += "，request-id=" + id
	}
	f.githubWait = githubCooldown{Until: until, Reason: reason}
	if f.CacheDir != "" {
		if err := Save(filepath.Join(f.CacheDir, "github-cooldown.json"), f.githubWait); err != nil {
			return fmt.Errorf("GitHub限流状态保存失败：%w", err)
		}
	}
	return nil
}

func (f *Fetcher) responseError(r *http.Response, u *url.URL) error {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
	if strings.EqualFold(u.Hostname(), "www.curseforge.com") && (r.Header.Get("Cf-Mitigated") == "challenge" || (strings.Contains(string(b), "Just a moment...") && strings.Contains(string(b), "challenges.cloudflare.com"))) {
		return fmt.Errorf("CurseForge已跳过：Cloudflare验证页（HTTP %d，cf-ray=%s）；普通抓取无法完成浏览器验证，其他来源继续", r.StatusCode, r.Header.Get("Cf-Ray"))
	}
	var detail struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(b, &detail)
	message := strings.Join(strings.Fields(detail.Message), " ")
	runes := []rune(message)
	if len(runes) > 240 {
		message = string(runes[:240]) + "…"
	}
	limited := r.StatusCode == http.StatusTooManyRequests ||
		r.StatusCode == http.StatusForbidden && (r.Header.Get("X-RateLimit-Remaining") == "0" ||
			r.Header.Get("Retry-After") != "" || strings.Contains(strings.ToLower(message), "rate limit"))
	if strings.EqualFold(u.Hostname(), "api.github.com") && limited {
		if err := f.rememberGitHubLimit(r); err != nil {
			return err
		}
		if message != "" {
			message += "；"
		}
		return fmt.Errorf("GitHub限流：%s%s；恢复时间（北京时间）%s，到期后下一轮检查重试", message, f.githubWait.Reason, f.githubWait.Until.In(beijing).Format("2006-01-02 15:04:05"))
	}
	if message != "" {
		message = "；" + message
	}
	return fmt.Errorf("来源%s%s：HTTP %d%s", u.Hostname(), u.EscapedPath(), r.StatusCode, message)
}
