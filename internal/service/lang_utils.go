package service

import "strings"

// NormalizeLang 将各类语言标签规范化为系统支持的 4 种标准代码之一：
// "zh-CN"（简体中文）、"zh-TW"（繁體中文）、"ja"（日本語）、"en"（English）。
func NormalizeLang(lang string) string {
	lower := strings.ToLower(strings.TrimSpace(lang))
	lower = strings.ReplaceAll(lower, "_", "-")
	switch {
	case lower == "":
		return "zh-CN"
	case lower == "zh-tw" || lower == "zh-hk" || lower == "zh-mo" || strings.Contains(lower, "hant"):
		return "zh-TW"
	case lower == "ja" || strings.HasPrefix(lower, "ja-") || lower == "jp":
		return "ja"
	case lower == "en" || strings.HasPrefix(lower, "en-"):
		return "en"
	case lower == "zh" || strings.HasPrefix(lower, "zh-"):
		return "zh-CN"
	default:
		return "zh-CN"
	}
}

// IsTraditionalChinese 判断语言标签是否为繁体中文。
func IsTraditionalChinese(lang string) bool {
	return NormalizeLang(lang) == "zh-TW"
}

// IsJapanese 判断语言标签是否为日语。
func IsJapanese(lang string) bool {
	return NormalizeLang(lang) == "ja"
}

// IsEnglish 判断语言标签是否为英语。
func IsEnglish(lang string) bool {
	return NormalizeLang(lang) == "en"
}

// PromptLanguageName 返回用于 AI Prompt 的目标语言名称。
func PromptLanguageName(targetLang string) string {
	switch NormalizeLang(targetLang) {
	case "zh-TW":
		return "Traditional Chinese (繁體中文)"
	case "ja":
		return "Japanese (日本語)"
	case "en":
		return "English"
	default:
		return "Chinese (简体中文)"
	}
}
