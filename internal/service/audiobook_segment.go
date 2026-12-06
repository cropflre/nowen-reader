package service

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ============================================================
// 听书文本预处理：章节纯文本抽取 + 规则分段（无 AI 时的兜底剧本）
// ============================================================

var (
	htmlDropBlockRes = func() []*regexp.Regexp {
		tags := []string{"script", "style", "head", "noscript", "template", "svg", "math", "rt", "rp"}
		out := make([]*regexp.Regexp, 0, len(tags))
		for _, tag := range tags {
			out = append(out, regexp.MustCompile(`(?is)<`+tag+`\b[^>]*>.*?</`+tag+`\s*>`))
		}
		return out
	}()
	htmlCommentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlBlockTagRe = regexp.MustCompile(`(?i)<\s*/?\s*(p|div|br|h[1-6]|li|ul|ol|tr|table|blockquote|section|article|header|footer|pre|hr|dd|dt|dl|figure|figcaption|aside|nav|title|body|html)\b[^>]*>`)
	htmlAnyTagRe   = regexp.MustCompile(`<[^>]*>`)
	inlineSpaceRe  = regexp.MustCompile(`[ \t\x{00a0}\x{3000}]+`)
)

// PlainTextFromChapter 把章节内容转为适合朗读的纯文本：EPUB/HTML 按块级元素分段，
// 去掉脚本、样式、注音（rt/rp）与注释；TXT 原样返回（仅统一换行）。
func PlainTextFromChapter(content, mimeType string) string {
	content = strings.ReplaceAll(content, "\uFEFF", "")
	if strings.Contains(strings.ToLower(mimeType), "html") {
		for _, re := range htmlDropBlockRes {
			content = re.ReplaceAllString(content, " ")
		}
		content = htmlCommentRe.ReplaceAllString(content, " ")
		content = htmlBlockTagRe.ReplaceAllString(content, "\n")
		content = htmlAnyTagRe.ReplaceAllString(content, "")
		content = html.UnescapeString(content)
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(inlineSpaceRe.ReplaceAllString(line, " "))
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

const (
	speechPreferredRunes = 65
	speechMaxRunes       = 140

	speechPauseInParagraph = 150
	speechPauseParagraph   = 450
)

const (
	speechSentenceEnders = "。！？!?…"
	speechClosers        = "”’」』）】》\"')"
	speechOpenQuotes     = "“「『\"﹁"
	speechCloseQuotes    = "”」』\"﹂"
)

type speechPiece struct {
	Text         string
	Paragraph    int // 纯文本中非空段落的序号
	ParagraphEnd bool
}

func isSpeechWordBreak(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("，、；：,;:", r)
}

// speechSentenceEnds 返回各句结束位置（rune 下标）。规则与 Flutter 的 splitNovelSpeech 一致：
// 中文句末标点连同其后的引号/括号一起结束一句；英文句点只有后接空白或段尾时才断句。
func speechSentenceEnds(runes []rune) []int {
	var ends []int
	n := len(runes)
	for i := 0; i < n; {
		r := runes[i]
		switch {
		case strings.ContainsRune(speechSentenceEnders, r):
			j := i
			for j < n && strings.ContainsRune(speechSentenceEnders, runes[j]) {
				j++
			}
			for j < n && strings.ContainsRune(speechClosers, runes[j]) {
				j++
			}
			ends = append(ends, j)
			i = j
		case r == '.':
			j := i
			for j < n && runes[j] == '.' {
				j++
			}
			k := j
			for k < n && strings.ContainsRune(speechClosers, runes[k]) {
				k++
			}
			if k == n || unicode.IsSpace(runes[k]) {
				ends = append(ends, k)
				i = k
			} else {
				i = j
			}
		default:
			i++
		}
	}
	return ends
}

// splitSpeechPieces 按段落、句子切分；单句不超过 140 字，短句合并到约 65 字。
func splitSpeechPieces(text string) []speechPiece {
	var pieces []speechPiece
	paragraph := -1
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		para := strings.TrimSpace(inlineSpaceRe.ReplaceAllString(line, " "))
		if para == "" {
			continue
		}
		paragraph++
		runes := []rune(para)
		var parts []string
		emit := func(s []rune) {
			if t := strings.TrimSpace(string(s)); t != "" {
				parts = append(parts, t)
			}
		}
		offset, previousEnd := 0, 0
		for _, end := range append(speechSentenceEnds(runes), len(runes)) {
			if end-offset > speechMaxRunes && previousEnd > offset {
				emit(runes[offset:previousEnd])
				offset = previousEnd
			}
			previousEnd = end
			for end-offset > speechMaxRunes {
				split := offset + speechMaxRunes
				for k := split - 1; k >= offset+speechPreferredRunes; k-- {
					if isSpeechWordBreak(runes[k]) {
						split = k + 1
						break
					}
				}
				emit(runes[offset:split])
				offset = split
			}
			if end-offset < speechPreferredRunes && end != len(runes) {
				continue
			}
			emit(runes[offset:end])
			offset = end
		}
		for i, part := range parts {
			pieces = append(pieces, speechPiece{Text: part, Paragraph: paragraph, ParagraphEnd: i == len(parts)-1})
		}
	}
	return pieces
}

// speechPieceType 整句被引号包裹时视为对白。
func speechPieceType(text string) string {
	first, _ := utf8.DecodeRuneInString(text)
	last, _ := utf8.DecodeLastRuneInString(text)
	if utf8.RuneCountInString(text) >= 2 && strings.ContainsRune(speechOpenQuotes, first) && strings.ContainsRune(speechCloseQuotes, last) {
		return "dialogue"
	}
	return "narration"
}

func speechPiecePause(p speechPiece) int {
	if p.ParagraphEnd {
		return speechPauseParagraph
	}
	return speechPauseInParagraph
}

// SplitSpeechText 规则分段，生成兜底剧本；纯符号片段（如「……」）并入上一段的停顿。
func SplitSpeechText(text string) []AudiobookSegment {
	pieces := splitSpeechPieces(text)
	segments := make([]AudiobookSegment, 0, len(pieces))
	for _, p := range pieces {
		if !hasSpeakableRune(p.Text) {
			if n := len(segments); n > 0 {
				segments[n-1].PauseAfterMs = max(segments[n-1].PauseAfterMs, speechPiecePause(p))
			}
			continue
		}
		segments = append(segments, AudiobookSegment{Type: speechPieceType(p.Text), Text: p.Text, PauseAfterMs: speechPiecePause(p)})
	}
	return segments
}

// truncateRunes 按字符（而非字节）截断，保证结果仍是合法 UTF-8。
func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}

