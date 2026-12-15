package diet_test

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/ArthurSens/fitness-mcp/diet"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func assertNutrientValues(t *testing.T, raw any, want map[string]float64, partial bool) {
	t.Helper()
	n := raw.(map[string]any)
	for key, value := range want {
		if n[key] != value {
			t.Errorf("%s: got %v, want %v", key, n[key], value)
		}
		if partial && !slices.Contains(n["partial_nutrients"].([]any), any(key)) {
			t.Errorf("missing partial %s: %v", key, n)
		}
	}
}

func TestOptionalNutrientsThroughMCPAndSQLite(t *testing.T) {
	ctx := context.Background()
	cfg := diet.Config{DBPath: filepath.Join(t.TempDir(), "diet.sqlite"), Timezone: "UTC"}
	d, err := diet.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	cs := connect(t, ctx, d)
	values := map[string]any{
		"calories_kcal": 100, "protein_g": 4, "carbohydrates_g": 10, "fiber_g": 0,
		"calcium_mg": 200, "vitamin_b12_ug": .8, "vitamin_c_mg": 12, "potassium_mg": 300, "iron_mg": 2,
		"saturated_fat_g": .2, "unsaturated_fat_g": .4,
	}
	foodInput := map[string]any{
		"name": "Bebida sintética", "source": "Fixture nutricional fictícia, por 200 ml",
		"nutrition_basis": map[string]any{"quantity": 200, "unit": "ml", "nutrients": values},
	}
	create := map[string]any{"idempotency_key": "drink", "food": foodInput}
	food := call(t, ctx, cs, "diet_create_food", create)
	id := food["id"]
	// Explicit null is accepted just like omission, in the legacy basis too.
	unknownValues := map[string]any{
		"calories_kcal": 100, "protein_g": 0, "carbohydrates_g": 0, "fiber_g": 0,
		"calcium_mg": nil, "vitamin_b12_ug": nil, "vitamin_c_mg": nil, "potassium_mg": nil, "iron_mg": nil,
		"saturated_fat_g": nil, "unsaturated_fat_g": nil,
	}
	legacy := call(t, ctx, cs, "diet_create_food", map[string]any{"idempotency_key": "legacy", "food": map[string]any{
		"name": "Alimento sintético sem micros", "source": "Fixture", "per_100g": unknownValues,
	}})
	if legacy["complete"] != false {
		t.Fatalf("unknown lipid classes reported complete: %v", legacy)
	}
	search := call(t, ctx, cs, "diet_search_foods", map[string]any{"query": id})
	found := search["foods"].([]any)[0].(map[string]any)
	assertNutrientValues(t, found["nutrition_basis"].(map[string]any)["nutrients"], map[string]float64{
		"calcium_mg": 200, "vitamin_b12_ug": .8, "vitamin_c_mg": 12, "potassium_mg": 300, "iron_mg": 2,
		"saturated_fat_g": .2, "unsaturated_fat_g": .4,
	}, false)
	values["saturated_fat_g"] = .3
	conflict, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "diet_create_food", Arguments: create})
	if err != nil || !conflict.IsError {
		t.Fatalf("changed lipid fraction reused creation key: %+v %v", conflict, err)
	}
	values["saturated_fat_g"] = .2
	items := []any{
		map[string]any{"food_id": id, "quantity": 100, "unit": "ml"},
		map[string]any{"food_id": legacy["id"], "grams": 50},
	}
	mealInput := map[string]any{"idempotency_key": "meal", "occurred_at": "2026-11-29T15:00:00Z", "items": items}
	result := call(t, ctx, cs, "diet_record_meal", mealInput)
	meal := result["meal"].(map[string]any)
	want := map[string]float64{"calcium_mg": 100, "vitamin_b12_ug": .4, "vitamin_c_mg": 6, "potassium_mg": 150, "iron_mg": 1, "saturated_fat_g": .1, "unsaturated_fat_g": .2}
	assertNutrientValues(t, meal["nutrients"], want, true)
	if nutrients := meal["nutrients"].(map[string]any); nutrients["calories_kcal"] != float64(100) {
		t.Fatalf("lipid fractions counted again in totals: %v", nutrients)
	}
	mealItems := meal["items"].([]any)
	assertNutrientValues(t, mealItems[0].(map[string]any)["nutrients"], want, false)
	unknown := mealItems[1].(map[string]any)["nutrients"].(map[string]any)
	for key := range want {
		if v, exists := unknown[key]; !exists || v != nil {
			t.Errorf("snapshot must expose unknown %s as null: %v", key, unknown)
		}
	}
	// The shared read-only calculation may expose the extra fields, without
	// changing the recipe skill's selection criteria, presentation or writes.
	calculation := call(t, ctx, cs, "diet_calculate_nutrients", map[string]any{"items": items})
	if !reflect.DeepEqual(calculation["nutrients"], meal["nutrients"]) || !reflect.DeepEqual(calculation["items"], meal["items"]) {
		t.Fatalf("calculation differs from recorded snapshot: %v %v", calculation, meal)
	}
	for key, value := range want {
		values[key] = value * 4 // Double the original per-200-ml composition.
	}
	updated := call(t, ctx, cs, "diet_update_food", map[string]any{"id": id, "expected_version": 1, "food": foodInput})
	if updated["version"] != float64(2) {
		t.Fatalf("version: %v", updated)
	}
	if err := cs.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = diet.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cs = connect(t, ctx, d)
	// Repeating the creation must still use its original values/hash, even
	// though the stored food now has a corrected composition.
	for key, value := range want {
		values[key] = value * 2
	}
	replayedFood := call(t, ctx, cs, "diet_create_food", create)
	if replayedFood["id"] != id || replayedFood["version"] != float64(2) {
		t.Fatalf("food idempotency changed: %v", replayedFood)
	}
	replay := call(t, ctx, cs, "diet_record_meal", mealInput)
	if replay["replayed"] != true || !reflect.DeepEqual(replay["meal"], meal) {
		t.Fatalf("meal replay changed snapshot: %v", replay)
	}
	listed := call(t, ctx, cs, "diet_list_meals", map[string]any{"start_date": "2026-11-29", "end_date": "2026-11-29", "limit": 1})
	if !reflect.DeepEqual(listed["meals"].([]any)[0], meal) {
		t.Fatalf("persisted snapshot changed: %v", listed)
	}
	totals := call(t, ctx, cs, "diet_get_consumption_totals", map[string]any{"start_date": "2026-11-29", "end_date": "2026-11-29"})
	assertNutrientValues(t, totals["nutrients"], want, true)
	metadata := call(t, ctx, cs, "diet_update_meal", map[string]any{"id": meal["id"], "expected_version": 1, "notes": "Somente uma nota"})
	if !reflect.DeepEqual(metadata["nutrients"], meal["nutrients"]) || !reflect.DeepEqual(metadata["items"], meal["items"]) {
		t.Fatalf("metadata recalculated nutrients: %v", metadata)
	}
	recalculated := call(t, ctx, cs, "diet_update_meal", map[string]any{"id": meal["id"], "expected_version": 2, "items": items})
	for key, value := range want {
		want[key] = value * 2
	}
	assertNutrientValues(t, recalculated["nutrients"], want, true)
}

