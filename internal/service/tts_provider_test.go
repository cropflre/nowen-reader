package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestNormalizeTTSEmotion(t *testing.T) {
	cases := map[string]string{
		"":          "",
		"neutral":   "",
		" Neutral ": "",
		"平静":        "",
		"HAPPY":     "happy",
		"开心":        "happy",
		"cheerful":  "happy",
		"伤心":        "sad",
		"furious":   "angry",
		"害怕":        "fear",
		"震惊":        "surprise",
		"温柔":        "gentle",
		"冷漠":        "serious",
		"耳语":        "whisper",
		"sarcastic": "", // 未知情绪按中性处理，而不是原样透传给上游
	}
	for in, want := range cases {
		if got := NormalizeTTSEmotion(in); got != want {
			t.Errorf("NormalizeTTSEmotion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeAudiobookGender(t *testing.T) {
	cases := map[string]string{
		"male": "male", " Male ": "male", "m": "male", "男": "male", "男性": "male",
		"female": "female", "F": "female", "女": "female", "女声": "female",
		"": "", "unknown": "", "other": "",
	}
	for in, want := range cases {
		if got := NormalizeAudiobookGender(in); got != want {
			t.Errorf("NormalizeAudiobookGender(%q) = %q, want %q", in, got, want)
		}
	}
}

// SpeakerHash 是跨端契约（Flutter / Web 需要得到相同的角色音色），固定 FNV-1a 32 位测试向量。
func TestSpeakerHashIsFNV1a32OverNormalizedName(t *testing.T) {
	vectors := map[string]uint32{
		"":       0x811c9dc5,
		"a":      0xe40c292c,
		"foobar": 0xbf9cf968,
	}
	for in, want := range vectors {
		if got := SpeakerHash(in); got != want {
			t.Errorf("SpeakerHash(%q) = %#x, want %#x", in, got, want)
		}
	}
	if SpeakerHash("  FooBar ") != SpeakerHash("foobar") {
		t.Fatal("SpeakerHash must trim and lowercase the speaker name")
	}
	if SpeakerHash("林黛玉") == SpeakerHash("贾宝玉") {
		t.Fatal("different speakers should hash differently")
	}
}

func TestAudiobookVoiceRole(t *testing.T) {
	cases := []struct{ typ, gender, want string }{
		{"narration", "", VoiceRoleNarrator},
		{"narration", "female", VoiceRoleNarrator},
		{"dialogue", "male", VoiceRoleMale},
		{"dialogue", "女", VoiceRoleFemale},
		{"dialogue", "", VoiceRoleNarrator},
		{"thought", "male", VoiceRoleThought},
		{"system", "", VoiceRoleSystem},
		{"unknown", "", VoiceRoleNarrator},
	}
	for _, c := range cases {
		if got := AudiobookVoiceRole(c.typ, c.gender); got != c.want {
			t.Errorf("AudiobookVoiceRole(%q,%q) = %q, want %q", c.typ, c.gender, got, c.want)
		}
	}
}

func TestResolveTTSVoiceCasting(t *testing.T) {
	casting := TTSCasting{
		Narrator: "narrator-v",
		Male:     []string{"male-a", "male-b", "male-c"},
		Female:   []string{"female-a", "female-b"},
		Thought:  "thought-v",
		System:   "system-v",
	}

	if a := ResolveTTSVoice(casting, TTSVoiceQuery{Type: "narration"}); a.Voice != "narrator-v" || a.Role != VoiceRoleNarrator {
		t.Fatalf("narration -> %+v", a)
	}
	if a := ResolveTTSVoice(casting, TTSVoiceQuery{Type: "thought"}); a.Voice != "thought-v" || a.Role != VoiceRoleThought {
		t.Fatalf("thought -> %+v", a)
	}
	if a := ResolveTTSVoice(casting, TTSVoiceQuery{Type: "system"}); a.Voice != "system-v" {
		t.Fatalf("system -> %+v", a)
	}

	// 同一角色稳定映射到池中同一音色，且与大小写/空白无关。
	for _, speaker := range []string{"林黛玉", "贾宝玉", "Tom", "Alice"} {
		want := casting.Male[SpeakerHash(speaker)%3]
		for _, variant := range []string{speaker, " " + speaker + " ", strings.ToUpper(speaker)} {
			a := ResolveTTSVoice(casting, TTSVoiceQuery{Type: "dialogue", Gender: "male", Speaker: variant})
			if a.Voice != want || a.Role != VoiceRoleMale || a.Slot != int(SpeakerHash(speaker)%3) {
				t.Fatalf("speaker %q -> %+v, want voice %q", variant, a, want)
			}
		}
	}
	female := ResolveTTSVoice(casting, TTSVoiceQuery{Type: "dialogue", Gender: "female", Speaker: "林黛玉"})
	if female.Voice != casting.Female[SpeakerHash("林黛玉")%2] {
		t.Fatalf("female dialogue -> %+v", female)
	}
	// 没有说话人时用池中第一个音色。
	if a := ResolveTTSVoice(casting, TTSVoiceQuery{Type: "dialogue", Gender: "male"}); a.Voice != "male-a" || a.Slot != 0 {
		t.Fatalf("anonymous male -> %+v", a)
	}

	// 显式音色优先；显式角色覆盖由类型推导的角色。
	if a := ResolveTTSVoice(casting, TTSVoiceQuery{Voice: "explicit", Type: "dialogue", Gender: "male"}); a.Voice != "explicit" || a.Role != VoiceRoleMale {
		t.Fatalf("explicit voice -> %+v", a)
	}
	if a := ResolveTTSVoice(casting, TTSVoiceQuery{Role: "system", Type: "dialogue", Gender: "male"}); a.Voice != "system-v" {
		t.Fatalf("explicit role -> %+v", a)
	}

	// 池为空、内心/系统音色缺省时回落到旁白。
	sparse := TTSCasting{Narrator: "only"}
	for _, q := range []TTSVoiceQuery{
		{Type: "dialogue", Gender: "male", Speaker: "甲"},
		{Type: "dialogue", Gender: "female", Speaker: "乙"},
		{Type: "thought"},
		{Type: "system"},
	} {
		if a := ResolveTTSVoice(sparse, q); a.Voice != "only" {
			t.Fatalf("sparse casting %+v -> %+v", q, a)
		}
	}
}

func TestSanitizeTTSText(t *testing.T) {
	bom := string(rune(0xFEFF))
	in := bom + "  第一行\r\n\t第二行\x00\x07  结尾  " + bom
	if got := sanitizeTTSText(in); got != "第一行 第二行 结尾" {
		t.Fatalf("sanitizeTTSText = %q", got)
	}
	if hasSpeakableRune("……——！？") {
		t.Fatal("punctuation-only text is not speakable")
	}
	if !hasSpeakableRune("……嗯") || !hasSpeakableRune("42") {
		t.Fatal("letters and digits are speakable")
	}
}

func TestTTSErrorClassification(t *testing.T) {
	requireTTSError(t, AsTTSError(context.DeadlineExceeded), "provider_timeout", http.StatusGatewayTimeout)
	requireTTSError(t, AsTTSError(errors.New("connection reset")), "provider_error", http.StatusBadGateway)
	wrapped := fmt.Errorf("outer: %w", ttsInvalid("bad"))
	requireTTSError(t, AsTTSError(wrapped), "invalid_request", http.StatusBadRequest)
	requireTTSError(t, ErrTTSDisabled, "tts_disabled", http.StatusServiceUnavailable)
	if AsTTSError(nil) != nil {
		t.Fatal("AsTTSError(nil) must be nil")
	}
	e := ttsProviderError("provider_error", "msg", errors.New("cause"))
	if !strings.Contains(e.Error(), "cause") || !errors.Is(e, e.Err) {
		t.Fatalf("provider error should wrap its cause: %v", e)
	}
}

func TestTTSMimeTypes(t *testing.T) {
	cases := map[string]string{"mp3": "audio/mpeg", "opus": "audio/ogg", "aac": "audio/aac", "flac": "audio/flac", "wav": "audio/wav", "pcm": "audio/pcm", "xyz": "application/octet-stream"}
	for format, want := range cases {
		if got := ttsMimeType(format); got != want {
			t.Errorf("ttsMimeType(%q) = %q, want %q", format, got, want)
		}
	}
}
