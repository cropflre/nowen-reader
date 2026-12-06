package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseChapterRecapResponseVariants(t *testing.T) {
	tests := []struct {
		name            string
		raw             string
		wantSummarySub  string
		wantCharsSub    string
		wantCliffSub    string
		wantErr         bool
	}{
		{
			name:           "canonical json",
			raw:            `{"summary":"主角出狱后遭遇碰瓷纠纷。","keyCharacters":"陈六合（主角）、苏婉玥","lastCliffhanger":"宝马女车主如何收场？"}`,
			wantSummarySub: "主角出狱后遭遇碰瓷纠纷。",
			wantCharsSub:   "陈六合",
			wantCliffSub:   "宝马女车主",
		},
		{
			name:           "issue57 recap alias key",
			raw:            `{"recap":"镇云监狱里关押着传奇人物陈六合。苏婉玥前来求助。"}`,
			wantSummarySub: "镇云监狱里关押着传奇人物陈六合。",
		},
		{
			name:           "issue57 thinking emoji and truncated json",
			raw:            `💭 {"recap":"镇云监狱里关押着传奇人物陈六合。一次收废品途中，他遇上一场疑似碰瓷的交通纠纷：红色宝马停在街上，女车主慌忙准备`,
			wantSummarySub: "红色宝马停在街上，女车主慌忙准备",
		},
		{
			name:           "think block before fenced json",
			raw:            "<think>先梳理前几章剧情</think>\n```json\n{\"summary\":\"剧情摘要\",\"key_characters\":[\"陈六合\",{\"name\":\"苏婉玥\",\"role\":\"求助者\"}],\"last_cliffhanger\":\"神秘少将的真正目的\"}\n```",
			wantSummarySub: "剧情摘要",
			wantCharsSub:   "陈六合、苏婉玥（求助者）",
			wantCliffSub:   "神秘少将的真正目的",
		},
		{
			name:           "nested recap object wrapper",
			raw:            `{"recap":{"summary":"嵌套摘要内容","keyCharacters":"主角A","lastCliffhanger":"悬念B"}}`,
			wantSummarySub: "嵌套摘要内容",
			wantCharsSub:   "主角A",
			wantCliffSub:   "悬念B",
		},
		{
			name:           "plain prose fallback",
			raw:            "前两章交代了陈六合出狱后的背景与首次冲突。",
			wantSummarySub: "陈六合出狱后的背景",
		},
		{
			name:    "empty object rejected",
			raw:     `{}`,
			wantErr: true,
		},
		{
			name:    "blank summary json rejected",
			raw:     `{"summary":"   ","keyCharacters":"","lastCliffhanger":""}`,
			wantErr: true,
		},
		{
			name:    "whitespace only rejected",
			raw:     "   \n\t  ",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseChapterRecapResponse(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantSummarySub != "" && !strings.Contains(got.Summary, tt.wantSummarySub) {
				t.Fatalf("Summary = %q, want substring %q", got.Summary, tt.wantSummarySub)
			}
			if tt.wantCharsSub != "" && !strings.Contains(got.KeyCharacters, tt.wantCharsSub) {
				t.Fatalf("KeyCharacters = %q, want substring %q", got.KeyCharacters, tt.wantCharsSub)
			}
			if tt.wantCliffSub != "" && !strings.Contains(got.LastCliffhanger, tt.wantCliffSub) {
				t.Fatalf("LastCliffhanger = %q, want substring %q", got.LastCliffhanger, tt.wantCliffSub)
			}
		})
	}
}

