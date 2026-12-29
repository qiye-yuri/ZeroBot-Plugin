package llm

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/FloatTech/zbputils/chat"
	"github.com/tidwall/gjson"
	zero "github.com/wdvxdr1123/ZeroBot"
	"github.com/wdvxdr1123/ZeroBot/message"
)

type groupHistory struct {
	rows   []gjson.Result
	cfg    chat.AgentConfig
	run    string
	ids    map[string]bool
	cutoff int64
}

func readGroupHistory(ctx *zero.Ctx, count int64) (groupHistory, error) {
	bot, gid := ctx.Event.SelfID, ctx.Event.GroupID
	// GetGroupMessageHistory drops the action status, even on a failed response.
	rsp := ctx.CallAction("get_group_msg_history", zero.Params{
		"group_id": gid, "message_seq": 0, "message_id": 0, "count": count, "reverseOrder": false,
	})
	messages := rsp.Data.Get("messages")
	if rsp.Status != "ok" || rsp.RetCode != 0 || !messages.IsArray() {
		return groupHistory{}, errors.New("未能读取本群聊天记录，请稍后重试。")
	}
	// Read the isolation index after receiving the history so it includes
	// messages marked while the OneBot request was in flight.
	run, _ := ctx.State[chat.StateKeyTestRun].(string)
	ids, err := chat.TestMessageIDs(bot, gid, run)
	if err != nil {
		return groupHistory{}, errors.New("无法核对测试会话范围，请稍后重试。")
	}
	cutoff, err := chat.TestIsolationCutoff(bot)
	if err != nil {
		return groupHistory{}, errors.New("无法核对测试会话范围，请稍后重试。")
	}
	return groupHistory{
		rows: recentGroupRows(messages.Array(), gid, int(count)),
		cfg:  chat.ConfigOf(ctx), run: run, ids: ids, cutoff: cutoff,
	}, nil
}

// Apply the message limit before selecting a test scope or filtering out media.
func recentGroupRows(rows []gjson.Result, gid int64, count int) []gjson.Result {
	rows = slices.DeleteFunc(rows, func(msg gjson.Result) bool {
		group := msg.Get("group_id")
		return group.Exists() && group.Int() != gid
	})
	slices.SortStableFunc(rows, func(a, b gjson.Result) int {
		return cmp.Compare(a.Get("time").Int(), b.Get("time").Int())
	})
	return rows[max(0, len(rows)-count):]
}

func (h groupHistory) includes(msg gjson.Result) bool {
	old := h.cutoff > 0 && msg.Get("time").Int() <= h.cutoff
	if old && h.run == "" {
		return false
	}
	test := h.ids[msg.Get("message_id").String()] || (old && h.run == "historical")
	return test == (h.run != "")
}

func (h groupHistory) text(msg gjson.Result) (speaker, text string) {
	if !h.includes(msg) {
		return "", ""
	}
	if body := msg.Get("message"); body.Exists() {
		text = message.ParseMessage([]byte(body.Raw)).ExtractPlainText()
	} else {
		text = message.ParseMessageFromString(msg.Get("raw_message").String()).ExtractPlainText()
	}
	text = h.cfg.FilterHistoryText(strings.TrimSpace(text))
	return h.cfg.FilterHistoryText(msg.Get("sender.nickname").String()), text
}
