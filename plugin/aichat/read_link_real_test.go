package aichat

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/FloatTech/zbputils/chat"
	goba "github.com/fumiama/go-onebot-agent"
)

const realLinkPage = "https://api-docs.deepseek.com/zh-cn/guides/asr/"

func TestRealLinkReadingOnce(t *testing.T) {
	testRealTool(t, "link", "LINK", checkRealLink)
}

// This fixed example checks the public page, never a link from chat history.
func checkRealLink(ctx context.Context, cfg chat.AgentConfig, client *http.Client) (string, bool, error) {
	const question = " 请实际读取此页，用中文回答：单次音频的时长和大小上限各是多少？支持哪两种音频格式？是否支持流式识别？请勿依据记忆回答。"
	answer, err := readLink(ctx, cfg, false, 456, 10, goba.PermRoleOwner, realLinkPage+question, client)
	// The values are expectations for this sample, not a substitute for verifying the page.
	text := strings.ToLower(answer)
	matched := regexp.MustCompile(`(^|[^0-9])120\s*秒`).MatchString(text) &&
		regexp.MustCompile(`(^|[^0-9])8\s*mb\b`).MatchString(text) &&
		strings.Contains(text, "wav") && strings.Contains(text, "opus") && strings.Contains(text, "不支持")
	return answer, matched, err
}
