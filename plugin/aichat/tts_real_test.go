package aichat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"testing"
	"time"
	"unicode/utf8"

	goba "github.com/fumiama/go-onebot-agent"
)

const realTTSText = "这是一段独立语音合成测试。明天上午九点开会，请带十二个传感器。测试总额五百五十元，尚未付款。"

func TestRealTTSOnce(t *testing.T) {
	db, out := realToolPaths(t, "tts", "TTS")
	if err := runRealTTS(t.Context(), db, out, time.Now, http.DefaultTransport); err != nil {
		t.Fatal(err)
	}
}

// Exercise synthesis only. Never enter QQ delivery or feed the WAV to ASR.
func runRealTTS(ctx context.Context, db, out string, now func() time.Time, next http.RoundTripper) error {
	const voice = "stella"
	units, err := ttsUnits(realTTSText)
	if err != nil {
		return err
	}
	a, err := startRealTool(ctx, "tts", db, out, now, next)
	if err != nil {
		return err
	}
	audio, err := runTTS(ctx, a.cfg, deepSeekToolEvent(), goba.PermRoleOwner, voice, realTTSText, a.client)
	failure := a.requestFailure(err)
	result := map[string]any{
		"tool": "tts", "voice": voice, "inputUnicodeCharacters": utf8.RuneCountInString(realTTSText),
		"locallyCalculatedBillingCharacters": units, "providerBillingCharacters": nil, "providerChargeAmount": nil,
		"chatModelCalls": 0, "legacyQQVoiceCalls": 0, "semanticListeningVerified": false,
	}
	if failure == "" {
		failure = saveTTSSample(out, audio, units, result)
	}
	return a.finish(out, now(), failure, result)
}

func saveTTSSample(out string, audio ttsAudio, units int, result map[string]any) string {
	info, err := inspectASRWAV(audio.WAV)
	if err != nil || info.Channels != 1 || binary.LittleEndian.Uint32(audio.WAV[24:]) != 24000 ||
		info.Milliseconds <= 0 || info.Milliseconds != audio.Milliseconds || audio.Units != units {
		return "invalid TTS audio or character count"
	}
	// The fixed WAV header from ttsPCMToWAV contains nonzero bytes even for silence.
	pcm := audio.WAV[44:]
	nonzero := len(bytes.Trim(pcm, "\x00")) != 0
	result["audioPCMBytes"], result["audioWAVBytes"] = len(pcm), len(audio.WAV)
	result["audioDurationMs"], result["audioNonzero"] = info.Milliseconds, nonzero
	if !nonzero {
		return "TTS returned all-zero PCM"
	}
	if err := writeToolFile(out, "tts.wav", audio.WAV); err != nil {
		return "cannot save TTS audio"
	}
	result["wavSHA256"] = fmt.Sprintf("%x", sha256.Sum256(audio.WAV))
	return ""
}
