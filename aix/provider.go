package aix

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Float64 returns a pointer to v (helper for Request.Temperature, including 0.0).
func Float64(v float64) *float64 { return &v }

// Usage reports token consumption returned by an LLM provider.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Message represents a single chat turn.
type Message struct {
	Role    string `json:"role"` // "user", "assistant", or "system"
	Content string `json:"content"`
}

// Request is a provider-agnostic AI generation or streaming request.
type Request struct {
	System      string
	Messages    []Message
	Prompt      string // Shorthand for a single user message if Messages is empty
	Model       string // Optional per-request model override
	MaxTokens   int
	Temperature *float64 // Pointer so 0.0 (deterministic) is distinct from unset
	JSONMode    bool
}

// Response is a normalized AI text response.
type Response struct {
	Text     string
	Provider string
	Model    string
	Usage    Usage
}

// ProviderAdapter abstracts any LLM API (Gemini, OpenAI, Claude, Groq, Ollama, etc.).
type ProviderAdapter interface {
	Name() string
	Generate(ctx context.Context, client *http.Client, apiKey string, req Request) (Response, int, error)
	Stream(ctx context.Context, client *http.Client, apiKey string, req Request, onChunk func(string) error) (int, error)
}

type providerSlot struct {
	adapter ProviderAdapter
	rotator *KeyRotator
}

// Router orchestrates multiple AI providers and API keys with round-robin key rotation,
// rate-limit cooldowns, cross-provider failover, SSE streaming, and IPv4/IPv6 network control.
type Router struct {
	slots        []providerSlot
	client       *http.Client
	streamClient *http.Client
	network      string
	timeout      time.Duration
}

// RouterOption configures a Router.
type RouterOption func(*Router)

// WithNetwork forces "tcp4", "tcp6", or "tcp" (useful on VPS hosts with IPv6 geo-restrictions).
func WithNetwork(network string) RouterOption {
	return func(r *Router) {
		n := strings.ToLower(strings.TrimSpace(network))
		if n == "tcp" || n == "tcp4" || n == "tcp6" {
			r.network = n
		}
	}
}

// WithTimeout sets the non-streaming request timeout (default 35s).
func WithTimeout(d time.Duration) RouterOption {
	return func(r *Router) {
		if d > 0 {
			r.timeout = d
		}
	}
}

// WithGemini registers Google Gemini with one or more API keys.
func WithGemini(keys []string, model string) RouterOption {
	return WithAdapter(NewGeminiAdapter("", model), keys)
}

// WithOpenAI registers OpenAI / ChatGPT with one or more API keys.
func WithOpenAI(keys []string, model string) RouterOption {
	return WithAdapter(NewOpenAIAdapter("openai", "", model), keys)
}

// WithOpenAICompatible registers any OpenAI-compatible API (Groq, DeepSeek, OpenRouter, Together, Ollama, vLLM).
func WithOpenAICompatible(name, baseURL string, keys []string, model string) RouterOption {
	return WithAdapter(NewOpenAIAdapter(name, baseURL, model), keys)
}

// WithClaude registers Anthropic Claude with one or more API keys.
func WithClaude(keys []string, model string) RouterOption {
	return WithAdapter(NewClaudeAdapter("", model), keys)
}

// WithAdapter registers any custom ProviderAdapter with its API keys.
func WithAdapter(adapter ProviderAdapter, keys []string) RouterOption {
	return func(r *Router) {
		if adapter == nil {
			return
		}
		rot := NewKeyRotator(keys)
		if !rot.HasKeys() {
			return
		}
		r.slots = append(r.slots, providerSlot{adapter: adapter, rotator: rot})
	}
}

// NewRouter creates a multi-provider AI Router.
func NewRouter(opts ...RouterOption) *Router {
	r := &Router{
		network: "tcp",
		timeout: 35 * time.Second,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(r)
		}
	}

	dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, r.network, addr)
		},
		ResponseHeaderTimeout: 30 * time.Second,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   25,
		IdleConnTimeout:       90 * time.Second,
	}

	r.client = &http.Client{Timeout: r.timeout, Transport: transport}
	r.streamClient = &http.Client{Transport: transport}
	return r
}

