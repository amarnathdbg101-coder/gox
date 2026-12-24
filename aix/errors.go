package aix

import (
	"errors"
	"fmt"
)

var (
	// ErrNoProviders indicates no AI providers or API keys were configured on the Router.
	ErrNoProviders = errors.New("aix: no providers configured")
	// ErrAllKeysExhausted indicates all configured API keys for a provider are currently in cooldown.
	ErrAllKeysExhausted = errors.New("aix: all api keys exhausted or in cooldown")
	// ErrEmptyPrompt indicates a request had no messages or prompt content.
	ErrEmptyPrompt = errors.New("aix: empty prompt or messages")
	// ErrInvalidJSON indicates the LLM output could not be repaired into valid JSON.
	ErrInvalidJSON = errors.New("aix: unable to repair output into valid JSON")
	// ErrNoKeysFound indicates NewRouterFromEnv found no API keys in environment variables.
	ErrNoKeysFound = errors.New("aix: no provider API keys found in environment variables")
)

// ProviderError represents an upstream HTTP or API error returned by an AI provider.
type ProviderError struct {
	Provider   string
	StatusCode int
	Message    string
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("aix: provider %s returned status %d: %s", e.Provider, e.StatusCode, e.Message)
}
