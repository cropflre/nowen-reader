package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

// installAudiobookLLMStub 替换 LLM 调用（并发安全），返回调用计数。
func installAudiobookLLMStub(t *testing.T, respond func(user string) (string, error)) *atomic.Int32 {
	t.Helper()
	prev := audiobookLLMCall
	var calls atomic.Int32
	audiobookLLMCall = func(cfg AIConfig, system, user string, opts *LLMCallOptions) (string, error) {
		calls.Add(1)
		if opts == nil || opts.Scenario != "audiobook" || opts.MaxTokens != audiobookChunkTokens {
			return "", fmt.Errorf("unexpected LLM options: %+v", opts)
		}
		return respond(user)
	}
	t.Cleanup(func() { audiobookLLMCall = prev })
	ClearAudiobookCache()
	t.Cleanup(ClearAudiobookCache)
	return &calls
}

func enableTestCloudAI(t *testing.T, model string) {
	t.Helper()
	cfg := LoadAIConfig()
	cfg.EnableCloudAI = true
	cfg.CloudAPIKey = "sk-test-audiobook"
	cfg.CloudModel = model
	if err := SaveAIConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

// audiobookPromptLines 取出 prompt 中 <user_content> 内的正文行（跳过章节标题行）。
func audiobookPromptLines(user string) []string {
	const open = "<user_content>\n"
	start := strings.Index(user, open)
	end := strings.Index(user, "\n</user_content>")
	if start < 0 || end < start {
		return nil
	}
	lines := strings.Split(user[start+len(open):end], "\n")
	if len(lines) < 2 {
		return nil
	}
	return lines[2:]
}

// echoAudiobookScript 把每行正文原样作为一段旁白返回（包在 markdown 代码块里，模拟真实模型）。
func echoAudiobookScript(user string) (string, error) {
	lines := audiobookPromptLines(user)
	segs := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		segs = append(segs, map[string]any{"type": "narration", "speaker": "", "gender": "unknown", "emotion": "neutral", "text": line, "pauseAfterMs": 400})
	}
	data, err := json.Marshal(map[string]any{"recap": "", "segments": segs})
	return "好的，以下是剧本：\n```json\n" + string(data) + "\n```", err
}

func TestAudiobookSegmentJSONBackwardCompatible(t *testing.T) {
	old := `{"type":"dialogue","speaker":"甲","text":"你好","pauseAfterMs":500}`
	var seg AudiobookSegment
	if err := json.Unmarshal([]byte(old), &seg); err != nil {
		t.Fatal(err)
	}
	if seg.Gender != "" || seg.Emotion != "" || seg.Speaker != "甲" {
		t.Fatalf("old segment decoded as %+v", seg)
	}
	out, _ := json.Marshal(seg)
	if string(out) != old {
		t.Fatalf("segments without gender/emotion must serialize exactly as before:\n got %s\nwant %s", out, old)
	}
	seg.Gender, seg.Emotion = "female", "happy"
	out, _ = json.Marshal(seg)
	if !strings.Contains(string(out), `"gender":"female","emotion":"happy"`) {
		t.Fatalf("new fields missing: %s", out)
	}

	// 旧版 prepare 响应（无新字段）仍能解码为结果结构。
	var result AudiobookPrepareResult
	legacy := `{"chapterIndex":2,"title":"第三章","recap":"","segments":[` + old + `],"source":"ai","model":"gpt-4o-mini","cached":true}`
	if err := json.Unmarshal([]byte(legacy), &result); err != nil || len(result.Segments) != 1 || !result.Cached {
		t.Fatalf("legacy prepare result: %+v %v", result, err)
	}
}

