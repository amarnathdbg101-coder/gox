package aix

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestKeyRotatorRotationAndCooldown(t *testing.T) {
	now := time.Now()
	rot := NewKeyRotator([]string{"k1", "k2", "k1", ""})
	rot.nowFn = func() time.Time { return now }

	if rot.KeyCount() != 2 {
		t.Fatalf("expected 2 unique keys, got %d", rot.KeyCount())
	}
	k, err := rot.Next()
	if err != nil || k != "k1" {
		t.Fatalf("expected k1, got %q err=%v", k, err)
	}
	rot.MarkRateLimited("k1", 30*time.Second)

	k, err = rot.Next()
	if err != nil || k != "k2" {
		t.Fatalf("expected k2 while k1 in cooldown, got %q err=%v", k, err)
	}

	rot.MarkRateLimited("k2", 10*time.Second)
	k, err = rot.Next()
	if err != ErrAllKeysExhausted || k != "k2" {
		t.Fatalf("expected ErrAllKeysExhausted with earliest key k2, got %q err=%v", k, err)
	}

	now = now.Add(15 * time.Second)
	k, err = rot.Next()
	if err != nil || k != "k2" {
		t.Fatalf("expected k2 recovered after 15s, got %q err=%v", k, err)
	}
}

func TestRouterMultiProviderFailoverAndStream(t *testing.T) {
	var geminiCalls atomic.Int32
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		geminiCalls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"quota exceeded"}`))
	}))
	defer geminiSrv.Close()

	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer oa-key-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello from openai"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
	}))
	defer openaiSrv.Close()

	claudeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hi \"}}\n\n")
		_, _ = io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"claude\"}}\n\n")
	}))
	defer claudeSrv.Close()

	// Gemini fails with 429 on both keys -> Router automatically fails over to OpenAI-compatible server.
	router := NewRouter(
		WithNetwork("tcp4"),
		WithAdapter(NewGeminiAdapter(geminiSrv.URL, "gemini-2.5-flash"), []string{"g-key-1", "g-key-2"}),
		WithAdapter(NewOpenAIAdapter("groq", openaiSrv.URL, "llama-3.3-70b"), []string{"oa-key-1"}),
	)

	resp, err := router.Generate(context.Background(), Request{Prompt: "say hi", Temperature: Float64(0)})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if geminiCalls.Load() != 2 || resp.Provider != "groq" || resp.Text != "hello from openai" || resp.Usage.TotalTokens != 15 {
		t.Fatalf("unexpected failover response: calls=%d resp=%+v", geminiCalls.Load(), resp)
	}

	// Verify Claude SSE streaming.
	claudeRouter := NewRouter(WithAdapter(NewClaudeAdapter(claudeSrv.URL, "claude-3-5-sonnet-latest"), []string{"cl-key"}))
	var streamed strings.Builder
	err = claudeRouter.Stream(context.Background(), Request{Prompt: "stream"}, func(chunk string) error {
		streamed.WriteString(chunk)
		return nil
	})
	if err != nil || streamed.String() != "hi claude" {
		t.Fatalf("Stream() = %q, err=%v", streamed.String(), err)
	}
}

func TestFluentRequestAndHelpers(t *testing.T) {
	req := NewRequest("Explain binary search").
		WithSystem("Be concise").
		WithTemperature(0.2).
		WithMaxTokens(150).
		WithJSON().
		WithModel("gpt-4o").
		WithTools(Tool{Name: "get_weather", Description: "Fetch weather"}).
		WithImageURL("https://example.com/image.png").
		WithImageData("image/png", []byte("fake-bytes"))

	if req.System != "Be concise" || *req.Temperature != 0.2 || req.MaxTokens != 150 || !req.JSONMode || req.Model != "gpt-4o" {
		t.Fatalf("fluent builder fields mismatch: %+v", req)
	}
	if len(req.Tools) != 1 || req.Tools[0].Name != "get_weather" {
		t.Fatalf("expected tool get_weather, got %+v", req.Tools)
	}
	if len(req.Messages) != 1 || len(req.Messages[0].Images) != 2 {
		t.Fatalf("expected 2 images attached to message, got %+v", req.Messages)
	}
}

func TestGenerateTextAndGenerateJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"count\": 42, \"name\": \"Go\"}"}}]}`))
	}))
	defer srv.Close()

	router := NewRouter(WithAdapter(NewOpenAIAdapter("openai", srv.URL, "gpt-4o-mini"), []string{"k1"}))

	// Test GenerateText
	txt, err := GenerateText(context.Background(), router, "Count items")
	if err != nil || !strings.Contains(txt, "42") {
		t.Fatalf("GenerateText failed: txt=%q err=%v", txt, err)
	}

	// Test GenerateJSON[T]
	type stats struct {
		Count int    `json:"count"`
		Name  string `json:"name"`
	}
	data, err := GenerateJSON[stats](context.Background(), router, NewRequest("Get stats"))
	if err != nil || data.Count != 42 || data.Name != "Go" {
		t.Fatalf("GenerateJSON failed: data=%+v err=%v", data, err)
	}
}

