package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// saveCastTestScript 为章节缓存一份 AI 剧本，清单会直接使用它（不调用大模型）。
func saveCastTestScript(t *testing.T, comicID string, chapterIndex int, content string, segments []AudiobookSegment) *ChapterContent {
	t.Helper()
	chapter := plainChapter(content)
	hash := ContentHash(PlainTextFromChapter(chapter.Content, chapter.MimeType))
	result := AudiobookPrepareResult{ChapterIndex: chapterIndex, Title: chapter.Title, Source: "ai", Model: "model-x", Segments: segments}
	if err := saveAudiobookScript(audiobookScriptFile{ComicID: comicID, ChapterIndex: chapterIndex, ContentHash: hash, Model: "model-x", Result: result}); err != nil {
		t.Fatal(err)
	}
	return chapter
}

func manifestSegmentByText(t *testing.T, m *AudiobookManifest, text string) AudiobookManifestSegment {
	t.Helper()
	for _, seg := range m.Segments {
		if seg.Text == text {
			return seg
		}
	}
	t.Fatalf("segment %q not found in %+v", text, m.Segments)
	return AudiobookManifestSegment{}
}

func castIndexOf(seg AudiobookManifestSegment) int {
	if seg.CastIndex == nil {
		return -1
	}
	return *seg.CastIndex
}

