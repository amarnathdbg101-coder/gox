package flagx

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// Operator defines a rule matching condition on an EvalContext attribute.
type Operator string

const (
	OpEquals    Operator = "eq"
	OpNotEquals Operator = "neq"
	OpIn        Operator = "in"
	OpNotIn     Operator = "not_in"
	OpContains  Operator = "contains"
)

// Rule targets specific users/attributes before percentage rollout is evaluated.
type Rule struct {
	Attribute string   `json:"attribute"`
	Op        Operator `json:"op"`
	Values    []string `json:"values"`
	Serve     bool     `json:"serve"`
	Variant   string   `json:"variant,omitempty"`
}

// VariantSplit defines a weighted A/B/n variant for multi-variant experiments.
type VariantSplit struct {
	Name   string `json:"name"`
	Weight int    `json:"weight"` // percentage weight (0-100)
}

// Flag configures a single feature flag or A/B experiment.
type Flag struct {
	Key            string         `json:"key"`
	Enabled        bool           `json:"enabled"`
	RolloutPercent int            `json:"rollout_percent"` // 0..100 (0 with Enabled=true serves 0%; 100 serves all)
	Rules          []Rule         `json:"rules,omitempty"`
	Variants       []VariantSplit `json:"variants,omitempty"`
	DefaultVariant string         `json:"default_variant,omitempty"`
}

// EvalContext carries the subject's UserID (for deterministic bucketing) and attributes.
type EvalContext struct {
	UserID     string
	Attributes map[string]string
}

// Engine evaluates feature flags and A/B variants in-memory with hot-reload support.
type Engine struct {
	mu    sync.RWMutex
	flags map[string]Flag
}

// NewEngine creates an empty feature flag Engine.
func NewEngine() *Engine {
	return &Engine{
		flags: make(map[string]Flag),
	}
}

// Set inserts or updates a Flag definition.
func (e *Engine) Set(flag Flag) {
	if flag.Key == "" {
		return
	}
	if flag.RolloutPercent < 0 {
		flag.RolloutPercent = 0
	} else if flag.RolloutPercent > 100 {
		flag.RolloutPercent = 100
	}

	e.mu.Lock()
	e.flags[flag.Key] = flag
	e.mu.Unlock()
}

// Get retrieves a Flag definition by key.
func (e *Engine) Get(key string) (Flag, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	f, ok := e.flags[key]
	return f, ok
}

// AllFlags returns a slice of all active Flag definitions.
func (e *Engine) AllFlags() []Flag {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Flag, 0, len(e.flags))
	for _, f := range e.flags {
		out = append(out, f)
	}
	return out
}

// Delete removes a flag by key.
func (e *Engine) Delete(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.flags[key]; !ok {
		return false
	}
	delete(e.flags, key)
	return true
}

// LoadJSON atomically replaces all flags from a JSON array of Flag definitions.
func (e *Engine) LoadJSON(data []byte) error {
	var list []Flag
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("flagx: invalid flags json: %w", err)
	}
	next := make(map[string]Flag, len(list))
	for _, f := range list {
		if f.Key == "" {
			continue
		}
		if f.RolloutPercent < 0 {
			f.RolloutPercent = 0
		} else if f.RolloutPercent > 100 {
			f.RolloutPercent = 100
		}
		next[f.Key] = f
	}

	e.mu.Lock()
	e.flags = next
	e.mu.Unlock()
	return nil
}

// Enabled evaluates whether flagKey is active for ctx.
func (e *Engine) Enabled(flagKey string, ctx EvalContext) bool {
	e.mu.RLock()
	flag, ok := e.flags[flagKey]
	e.mu.RUnlock()

	if !ok || !flag.Enabled {
		return false
	}

	for _, rule := range flag.Rules {
		if matchRule(rule, ctx) {
			return rule.Serve
		}
	}

	if flag.RolloutPercent >= 100 {
		return true
	}
	if flag.RolloutPercent <= 0 || ctx.UserID == "" {
		return false
	}
	return bucketPercent(flagKey, ctx.UserID) < flag.RolloutPercent
}

// Variant evaluates a multi-variant A/B/n experiment deterministically for ctx.
// Returns DefaultVariant (or "") if the flag is missing or disabled.
func (e *Engine) Variant(flagKey string, ctx EvalContext) string {
	e.mu.RLock()
	flag, ok := e.flags[flagKey]
	e.mu.RUnlock()

	if !ok || !flag.Enabled {
		return flag.DefaultVariant
	}

	for _, rule := range flag.Rules {
		if matchRule(rule, ctx) {
			if !rule.Serve {
				return flag.DefaultVariant
			}
			if rule.Variant != "" {
				return rule.Variant
			}
			break
		}
	}

	if len(flag.Variants) == 0 || ctx.UserID == "" {
		return flag.DefaultVariant
	}

	bucket := bucketPercent(flagKey, ctx.UserID)
	cumulative := 0
	for _, v := range flag.Variants {
		if v.Weight <= 0 {
			continue
		}
		cumulative += v.Weight
		if bucket < cumulative {
			return v.Name
		}
	}
	return flag.DefaultVariant
}

func matchRule(rule Rule, ctx EvalContext) bool {
	var attrVal string
	if rule.Attribute == "user_id" {
		attrVal = ctx.UserID
	} else if ctx.Attributes != nil {
		attrVal = ctx.Attributes[rule.Attribute]
	}

	switch rule.Op {
	case OpEquals:
		return len(rule.Values) > 0 && attrVal == rule.Values[0]
	case OpNotEquals:
		return len(rule.Values) > 0 && attrVal != rule.Values[0]
	case OpIn:
		for _, v := range rule.Values {
			if attrVal == v {
				return true
			}
		}
		return false
	case OpNotIn:
		for _, v := range rule.Values {
			if attrVal == v {
				return false
			}
		}
		return true
	case OpContains:
		return len(rule.Values) > 0 && strings.Contains(attrVal, rule.Values[0])
	default:
		return false
	}
}

// bucketPercent computes a deterministic [0, 99] bucket using inline FNV-1a (zero heap allocations).
func bucketPercent(flagKey, userID string) int {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	var h uint32 = offset32
	for i := 0; i < len(flagKey); i++ {
		h ^= uint32(flagKey[i])
		h *= prime32
	}
	h ^= ':'
	h *= prime32
	for i := 0; i < len(userID); i++ {
		h ^= uint32(userID[i])
		h *= prime32
	}
	return int(h % 100)
}
