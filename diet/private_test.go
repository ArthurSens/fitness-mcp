package diet_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ArthurSens/fitness-mcp/diet"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func toolError(t *testing.T, ctx context.Context, cs *mcp.ClientSession, name string, args map[string]any) {
	t.Helper()
	r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || !r.IsError {
		t.Fatalf("expected tool error for %s: %+v %v", name, r, err)
	}
}

func TestPrivateCatalogIsolationSnapshotsAndRestore(t *testing.T) {
	// These integration tests provision the full bundled catalog under -race.
	// Use the test lifecycle rather than a machine-dependent wall-clock limit.
	ctx := t.Context()
	root := t.TempDir()
	cfg := diet.Config{DBPath: filepath.Join(root, "a ?#%.sqlite"), Timezone: "America/Sao_Paulo"}
	a, err := diet.Create(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	b, err := diet.Create(ctx, diet.Config{DBPath: filepath.Join(root, "b.sqlite"), Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	ca, cb := connect(t, ctx, a), connect(t, ctx, b)
	food := call(t, ctx, ca, "diet_search_foods", map[string]any{"query": "taco:182"})["foods"].([]any)[0].(map[string]any)
	if food["version"] != float64(1) || food["provenance"].(map[string]any)["reference_source"] != food["source"] {
		t.Fatalf("missing initial provenance: %v", food)
	}
	mealInput := map[string]any{"idempotency_key": "same-key", "occurred_at": "2026-12-01T12:00:00-03:00", "items": []any{map[string]any{"food_id": "taco:182", "grams": 100}}}
	meal := call(t, ctx, ca, "diet_record_meal", mealInput)["meal"].(map[string]any)
	correction := map[string]any{"id": "taco:182", "expected_version": 1, "food": map[string]any{"name": "Arroz corrigido de teste", "source": "Valor informado pelo usuário para teste", "per_100g": map[string]any{"calories_kcal": 999}}}
	updated := call(t, ctx, ca, "diet_update_food", correction)
	if updated["version"] != float64(2) || updated["provenance"].(map[string]any)["modified_by"] != "user" || updated["provenance"].(map[string]any)["reference_source"] != food["source"] {
		t.Fatalf("invalid correction provenance: %v", updated)
	}
	toolError(t, ctx, ca, "diet_update_food", correction) // Optimistic version conflict.
	other := call(t, ctx, cb, "diet_search_foods", map[string]any{"query": "taco:182"})["foods"].([]any)[0].(map[string]any)
	if other["version"] != float64(1) || other["name"] != food["name"] {
		t.Fatalf("correction leaked to another account: %v", other)
	}
	if got := call(t, ctx, cb, "diet_list_meals", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-01"}); len(got["meals"].([]any)) != 0 {
		t.Fatalf("meals leaked: %v", got)
	}
	// The same operation key belongs independently to each diary.
	call(t, ctx, cb, "diet_record_meal", mealInput)
	calc := call(t, ctx, ca, "diet_calculate_nutrients", map[string]any{"items": mealInput["items"]})
	if calc["nutrients"].(map[string]any)["calories_kcal"] != float64(999) || calc["nutrients"].(map[string]any)["protein_g"] != nil {
		t.Fatalf("correction or unknown nutrients lost: %v", calc)
	}
	unchanged := call(t, ctx, ca, "diet_update_meal", map[string]any{"id": meal["id"], "expected_version": 1, "notes": "Somente notas"})
	if !reflect.DeepEqual(meal["nutrients"], unchanged["nutrients"]) {
		t.Fatal("food correction changed saved snapshot")
	}
	recalculated := call(t, ctx, ca, "diet_update_meal", map[string]any{"id": meal["id"], "expected_version": 2, "items": mealInput["items"]})
	if recalculated["nutrients"].(map[string]any)["calories_kcal"] != float64(999) || recalculated["items"].([]any)[0].(map[string]any)["food_version"] != float64(2) {
		t.Fatalf("explicit recalculation ignored correction: %v", recalculated)
	}
	list, err := ca.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 13 {
		t.Fatalf("tool count %d", len(list.Tools))
	}
	for _, tool := range list.Tools {
		if tool.Name == "diet_update_food" {
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(schema), "taco:") || strings.Contains(string(schema), "não são editáveis") {
				t.Fatalf("private schema contradicts edit support: %s", schema)
			}
		}
	}
	if err := ca.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	// A closed SQLite copy represents a consistent offline backup, without WAL.
	raw, err := os.ReadFile(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	restoredCfg := diet.Config{DBPath: filepath.Join(root, "restored.sqlite"), Timezone: cfg.Timezone}
	if err := os.WriteFile(restoredCfg.DBPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	for _, openCfg := range []diet.Config{cfg, restoredCfg} {
		d, err := diet.Open(ctx, openCfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Close() })
		cs := connect(t, ctx, d)
		f := call(t, ctx, cs, "diet_search_foods", map[string]any{"query": "taco:182"})["foods"].([]any)[0].(map[string]any)
		if f["version"] != float64(2) || f["name"] != updated["name"] {
			t.Fatalf("reopen/restore reseeded catalog: %v", f)
		}
		replayed := call(t, ctx, cs, "diet_record_meal", mealInput)
		if replayed["replayed"] != true || replayed["meal"].(map[string]any)["id"] != meal["id"] {
			t.Fatalf("replay lost: %v", replayed)
		}
	}
}

func TestStrictPrivateLifecycle(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	cfg := diet.Config{DBPath: filepath.Join(root, "missing", "diet.sqlite"), Timezone: "UTC"}
	if _, err := diet.Open(ctx, cfg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing database: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(cfg.DBPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Open created directory: %v", err)
	}
	d, err := diet.Create(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diet.Create(ctx, cfg); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing database: %v", err)
	}
	opened, err := diet.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("rejected operations modified private database")
	}
	for _, cfg := range []diet.Config{
		{DBPath: filepath.Join(root, "invalid.sqlite"), Timezone: "UTC", FoodsFile: "any.json"},
		{DBPath: filepath.Join(root, "invalid.sqlite"), Timezone: "invalid-zone"},
	} {
		if _, err := diet.Create(ctx, cfg); err == nil {
			t.Fatal("invalid private configuration accepted")
		}
		if _, err := os.Stat(cfg.DBPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid configuration created file: %v", err)
		}
	}
	if err := os.Remove(cfg.DBPath); err != nil {
		t.Fatal(err)
	}
	if _, err := diet.Open(ctx, cfg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing active database recreated: %v", err)
	}
}

func TestConcurrentCreateIsExclusive(t *testing.T) {
	cfg := diet.Config{DBPath: filepath.Join(t.TempDir(), "diet.sqlite"), Timezone: "UTC"}
	var wg sync.WaitGroup
	results := make(chan error, 4)
	for range 4 {
		wg.Go(func() {
			d, err := diet.Create(context.Background(), cfg)
			if err == nil {
				err = d.Close()
			}
			results <- err
		})
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("successful provisions: %d", success)
	}
}
