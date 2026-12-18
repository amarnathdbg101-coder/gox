# flagx

Zero-dependency dynamic feature flags, deterministic percentage rollouts, targeting rules, and A/B experiment engine for Go (`github.com/amarnathdbg101-coder/gox/flagx`).

## The Problem

Deploying code just to toggle a feature, test a new AI prompt on 10% of users, or roll back a broken flow wastes time and increases outage risk. Naive `rand.Intn(100) < 10` rollouts also cause users to flicker randomly between old and new behavior on every request.

## How `flagx` Solves It

- **Deterministic Consistent Bucketing:** Inline `FNV-1a` hashing over `flagKey + ":" + userID` guarantees the same user always lands in the same bucket with zero allocations.
- **Targeting Rules (`eq`, `neq`, `in`, `not_in`, `contains`):** Target beta users, plans, or countries before percentage rollout runs.
- **Multi-Variant A/B/n Experiments (`Variant`):** Weighted traffic splits (`control`, `variant_a`, `variant_b`).
- **Hot-Reload (`LoadJSON`):** Atomically swap flag configs at runtime without restarting the server.

## Quick Start

```go
eng := flagx.NewEngine()
eng.Set(flagx.Flag{
    Key:            "gemini_v3",
    Enabled:        true,
    RolloutPercent: 25,
    Rules: []flagx.Rule{
        {Attribute: "plan", Op: flagx.OpEquals, Values: []string{"pro"}, Serve: true},
    },
})

if eng.Enabled("gemini_v3", flagx.EvalContext{
    UserID:     userID,
    Attributes: map[string]string{"plan": userPlan},
}) {
    // Serve new feature
}
```