func TestBuildAudiobookManifestCastsCharactersByFirstAppearance(t *testing.T) {
	useTempDataDir(t)
	useFakeTTSProvider(t)
	installAudiobookLLMStub(t, func(string) (string, error) {
		t.Error("the manifest must not call the LLM when a script is cached")
		return "", nil
	})
	casting := DefaultTTSConfig().Edge.Casting

	ch1 := saveCastTestScript(t, "cast-book", 0, "第一章正文", []AudiobookSegment{
		{Type: "dialogue", Speaker: "张三", Gender: "male", Text: "“我先说。”"},
		{Type: "dialogue", Speaker: "李四", Gender: "male", Text: "“我第二。”"},
		{Type: "narration", Text: "众人都笑了。"},
		{Type: "dialogue", Speaker: "小红", Gender: "female", Text: "“还有我。”"},
		{Type: "dialogue", Speaker: "王五", Gender: "male", Text: "“我第三。”"},
		{Type: "dialogue", Speaker: " 张三 ", Gender: "male", Text: "“又是我。”"},
		{Type: "dialogue", Speaker: "赵六", Gender: "male", Text: "“我第四。”"},
		{Type: "thought", Speaker: "张三", Text: "心里想着事。"},
		{Type: "dialogue", Speaker: "小翠", Gender: "female", Text: "“我是第二个女角色。”"},
		{Type: "dialogue", Gender: "male", Text: "“路人没有名字。”"},
	})
	m1, err := BuildAudiobookManifest("cast-book", 0, ch1, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	if m1.Source != "ai" {
		t.Fatalf("manifest should use the cached script: %+v", m1)
	}
	want := []struct {
		text, role, voice string
		cast              int
	}{
		{"“我先说。”", VoiceRoleMale, casting.Male[0], 0},
		{"“我第二。”", VoiceRoleMale, casting.Male[1], 1},
		{"众人都笑了。", VoiceRoleNarrator, casting.Narrator, -1},
		{"“还有我。”", VoiceRoleFemale, casting.Female[0], 0},
		{"“我第三。”", VoiceRoleMale, casting.Male[2], 2},
		{"“又是我。”", VoiceRoleMale, casting.Male[0], 0},
		{"“我第四。”", VoiceRoleMale, casting.Male[3], 3},
		{"心里想着事。", VoiceRoleThought, casting.Thought, -1},
		{"“我是第二个女角色。”", VoiceRoleFemale, casting.Female[1], 1},
		{"“路人没有名字。”", VoiceRoleMale, casting.Male[0], -1},
	}
	for _, w := range want {
		seg := manifestSegmentByText(t, m1, w.text)
		if seg.VoiceRole != w.role || seg.Voice != w.voice || castIndexOf(seg) != w.cast {
			t.Fatalf("%s: role %q voice %q castIndex %d, want %q %q %d", w.text, seg.VoiceRole, seg.Voice, castIndexOf(seg), w.role, w.voice, w.cast)
		}
		if w.cast >= 0 && seg.VoiceSlot != w.cast {
			t.Fatalf("%s: voiceSlot %d, want %d", w.text, seg.VoiceSlot, w.cast)
		}
	}
	// 前四个男角色的音色两两不同（以前按名字哈希、只有 3 个男声时必然撞声）。
	distinct := map[string]string{}
	for _, text := range []string{"“我先说。”", "“我第二。”", "“我第三。”", "“我第四。”"} {
		voice := manifestSegmentByText(t, m1, text).Voice
		if other, dup := distinct[voice]; dup {
			t.Fatalf("%s and %s share voice %s", other, text, voice)
		}
		distinct[voice] = text
	}
	// castIndex 0 也要出现在 JSON 中；旁白没有 castIndex。
	if data, _ := json.Marshal(manifestSegmentByText(t, m1, "“我先说。”")); !strings.Contains(string(data), `"castIndex":0`) {
		t.Fatalf("castIndex 0 must be serialized: %s", data)
	}
	if data, _ := json.Marshal(manifestSegmentByText(t, m1, "众人都笑了。")); strings.Contains(string(data), "castIndex") {
		t.Fatalf("narration must not carry a castIndex: %s", data)
	}

	// 重新生成清单：分配与音频 key 完全一致（逐段音频接口据此校验 k）。
	again, err := BuildAudiobookManifest("cast-book", 0, ch1, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	for i := range m1.Segments {
		if again.Segments[i].AudioKey != m1.Segments[i].AudioKey || castIndexOf(again.Segments[i]) != castIndexOf(m1.Segments[i]) {
			t.Fatalf("segment %d changed between builds: %+v vs %+v", i, again.Segments[i], m1.Segments[i])
		}
	}

	// 第二章：老角色保持原音色，新角色接着编号；名字不区分大小写；老角色性别留空时沿用角色表。
	ch2 := saveCastTestScript(t, "cast-book", 1, "第二章正文", []AudiobookSegment{
		{Type: "dialogue", Speaker: "钱七", Gender: "male", Text: "“我是新来的。”"},
		{Type: "dialogue", Speaker: "李四", Gender: "male", Text: "“我还是老样子。”"},
		{Type: "dialogue", Speaker: "张三", Gender: "", Text: "“性别省略也应沿用旧音色。”"},
		{Type: "dialogue", Speaker: "Tom", Gender: "male", Text: "“Hello.”"},
		{Type: "dialogue", Speaker: "TOM", Gender: "male", Text: "“Hello again.”"},
	})
	m2, err := BuildAudiobookManifest("cast-book", 1, ch2, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	for text, wantCast := range map[string]int{"“我是新来的。”": 4, "“我还是老样子。”": 1, "“性别省略也应沿用旧音色。”": 0, "“Hello.”": 5, "“Hello again.”": 5} {
		seg := manifestSegmentByText(t, m2, text)
		if castIndexOf(seg) != wantCast || seg.Voice != casting.Male[wantCast] {
			t.Fatalf("%s: castIndex %d voice %q, want %d %q", text, castIndexOf(seg), seg.Voice, wantCast, casting.Male[wantCast])
		}
	}
	cast := loadAudiobookCast("cast-book")
	if !slices.Equal(cast.Male, []string{"张三", "李四", "王五", "赵六", "钱七", "tom"}) || !slices.Equal(cast.Female, []string{"小红", "小翠"}) {
		t.Fatalf("persisted cast = %+v", cast)
	}

	// 单一音色与规则分段不分配角色。
	single, err := BuildAudiobookManifest("cast-book", 0, ch1, manifestOpts(func(o *AudiobookManifestOptions) { o.MultiVoice = false }))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := BuildAudiobookManifest("cast-book", 0, ch1, manifestOpts(func(o *AudiobookManifestOptions) { o.Source = "plain" }))
	if err != nil {
		t.Fatal(err)
	}
	for _, seg := range append(single.Segments, plain.Segments...) {
		if seg.CastIndex != nil {
			t.Fatalf("single-voice / plain segments must not carry a castIndex: %+v", seg)
		}
	}

	// 修剪剧本缓存时保留角色表。
	pruneAudiobookScripts(audiobookScriptsDir(), 0)
	if _, ok := FindCachedAudiobookScript("cast-book", 0, m1.ContentHash); ok {
		t.Fatal("scripts should have been pruned")
	}
	if got := loadAudiobookCast("cast-book"); !slices.Equal(got.Male, cast.Male) || !slices.Equal(got.Female, cast.Female) {
		t.Fatalf("pruning scripts must keep the cast table, got %+v", got)
	}
}

func TestAssignAudiobookCastIsConsistentUnderConcurrency(t *testing.T) {
	useTempDataDir(t)
	speakers := []string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛"}
	results := make([]map[string]int, 16)
	var wg sync.WaitGroup
	for g := range results {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			segs := make([]AudiobookManifestSegment, 0, len(speakers))
			for i := range speakers {
				// 每个协程以不同顺序遇到这些角色。
				segs = append(segs, AudiobookManifestSegment{Type: "dialogue", Gender: "male", Speaker: speakers[(i+g)%len(speakers)]})
			}
			assignAudiobookCast("race-book", segs)
			got := map[string]int{}
			for _, seg := range segs {
				got[seg.Speaker] = castIndexOf(seg)
			}
			results[g] = got
		}(g)
	}
	wg.Wait()

	final := loadAudiobookCast("race-book")
	if len(final.Male) != len(speakers) || len(final.Female) != 0 {
		t.Fatalf("final cast = %+v", final)
	}
	for g, got := range results {
		for name, idx := range got {
			if idx < 0 || idx >= len(final.Male) || final.Male[idx] != audiobookCastKey(name) {
				t.Fatalf("goroutine %d saw %s → %d, but the table says %v", g, name, idx, final.Male)
			}
		}
	}
}

func TestAudiobookCastFileEdgeCases(t *testing.T) {
	useTempDataDir(t)
	// 损坏的角色表视为空表并被重写。
	path := audiobookCastPath("broken-book")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	segs := []AudiobookManifestSegment{
		{Type: "dialogue", Gender: "female", Speaker: "小红"},
		{Type: "dialogue", Gender: "", Speaker: "不明"}, // 性别未知按旁白处理
		{Type: "narration", Speaker: "小红"},
	}
	assignAudiobookCast("broken-book", segs)
	if castIndexOf(segs[0]) != 0 || segs[1].CastIndex != nil || segs[2].CastIndex != nil {
		t.Fatalf("castIndex = %d %v %v", castIndexOf(segs[0]), segs[1].CastIndex, segs[2].CastIndex)
	}
	var persisted audiobookCastFile
	if data, err := os.ReadFile(path); err != nil || json.Unmarshal(data, &persisted) != nil || persisted.Version != audiobookCastVersion || !slices.Equal(persisted.Female, []string{"小红"}) {
		t.Fatalf("cast file not rewritten: %+v (%v)", persisted, err)
	}

	// 书籍 ID 不能把角色表写到剧本目录之外。
	for _, id := range []string{"../../etc", "..", "a/b"} {
		if p := audiobookCastPath(id); !strings.HasPrefix(p, audiobookScriptsDir()+string(filepath.Separator)) || filepath.Base(p) != audiobookCastFileName {
			t.Fatalf("unsafe cast path for %q: %s", id, p)
		}
	}
}
