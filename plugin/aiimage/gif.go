package aiimage

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image/gif"
	"net/url"
	"strings"

	core "github.com/FloatTech/ZeroBot-Plugin/internal/imagegen"
)

const (
	maxGIFPixels = int64(8294400) // Local cap across all frames and outputs.
	maxGIFBytes  = 16 << 20
	maxGIFFrames = 16
)

func gifOptions(o core.GenerationOptions) (int, int) {
	frames, delay := o.FrameCount, o.FrameDurationMS
	if frames == 0 {
		frames = 9
	}
	if delay == 0 {
		delay = 200
	}
	return frames, ((delay + 5) / 10) * 10
}

func validRenderSize(size, format string) bool {
	if format != "gif" || size == "auto" {
		return validSize(size)
	}
	_, _, err := frameDimensions(size)
	return err == nil
}

func validateGIF(c imageConfig, mode string, v renderSettings, o core.GenerationOptions) error {
	if o.Format != "gif" {
		if o.FrameCount != 0 || o.FrameDurationMS != 0 {
			return fmt.Errorf("帧数和帧时长仅用于GIF；静态图片请移除动画参数")
		}
		return nil
	}
	if mode != "openai" || modelFamily(c.ModelName) != "gpt-image-2.6" {
		return fmt.Errorf("GIF仅支持GPT Image 2.6的OpenAI兼容生成接口")
	}
	endpoint, err := url.Parse(c.APIURL)
	if err != nil || strings.HasSuffix(strings.TrimRight(strings.ToLower(endpoint.Path), "/"), "/images/edits") {
		return fmt.Errorf("GIF不支持编辑端点，请使用/images/generations")
	}
	if o.Stream || o.PartialImages != 0 || o.Compression != 100 {
		return fmt.Errorf("GIF不支持流式、预览或自定义压缩；请关闭相关选项")
	}
	frames, _ := gifOptions(o)
	if frames < 2 || frames > maxGIFFrames || (o.FrameDurationMS != 0 && (o.FrameDurationMS < 20 || o.FrameDurationMS > 2000)) {
		return fmt.Errorf("GIF帧数须为2–16，帧时长20–2000毫秒（四舍五入至10毫秒）")
	}
	if v.Size != "auto" {
		w, h, e := frameDimensions(v.Size)
		if e != nil {
			return e
		}
		if w*h*int64(frames)*int64(o.Count) > maxGIFPixels {
			return fmt.Errorf("GIF总像素超过bot的8294400限制（宽×高×帧数×份数）；请减小尺寸/帧数/份数或用--size=auto")
		}
	}
	return nil
}

// Conservative per-frame reservation using still-image coefficients. This is not a quoted GIF price.
func gifOutputReserve(v renderSettings, o core.GenerationOptions) (int64, error) {
	frames, _ := gifOptions(o)
	if frames < 2 || frames > maxGIFFrames || o.Count < 1 || o.Count > 10 {
		return 0, fmt.Errorf("GIF帧数或份数无效")
	}
	var tokens int64
	var err error
	if v.Size == "auto" {
		// Square frames maximize the grid. Round the per-frame pixel share up.
		count := int64(frames * o.Count)
		tokens, err = estimateFrameTokens("gpt-image-2.6", v.Quality, 1, (maxGIFPixels+count-1)/count)
	} else {
		w, h, e := frameDimensions(v.Size)
		if e != nil {
			return 0, e
		}
		tokens, err = estimateFrameTokens("gpt-image-2.6", v.Quality, frameAspect(w, h), w*h)
	}
	return tokens * int64(frames), err
}

type gifInfo struct {
	Width, Height, Frames, DurationMS int
}

// Scan blocks before decoding so a compressed payload cannot allocate unbounded frames.
func inspectGIF(b []byte, expectedFrames int) (gifInfo, error) {
	var info gifInfo
	bad := fmt.Errorf("接口未返回有效完整GIF动图")
	if len(b) < 13 || len(b) > maxGIFBytes || (string(b[:6]) != "GIF89a" && string(b[:6]) != "GIF87a") {
		return info, bad
	}
	info.Width = int(binary.LittleEndian.Uint16(b[6:8]))
	info.Height = int(binary.LittleEndian.Uint16(b[8:10]))
	pixels := int64(info.Width) * int64(info.Height)
	if !validCanvas(int64(info.Width), int64(info.Height)) || pixels > maxGIFPixels {
		return info, bad
	}
	pos := 13
	if b[10]&128 != 0 {
		pos += 3 * (1 << ((b[10] & 7) + 1))
	}
	skip := func() bool {
		for pos < len(b) {
			n := int(b[pos])
			pos++
			if n == 0 {
				return true
			}
			pos += n
			if pos > len(b) {
				return false
			}
		}
		return false
	}
	done := false
	for pos < len(b) {
		tag := b[pos]
		pos++
		switch tag {
		case 0x3b:
			done = true
		case 0x21:
			if pos >= len(b) {
				return info, bad
			}
			pos++
			if !skip() {
				return info, bad
			}
		case 0x2c:
			if pos+9 > len(b) {
				return info, bad
			}
			w := int64(binary.LittleEndian.Uint16(b[pos+4 : pos+6]))
			h := int64(binary.LittleEndian.Uint16(b[pos+6 : pos+8]))
			left := int64(binary.LittleEndian.Uint16(b[pos : pos+2]))
			top := int64(binary.LittleEndian.Uint16(b[pos+2 : pos+4]))
			if w < 1 || h < 1 || left+w > int64(info.Width) || top+h > int64(info.Height) {
				return info, bad
			}
			packed := b[pos+8]
			pos += 9
			if packed&128 != 0 {
				pos += 3 * (1 << ((packed & 7) + 1))
			}
			if pos >= len(b) {
				return info, bad
			}
			pos++
			info.Frames++
			if info.Frames > maxGIFFrames || pixels*int64(info.Frames) > maxGIFPixels {
				return info, bad
			}
			if !skip() {
				return info, bad
			}
		default:
			return info, bad
		}
		if done {
			break
		}
	}
	if !done || pos != len(b) || info.Frames < 2 || info.Frames != expectedFrames {
		return info, fmt.Errorf("GIF帧数/结构不符合请求（收到%d帧，需要%d帧）", info.Frames, expectedFrames)
	}
	animation, e := gif.DecodeAll(bytes.NewReader(b))
	if e != nil || len(animation.Image) != info.Frames {
		return info, bad
	}
	for _, delay := range animation.Delay {
		if delay < 2 || delay > 200 {
			return info, bad
		}
		info.DurationMS += delay * 10
	}
	return info, nil
}

func decodeGIFItem(item imageItem, frames int) (string, gifInfo, error) {
	// Official Image API returns b64_json. Do not trust an unchecked remote image URL for GIF.
	if item.Base64 == "" || len(item.Base64) > base64.StdEncoding.EncodedLen(maxGIFBytes) {
		return "", gifInfo{}, fmt.Errorf("GIF须返回不超过16MiB的Base64成品")
	}
	b, e := base64.StdEncoding.DecodeString(item.Base64)
	if e != nil {
		return "", gifInfo{}, fmt.Errorf("GIF Base64无效")
	}
	info, e := inspectGIF(b, frames)
	if e != nil {
		return "", info, e
	}
	return "base64://" + item.Base64, info, nil
}