// splitHeadAtLine 把文本在不超过 maxRunes 的最后一个换行处一分为二。
func splitHeadAtLine(text string, maxRunes int) (head, tail string) {
	if utf8.RuneCountInString(text) <= maxRunes {
		return text, ""
	}
	cut := len(truncateRunes(text, maxRunes))
	if nl := strings.LastIndexByte(text[:cut], '\n'); nl > 0 {
		cut = nl
	}
	return strings.TrimRight(text[:cut], "\n"), strings.TrimLeft(text[cut:], "\n")
}

// chunkTextForLLM 把长章节按段落聚合成不超过 maxRunes 的块；超长段落按句子再拆。
func chunkTextForLLM(text string, maxRunes int) []string {
	var chunks []string
	var current strings.Builder
	currentRunes := 0
	flush := func() {
		if s := strings.TrimSpace(current.String()); s != "" {
			chunks = append(chunks, s)
		}
		current.Reset()
		currentRunes = 0
	}
	add := func(line string) {
		n := utf8.RuneCountInString(line)
		if currentRunes > 0 && currentRunes+n+1 > maxRunes {
			flush()
		}
		if currentRunes > 0 {
			current.WriteByte('\n')
			currentRunes++
		}
		current.WriteString(line)
		currentRunes += n
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) <= maxRunes {
			add(line)
			continue
		}
		// 超长段落：逐句加入（add 会在放不下时换块），单句仍超长则硬切。
		runes := []rune(line)
		start := 0
		for _, end := range append(speechSentenceEnds(runes), len(runes)) {
			for end-start > maxRunes {
				add(string(runes[start : start+maxRunes]))
				start += maxRunes
			}
			if end > start {
				add(string(runes[start:end]))
				start = end
			}
		}
	}
	flush()
	return chunks
}
