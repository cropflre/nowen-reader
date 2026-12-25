package service

import "testing"

func TestNormalizeLangAndPromptName(t *testing.T) {
	cases := []struct {
		in       string
		norm     string
		prompt   string
		google   string
		baidu    string
		deepl    string
	}{
		{"", "zh-CN", "Chinese (简体中文)", "en", "en", ""},
		{"zh", "zh-CN", "Chinese (简体中文)", "zh-CN", "zh", "ZH"},
		{"zh-CN", "zh-CN", "Chinese (简体中文)", "zh-CN", "zh", "ZH"},
		{"zh-TW", "zh-TW", "Traditional Chinese (繁體中文)", "zh-TW", "cht", "ZH-HANT"},
		{"zh_HK", "zh-TW", "Traditional Chinese (繁體中文)", "zh-TW", "cht", "ZH-HANT"},
		{"zh-Hant", "zh-TW", "Traditional Chinese (繁體中文)", "zh-TW", "cht", "ZH-HANT"},
		{"ja", "ja", "Japanese (日本語)", "ja", "jp", "JA"},
		{"ja-JP", "ja", "Japanese (日本語)", "ja", "jp", "JA"},
		{"en", "en", "English", "en", "en", "EN"},
		{"en-US", "en", "English", "en", "en", "EN"},
	}

	for _, tc := range cases {
		if got := NormalizeLang(tc.in); got != tc.norm {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.in, got, tc.norm)
		}
		if got := PromptLanguageName(tc.in); got != tc.prompt {
			t.Errorf("PromptLanguageName(%q) = %q, want %q", tc.in, got, tc.prompt)
		}
		if got := googleTargetLang(tc.in); got != tc.google {
			t.Errorf("googleTargetLang(%q) = %q, want %q", tc.in, got, tc.google)
		}
		if got := baiduTargetLang(tc.in); got != tc.baidu {
			t.Errorf("baiduTargetLang(%q) = %q, want %q", tc.in, got, tc.baidu)
		}
		if tc.deepl != "" {
			if got := deeplTargetLang(tc.in); got != tc.deepl {
				t.Errorf("deeplTargetLang(%q) = %q, want %q", tc.in, got, tc.deepl)
			}
		}
	}
}

func TestTranslateGenreMultiLang(t *testing.T) {
	if got := TranslateGenre("Action, Romance", "zh-CN"); got != "动作, 恋爱" {
		t.Errorf("zh-CN genre = %q", got)
	}
	if got := TranslateGenre("Action, Romance", "zh-TW"); got != "動作, 戀愛" {
		t.Errorf("zh-TW genre = %q", got)
	}
	if got := TranslateGenre("Action, Romance", "ja"); got != "アクション, 恋愛" {
		t.Errorf("ja genre = %q", got)
	}
	if got := TranslateGenre("Action, Romance", "en"); got != "Action, Romance" {
		t.Errorf("en genre = %q", got)
	}
}

func TestPickLangValue(t *testing.T) {
	m := map[string]string{
		"zh":    "简体简介",
		"zh-hk": "繁體簡介",
		"ja":    "日本語あらすじ",
		"en":    "English description",
	}
	if got := pickLangValue(m, "zh-CN"); got != "简体简介" {
		t.Errorf("zh-CN pick = %q", got)
	}
	if got := pickLangValue(m, "zh-TW"); got != "繁體簡介" {
		t.Errorf("zh-TW pick = %q", got)
	}
	if got := pickLangValue(m, "ja"); got != "日本語あらすじ" {
		t.Errorf("ja pick = %q", got)
	}
	if got := pickLangValue(m, "en"); got != "English description" {
		t.Errorf("en pick = %q", got)
	}
}
