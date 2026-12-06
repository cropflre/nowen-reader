package service

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPlainTextFromChapterHTML(t *testing.T) {
	bom := string(rune(0xFEFF))
	html := bom + `<html><head><title>页眉标题</title><style>p{color:red}</style></head><body>
<!-- 广告注释 -->
<h1>第一章　风起</h1>
<p>第一段&amp;测试</p><p>漢<ruby>字<rt>zi</rt><rp>(</rp></ruby></p>
<script>alert("不要朗读")</script><noscript>启用脚本</noscript>
<div>第二段&nbsp;&nbsp;结束<br/>换行后</div>
<svg><text>图形文字</text></svg>
</body></html>`
	got := PlainTextFromChapter(html, "application/xhtml+xml")
	want := "第一章 风起\n第一段&测试\n漢字\n第二段 结束\n换行后"
	if got != want {
		t.Fatalf("PlainTextFromChapter(html) =\n%q\nwant\n%q", got, want)
	}
}

func TestPlainTextFromChapterText(t *testing.T) {
	bom := string(rune(0xFEFF))
	got := PlainTextFromChapter(bom+"  第一行  \r\n\r\n\t第二行\r第三行<b>不是标签</b>\n", "text/plain")
	if got != "第一行\n第二行\n第三行<b>不是标签</b>" {
		t.Fatalf("PlainTextFromChapter(txt) = %q", got)
	}
}

func TestSplitSpeechTextRules(t *testing.T) {
	text := "第一章 风起\n“你来了。”\n……\n他点点头。她笑了。"
	segs := SplitSpeechText(text)
	if len(segs) != 3 {
		t.Fatalf("expected 3 segments, got %d: %+v", len(segs), segs)
	}
	if segs[0].Text != "第一章 风起" || segs[0].Type != "narration" || segs[0].PauseAfterMs != speechPauseParagraph {
		t.Fatalf("segment 0 = %+v", segs[0])
	}
	if segs[1].Text != "“你来了。”" || segs[1].Type != "dialogue" {
		t.Fatalf("quoted paragraph should be dialogue: %+v", segs[1])
	}
	// 「……」独立成段时不朗读，只并入上一段的停顿。
	if segs[1].PauseAfterMs != speechPauseParagraph {
		t.Fatalf("punctuation-only paragraph should merge into the previous pause: %+v", segs[1])
	}
	// 短句合并为一段。
	if segs[2].Text != "他点点头。她笑了。" {
		t.Fatalf("short sentences should be merged: %+v", segs[2])
	}
	for _, s := range segs {
		if s.Gender != "" || s.Emotion != "" || s.Speaker != "" {
			t.Fatalf("rule-based segments carry no casting metadata: %+v", s)
		}
	}
	if got := SplitSpeechText("  \n……\n"); len(got) != 0 {
		t.Fatalf("unspeakable text should produce no segments, got %+v", got)
	}
}

func TestSplitSpeechTextLongParagraphs(t *testing.T) {
	sentence := strings.Repeat("字", 40) + "。"
	paragraph := strings.Repeat(sentence, 8) // 328 字，8 句
	run := strings.Repeat("无", 400)          // 无标点长串
	english := "This is a sentence. Another one follows! And Mr. Smith arrived at 3.14 o'clock? Yes."
	segs := SplitSpeechText(paragraph + "\n" + run + "\n" + english)

	var rebuilt [3]strings.Builder
	para := 0
	for i, s := range segs {
		n := utf8.RuneCountInString(s.Text)
		if n == 0 || n > speechMaxRunes {
			t.Fatalf("segment %d has %d runes", i, n)
		}
		rebuilt[para].WriteString(s.Text)
		if s.PauseAfterMs == speechPauseParagraph {
			para++
		} else if s.PauseAfterMs != speechPauseInParagraph {
			t.Fatalf("unexpected pause %d", s.PauseAfterMs)
		}
	}
	if para != 3 {
		t.Fatalf("expected 3 paragraph ends, got %d", para)
	}
	if rebuilt[0].String() != paragraph || rebuilt[1].String() != run {
		t.Fatal("splitting must not drop or reorder text")
	}
	// 英文句点只有后接空白才断句（3.14 不会被拆开）。
	if !strings.Contains(rebuilt[2].String(), "3.14") {
		t.Fatalf("decimal number was split: %q", rebuilt[2].String())
	}
}

func TestSpeechSentenceEnds(t *testing.T) {
	runes := []rune("他说：“走吧！”然后……离开了。End. 3.5")
	ends := speechSentenceEnds(runes)
	var parts []string
	start := 0
	for _, e := range ends {
		parts = append(parts, string(runes[start:e]))
		start = e
	}
	want := []string{"他说：“走吧！”", "然后……", "离开了。", "End."}
	if strings.Join(parts, "|") != strings.Join(want, "|") {
		t.Fatalf("sentences = %q, want %q", parts, want)
	}
}

func TestTruncateRunesAndSplitHead(t *testing.T) {
	if truncateRunes("你好世界", 2) != "你好" || truncateRunes("你好", 5) != "你好" || truncateRunes("你好", 0) != "" {
		t.Fatal("truncateRunes must count characters, not bytes")
	}
	head, tail := splitHeadAtLine("第一段\n第二段\n第三段", 9)
	if head != "第一段\n第二段" || tail != "第三段" {
		t.Fatalf("splitHeadAtLine = %q | %q", head, tail)
	}
	head, tail = splitHeadAtLine("短文本", 10)
	if head != "短文本" || tail != "" {
		t.Fatalf("short text should not split: %q | %q", head, tail)
	}
	head, tail = splitHeadAtLine(strings.Repeat("无", 12), 5) // 没有换行时硬切且不破坏 UTF-8
	if head != strings.Repeat("无", 5) || tail != strings.Repeat("无", 7) {
		t.Fatalf("hard split = %q | %q", head, tail)
	}
}

func TestChunkTextForLLM(t *testing.T) {
	paragraphs := []string{
		strings.Repeat("甲", 30),
		strings.Repeat("乙", 30),
		strings.Repeat("丙", 30),
		strings.Repeat("长句。", 30), // 90 字的段落需要按句拆分
		strings.Repeat("无", 130),  // 无标点：硬切
	}
	chunks := chunkTextForLLM(strings.Join(paragraphs, "\n\n"), 64)
	var joined strings.Builder
	for i, c := range chunks {
		if n := utf8.RuneCountInString(c); n == 0 || n > 64 {
			t.Fatalf("chunk %d has %d runes", i, n)
		}
		joined.WriteString(strings.ReplaceAll(c, "\n", ""))
	}
	if joined.String() != strings.Join(paragraphs, "") {
		t.Fatal("chunking must preserve every character in order")
	}
	if !strings.HasPrefix(chunks[0], paragraphs[0]+"\n"+paragraphs[1]) {
		t.Fatalf("short paragraphs should be grouped: %q", chunks[0])
	}
	if got := chunkTextForLLM(" \n\n ", 64); len(got) != 0 {
		t.Fatalf("blank text should produce no chunks, got %q", got)
	}
}
