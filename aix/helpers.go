package aix

import (
	"context"
	"os"
	"strings"
)

// ImagePart represents an image attachment in a message (URL or base64 data).
type ImagePart struct {
	URL      string `json:"url,omitempty"`       // Image URL or data URI (data:image/png;base64,...)
	Data     []byte `json:"data,omitempty"`      // Raw image bytes
	MIMEType string `json:"mime_type,omitempty"` // e.g. "image/png", "image/jpeg", "image/webp"
}

// Tool represents a function/tool declaration that the LLM can invoke.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters,omitempty"` // JSON Schema object (e.g. map[string]any or struct)
}

// ToolCall represents a tool invocation requested by the LLM response.
type ToolCall struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // Raw JSON string of arguments
}

// NewRequest creates a Request with prompt set as the initial user message.
func NewRequest(prompt string) Request {
	return Request{Prompt: prompt}
}

// WithSystem returns a copy of Request with system prompt set.
func (r Request) WithSystem(sys string) Request {
	r.System = sys
	return r
}

// WithTemperature returns a copy of Request with temperature set.
func (r Request) WithTemperature(temp float64) Request {
	r.Temperature = Float64(temp)
	return r
}

// WithMaxTokens returns a copy of Request with max tokens set.
func (r Request) WithMaxTokens(tokens int) Request {
	r.MaxTokens = tokens
	return r
}

// WithJSON returns a copy of Request with JSONMode set to true.
func (r Request) WithJSON() Request {
	r.JSONMode = true
	return r
}

// WithModel returns a copy of Request with model override set.
func (r Request) WithModel(model string) Request {
	r.Model = model
	return r
}

// WithTools returns a copy of Request with tools attached.
func (r Request) WithTools(tools ...Tool) Request {
	r.Tools = append(r.Tools, tools...)
	return r
}

// WithImageURL returns a copy of Request with an image URL attached to the prompt message.
func (r Request) WithImageURL(url string) Request {
	img := ImagePart{URL: url}
	if len(r.Messages) == 0 {
		r.Messages = []Message{{Role: "user", Content: r.Prompt, Images: []ImagePart{img}}}
		r.Prompt = ""
	} else {
		last := len(r.Messages) - 1
		r.Messages[last].Images = append(r.Messages[last].Images, img)
	}
	return r
}

// WithImageData returns a copy of Request with raw image bytes attached to the prompt message.
func (r Request) WithImageData(mimeType string, data []byte) Request {
	img := ImagePart{MIMEType: mimeType, Data: data}
	if len(r.Messages) == 0 {
		r.Messages = []Message{{Role: "user", Content: r.Prompt, Images: []ImagePart{img}}}
		r.Prompt = ""
	} else {
		last := len(r.Messages) - 1
		r.Messages[last].Images = append(r.Messages[last].Images, img)
	}
	return r
}

// WithMessages appends multiple messages to Request.
func (r Request) WithMessages(msgs ...Message) Request {
	if len(r.Prompt) > 0 && len(r.Messages) == 0 {
		r.Messages = append(r.Messages, Message{Role: "user", Content: r.Prompt})
		r.Prompt = ""
	}
	r.Messages = append(r.Messages, msgs...)
	return r
}

// WithUser appends a user message turn to Request.
func (r Request) WithUser(content string) Request {
	return r.WithMessages(Message{Role: "user", Content: content})
}

// WithAssistant appends an assistant message turn to Request.
func (r Request) WithAssistant(content string) Request {
	return r.WithMessages(Message{Role: "assistant", Content: content})
}

// GenerateText generates a text response for prompt in a single line.
func (r *Router) GenerateText(ctx context.Context, prompt string) (string, error) {
	resp, err := r.Generate(ctx, NewRequest(prompt))
	if err != nil {
		return "", err
	}
	return resp.Text, nil
}

// StreamText streams text chunks for prompt into onChunk in a single line.
func (r *Router) StreamText(ctx context.Context, prompt string, onChunk func(string) error) error {
	return r.Stream(ctx, NewRequest(prompt), onChunk)
}

// StreamText streams text chunks using router for prompt into onChunk in a single line.
func StreamText(ctx context.Context, router *Router, prompt string, onChunk func(string) error) error {
	if router == nil {
		return ErrNoProviders
	}
	return router.StreamText(ctx, prompt, onChunk)
}

// GenerateJSON generates a structured JSON response and unmarshals it directly into T using the given Router.
func GenerateJSON[T any](ctx context.Context, router *Router, req Request) (T, error) {
	if router == nil {
		var zero T
		return zero, ErrNoProviders
	}
	req.JSONMode = true
	resp, err := router.Generate(ctx, req)
	if err != nil {
		var zero T
		return zero, err
	}
	return UnmarshalRepaired[T](resp.Text)
}

// GenerateText generates a text response using router for prompt in a single line.
func GenerateText(ctx context.Context, router *Router, prompt string) (string, error) {
	if router == nil {
		return "", ErrNoProviders
	}
	return router.GenerateText(ctx, prompt)
}

// NewRouterFromEnv creates a Router automatically configured with providers found in environment variables.
// Environment variables checked:
// - GEMINI_API_KEY or GEMINI_API_KEYS (Google Gemini)
// - OPENAI_API_KEY or OPENAI_API_KEYS (OpenAI)
// - ANTHROPIC_API_KEY or CLAUDE_API_KEY (Anthropic Claude)
// - GROQ_API_KEY or GROQ_API_KEYS (Groq)
// - DEEPSEEK_API_KEY or DEEPSEEK_API_KEYS (DeepSeek)
func NewRouterFromEnv(opts ...RouterOption) (*Router, error) {
	var envOpts []RouterOption

	addKeys := func(envNames []string, fn func(keys []string) RouterOption) {
		for _, name := range envNames {
			val := strings.TrimSpace(os.Getenv(name))
			if val == "" {
				continue
			}
			parts := strings.Split(val, ",")
			keys := make([]string, 0, len(parts))
			for _, p := range parts {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					keys = append(keys, trimmed)
				}
			}
			if len(keys) > 0 {
				envOpts = append(envOpts, fn(keys))
				break
			}
		}
	}

	addKeys([]string{"GEMINI_API_KEY", "GEMINI_API_KEYS"}, func(keys []string) RouterOption {
		return WithGemini(keys, "gemini-2.5-flash")
	})
	addKeys([]string{"OPENAI_API_KEY", "OPENAI_API_KEYS"}, func(keys []string) RouterOption {
		return WithOpenAI(keys, "gpt-4o-mini")
	})
	addKeys([]string{"ANTHROPIC_API_KEY", "CLAUDE_API_KEY", "CLAUDE_API_KEYS"}, func(keys []string) RouterOption {
		return WithClaude(keys, "claude-3-5-sonnet-latest")
	})
	addKeys([]string{"GROQ_API_KEY", "GROQ_API_KEYS"}, func(keys []string) RouterOption {
		return WithOpenAICompatible("groq", "https://api.groq.com/openai/v1", keys, "llama-3.3-70b-versatile")
	})
	addKeys([]string{"DEEPSEEK_API_KEY", "DEEPSEEK_API_KEYS"}, func(keys []string) RouterOption {
		return WithOpenAICompatible("deepseek", "https://api.deepseek.com/v1", keys, "deepseek-chat")
	})

	if len(envOpts) == 0 {
		return nil, ErrNoKeysFound
	}

	allOpts := append(envOpts, opts...)
	return NewRouter(allOpts...), nil
}
