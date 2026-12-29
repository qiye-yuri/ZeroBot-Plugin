package aiimage

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestImageHelpRoutesBeforeGeneration(t *testing.T) {
	for _, query := range []string{"", "帮助", "帮助 尺寸", "帮助尺寸", "--help", "help", "--help 质量", "参数", "帮助 未知主题", "帮助 --size=4k"} {
		pages, ok := imageHelp(query)
		if !ok || len(pages) == 0 || !strings.Contains(strings.Join(pages, "\n"), "AI画图") {
			t.Fatal(query, pages, ok)
		}
	}
	for _, query := range []string{"海边日落", "--size=4k 海边", "帮我画一只猫"} {
		if _, ok := imageHelp(query); ok {
			t.Fatal("prompt mistaken for help", query)
		}
	}
	pages, ok := imageHelp("帮助 全部")
	if !ok || len(pages) != 11 {
		t.Fatal(len(pages), ok)
	}
	for _, page := range pages {
		if utf8.RuneCountInString(page) > 1200 {
			t.Fatal("help page too long")
		}
	}
}

func TestCloudHelpExplainsComplexityAndCredit(t *testing.T) {
	for topic, words := range map[string][]string{
		"参数": {"--complexity=medium"},
		"质量": {"2.6", "--complexity=low", "--quality=high"},
		"预算": {"自然月", "到期", "跨月不重置", "保留预留"},
		"配置": {"实际账户额度", "gpt-image-2.6-sunburst"},
	} {
		pages, ok := imageHelp("帮助 " + topic)
		if !ok || len(pages) != 1 {
			t.Fatal(topic)
		}
		for _, word := range words {
			if !strings.Contains(pages[0], word) {
				t.Fatal(topic, word)
			}
		}
	}
}

func TestGIFHelpMatchesPublishedPages(t *testing.T) {
	for _, topic := range []string{"动图", "gif", "GIF"} {
		pages, ok := imageHelp("帮助 " + topic)
		if !ok || len(pages) != 1 || !strings.Contains(pages[0], "2–16 帧") || !strings.Contains(pages[0], "--frame-duration-ms=200") {
			t.Fatal("missing GIF help", topic)
		}
	}
	raw, err := os.ReadFile("../../docs/local-admin/aiimage-qq-help.md")
	if err != nil {
		t.Fatal(err)
	}
	normalize := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
	doc := normalize(string(raw))
	pages, _ := imageHelp("帮助 全部")
	for _, page := range pages {
		if !strings.Contains(doc, "```text\n"+normalize(page)+"\n```") {
			t.Errorf("published help differs from %q", strings.Split(page, "\n")[0])
		}
	}
}