func TestGenerateChapterRecapWithReasoningContentAndAliasKey(t *testing.T) {
	var capturedUserPrompt string
	var capturedMaxTokens float64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody struct {
			MaxTokens float64 `json:"max_tokens"`
			Messages  []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		capturedMaxTokens = reqBody.MaxTokens
		for _, m := range reqBody.Messages {
			if m.Role == "user" {
				capturedUserPrompt = m.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		// Simulate an OpenAI-compatible reasoning gateway returning empty content and JSON in reasoning_content.
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","reasoning_content":"{\"recap\":\"镇云监狱里关押着传奇人物陈六合。\"}"}}],"usage":{"prompt_tokens":100,"completion_tokens":40,"total_tokens":140}}`))
	}))
	defer server.Close()

	cfg := AIConfig{
		EnableCloudAI: true,
		CloudProvider: "compatible",
		CloudAPIKey:   "test-key",
		CloudAPIURL:   server.URL + "/v1",
		CloudModel:    "gpt-6.1-terra",
		MaxTokens:     2000,
		MaxRetries:    0,
	}

	recap, err := GenerateChapterRecap(cfg, "都市之最强狂兵", []string{"第一章摘要", "第二章摘要"}, "第0003章 三年", "zh-CN")
	if err != nil {
		t.Fatalf("GenerateChapterRecap failed: %v", err)
	}
	if !strings.Contains(recap.Summary, "镇云监狱里关押着传奇人物陈六合") {
		t.Fatalf("unexpected recap summary: %+v", recap)
	}
	if !strings.Contains(capturedUserPrompt, `"summary"`) || !strings.Contains(capturedUserPrompt, `"keyCharacters"`) {
		t.Fatalf("userPrompt should explicitly name required JSON keys, got: %q", capturedUserPrompt)
	}
	if capturedMaxTokens < 2000 {
		t.Fatalf("expected max_tokens >= 2000 (respecting cfg.MaxTokens), got %v", capturedMaxTokens)
	}
}

func TestCallOpenAICompatibleMultipartAndEmptyErrors(t *testing.T) {
	t.Run("multipart array content", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":[{"type":"text","text":"<think>思考中</think>真实正文"}]}}]}`))
		}))
		defer server.Close()

		got, _, err := callOpenAICompatible(AIConfig{CloudAPIKey: "k", CloudModel: "m"}, server.URL+"/v1", "sys", "usr", 100, 0.3, nil)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got != "真实正文" {
			t.Fatalf("got %q, want %q", got, "真实正文")
		}
	})

	t.Run("empty content and empty reasoning returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","reasoning_content":""}}]}`))
		}))
		defer server.Close()

		if _, _, err := callOpenAICompatible(AIConfig{CloudAPIKey: "k", CloudModel: "m"}, server.URL+"/v1", "sys", "usr", 100, 0.3, nil); err == nil {
			t.Fatal("expected error for completely empty LLM response")
		}
	})
}

func TestCallGeminiSkipsThoughtPart(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"internal thought","thought":true},{"text":"{\"summary\":\"最终摘要\"}"}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":20,"totalTokenCount":30}}`))
	}))
	defer server.Close()

	got, _, err := callGemini(AIConfig{CloudAPIKey: "k", CloudModel: "gemini-2.5-flash"}, server.URL, "sys", "usr", 100, 0.3, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != `{"summary":"最终摘要"}` {
		t.Fatalf("got %q, want final non-thought part", got)
	}
}

func TestSummarizeChapterUTF8TruncationAndNoEmptyCache(t *testing.T) {
	const comicID = "test-issue57-chapter-summary"
	ClearChapterSummaryCache(comicID)
	t.Cleanup(func() { ClearChapterSummaryCache(comicID) })

	var receivedPrompt string
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		var reqBody struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		for _, m := range reqBody.Messages {
			if m.Role == "user" {
				receivedPrompt = m.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if callCount == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"   "}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"<think>整理要点</think>本章讲述了主角重回都市。"}}]}`))
	}))
	defer server.Close()

	cfg := AIConfig{
		EnableCloudAI: true,
		CloudProvider: "compatible",
		CloudAPIKey:   "k",
		CloudAPIURL:   server.URL + "/v1",
		CloudModel:    "m",
		MaxRetries:    0,
	}

	longChinese := strings.Repeat("陈六合重返都市。", 700) // 5600 runes > 4000
	if _, err := SummarizeChapter(cfg, comicID, 0, "第一章", longChinese, "测试书", "zh-CN"); err == nil {
		t.Fatal("expected error when LLM returns empty summary")
	}
	if cached := GetChapterSummaryFromCache(comicID, 0); cached != nil {
		t.Fatalf("empty summary must not be cached, got %+v", cached)
	}
	if !utf8.ValidString(receivedPrompt) {
		t.Fatal("truncated Chinese prompt produced invalid UTF-8")
	}

	got, err := SummarizeChapter(cfg, comicID, 0, "第一章", longChinese, "测试书", "zh-CN")
	if err != nil {
		t.Fatalf("second SummarizeChapter failed: %v", err)
	}
	if got.Summary != "本章讲述了主角重回都市。" {
		t.Fatalf("unexpected cleaned summary: %q", got.Summary)
	}
}
