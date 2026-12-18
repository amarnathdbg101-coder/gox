# aix

Zero-dependency, multi-provider AI/LLM gateway for Go with API key rotation, cross-provider failover, SSE streaming, IPv4/IPv6 network control, and LLM JSON repair (`github.com/amarnathdbg101-coder/gox/aix`).

## The Problem

Integrating AI in production Go backends usually forces pulling heavy provider-specific SDKs and rewriting the same boilerplate:
- Rotating multiple Gemini / OpenAI / Claude / Groq API keys with per-key rate-limit cooldowns.
- Failing over automatically from one provider to another when a quota runs out.
- Parsing SSE streams consistently across Gemini, OpenAI, and Anthropic.
- Repairing malformed/truncated JSON wrapped in markdown fences by LLMs.
- Forcing IPv4 (`tcp4`) on VPS hosts where Google's IPv6 egress hits location restrictions.

## Supported Providers

- **Google Gemini** (`WithGemini`)
- **OpenAI / ChatGPT** (`WithOpenAI`)
- **Any OpenAI-Compatible API** (`WithOpenAICompatible`: Groq, DeepSeek, OpenRouter, Together, Fireworks, Ollama, vLLM)
- **Anthropic Claude** (`WithClaude`)
- **Custom Adapters** (`WithAdapter`)

## Quick Start

```go
router := aix.NewRouter(
    aix.WithNetwork("tcp4"),
    aix.WithGemini([]string{key1, key2}, "gemini-2.5-flash"),
    aix.WithOpenAICompatible("groq", "https://api.groq.com/openai/v1/chat/completions", []string{groqKey}, "llama-3.3-70b-versatile"),
    aix.WithOpenAI([]string{openaiKey}, "gpt-4o-mini"),
    aix.WithClaude([]string{claudeKey}, "claude-3-5-sonnet-latest"),
)

// Automatic key rotation + cross-provider failover
resp, err := router.Generate(ctx, aix.Request{
    System:   "Return concise JSON.",
    Prompt:   "Explain binary search",
    JSONMode: true,
})

// Real-time SSE streaming
err = router.Stream(ctx, aix.Request{Prompt: "Stream a summary"}, func(chunk string) error {
    fmt.Print(chunk)
    return nil
})

// Repair broken LLM JSON output directly into a struct
type Note struct {
    Title string `json:"title"`
}
note, err := aix.UnmarshalRepaired[Note](resp.Text)
```