func TestNewRouterFromEnv(t *testing.T) {
	_ = os.Unsetenv("OPENAI_API_KEY")
	_ = os.Unsetenv("GEMINI_API_KEY")

	_, err := NewRouterFromEnv()
	if err != ErrNoKeysFound {
		t.Fatalf("expected ErrNoKeysFound when env empty, got %v", err)
	}

	_ = os.Setenv("OPENAI_API_KEY", "sk-test-1,sk-test-2")
	defer os.Unsetenv("OPENAI_API_KEY")

	r, err := NewRouterFromEnv()
	if err != nil || r == nil {
		t.Fatalf("NewRouterFromEnv failed: err=%v", err)
	}
	if len(r.slots) != 1 {
		t.Fatalf("expected 1 slot, got %d", len(r.slots))
	}
}

func TestVisionAndToolsIntegration(t *testing.T) {
	// 1. OpenAI Function Calling & Vision
	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodyStr := string(body)

		if !strings.Contains(bodyStr, `"image_url"`) || !strings.Contains(bodyStr, `"get_weather"`) {
			t.Errorf("openai request missing vision or tools: %s", bodyStr)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices": [{
				"message": {
					"content": "",
					"tool_calls": [{
						"id": "call_123",
						"function": {
							"name": "get_weather",
							"arguments": "{\"location\":\"Delhi\"}"
						}
					}]
				}
			}]
		}`))
	}))
	defer openaiSrv.Close()

	r := NewRouter(WithAdapter(NewOpenAIAdapter("openai", openaiSrv.URL, "gpt-4o"), []string{"k1"}))
	req := NewRequest("What's the weather in this photo?").
		WithTools(Tool{Name: "get_weather", Description: "Get weather for location"}).
		WithImageData("image/png", []byte("fake-image"))

	resp, err := r.Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("Generate vision+tools error = %v", err)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "get_weather" || !strings.Contains(resp.ToolCalls[0].Arguments, "Delhi") {
		t.Fatalf("unexpected tool call result: %+v", resp.ToolCalls)
	}
}

func TestCustomHTTPClient(t *testing.T) {
	customClient := &http.Client{Timeout: 5 * time.Second}
	r := NewRouter(WithHTTPClient(customClient))

	if r.client != customClient || r.streamClient != customClient {
		t.Fatalf("WithHTTPClient failed to set custom client")
	}
}

func TestRepairJSONAndUnmarshal(t *testing.T) {
	broken := "Here is the JSON:\n```json\n{\"title\": \"Binary Search\", \"tags\": [\"dsa\", \"tree\",],\n```"
	type item struct {
		Title string   `json:"title"`
		Tags  []string `json:"tags"`
	}
	got, err := UnmarshalRepaired[item](broken)
	if err != nil {
		t.Fatalf("UnmarshalRepaired() error = %v", err)
	}
	if got.Title != "Binary Search" || len(got.Tags) != 2 {
		t.Fatalf("unexpected repaired struct: %+v", got)
	}

	// Trailing prose after root JSON object should also be stripped cleanly.
	withTrailingProse := `Sure! {"title": "OS", "tags": ["kernel"]} Hope that helps!`
	got2, err := UnmarshalRepaired[item](withTrailingProse)
	if err != nil || got2.Title != "OS" {
		t.Fatalf("trailing prose repair failed: got=%+v err=%v", got2, err)
	}

	// Unescaped raw newlines inside JSON string values should be escaped cleanly.
	withRawNewline := "{\"title\": \"Line1\nLine2\", \"tags\": [\"a\"]}"
	got3, err := UnmarshalRepaired[item](withRawNewline)
	if err != nil || got3.Title != "Line1\nLine2" {
		t.Fatalf("raw newline repair failed: got=%+v err=%v", got3, err)
	}
}

func TestRepairJSONWithJSComments(t *testing.T) {
	jsonWithComments := "{\n// user comment\n\"title\": \"Linux Kernel\", /* inline comment */\n\"tags\": [\"os\", \"c\",],\n}"
	type item struct {
		Title string   `json:"title"`
		Tags  []string `json:"tags"`
	}
	got, err := UnmarshalRepaired[item](jsonWithComments)
	if err != nil || got.Title != "Linux Kernel" || len(got.Tags) != 2 {
		t.Fatalf("failed to repair JSON with comments: got=%+v err=%v", got, err)
	}
}

func TestMultiTurnAndStreamText(t *testing.T) {
	req := NewRequest("Initial prompt").
		WithUser("Hello").
		WithAssistant("Hi there").
		WithUser("How are you?")

	if len(req.Messages) != 4 {
		t.Fatalf("expected 4 messages, got %d", len(req.Messages))
	}
}

func TestEmptyRequestValidation(t *testing.T) {
	router := NewRouter(WithGemini([]string{"k1"}, "model"))
	_, err := router.Generate(context.Background(), Request{Prompt: "   "})
	if err != ErrEmptyPrompt {
		t.Fatalf("expected ErrEmptyPrompt for whitespace prompt, got %v", err)
	}
}

func BenchmarkRepairJSON(b *testing.B) {
	broken := "```json\n{\"title\": \"Binary Search\", \"tags\": [\"dsa\", \"tree\",]}\n```"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = RepairJSON(broken)
	}
}