func TestParseAudiobookResultNormalizes(t *testing.T) {
	raw := "```json\n" + `{
	"recap": "` + strings.Repeat("前情", 100) + `",
	"segments": [
		{"type":"Dialogue","speaker":" 林黛玉 ","gender":"女","emotion":"伤心","text":" “你来了。” ","pauseAfterMs":0},
		{"type":"monologue","speaker":"","gender":"unknown","emotion":"neutral","text":"她低下头。","pauseAfterMs":9000},
		{"type":"thought","speaker":"宝玉","gender":"M","emotion":"surprised","text":"怎么回事？","pauseAfterMs":300},
		{"type":"narration","text":"   ","pauseAfterMs":300}
	]
}` + "\n```"
	res, err := parseAudiobookResult(raw, 4, "第五章")
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(res.Recap) || utf8.RuneCountInString(res.Recap) != maxRecapLength {
		t.Fatalf("recap should be truncated to %d runes, got %d", maxRecapLength, utf8.RuneCountInString(res.Recap))
	}
	want := []AudiobookSegment{
		{Type: "dialogue", Speaker: "林黛玉", Text: "“你来了。”", PauseAfterMs: 500, Gender: "female", Emotion: "sad"},
		{Type: "narration", Speaker: "", Text: "她低下头。", PauseAfterMs: 2000},
		{Type: "thought", Speaker: "宝玉", Text: "怎么回事？", PauseAfterMs: 300, Gender: "male", Emotion: "surprise"},
	}
	if !reflect.DeepEqual(res.Segments, want) {
		t.Fatalf("segments =\n%+v\nwant\n%+v", res.Segments, want)
	}
	if _, err := parseAudiobookResult("模型拒绝了请求", 0, ""); err == nil {
		t.Fatal("non-JSON output must be an error")
	}
	if _, err := parseAudiobookResult(`{"recap":"","segments":[]}`, 0, ""); err == nil {
		t.Fatal("empty segments must be an error")
	}
	// 推理模型在 <think> 中提及 JSON 示例时，不能破坏后续真实 JSON 的提取。
	thinking := `<think>先按 {"segments": []} 的结构组织一下</think>` + "\n```json\n" +
		`{"recap":"","segments":[{"type":"dialogue","speaker":"林舟","gender":"male","text":"“我回来了。”","pauseAfterMs":600}]}` +
		"\n```"
	thinkRes, err := parseAudiobookResult(thinking, 1, "第二章")
	if err != nil || len(thinkRes.Segments) != 1 || thinkRes.Segments[0].Speaker != "林舟" || thinkRes.Segments[0].Gender != "male" {
		t.Fatalf("thinking response parse = %+v %v", thinkRes, err)
	}
}

func TestPrepareAudiobookPersistsScriptAcrossRestart(t *testing.T) {
	useTempDataDir(t)
	enableTestCloudAI(t, "model-a")
	calls := installAudiobookLLMStub(t, func(user string) (string, error) {
		return `{"recap":"","segments":[
			{"type":"dialogue","speaker":"林黛玉","gender":"女","emotion":"伤心","text":"“你来了。”","pauseAfterMs":600},
			{"type":"narration","speaker":"","gender":"unknown","emotion":"neutral","text":"她轻声说。","pauseAfterMs":0}]}`, nil
	})
	content := "“你来了。”她轻声说。"
	hash := ContentHash(content)

	first, err := PrepareAudiobook("persist-book", 3, "第四章", content, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if first.Cached || first.Source != "ai" || first.Model != "model-a" || calls.Load() != 1 {
		t.Fatalf("first prepare = %+v (calls=%d)", first, calls.Load())
	}
	if first.Segments[0].Gender != "female" || first.Segments[0].Emotion != "sad" || first.Segments[1].PauseAfterMs != 500 {
		t.Fatalf("segments not normalized: %+v", first.Segments)
	}
	path, ok := audiobookScriptPath("persist-book", 3, hash, false)
	if !ok {
		t.Fatal("script path should be valid")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("script should be persisted to %s: %v", path, err)
	}

	// 内存命中。
	if again, err := PrepareAudiobook("persist-book", 3, "第四章", content, false, false); err != nil || !again.Cached || calls.Load() != 1 {
		t.Fatalf("memory hit = %+v %v (calls=%d)", again, err, calls.Load())
	}

	// 模拟重启：清空内存缓存后从磁盘命中，不再消耗 Token。
	ClearAudiobookCache()
	second, err := PrepareAudiobook("persist-book", 3, "第四章", content, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Cached || calls.Load() != 1 || !reflect.DeepEqual(second.Segments, first.Segments) || second.Model != "model-a" {
		t.Fatalf("disk hit after restart = %+v (calls=%d)", second, calls.Load())
	}

	// 清单接口复用任意模型的剧本；prepare 仍要求模型一致（沿用原语义）。
	enableTestCloudAI(t, "model-b")
	ClearAudiobookCache()
	if script, ok := FindCachedAudiobookScript("persist-book", 3, hash); !ok || script.Model != "model-a" || !script.Cached {
		t.Fatalf("FindCachedAudiobookScript = %+v %v", script, ok)
	}
	third, err := PrepareAudiobook("persist-book", 3, "第四章", content, false, false)
	if err != nil || third.Cached || third.Model != "model-b" || calls.Load() != 2 {
		t.Fatalf("model switch should regenerate: %+v %v (calls=%d)", third, err, calls.Load())
	}

	// forceRefresh 跳过所有缓存。
	if _, err := PrepareAudiobook("persist-book", 3, "第四章", content, false, true); err != nil || calls.Load() != 3 {
		t.Fatalf("forceRefresh should call the LLM again (calls=%d, err=%v)", calls.Load(), err)
	}

	// 含前情提要的版本单独存放。
	if _, err := PrepareAudiobook("persist-book", 3, "第四章", content, true, false); err != nil || calls.Load() != 4 {
		t.Fatalf("includeRecap=true is a separate script (calls=%d, err=%v)", calls.Load(), err)
	}
	if p, _ := audiobookScriptPath("persist-book", 3, hash, true); p == path {
		t.Fatal("recap and non-recap scripts must not share a file")
	}

	// 章节内容变化后旧剧本不再命中。
	if _, ok := FindCachedAudiobookScript("persist-book", 3, ContentHash(content+"修订")); ok {
		t.Fatal("edited chapter content must not reuse the old script")
	}
}

func TestPrepareAudiobookChunksLongChapterInOrder(t *testing.T) {
	useTempDataDir(t)
	enableTestCloudAI(t, "chunk-model")
	var mu sync.Mutex
	var prompts []string
	calls := installAudiobookLLMStub(t, func(user string) (string, error) {
		mu.Lock()
		prompts = append(prompts, user)
		mu.Unlock()
		return echoAudiobookScript(user)
	})

	paragraphs := make([]string, 10)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("第%02d段", i) + strings.Repeat("长", 395) + "。" // 400 字
	}
	res, err := PrepareAudiobook("chunk-book", 0, "长章节", strings.Join(paragraphs, "\n"), true, false)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("4000 runes in 1800-rune chunks should take 3 calls, got %d", calls.Load())
	}
	if len(res.Segments) != len(paragraphs) {
		t.Fatalf("segments = %d, want %d", len(res.Segments), len(paragraphs))
	}
	for i, seg := range res.Segments {
		if seg.Text != paragraphs[i] {
			t.Fatalf("segment %d out of order: %.12q", i, seg.Text)
		}
	}
	recapRequests := 0
	for _, p := range prompts {
		if !strings.Contains(p, "不需要前情提要") {
			recapRequests++
		}
		if !strings.Contains(p, "/3 部分") {
			t.Fatalf("chunked prompts should say which part they are: %.80q", p)
		}
	}
	if recapRequests != 1 {
		t.Fatalf("only the first chunk may ask for a recap, got %d", recapRequests)
	}
}

