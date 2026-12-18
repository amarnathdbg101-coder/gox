package aix

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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
		_, _ = fmt.Fprintln(w, `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"hi "}}`)
		_, _ = fmt.Fprintln(w, `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"claude"}}`)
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

func BenchmarkRepairJSON(b *testing.B) {
	broken := "```json\n{\"title\": \"Binary Search\", \"tags\": [\"dsa\", \"tree\",]}\n```"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = RepairJSON(broken)
	}
}
