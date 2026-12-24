# aix

Zero-dependency, high-performance, multi-provider AI/LLM gateway for Go with API key rotation, cross-provider failover, vision/multi-modal support, function calling/tools, SSE streaming, IPv4/IPv6 network control, and high-speed LLM JSON repair (`github.com/amarnathdbg101-coder/gox/aix`).

## Features

- **Zero Heavy SDK Dependencies**: Pure standard library implementation (`net/http`, `encoding/json`, `sync`).
- **High Performance & Low Allocations**: Optimized memory buffer pooling (`sync.Pool`) for JSON repairing and SSE streaming scanners.
- **Auto-Config from Environment**: `NewRouterFromEnv()` automatically loads keys from `OPENAI_API_KEY`, `GEMINI_API_KEY`, `ANTHROPIC_API_KEY`, `GROQ_API_KEY`, and `DEEPSEEK_API_KEY`.
- **1-Line Ergonomic Helpers**: `GenerateText(ctx, router, prompt)` and `GenerateJSON[T](ctx, router, req)` for immediate typed output.
- **Fluent Request Builder**: `NewRequest("prompt").WithSystem("...").WithTemperature(0.2).WithTools(...).WithImageURL(...)`.
- **Multi-Modal / Vision Support**: Attach images via URL or raw bytes across Gemini, OpenAI/Groq, and Claude.
- **Function Calling / Structured Tools**: Declare tools in `Request` and receive parsed `ToolCalls` in `Response`.
- **API Key Rotation & Rate-limit Cooldowns**: Round-robin key rotation with per-key cooldowns on 429/401/403/5xx errors.
- **Cross-Provider Failover**: Fail over seamlessly across Google Gemini, OpenAI, Groq, DeepSeek, and Anthropic.
- **Custom Network & Proxy Control**: Force IPv4 (`tcp4`), custom timeouts, or inject a custom `*http.Client` via `WithHTTPClient()`.

## Supported Providers

- **Google Gemini** (`WithGemini`)
- **OpenAI / ChatGPT** (`WithOpenAI`)
- **OpenAI-Compatible APIs** (`WithOpenAICompatible`: Groq, DeepSeek, OpenRouter, Together, Fireworks, Ollama, vLLM)
- **Anthropic Claude** (`WithClaude`)
- **Custom Adapters** (`WithAdapter`)

## Quick Start

### 1. Auto-Config from Environment Variables
```go
// Reads OPENAI_API_KEY, GEMINI_API_KEY, ANTHROPIC_API_KEY, GROQ_API_KEY, DEEPSEEK_API_KEY
router, err := aix.NewRouterFromEnv(aix.WithNetwork("tcp4"))

// 1-line Text Generation
txt, err := aix.GenerateText(ctx, router, "Explain binary search in 1 sentence")

// 1-line Typed JSON Generation
type UserProfile struct {
    Name string   `json:"name"`
    Skills []string `json:"skills"`
}
profile, err := aix.GenerateJSON[UserProfile](ctx, router, aix.NewRequest("Extract user skills from bio"))
```

### 2. Manual Router Setup with Multi-Provider Failover
```go
router := aix.NewRouter(
    aix.WithGemini([]string{geminiKey1, geminiKey2}, "gemini-2.5-flash"),
    aix.WithOpenAICompatible("groq", "https://api.groq.com/openai/v1", []string{groqKey}, "llama-3.3-70b-versatile"),
    aix.WithOpenAI([]string{openaiKey}, "gpt-4o-mini"),
    aix.WithClaude([]string{claudeKey}, "claude-3-5-sonnet-latest"),
)
```

### 3. Fluent Request Builder, Vision & Function Calling
```go
// Multi-modal Vision Request
req := aix.NewRequest("What is inside this image?").
    WithSystem("Be concise and precise.").
    WithTemperature(0.2).
    WithImageURL("https://example.com/sample.png")

resp, err := router.Generate(ctx, req)

// Function Calling / Structured Tools
toolReq := aix.NewRequest("What is the weather in Tokyo?").
    WithTools(aix.Tool{
        Name:        "get_weather",
        Description: "Fetch weather info for a given city",
        Parameters: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "location": map[string]string{"type": "string"},
            },
            "required": []string{"location"},
        },
    })

resp, err = router.Generate(ctx, toolReq)
for _, call := range resp.ToolCalls {
    fmt.Printf("Tool invoked: %s(%s)\n", call.Name, call.Arguments)
}
```

### 4. Real-time SSE Streaming
```go
err := router.Stream(ctx, aix.NewRequest("Stream a summary of AI history"), func(chunk string) error {
    fmt.Print(chunk)
    return nil
})
```

### 5. High-Speed LLM JSON Repair
```go
// Repairs broken JSON, unclosed quotes/brackets, trailing commas, and markdown fences
type Item struct {
    Title string `json:"title"`
}
item, err := aix.UnmarshalRepaired[Item](rawLLMOutput)
```