// Generate tries each configured provider and rotates keys on rate limits / auth errors.
func (r *Router) Generate(ctx context.Context, req Request) (Response, error) {
	if len(r.slots) == 0 {
		return Response{}, ErrNoProviders
	}
	normReq, err := normalizeRequest(req)
	if err != nil {
		return Response{}, err
	}

	var lastErr error
	for _, slot := range r.slots {
		attempts := slot.rotator.KeyCount()
		for i := 0; i < attempts; i++ {
			if ctx.Err() != nil {
				return Response{}, ctx.Err()
			}
			key, _ := slot.rotator.Next()
			if key == "" {
				break
			}

			resp, status, callErr := slot.adapter.Generate(ctx, r.client, key, normReq)
			if callErr == nil {
				slot.rotator.MarkSuccess(key)
				return resp, nil
			}
			lastErr = callErr
			applyKeyCooldown(slot.rotator, key, status)
		}
	}
	if lastErr == nil {
		return Response{}, ErrAllKeysExhausted
	}
	return Response{}, lastErr
}

// Stream streams text chunks from the first healthy provider/key into onChunk.
// Once at least one chunk has been emitted, Stream does not fail over to another provider
// so partial outputs are never duplicated.
func (r *Router) Stream(ctx context.Context, req Request, onChunk func(string) error) error {
	if len(r.slots) == 0 {
		return ErrNoProviders
	}
	normReq, err := normalizeRequest(req)
	if err != nil {
		return err
	}

	var lastErr error
	for _, slot := range r.slots {
		attempts := slot.rotator.KeyCount()
		for i := 0; i < attempts; i++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			key, _ := slot.rotator.Next()
			if key == "" {
				break
			}

			emitted := false
			wrapped := func(chunk string) error {
				emitted = true
				if onChunk != nil {
					return onChunk(chunk)
				}
				return nil
			}

			status, callErr := slot.adapter.Stream(ctx, r.streamClient, key, normReq, wrapped)
			if callErr == nil {
				slot.rotator.MarkSuccess(key)
				return nil
			}
			lastErr = callErr
			applyKeyCooldown(slot.rotator, key, status)
			if emitted {
				return callErr
			}
		}
	}
	if lastErr == nil {
		return ErrAllKeysExhausted
	}
	return lastErr
}

func normalizeRequest(req Request) (Request, error) {
	if len(req.Messages) == 0 && strings.TrimSpace(req.Prompt) != "" {
		req.Messages = []Message{{Role: "user", Content: req.Prompt}}
	}
	if len(req.Messages) == 0 {
		return req, ErrEmptyPrompt
	}
	return req, nil
}

func applyKeyCooldown(rot *KeyRotator, key string, status int) {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		rot.MarkRateLimited(key, 24*time.Hour)
	case http.StatusTooManyRequests:
		rot.MarkRateLimited(key, 60*time.Second)
	default:
		if status >= 500 || status == 0 {
			rot.MarkRateLimited(key, 15*time.Second)
		}
	}
}

// ---------------- Gemini Adapter ----------------

type geminiAdapter struct {
	baseURL      string
	defaultModel string
}

// NewGeminiAdapter creates a Google Gemini REST adapter.
func NewGeminiAdapter(baseURL, defaultModel string) ProviderAdapter {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://generativelanguage.googleapis.com/v1beta"
	}
	if strings.TrimSpace(defaultModel) == "" {
		defaultModel = "gemini-2.5-flash"
	}
	return &geminiAdapter{
		baseURL:      strings.TrimRight(baseURL, "/"),
		defaultModel: defaultModel,
	}
}

func (g *geminiAdapter) Name() string { return "gemini" }

func (g *geminiAdapter) buildBody(req Request) ([]byte, string, error) {
	model := g.defaultModel
	if strings.TrimSpace(req.Model) != "" {
		model = req.Model
	}

	contents := make([]map[string]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		role := "user"
		if m.Role == "assistant" || m.Role == "model" {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": []map[string]string{{"text": m.Content}},
		})
	}

	payload := map[string]any{"contents": contents}
	if strings.TrimSpace(req.System) != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]string{{"text": req.System}},
		}
	}
	genCfg := map[string]any{}
	if req.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		genCfg["temperature"] = *req.Temperature
	}
	if req.JSONMode {
		genCfg["responseMimeType"] = "application/json"
	}
	if len(genCfg) > 0 {
		payload["generationConfig"] = genCfg
	}

	raw, err := json.Marshal(payload)
	return raw, model, err
}

