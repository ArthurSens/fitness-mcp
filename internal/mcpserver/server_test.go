package mcpserver

import (
	"encoding/json"
	"fmt"
	"github.com/ArthurSens/fitness-mcp/diet"
	"github.com/ArthurSens/fitness-mcp/garmin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUnifiedProtocolDietLifecycleAndGarminIsolation(t *testing.T) {
	// The full-catalog protocol test is bounded by the Go test timeout.
	ctx := t.Context()
	root := t.TempDir()
	diary, err := diet.New(ctx, diet.Config{DBPath: filepath.Join(root, "diet.sqlite"), Timezone: "America/Sao_Paulo"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = diary.Close() }()
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	s, err := New(diary, &garmin.Service{DataDir: filepath.Join(root, "garmin"), TokenFile: filepath.Join(root, "missing.json"), Location: loc})
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ss.Close() }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 32 {
		t.Fatalf("tools %d", len(list.Tools))
	}
	for _, tool := range list.Tools {
		if tool.Name != "connection_status" && !strings.HasPrefix(tool.Name, "diet_") && !strings.HasPrefix(tool.Name, "garmin_") {
			t.Fatalf("unexpected tool prefix: %s", tool.Name)
		}
		if tool.Name == "diet_get_goals" || tool.Name == "diet_calculate_nutrients" || tool.Name == "diet_list_inventory" || tool.Name == "diet_list_kitchen_equipment" {
			if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Fatalf("missing read-only hint: %s", tool.Name)
			}
		}
		if tool.Name == "diet_update_inventory" || tool.Name == "diet_list_inventory" {
			raw, err := json.Marshal(tool)
			if err != nil || strings.Contains(string(raw), "expires_on") || strings.Contains(string(raw), `"available"`) {
				t.Fatalf("inventory tool still advertises removed fields: %s %v", raw, err)
			}
		}
		if tool.InputSchema == nil {
			t.Fatal("missing schema")
		}
		if strings.Contains(tool.Name, "delete_") && (tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint) {
			t.Fatal("missing destructive hint")
		}
	}
	call := func(name string, args map[string]any, wantError bool) map[string]any {
		t.Helper()
		r, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if e != nil || r.IsError != wantError {
			t.Fatalf("%s: %+v %v", name, r, e)
		}
		text := r.Content[0].(*mcp.TextContent).Text
		var out map[string]any
		if e = json.Unmarshal([]byte(text), &out); e != nil {
			if wantError {
				return map[string]any{"error": text}
			}
			t.Fatal(e)
		}
		return out
	}
	call("garmin_get_sleep", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-01"}, true)
	call("connection_status", map[string]any{}, false)
	// Check description omission/null and replay through the actual MCP schemas.
	for i, value := range []any{"5 litros", "omitted", nil} {
		equipmentArgs := map[string]any{"idempotency_key": fmt.Sprintf("equipment-%d", i), "action": "add", "name": "Air fryer"}
		want := value
		if value == "omitted" {
			want = "5 litros"
		} else {
			equipmentArgs["description"] = value
		}
		result := call("diet_update_kitchen_equipment", equipmentArgs, false)
		if result["item"].(map[string]any)["description"] != want {
			t.Fatalf("equipment description: %v", result)
		}
		listed := call("diet_list_kitchen_equipment", map[string]any{}, false)
		if listed["storage"] != "local" || len(listed["items"].([]any)) != 1 || listed["items"].([]any)[0].(map[string]any)["description"] != want {
			t.Fatalf("equipment list: %v", listed)
		}
	}
	call("diet_update_kitchen_equipment", map[string]any{"idempotency_key": "equipment-remove", "action": "remove", "name": "Air fryer"}, false)
	replayedEquipment := call("diet_update_kitchen_equipment", map[string]any{"idempotency_key": "equipment-0", "action": "add", "name": "air fryer", "description": "5 litros"}, false)
	if replayedEquipment["replayed"] != true || len(call("diet_list_kitchen_equipment", map[string]any{}, false)["items"].([]any)) != 0 {
		t.Fatal("equipment retry reapplied an old action")
	}
	readded := call("diet_update_kitchen_equipment", map[string]any{"idempotency_key": "equipment-readd", "action": "add", "name": "Air fryer"}, false)
	if readded["item"].(map[string]any)["description"] != nil {
		t.Fatal("readd recovered old description")
	}
	food := call("diet_create_food", map[string]any{"idempotency_key": "food-1", "food": map[string]any{"name": "Alimento de teste", "source": "rótulo sintético", "per_100g": map[string]any{"calories_kcal": 200, "protein_g": 10, "carbohydrates_g": 25, "fiber_g": 2}}}, false)
	// The service returns a food directly.
	foodID := food["id"]
	if foodID == nil {
		t.Fatalf("food %v", food)
	}
	args := map[string]any{"idempotency_key": "meal-1", "occurred_at": "2026-12-01T12:00:00-03:00", "items": []any{map[string]any{"food_id": foodID, "grams": 150}}}
	call("diet_update_inventory", map[string]any{"idempotency_key": "inventory-add", "action": "add", "name": "Alimento de teste"}, false)
	calculated := call("diet_calculate_nutrients", map[string]any{"items": args["items"]}, false)
	if calculated["nutrients"].(map[string]any)["calories_kcal"] != float64(300) {
		t.Fatalf("calculation: %v", calculated)
	}
	before := call("diet_get_consumption_totals", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-01"}, false)
	if before["meal_count"] != float64(0) {
		t.Fatal("calculation registered consumption")
	}
	meal := call("diet_record_meal", args, false)
	stock := call("diet_list_inventory", map[string]any{}, false)
	if len(stock["items"].([]any)) != 1 {
		t.Fatal("meal changed inventory")
	}
	removedInventory := call("diet_update_inventory", map[string]any{"idempotency_key": "inventory-remove", "action": "remove", "name": "Alimento de teste"}, false)
	if removedInventory["item"] != nil {
		t.Fatalf("removal returned an inventory item: %v", removedInventory)
	}
	call("diet_update_inventory", map[string]any{"idempotency_key": "inventory-add", "action": "add", "name": "Alimento de teste"}, false)
	stock = call("diet_list_inventory", map[string]any{}, false)
	if len(stock["items"].([]any)) != 0 {
		t.Fatal("old retry resurrected inventory")
	}

	// The removed field is rejected by the published MCP input schema.
	call("diet_update_inventory", map[string]any{"idempotency_key": "legacy-expiry", "action": "add", "name": "Alimento de teste", "expires_on": "2028-02-29"}, true)
	result := call("diet_update_inventory", map[string]any{"idempotency_key": "inventory-readd", "action": "add", "name": "Alimento de teste"}, false)
	if _, ok := result["item"].(map[string]any)["expires_on"]; ok {
		t.Fatal("inventory update exposed expiry")
	}
	stock = call("diet_list_inventory", map[string]any{}, false)
	if _, ok := stock["items"].([]any)[0].(map[string]any)["expires_on"]; ok {
		t.Fatal("inventory list exposed expiry")
	}
	if _, ok := result["item"].(map[string]any)["available"]; ok {
		t.Fatal("inventory update exposed availability flag")
	}
	if _, ok := stock["items"].([]any)[0].(map[string]any)["available"]; ok {
		t.Fatal("inventory list exposed availability flag")
	}
	removedReplay := call("diet_update_inventory", map[string]any{"idempotency_key": "inventory-remove", "action": "remove", "name": "Alimento de teste"}, false)
	if removedReplay["replayed"] != true || removedReplay["item"] != nil || len(call("diet_list_inventory", map[string]any{}, false)["items"].([]any)) != 1 {
		t.Fatal("old removal deleted a re-added item")
	}

	saved := meal["meal"].(map[string]any)
	if saved["nutrients"].(map[string]any)["calories_kcal"] != float64(300) {
		t.Fatalf("meal %v", meal)
	}
	replay := call("diet_record_meal", args, false)
	if replay["replayed"] != true {
		t.Fatal("duplicated meal")
	}
	totals := call("diet_get_consumption_totals", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-01"}, false)
	raw, _ := json.Marshal(totals)
	if !strings.Contains(string(raw), `"calories_kcal":300`) {
		t.Fatalf("totals %s", raw)
	}
	call("diet_delete_meal", map[string]any{"id": saved["id"], "expected_version": saved["version"]}, false)
	call("diet_record_meal", args, true)
	// Exercise the actual MCP schemas: native volume basis and omitted/null macros.
	drink := call("diet_create_food", map[string]any{
		"idempotency_key": "drink",
		"food": map[string]any{"name": "Bebida sintética", "source": "Rótulo de teste",
			"nutrition_basis": map[string]any{"quantity": 200, "unit": "ml",
				"nutrients": map[string]any{"calories_kcal": 80, "protein_g": nil, "fiber_g": 0}}},
	}, false)
	drinkArgs := map[string]any{"idempotency_key": "drink-meal", "occurred_at": "2026-12-01T13:00:00-03:00",
		"items": []any{map[string]any{"food_id": drink["id"], "quantity": 250, "unit": "ml"}}}
	drinkMeal := call("diet_record_meal", drinkArgs, false)["meal"].(map[string]any)
	drinkNutrients := drinkMeal["nutrients"].(map[string]any)
	if drinkNutrients["calories_kcal"] != float64(100) || drinkNutrients["protein_g"] != nil || drinkNutrients["fiber_g"] != float64(0) {
		t.Fatalf("nullable nutrients over MCP: %v", drinkMeal)
	}
	call("diet_record_meal", drinkArgs, false)
	drinkTotals := call("diet_get_consumption_totals", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-01"}, false)
	if drinkTotals["meal_count"] != float64(1) || drinkTotals["nutrients"].(map[string]any)["protein_g"] != nil {
		t.Fatalf("partial totals over MCP: %v", drinkTotals)
	}
	call("diet_create_food", map[string]any{"idempotency_key": "no-calories", "food": map[string]any{
		"name": "Inválido", "source": "Teste", "nutrition_basis": map[string]any{
			"quantity": 200, "unit": "ml", "nutrients": map[string]any{"protein_g": 2}}}}, true)
	drinkArgs["items"] = []any{map[string]any{"food_id": drink["id"], "quantity": 1, "unit": "L"}}
	drinkArgs["idempotency_key"] = "invalid-unit"
	call("diet_record_meal", drinkArgs, true)
	for _, test := range []struct {
		name string
		args map[string]any
	}{
		{"garmin_get_sleep", map[string]any{}},
		{"garmin_get_sleep", map[string]any{"start_date": "2026-02-30", "end_date": "2026-03-01"}},
		{"garmin_get_activity", map[string]any{"activity_id": "../../secret"}},
		{"garmin_search_exercises", map[string]any{"query": "squat", "offset": -1}},
		{"garmin_get_workout_types", map[string]any{"url": "https://example.com"}},
		{"diet_search_foods", map[string]any{"query": "arroz", "unexpected": true}},
		{"diet_record_meal", map[string]any{}},
		{"diet_calculate_nutrients", map[string]any{"items": []any{}}},
		{"diet_calculate_nutrients", map[string]any{"items": args["items"], "occurred_at": "2026-12-01T12:00:00Z"}},
		{"diet_update_inventory", map[string]any{"idempotency_key": "bad", "action": "eat", "name": "Banana"}},
		{"diet_list_inventory", map[string]any{"offset": -1}},
		{"diet_list_kitchen_equipment", map[string]any{"offset": -1}},
		{"diet_update_kitchen_equipment", map[string]any{"idempotency_key": "bad-equipment", "action": "borrow", "name": "Forno"}},
		{"diet_update_kitchen_equipment", map[string]any{"idempotency_key": "bad-equipment-type", "action": "add", "name": "Forno", "description": 123}},
		{"diet_update_kitchen_equipment", map[string]any{"idempotency_key": "bad-equipment-remove", "action": "remove", "name": "Forno", "description": nil}},
	} {
		call(test.name, test.args, true)
	}
	call("garmin_search_exercises", map[string]any{"query": "squat"}, false)
}
