package service

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ============================================================
// Phase 7-1: AI 章节回顾 / 前情提要
// ============================================================

// ChapterRecap AI 生成的前情提要
type ChapterRecap struct {
	Summary         string `json:"summary"`         // 前情提要文本
	KeyCharacters   string `json:"keyCharacters"`   // 关键角色
	LastCliffhanger string `json:"lastCliffhanger"` // 上一章的悬念/未解问题
}

// GenerateChapterRecap 使用 AI 生成前情提要（回顾之前的章节）。
// previousSummaries: 之前各章节的摘要；currentChapterTitle: 当前章节标题
func GenerateChapterRecap(cfg AIConfig, bookTitle string, previousSummaries []string, currentChapterTitle string, targetLang string) (*ChapterRecap, error) {
	if !cfg.EnableCloudAI || cfg.CloudAPIKey == "" {
		return nil, fmt.Errorf("cloud AI not configured")
	}

	langName := "Chinese (简体中文)"
	if targetLang == "en" {
		langName = "English"
	}

	systemPrompt := fmt.Sprintf(`You are a reading companion helping a reader recall what happened before in a novel. Generate a concise "Previously On" recap in %s.

Requirements:
- Write a cohesive 3-5 sentence recap of the story so far, based on the chapter summaries provided
- Highlight the most important plot points, character developments, and unresolved tensions
- End with a brief mention of what to expect or watch for in the upcoming chapter
- Keep it engaging and spoiler-free for future chapters
- Respond ONLY with a valid JSON object

Response format:
{
  "summary": "A cohesive recap of the story so far...",
  "keyCharacters": "Character A (role), Character B (role)",
  "lastCliffhanger": "The last unresolved tension or question"
}`, langName)

	// 构建之前章节的摘要
	var summaryLines []string
	for i, s := range previousSummaries {
		if s != "" {
			summaryLines = append(summaryLines, fmt.Sprintf("Chapter %d: %s", i+1, s))
		}
	}
	if len(summaryLines) == 0 {
		return nil, fmt.Errorf("no previous chapter summaries available")
	}

	// 限制最多使用最近 20 章的摘要
	if len(summaryLines) > 20 {
		summaryLines = summaryLines[len(summaryLines)-20:]
	}

	userPrompt := fmt.Sprintf("Book: %s\nAbout to read: %s\n\nPrevious chapter summaries:\n%s\n\nGenerate a \"Previously On\" recap in %s. Return ONLY a valid JSON object with keys \"summary\", \"keyCharacters\", and \"lastCliffhanger\".",
		bookTitle, currentChapterTitle, strings.Join(summaryLines, "\n"), langName)

	maxTokens := 1200
	if cfg.MaxTokens > maxTokens {
		maxTokens = cfg.MaxTokens
	}

	content, err := CallCloudLLM(cfg, systemPrompt, userPrompt, &LLMCallOptions{
		Scenario:  "chapter_recap",
		MaxTokens: maxTokens,
	})
	if err != nil {
		return nil, err
	}

	return parseChapterRecapResponse(content)
}

func parseChapterRecapResponse(raw string) (*ChapterRecap, error) {
	cleaned := stripThinkTags(raw)
	cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "💭"))
	cleaned = strings.ReplaceAll(cleaned, "```json", "")
	cleaned = strings.ReplaceAll(cleaned, "```JSON", "")
	cleaned = strings.ReplaceAll(cleaned, "```", "")
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return nil, fmt.Errorf("AI returned empty chapter recap")
	}

	if start := strings.Index(cleaned, "{"); start >= 0 {
		if end := strings.LastIndex(cleaned, "}"); end > start {
			jsonStr := cleaned[start : end+1]
			var rawObj map[string]interface{}
			if err := json.Unmarshal([]byte(jsonStr), &rawObj); err == nil {
				recap := extractChapterRecapFromMap(rawObj)
				if !recap.isEmpty() {
					return recap, nil
				}
				return nil, fmt.Errorf("AI returned empty chapter recap JSON")
			}
		}

		// Tolerate truncated JSON output (e.g. cut off mid-string before closing "}").
		if partial := extractChapterRecapFromTruncatedJSON(cleaned[start:]); !partial.isEmpty() {
			return partial, nil
		}
	}

	// Plain prose fallback (ignore bare empty braces/brackets).
	plain := strings.TrimSpace(strings.Trim(cleaned, "{}[]"))
	if plain == "" {
		return nil, fmt.Errorf("AI returned empty chapter recap")
	}
	return &ChapterRecap{
		Summary: cleaned,
	}, nil
}

func (r *ChapterRecap) isEmpty() bool {
	if r == nil {
		return true
	}
	return strings.TrimSpace(r.Summary) == "" &&
		strings.TrimSpace(r.KeyCharacters) == "" &&
		strings.TrimSpace(r.LastCliffhanger) == ""
}

func normalizeRecapJSONKey(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	k = strings.ReplaceAll(k, "_", "")
	k = strings.ReplaceAll(k, "-", "")
	k = strings.ReplaceAll(k, " ", "")
	return k
}