func TestMCPOptionalNutrientValidationInBothBases(t *testing.T) {
	ctx := context.Background()
	d, err := diet.New(ctx, diet.Config{DBPath: filepath.Join(t.TempDir(), "diet.sqlite"), Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	cs := connect(t, ctx, d)
	for _, key := range []string{"calcium_mg", "vitamin_b12_ug", "vitamin_c_mg", "potassium_mg", "iron_mg", "saturated_fat_g", "unsaturated_fat_g"} {
		for _, basis := range []string{"per_100g", "nutrition_basis"} {
			values := map[string]any{"calories_kcal": 100, key: -1}
			food := map[string]any{"name": "Fixture", "source": "Fixture", basis: values}
			if basis == "nutrition_basis" {
				food[basis] = map[string]any{"quantity": 100, "unit": "g", "nutrients": values}
			}
			out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "diet_create_food", Arguments: map[string]any{"idempotency_key": "invalid", "food": food}})
			if err != nil || !out.IsError {
				t.Fatalf("negative %s accepted in %s: %+v %v", key, basis, out, err)
			}
		}
		// A micronutrient alone in per_100g also conflicts with nutrition_basis.
		out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "diet_create_food", Arguments: map[string]any{"idempotency_key": "conflicting", "food": map[string]any{
			"name": "Fixture", "source": "Fixture", "per_100g": map[string]any{key: 1},
			"nutrition_basis": map[string]any{"quantity": 100, "unit": "g", "nutrients": map[string]any{"calories_kcal": 100}},
		}}})
		if err != nil || !out.IsError {
			t.Fatalf("conflicting bases accepted for %s: %+v %v", key, out, err)
		}
	}
}
