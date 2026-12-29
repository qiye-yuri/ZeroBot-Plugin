package fishfind

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/wdvxdr1123/ZeroBot/message"
	_ "golang.org/x/image/webp"
)

const maxImageBytes = 20 << 20

type imageSource struct{ URL, File string }

func collectSources(msg message.Message, bot, user, group, cutoff int64, allowed func(string) (bool, error), fetch func(int64) (gjson.Result, error)) ([]imageSource, error) {
	var sources []imageSource
	reply := ""
	for _, seg := range msg {
		if seg.Type == "image" {
			sources = append(sources, imageSource{seg.Data["url"], seg.Data["file"]})
		}
		if seg.Type == "reply" {
			if reply != "" || seg.Data["id"] == "" {
				return nil, fmt.Errorf("每次只能引用一条有效消息")
			}
			reply = seg.Data["id"]
		}
	}
	if reply == "" {
		return sources, nil
	}
	id, err := strconv.ParseInt(reply, 10, 64)
	// Recall checks use the original string, while get_msg uses an integer.
	if err != nil || id == 0 || strconv.FormatInt(id, 10) != reply {
		return nil, fmt.Errorf("引用消息编号无效")
	}
	ok, err := allowed(reply)
	if err != nil || !ok {
		return nil, fmt.Errorf("引用消息不在允许的测试或会话范围")
	}
	data, err := fetch(id)
	if err != nil {
		return nil, err
	}
	if data.Get("message_id").String() != reply {
		return nil, fmt.Errorf("引用消息回执编号不一致")
	}
	if self := data.Get("self_id").Int(); self != 0 && self != bot {
		return nil, fmt.Errorf("引用消息不属于当前机器人")
	}
	if group != 0 {
		if data.Get("group_id").Int() != group || data.Get("message_type").String() == "private" {
			return nil, fmt.Errorf("引用图片不属于当前群")
		}
	} else {
		if data.Get("group_id").Int() != 0 || data.Get("message_type").String() == "group" {
			return nil, fmt.Errorf("不能从私聊读取群图片")
		}
		sender, peer, target := data.Get("sender.user_id").Int(), data.Get("user_id").Int(), data.Get("target_id").Int()
		incoming := sender == user && (target == 0 || target == bot) && (peer == 0 || peer == user)
		// Some adapters use user_id for the sender, others for the peer.
		// An explicit target must agree with the current conversation.
		outgoing := sender == bot && ((target == user && (peer == 0 || peer == bot || peer == user)) ||
			(target == 0 && peer == user))
		if !incoming && !outgoing {
			return nil, fmt.Errorf("无法确认引用图片属于当前私聊")
		}
	}
	if cutoff > 0 && data.Get("time").Int() <= cutoff {
		return nil, fmt.Errorf("引用消息属于历史测试边界或时间未知")
	}
	raw := data.Get("message")
	if !raw.Exists() {
		raw = data.Get("raw_message")
	}
	var list message.Message
	if raw.IsArray() {
		list = message.ParseMessage([]byte(raw.Raw))
	} else {
		list = message.ParseMessageFromString(raw.String())
	}
	for _, seg := range list {
		if seg.Type == "image" {
			sources = append(sources, imageSource{seg.Data["url"], seg.Data["file"]})
		}
	}
	return sources, nil
}

func acceptedSource(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(s, "base64://")
}

func resolveSource(src imageSource, bot int64, resolve func(string) gjson.Result) (string, error) {
	// Prefer the trusted get_image cache to avoid expired QQ download links.
	if src.File != "" && !strings.ContainsAny(src.File, "/\\:") {
		data := resolve(src.File)
		if encoded := trustedCacheImage(data.Get("file").String(), src.File, bot); encoded != "" {
			return encoded, nil
		}
		if u := data.Get("url").String(); acceptedSource(u) {
			return u, nil
		}
	}
	for _, s := range []string{src.URL, src.File} {
		if acceptedSource(s) {
			if len(s) > 29*1024*1024 {
				return "", fmt.Errorf("图片数据超过限制")
			}
			return s, nil
		}
	}
	return "", fmt.Errorf("图片缺少安全可读的链接，请重新发送原图；不允许聊天指定本机路径")
}

var qqUUIDName = regexp.MustCompile(`(?i)^\{([0-9a-f]{8})-([0-9a-f]{4})-([0-9a-f]{4})-([0-9a-f]{4})-([0-9a-f]{12})\}(\.(?:png|jpg|jpeg|gif|webp))$`)

func sameImageName(cache, file string) bool {
	if strings.ContainsAny(file, "/\\:") {
		return false
	}
	if strings.EqualFold(cache, file) {
		return true
	}
	m := qqUUIDName.FindStringSubmatch(file)
	return len(m) == 7 && strings.EqualFold(cache, strings.Join(m[1:6], "")+m[6])
}

func trustedCacheImage(file, requested string, bot int64) string {
	if !filepath.IsAbs(file) || !sameImageName(filepath.Base(file), requested) {
		return ""
	}
	full, err := filepath.Abs(file)
	if err != nil {
		return ""
	}
	marker := "/" + strconv.FormatInt(bot, 10) + "/nt_qq/nt_data/pic/"
	index := strings.Index(strings.ToLower(filepath.ToSlash(full)), marker)
	if index < 0 {
		return ""
	}
	root := full[:index+len(marker)-1]
	resolved, err := filepath.EvalSymlinks(full)
	if err != nil {
		return ""
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return ""
	}
	f, err := os.Open(resolved)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := readCheckedImage(f)
	if err != nil {
		return ""
	}
	return "base64://" + base64.StdEncoding.EncodeToString(data)
}

func readCheckedImage(f *os.File) ([]byte, error) {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxImageBytes {
		return nil, fmt.Errorf("图片不是普通文件或超过20MiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxImageBytes {
		return nil, fmt.Errorf("图片为空或超过20MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "gif" && format != "webp") {
		return nil, fmt.Errorf("图片格式无效")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width > (16<<20)/cfg.Height {
		return nil, fmt.Errorf("图片尺寸超过限制")
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return nil, fmt.Errorf("图片文件损坏")
	}
	return data, nil
}