func extractChapterRecapFromMap(m map[string]interface{}) *ChapterRecap {
	// Unwrap nested wrapper objects such as {"recap": {"summary": "..."}} or {"data": {...}}.
	for depth := 0; depth < 2; depth++ {
		unwrapped := false
		for _, wrapperKey := range []string{"recap", "data", "result"} {
			for k, v := range m {
				if normalizeRecapJSONKey(k) == wrapperKey {
					if nested, ok := v.(map[string]interface{}); ok && len(nested) > 0 {
						m = nested
						unwrapped = true
						break
					}
				}
			}
			if unwrapped {
				break
			}
		}
		if !unwrapped {
			break
		}
	}

	normMap := make(map[string]interface{}, len(m))
	for k, v := range m {
		normMap[normalizeRecapJSONKey(k)] = v
	}

	pickValue := func(keys []string) (string, string) {
		for _, key := range keys {
			if v, ok := normMap[key]; ok {
				if text := coerceRecapFieldToString(v); text != "" {
					return text, key
				}
			}
		}
		return "", ""
	}

	summary, summaryKey := pickValue([]string{
		"summary", "recap", "previouslyon", "content", "text",
		"overview", "story", "plot", "前情提要", "摘要", "总结", "简介",
	})
	keyChars, charsKey := pickValue([]string{
		"keycharacters", "characters", "maincharacters", "关键角色", "主要角色", "人物", "角色",
	})
	cliffhanger, cliffKey := pickValue([]string{
		"lastcliffhanger", "cliffhanger", "hook", "unresolvedtension",
		"nextexpectation", "悬念", "未解悬念", "看点", "伏笔",
	})

	// If model invented another unexpected key name for the recap text, pick the longest
	// remaining non-metadata string value rather than returning an empty card.
	if summary == "" {
		ignored := map[string]bool{
			summaryKey: true, charsKey: true, cliffKey: true,
			"success": true, "status": true, "error": true,
			"lang": true, "language": true, "book": true, "title": true,
			"chapter": true, "chaptertitle": true, "chapterindex": true,
		}
		longest := ""
		for k, v := range normMap {
			if ignored[k] {
				continue
			}
			if text := coerceRecapFieldToString(v); len([]rune(text)) > len([]rune(longest)) {
				longest = text
			}
		}
		summary = longest
	}

	return &ChapterRecap{
		Summary:         strings.TrimSpace(summary),
		KeyCharacters:   strings.TrimSpace(keyChars),
		LastCliffhanger: strings.TrimSpace(cliffhanger),
	}
}

func coerceRecapFieldToString(v interface{}) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case []interface{}:
		parts := make([]string, 0, len(val))
		for _, elem := range val {
			switch item := elem.(type) {
			case string:
				if s := strings.TrimSpace(item); s != "" {
					parts = append(parts, s)
				}
			case map[string]interface{}:
				name := coerceRecapFieldToString(item["name"])
				role := coerceRecapFieldToString(item["role"])
				if role == "" {
					role = coerceRecapFieldToString(item["description"])
				}
				switch {
				case name != "" && role != "":
					parts = append(parts, fmt.Sprintf("%s（%s）", name, role))
				case name != "":
					parts = append(parts, name)
				case role != "":
					parts = append(parts, role)
				}
			}
		}
		return strings.Join(parts, "、")
	default:
		return ""
	}
}

func extractChapterRecapFromTruncatedJSON(src string) *ChapterRecap {
	pick := func(keys []string) string {
		for _, key := range keys {
			if v := extractPartialJSONStringField(src, key); v != "" {
				return v
			}
		}
		return ""
	}
	return &ChapterRecap{
		Summary:         pick([]string{"summary", "recap", "previouslyOn", "previously_on", "content", "text", "前情提要"}),
		KeyCharacters:   pick([]string{"keyCharacters", "key_characters", "characters", "关键角色"}),
		LastCliffhanger: pick([]string{"lastCliffhanger", "last_cliffhanger", "cliffhanger", "悬念"}),
	}
}

func extractPartialJSONStringField(src, key string) string {
	lowerSrc := strings.ToLower(src)
	needle := `"` + strings.ToLower(key) + `"`
	searchFrom := 0
	for {
		idx := strings.Index(lowerSrc[searchFrom:], needle)
		if idx < 0 {
			return ""
		}
		pos := searchFrom + idx + len(needle)
		for pos < len(src) && (src[pos] == ' ' || src[pos] == '\t' || src[pos] == '\r' || src[pos] == '\n') {
			pos++
		}
		if pos >= len(src) || src[pos] != ':' {
			searchFrom += idx + len(needle)
			continue
		}
		pos++
		for pos < len(src) && (src[pos] == ' ' || src[pos] == '\t' || src[pos] == '\r' || src[pos] == '\n') {
			pos++
		}
		if pos >= len(src) || src[pos] != '"' {
			searchFrom += idx + len(needle)
			continue
		}
		pos++ // skip opening quote

		var sb strings.Builder
		for pos < len(src) {
			ch := src[pos]
			if ch == '"' {
				break
			}
			if ch == '\\' {
				if pos+1 >= len(src) {
					break
				}
				next := src[pos+1]
				switch next {
				case '"', '\\', '/':
					sb.WriteByte(next)
					pos += 2
				case 'n':
					sb.WriteByte('\n')
					pos += 2
				case 'r':
					sb.WriteByte('\r')
					pos += 2
				case 't':
					sb.WriteByte('\t')
					pos += 2
				case 'u':
					if pos+6 <= len(src) {
						if code, err := strconv.ParseUint(src[pos+2:pos+6], 16, 32); err == nil {
							sb.WriteRune(rune(code))
							pos += 6
							continue
						}
					}
					pos += 2
				default:
					sb.WriteByte(next)
					pos += 2
				}
				continue
			}
			sb.WriteByte(ch)
			pos++
		}
		return strings.TrimSpace(sb.String())
	}
}