func TestPrepareAudiobookKeepsTextBeyondAILimit(t *testing.T) {
	useTempDataDir(t)
	enableTestCloudAI(t, "limit-model")
	calls := installAudiobookLLMStub(t, echoAudiobookScript)

	paragraphs := make([]string, 80)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("第%02d段", i) + strings.Repeat("长", 395) + "。"
	}
	content := strings.Join(paragraphs, "\n") // 约 3.2 万字，超过 AI 处理上限
	res, err := PrepareAudiobook("limit-book", 0, "超长章节", content, false, false)
	if err != nil {
		t.Fatal(err)
	}
	// 前 74 段（≤3 万字，按行截断）交给 AI，共 19 块；其余 6 段按规则拆成 ≤140 字的片段。
	if calls.Load() != 19 {
		t.Fatalf("LLM calls = %d, want 19", calls.Load())
	}
	var rebuilt strings.Builder
	for _, seg := range res.Segments {
		rebuilt.WriteString(seg.Text)
	}
	if rebuilt.String() != strings.ReplaceAll(content, "\n", "") {
		t.Fatal("text beyond the AI limit must be kept (rule-split), not dropped")
	}
	if len(res.Segments) != 74+6*3 {
		t.Fatalf("segments = %d, want %d", len(res.Segments), 74+6*3)
	}
}

func TestPrepareAudiobookFailsAtomically(t *testing.T) {
	useTempDataDir(t)
	enableTestCloudAI(t, "flaky-model")
	var fail atomic.Bool
	fail.Store(true)
	calls := installAudiobookLLMStub(t, func(user string) (string, error) {
		if fail.Load() && strings.Contains(user, "第 2/3 部分") {
			return "", errors.New("upstream 500")
		}
		return echoAudiobookScript(user)
	})
	paragraphs := make([]string, 10)
	for i := range paragraphs {
		paragraphs[i] = strings.Repeat("段", 399) + "。"
	}
	content := strings.Join(paragraphs, "\n")
	if _, err := PrepareAudiobook("flaky-book", 0, "", content, false, false); err == nil {
		t.Fatal("a failed chunk must fail the whole prepare (caller falls back to rule segments)")
	}
	if _, ok := FindCachedAudiobookScript("flaky-book", 0, ContentHash(content)); ok {
		t.Fatal("partial scripts must not be persisted")
	}
	before := calls.Load()
	fail.Store(false)
	res, err := PrepareAudiobook("flaky-book", 0, "", content, false, false)
	if err != nil || res.Cached || calls.Load() != before+3 {
		t.Fatalf("retry after failure should regenerate: cached=%v err=%v calls=%d", res != nil && res.Cached, err, calls.Load()-before)
	}
}

