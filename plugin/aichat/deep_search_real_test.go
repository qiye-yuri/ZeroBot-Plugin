package aichat

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/FloatTech/zbputils/chat"
	goba "github.com/fumiama/go-onebot-agent"
)

func TestRealDeepSearchOnce(t *testing.T) {
	testRealTool(t, "search", "DEEP_SEARCH", checkRealDeepSearch)
}

func checkRealDeepSearch(ctx context.Context, cfg chat.AgentConfig, client *http.Client) (string, bool, error) {
	const question = "请实际联网查证：NASA 的 Europa Clipper 与 ESA 的 Juice 分别何时发射，预计何年何月抵达木星？只用 NASA 与 ESA 官方资料，给出简短对比和来源引用。区分已发生的发射和未来计划，不把抵达木星与抵达某颗卫星混淆。答案控制在 300 字以内。"
	answer, err := runDeepSearch(ctx, cfg, deepSeekToolEvent(), goba.PermRoleOwner, false, question, client)
	return answer, hasMissionSources(answer), err
}

// Only count URLs in the source list built by parseDeepSearch. A mention in
// generated prose, a page title or a URL query is not evidence of that origin.
func hasMissionSources(answer string) bool {
	end := strings.LastIndex(answer, "\n\n服务端用量：")
	if end < 0 {
		return false
	}
	// The last paragraph before usage is always the host-built list. Do not
	// match an earlier lookalike when the real list only contains search hits.
	start := strings.LastIndex(answer[:end], "\n\n")
	if start < 0 || !strings.HasPrefix(answer[start:end], "\n\n引用来源：\n") {
		return false
	}
	var nasa, esa bool
	for _, line := range strings.Split(answer[start:end], "\n") {
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "https" || u.User != nil {
			continue
		}
		host := strings.ToLower(u.Hostname())
		nasa = nasa || host == "nasa.gov" || strings.HasSuffix(host, ".nasa.gov")
		esa = esa || host == "esa.int" || strings.HasSuffix(host, ".esa.int")
	}
	return nasa && esa
}
