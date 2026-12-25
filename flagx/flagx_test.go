package flagx

import (
	"fmt"
	"testing"
)

func TestFeatureFlagRulesAndRollout(t *testing.T) {
	eng := NewEngine()
	eng.Set(Flag{
		Key:            "ai_v2",
		Enabled:        true,
		RolloutPercent: 50,
		Rules: []Rule{
			{Attribute: "plan", Op: OpEquals, Values: []string{"pro"}, Serve: true},
			{Attribute: "country", Op: OpIn, Values: []string{"BLOCKED"}, Serve: false},
		},
	})

	// Pro user always gets true regardless of rollout bucket
	if !eng.Enabled("ai_v2", EvalContext{UserID: "u-1", Attributes: map[string]string{"plan": "pro"}}) {
		t.Fatal("expected pro user to be enabled via rule")
	}

	// Blocked country gets false
	if eng.Enabled("ai_v2", EvalContext{UserID: "u-1", Attributes: map[string]string{"country": "BLOCKED"}}) {
		t.Fatal("expected BLOCKED country to be disabled via rule")
	}

	// Deterministic bucketing: same user always gets same answer, ~50% across 1000 users
	u42 := EvalContext{UserID: "user-42"}
	first := eng.Enabled("ai_v2", u42)
	for i := 0; i < 10; i++ {
		if eng.Enabled("ai_v2", u42) != first {
			t.Fatal("bucketing was not deterministic for same user")
		}
	}

	enabledCount := 0
	for i := 0; i < 1000; i++ {
		if eng.Enabled("ai_v2", EvalContext{UserID: fmt.Sprintf("user-%d", i)}) {
			enabledCount++
		}
	}
	if enabledCount < 420 || enabledCount > 580 {
		t.Fatalf("expected ~500/1000 enabled for 50%% rollout, got %d", enabledCount)
	}
}

func TestVariantsAndLoadJSON(t *testing.T) {
	eng := NewEngine()
	raw := []byte(`[
		{
			"key": "checkout_ui",
			"enabled": true,
			"default_variant": "control",
			"rules": [{"attribute": "user_id", "op": "eq", "values": ["vip-1"], "serve": true, "variant": "new_ui"}],
			"variants": [{"name": "control", "weight": 50}, {"name": "new_ui", "weight": 50}]
		}
	]`)
	if err := eng.LoadJSON(raw); err != nil {
		t.Fatalf("LoadJSON = %v", err)
	}

	if got := eng.Variant("checkout_ui", EvalContext{UserID: "vip-1"}); got != "new_ui" {
		t.Fatalf("expected vip-1 to get new_ui, got %q", got)
	}
	v := eng.Variant("checkout_ui", EvalContext{UserID: "regular-99"})
	if v != "control" && v != "new_ui" {
		t.Fatalf("unexpected variant %q", v)
	}
}

func TestGetAndAllFlags(t *testing.T) {
	eng := NewEngine()
	eng.Set(Flag{Key: "f1", Enabled: true})
	eng.Set(Flag{Key: "f2", Enabled: false})

	f, ok := eng.Get("f1")
	if !ok || !f.Enabled {
		t.Fatal("Get failed")
	}
	if _, ok := eng.Get("missing"); ok {
		t.Fatal("expected missing flag to return false")
	}

	all := eng.AllFlags()
	if len(all) != 2 {
		t.Fatalf("expected 2 flags, got %d", len(all))
	}

	if !eng.Delete("f1") || eng.Delete("f1") {
		t.Fatal("Delete failed")
	}
}

func BenchmarkFlagEnabled(b *testing.B) {
	eng := NewEngine()
	eng.Set(Flag{
		Key:            "ai_v2",
		Enabled:        true,
		RolloutPercent: 50,
		Rules:          []Rule{{Attribute: "plan", Op: OpEquals, Values: []string{"pro"}, Serve: true}},
	})
	ctx := EvalContext{UserID: "user-123", Attributes: map[string]string{"plan": "free"}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = eng.Enabled("ai_v2", ctx)
	}
}
