# `flagx` — Dynamic Feature Flags, Consistent Rollouts & A/B Engine

A zero-dependency feature flagging, targeting rules, percentage rollouts, and A/B experiment engine for Go (`github.com/amarnathdbg101-coder/gox/flagx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Feature Flags & Consistent Percentage Rollouts (`Engine`, `Enabled`)
```go
eng := flagx.NewEngine()

// Configure flag with 25% percentage rollout & targeting rules
eng.Set(flagx.Flag{
	Key:            "ai_v3_feature",
	Enabled:        true,
	RolloutPercent: 25,
	Rules: []flagx.Rule{
		{Attribute: "plan", Op: flagx.OpEquals, Values: []string{"pro"}, Serve: true},
	},
})

// Deterministic FNV-1a hashing guarantees same user always lands in same bucket
isEligible := eng.Enabled("ai_v3_feature", flagx.EvalContext{
	UserID:     "user_12345",
	Attributes: map[string]string{"plan": "free"},
})
```

### 2. Weighted A/B/n Experiments (`Variant`)
```go
eng.Set(flagx.Flag{
	Key:     "checkout_flow_experiment",
	Enabled: true,
	Variants: []flagx.VariantWeight{
		{Variant: "control", Weight: 50},
		{Variant: "new_checkout", Weight: 50},
	},
})

variant := eng.Variant("checkout_flow_experiment", flagx.EvalContext{UserID: userID})
if variant == "new_checkout" {
	// Serve A/B experiment variant
}
```

### 3. Hot-Reload Configuration (`LoadJSON`)
```go
// Atomically reloads flag definitions from JSON without restarting server
err := eng.LoadJSON([]byte(`[
	{"key": "beta_access", "enabled": true, "rollout_percent": 100}
]`))
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `flagx.NewEngine()` | Constructs a thread-safe feature flagging engine |
| `Engine.Set(flag)` | Registers or updates a feature flag |
| `Engine.Get(key)` | Retrieves flag definition by key |
| `Engine.Delete(key)` | Removes flag from engine |
| `Engine.Enabled(key, ctx)` | Evaluates whether flag is enabled for user context |
| `Engine.Variant(key, ctx)` | Returns assigned A/B experiment variant string |
| `Engine.LoadJSON(jsonData)` | Atomically reloads flags from JSON bytes |
| `flagx.OpEquals` / `OpNotEquals` | Rule operators for exact attribute comparison |
| `flagx.OpIn` / `OpNotIn` | Rule operators for slice set inclusion |
| `flagx.OpContains` | Rule operator for substring matching |
