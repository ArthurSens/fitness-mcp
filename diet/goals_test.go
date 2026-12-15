package diet_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ArthurSens/fitness-mcp/diet"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestGoalsHistoryReplayAndPersistence(t *testing.T) {
	ctx := context.Background()
	cfg := diet.Config{DBPath: filepath.Join(t.TempDir(), "diary.sqlite"), Timezone: "America/Sao_Paulo"}
	d, err := diet.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	cs := connect(t, ctx, d)
	get := func(date string) map[string]any {
		return call(t, ctx, cs, "diet_get_goals", map[string]any{"date": date})
	}
	initial := get("2026-12-01")
	if initial["version"] != float64(0) || len(initial["goals"].(map[string]any)) != 0 {
		t.Fatal(initial)
	}
	input := map[string]any{"idempotency_key": "one", "expected_version": 0, "effective_from": "2026-12-02", "source": "Origem sintética", "goals": map[string]any{
		"protein_g":      map[string]any{"basis": "per_kg", "value": 2, "criterion": "target"},
		"vitamin_b12_ug": map[string]any{"basis": "daily", "value": 0, "criterion": "minimum"},
	}}
	first := call(t, ctx, cs, "diet_update_goals", input)
	if first["replayed"] != false {
		t.Fatal(first)
	}
	if len(get("2026-12-01")["goals"].(map[string]any)) != 0 {
		t.Fatal("future goals leaked")
	}
	plan := get("2026-12-02")
	if len(plan["goals"].(map[string]any)) != 2 || plan["timezone"] != cfg.Timezone {
		t.Fatal(plan)
	}
	call(t, ctx, cs, "diet_update_goals", map[string]any{"idempotency_key": "end", "expected_version": 1, "effective_from": "2026-12-10", "goals": map[string]any{}})
	if len(get("2026-12-10")["goals"].(map[string]any)) != 0 {
		t.Fatal("goals not ended")
	}
	old := get("2026-12-05")
	if old["version"] != float64(2) || old["plan_version"] != float64(1) {
		t.Fatal(old)
	}
	replay := call(t, ctx, cs, "diet_update_goals", input)
	if replay["replayed"] != true || replay["plan"].(map[string]any)["version"] != float64(1) {
		t.Fatal(replay)
	}
	if len(get("2026-12-10")["goals"].(map[string]any)) != 0 {
		t.Fatal("replay reapplied")
	}
	// Changing the same date retains chronology while the latest revision wins.
	call(t, ctx, cs, "diet_update_goals", map[string]any{"idempotency_key": "replace", "expected_version": 2, "effective_from": "2026-12-02", "goals": map[string]any{
		"fat_g": map[string]any{"basis": "per_kg", "value": 1, "criterion": "range", "max_value": 1.2},
	}})
	if len(get("2026-12-05")["goals"].(map[string]any)) != 1 || len(get("2026-12-10")["goals"].(map[string]any)) != 0 {
		t.Fatal("replacement changed later plan")
	}
	for _, bad := range []map[string]any{
		input, // Same key, changed content.
		{"idempotency_key": "stale", "expected_version": 0, "effective_from": "2026-12-02", "goals": map[string]any{}},
		{"idempotency_key": "bad-date", "expected_version": 3, "effective_from": "2026-02-30", "goals": map[string]any{}},
		{"idempotency_key": "null", "expected_version": 3, "effective_from": "2026-12-02", "goals": nil},
	} {
		if bad["idempotency_key"] == "one" {
			bad["source"] = "Changed"
		}
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "diet_update_goals", Arguments: bad})
		if err == nil && !r.IsError {
			t.Fatalf("accepted invalid update: %v", bad)
		}
	}
	if get("2026-12-05")["version"] != float64(3) {
		t.Fatal("failed writes changed revision")
	}
	// A second instance sees the same persisted history without Garmin credentials.
	reopened, err := diet.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()
	other := connect(t, ctx, reopened)
	if got := call(t, ctx, other, "diet_get_goals", map[string]any{"date": "2026-12-05"}); got["plan_version"] != float64(3) {
		t.Fatal(got)
	}
}

func TestGoalRuleValidation(t *testing.T) {
	ctx := context.Background()
	d, err := diet.New(ctx, diet.Config{DBPath: filepath.Join(t.TempDir(), "diet.sqlite"), Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	cs := connect(t, ctx, d)
	for _, rule := range []map[string]any{
		{"basis": "weekly", "value": 1, "criterion": "target"},
		{"basis": "daily", "value": -1, "criterion": "target"},
		{"basis": "daily", "value": 1, "criterion": "invented"},
		{"basis": "daily", "value": 1, "criterion": "range"},
		{"basis": "daily", "value": 1, "criterion": "range", "max_value": 0},
		{"basis": "daily", "value": 1, "criterion": "target", "max_value": 2},
		{"basis": "daily", "criterion": "target"},
	} {
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "diet_update_goals", Arguments: map[string]any{"idempotency_key": "bad", "expected_version": 0, "effective_from": "2026-12-01", "goals": map[string]any{"protein_g": rule}}})
		if err == nil && !r.IsError {
			t.Fatalf("accepted invalid rule: %v", rule)
		}
	}
	r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "diet_update_goals", Arguments: map[string]any{"idempotency_key": "unknown", "expected_version": 0, "effective_from": "2026-12-01", "goals": map[string]any{"unknown_mg": map[string]any{"basis": "daily", "value": 1, "criterion": "target"}}}})
	if err == nil && !r.IsError {
		t.Fatal("unknown nutrient accepted")
	}
}