func TestPrepareAudiobookRequiresAI(t *testing.T) {
	useTempDataDir(t)
	calls := installAudiobookLLMStub(t, echoAudiobookScript)
	if _, err := PrepareAudiobook("no-ai", 0, "", "正文。", false, false); err == nil {
		t.Fatal("prepare without AI configured must fail")
	}
	enableTestCloudAI(t, "m")
	if _, err := PrepareAudiobook("no-ai", 0, "", " \n ", false, false); err == nil {
		t.Fatal("empty chapter must fail")
	}
	if calls.Load() != 0 {
		t.Fatalf("LLM must not be called, got %d", calls.Load())
	}
}

func TestAudiobookScriptStoreKeepsPathsInside(t *testing.T) {
	dir := useTempDataDir(t)
	root := filepath.Join(dir, "audiobook")
	hash := ContentHash("正文")
	script := AudiobookPrepareResult{Source: "ai", Model: "m", Segments: []AudiobookSegment{{Type: "narration", Text: "正文", PauseAfterMs: 300}}}

	for _, id := range []string{"../../etc/passwd", `a\..\..\b`, "a/b", "..", ".", "普通书", "cm1abc_DEF-9.x"} {
		if err := saveAudiobookScript(audiobookScriptFile{ComicID: id, ChapterIndex: 2, ContentHash: hash, Model: "m", Result: script}); err != nil {
			t.Fatalf("save %q: %v", id, err)
		}
		path, ok := audiobookScriptPath(id, 2, hash, false)
		if !ok {
			t.Fatalf("path for %q should be valid", id)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || strings.HasPrefix(rel, "..") || len(strings.Split(filepath.ToSlash(rel), "/")) != 2 {
			t.Fatalf("script for %q escapes the store: %s", id, path)
		}
		got, ok := FindCachedAudiobookScript(id, 2, hash)
		if !ok || !got.Cached || got.Segments[0].Text != "正文" {
			t.Fatalf("lookup %q = %+v %v", id, got, ok)
		}
		if _, ok := FindCachedAudiobookScript(id, 3, hash); ok {
			t.Fatalf("other chapters must miss for %q", id)
		}
	}
	if audiobookComicDirName("cm1abc_DEF-9.x") != "cm1abc_DEF-9.x" {
		t.Fatal("ordinary ids should be used verbatim for readability")
	}

	for _, bad := range []audiobookScriptFile{
		{ComicID: "x", ChapterIndex: 0, ContentHash: "../../evil"},
		{ComicID: "x", ChapterIndex: -1, ContentHash: hash},
	} {
		if err := saveAudiobookScript(bad); err == nil {
			t.Fatalf("invalid key %+v must be rejected", bad)
		}
	}

	// 文件内容与文件名不符（被篡改或哈希碰撞）时视为未命中。
	path, _ := audiobookScriptPath("tampered", 0, hash, false)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	forged, _ := json.Marshal(audiobookScriptFile{ComicID: "someone-else", ChapterIndex: 0, ContentHash: hash, Result: script})
	if err := os.WriteFile(path, forged, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := FindCachedAudiobookScript("tampered", 0, hash); ok {
		t.Fatal("mismatched script content must be ignored")
	}

	if err := DeleteAudiobookScripts("普通书"); err != nil {
		t.Fatal(err)
	}
	if _, ok := FindCachedAudiobookScript("普通书", 2, hash); ok {
		t.Fatal("DeleteAudiobookScripts should remove the book's scripts")
	}
	if err := ClearAudiobookScriptStore(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("ClearAudiobookScriptStore should remove the store")
	}
}

func TestPruneAudiobookScriptsRemovesOldest(t *testing.T) {
	dir := t.TempDir()
	bookDir := filepath.Join(dir, "book")
	if err := os.MkdirAll(bookDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 0; i < 5; i++ {
		p := filepath.Join(bookDir, fmt.Sprintf("%d.json", i))
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		mod := now.Add(-time.Duration(5-i) * time.Hour) // 0 最旧
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(bookDir, "notes.txt")
	_ = os.WriteFile(other, []byte("keep"), 0o644)

	pruneAudiobookScripts(dir, 3)
	for i := 0; i < 5; i++ {
		_, err := os.Stat(filepath.Join(bookDir, fmt.Sprintf("%d.json", i)))
		if exists := err == nil; exists != (i >= 2) {
			t.Fatalf("file %d exists=%v after prune", i, exists)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("non-script files must be left alone")
	}
}