func (g *geminiAdapter) Generate(ctx context.Context, client *http.Client, apiKey string, req Request) (Response, int, error) {
	raw, model, err := g.buildBody(req)
	if err != nil {
		return Response{}, 0, err
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent", g.baseURL, model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return Response{}, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return Response{}, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Response{}, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, resp.StatusCode, &ProviderError{Provider: g.Name(), StatusCode: resp.StatusCode, Message: string(body)}
	}

	text, usage := extractGeminiResult(body)
	return Response{Text: text, Provider: g.Name(), Model: model, Usage: usage}, resp.StatusCode, nil
}

func (g *geminiAdapter) Stream(ctx context.Context, client *http.Client, apiKey string, req Request, onChunk func(string) error) (int, error) {
	raw, model, err := g.buildBody(req)
	if err != nil {
		return 0, err
	}

	endpoint := fmt.Sprintf("%s/models/%s:streamGenerateContent?alt=sse", g.baseURL, model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, &ProviderError{Provider: g.Name(), StatusCode: resp.StatusCode, Message: string(body)}
	}

	return resp.StatusCode, readSSELines(resp.Body, func(data []byte) error {
		if txt := extractGeminiText(data); txt != "" && onChunk != nil {
			return onChunk(txt)
		}
		return nil
	})
}

func extractGeminiText(raw []byte) string {
	txt, _ := extractGeminiResult(raw)
	return txt
}

func extractGeminiResult(raw []byte) (string, Usage) {
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Candidates) == 0 {
		return "", Usage{}
	}
	var b strings.Builder
	for _, p := range parsed.Candidates[0].Content.Parts {
		b.WriteString(p.Text)
	}
	return b.String(), Usage{
		PromptTokens:     parsed.UsageMetadata.PromptTokenCount,
		CompletionTokens: parsed.UsageMetadata.CandidatesTokenCount,
		TotalTokens:      parsed.UsageMetadata.TotalTokenCount,
	}
}

// ---------------- OpenAI / Compatible Adapter ----------------

type openAIAdapter struct {
	name         string
	endpoint     string
	defaultModel string
}

// NewOpenAIAdapter creates an adapter for OpenAI or any OpenAI-compatible API
// (Groq, DeepSeek, OpenRouter, Together, Ollama, vLLM).
func NewOpenAIAdapter(name, baseURL, defaultModel string) ProviderAdapter {
	if strings.TrimSpace(name) == "" {
		name = "openai"
	}
	ep := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if ep == "" {
		ep = "https://api.openai.com/v1/chat/completions"
	} else if strings.HasSuffix(ep, "/v1") {
		ep += "/chat/completions"
	}
	if strings.TrimSpace(defaultModel) == "" {
		defaultModel = "gpt-4o-mini"
	}
	return &openAIAdapter{
		name:         name,
		endpoint:     ep,
		defaultModel: defaultModel,
	}
}

func (o *openAIAdapter) Name() string { return o.name }

