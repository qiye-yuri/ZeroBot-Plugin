package aiimage

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestQQGuideMatchesRegisteredUsageAndAllHelpPages(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile("../../docs/local-admin/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	guide := read("aiimage-qq-help.md")
	pages, _ := imageHelp("帮助 全部")
	for _, page := range append([]string{imagePluginHelp}, pages...) {
		page = strings.ReplaceAll(page, "\r\n", "\n")
		if !strings.Contains(guide, "```text\n"+page+"\n```") {
			t.Errorf("aiimage-qq-help.md 未同步 %s", strings.SplitN(page, "\n", 2)[0])
		}
	}
	for _, path := range []string{"README.md", "user-guide.md", "aiimage.md"} {
		if !strings.Contains(read(path), "](aiimage-local.md)") {
			t.Errorf("%s 缺少本地画图使用入口", path)
		}
	}
}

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
	if !ok || len(pages) != 12 {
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

func TestGIFHelpAliases(t *testing.T) {
	for _, topic := range []string{"动图", "gif", "GIF"} {
		pages, ok := imageHelp("帮助 " + topic)
		if !ok || len(pages) != 1 || !strings.Contains(pages[0], "2–16 帧") || !strings.Contains(pages[0], "--frame-duration-ms=200") {
			t.Fatal("missing GIF help", topic)
		}
	}
}

func TestLocalDrawingHelpIsShared(t *testing.T) {
	local, ok := localSD.query("帮助")
	if !ok {
		t.Fatal("本地画图帮助 未命中")
	}
	topic, ok := imageHelp("帮助 本地")
	all, _ := imageHelp("帮助 全部")
	if !ok || len(topic) != 1 || topic[0] != local || all[len(all)-1] != local {
		t.Fatal("本地说明与 AI画图帮助 本地、全部 不一致")
	}
	for _, command := range []string{"本地画图帮助", "本地画图模型", "本地画图状态", "AI画图帮助"} {
		if !strings.Contains(imagePluginHelp, command) || !strings.Contains(all[0], command) {
			t.Errorf("插件用法或帮助目录缺少 %s", command)
		}
	}
	for _, description := range []string{imagePluginHelp, local} {
		for _, term := range []string{"所有能使用本插件的用户", "引用一张图", "--翻译", "计费"} {
			if !strings.Contains(description, term) {
				t.Errorf("画图说明缺少 %s", term)
			}
		}
	}
}