func (o *openAIAdapter) buildBody(req Request, stream bool) ([]byte, string, error) {
	model := o.defaultModel
	if strings.TrimSpace(req.Model) != "" {
		model = req.Model
	}

	msgs := make([]Message, 0, len(req.Messages)+1)
	if strings.TrimSpace(req.System) != "" {
		msgs = append(msgs, Message{Role: "system", Content: req.System})
	}
	msgs = append(msgs, req.Messages...)

	payload := map[string]any{
		"model":    model,
		"messages": msgs,
		"stream":   stream,
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.JSONMode {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}

	raw, err := json.Marshal(payload)
	return raw, model, err
}

func (o *openAIAdapter) Generate(ctx context.Context, client *http.Client, apiKey string, req Request) (Response, int, error) {
	raw, model, err := o.buildBody(req, false)
	if err != nil {
		return Response{}, 0, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.endpoint, bytes.NewReader(raw))
	if err != nil {
		return Response{}, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return Response{}, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Response{}, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, resp.StatusCode, &ProviderError{Provider: o.name, StatusCode: resp.StatusCode, Message: string(body)}
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage Usage `json:"usage"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Response{}, resp.StatusCode, err
	}
	text := ""
	if len(parsed.Choices) > 0 {
		text = parsed.Choices[0].Message.Content
	}
	return Response{Text: text, Provider: o.name, Model: model, Usage: parsed.Usage}, resp.StatusCode, nil
}

func (o *openAIAdapter) Stream(ctx context.Context, client *http.Client, apiKey string, req Request, onChunk func(string) error) (int, error) {
	raw, _, err := o.buildBody(req, true)
	if err != nil {
		return 0, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.endpoint, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, &ProviderError{Provider: o.name, StatusCode: resp.StatusCode, Message: string(body)}
	}

	return resp.StatusCode, readSSELines(resp.Body, func(data []byte) error {
		if bytes.Equal(data, []byte("[DONE]")) {
			return nil
		}
		var parsed struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(data, &parsed); err == nil && len(parsed.Choices) > 0 {
			if txt := parsed.Choices[0].Delta.Content; txt != "" && onChunk != nil {
				return onChunk(txt)
			}
		}
		return nil
	})
}

// ---------------- Claude (Anthropic) Adapter ----------------

type claudeAdapter struct {
	endpoint     string
	defaultModel string
}

// NewClaudeAdapter creates an Anthropic Messages API adapter.
func NewClaudeAdapter(endpoint, defaultModel string) ProviderAdapter {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "https://api.anthropic.com/v1/messages"
	}
	if strings.TrimSpace(defaultModel) == "" {
		defaultModel = "claude-3-5-sonnet-latest"
	}
	return &claudeAdapter{
		endpoint:     strings.TrimSpace(endpoint),
		defaultModel: defaultModel,
	}
}

func (c *claudeAdapter) Name() string { return "claude" }

func (c *claudeAdapter) buildBody(req Request, stream bool) ([]byte, string, error) {
	model := c.defaultModel
	if strings.TrimSpace(req.Model) != "" {
		model = req.Model
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}

	msgs := make([]Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		msgs = append(msgs, Message{Role: role, Content: m.Content})
	}

	payload := map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"messages":   msgs,
		"stream":     stream,
	}
	if strings.TrimSpace(req.System) != "" {
		payload["system"] = req.System
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}

	raw, err := json.Marshal(payload)
	return raw, model, err
}

func (c *claudeAdapter) Generate(ctx context.Context, client *http.Client, apiKey string, req Request) (Response, int, error) {
	raw, model, err := c.buildBody(req, false)
	if err != nil {
		return Response{}, 0, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(raw))
	if err != nil {
		return Response{}, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := client.Do(httpReq)
	if err != nil {
		return Response{}, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Response{}, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, resp.StatusCode, &ProviderError{Provider: c.Name(), StatusCode: resp.StatusCode, Message: string(body)}
	}

	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Response{}, resp.StatusCode, err
	}
	var b strings.Builder
	for _, block := range parsed.Content {
		if block.Type == "text" {
			b.WriteString(block.Text)
		}
	}
	return Response{
		Text:     b.String(),
		Provider: c.Name(),
		Model:    model,
		Usage: Usage{
			PromptTokens:     parsed.Usage.InputTokens,
			CompletionTokens: parsed.Usage.OutputTokens,
			TotalTokens:      parsed.Usage.InputTokens + parsed.Usage.OutputTokens,
		},
	}, resp.StatusCode, nil
}

func (c *claudeAdapter) Stream(ctx context.Context, client *http.Client, apiKey string, req Request, onChunk func(string) error) (int, error) {
	raw, _, err := c.buildBody(req, true)
	if err != nil {
		return 0, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := client.Do(httpReq)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, &ProviderError{Provider: c.Name(), StatusCode: resp.StatusCode, Message: string(body)}
	}

	return resp.StatusCode, readSSELines(resp.Body, func(data []byte) error {
		var parsed struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
		}
		if err := json.Unmarshal(data, &parsed); err == nil && parsed.Type == "content_block_delta" {
			if txt := parsed.Delta.Text; txt != "" && onChunk != nil {
				return onChunk(txt)
			}
		}
		return nil
	})
}

func readSSELines(r io.Reader, onData func([]byte) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if err := onData([]byte(data)); err != nil {
			return err
		}
	}
	return scanner.Err()
}
