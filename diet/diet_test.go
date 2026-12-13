package diet_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ArthurSens/fitness-mcp/diet"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connect(t *testing.T, ctx context.Context, d *diet.Diary) *mcp.ClientSession {
	t.Helper()
	s := mcp.NewServer(&mcp.Implementation{Name: "diet-consumer", Version: "test"}, nil)
	d.RegisterTools(s)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call(t *testing.T, ctx context.Context, cs *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || r.IsError {
		t.Fatalf("%s: %+v %v", name, r, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(r.Content[0].(*mcp.TextContent).Text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestExplicitConfigAndIndependentDiaries(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	// The library must not read the local command's environment configuration.
	t.Setenv("DIET_DB_PATH", filepath.Join(root, "must-not-exist.sqlite"))
	t.Setenv("FITNESS_TIMEZONE", "invalid-zone")
	t.Setenv("DIET_FOODS_FILE", filepath.Join(root, "missing.json"))
	cfg := diet.Config{DBPath: filepath.Join(root, "a", "diet.sqlite"), Timezone: "America/Sao_Paulo"}
	a, err := diet.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	b, err := diet.New(ctx, diet.Config{DBPath: filepath.Join(root, "b.sqlite"), Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	if a.Timezone() != cfg.Timezone || b.Timezone() != "UTC" {
		t.Fatal("explicit timezones were not preserved")
	}
	if err := a.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	ca, cb := connect(t, ctx, a), connect(t, ctx, b)
	list, err := ca.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 13 {
		t.Fatalf("expected 13 tools, got %d", len(list.Tools))
	}
	for _, tool := range list.Tools {
		if !strings.HasPrefix(tool.Name, "diet_") {
			t.Fatalf("unexpected tool: %s", tool.Name)
		}
	}
	in := map[string]any{"idempotency_key": "same-key", "action": "add", "name": "Arroz"}
	call(t, ctx, ca, "diet_update_inventory", in)
	if got := call(t, ctx, cb, "diet_list_inventory", nil); len(got["items"].([]any)) != 0 {
		t.Fatalf("second diary received first diary's data: %v", got)
	}
	in["name"] = "Feijão"
	call(t, ctx, cb, "diet_update_inventory", in)
	if got := call(t, ctx, ca, "diet_list_inventory", nil); got["items"].([]any)[0].(map[string]any)["name"] != "Arroz" {
		t.Fatalf("second diary changed first diary: %v", got)
	}
	if err := ca.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Ping(ctx); err == nil {
		t.Fatal("closed diary still responds to Ping")
	}
	reopened, err := diet.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	cr := connect(t, ctx, reopened)
	got := call(t, ctx, cr, "diet_list_inventory", nil)
	if len(got["items"].([]any)) != 1 || got["items"].([]any)[0].(map[string]any)["name"] != "Arroz" {
		t.Fatalf("inventory did not survive reopening: %v", got)
	}
	if _, err := os.Stat(os.Getenv("DIET_DB_PATH")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("environment database was touched: %v", err)
	}
}

func TestAdditionalCatalogImportedOnlyOnce(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	file := filepath.Join(root, "foods.json")
	if err := os.WriteFile(file, []byte(`[{"id":"custom:example","name":"Alimento sintético","source":"Fixture","per_100g":{"calories_kcal":123}}]`), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := diet.New(ctx, diet.Config{DBPath: filepath.Join(root, "diet.sqlite"), Timezone: "UTC", FoodsFile: file})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	count, err := d.FoodCount(ctx)
	if err != nil || count <= 1 {
		t.Fatalf("combined catalog missing: %d %v", count, err)
	}
	cs := connect(t, ctx, d)
	for _, id := range []string{"custom:example", "taco:182"} {
		got := call(t, ctx, cs, "diet_search_foods", map[string]any{"query": id})
		if got["matches"] != float64(1) || got["foods"].([]any)[0].(map[string]any)["id"] != id {
			t.Fatalf("missing legacy food %s: %v", id, got)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := diet.Migrate(ctx, diet.Config{DBPath: filepath.Join(root, "diet.sqlite"), Timezone: "UTC", FoodsFile: file}); err != nil {
		t.Fatalf("completed migration still depends on removed import file: %v", err)
	}
	reopened, err := diet.New(ctx, diet.Config{DBPath: filepath.Join(root, "diet.sqlite"), Timezone: "UTC", FoodsFile: file})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	cs = connect(t, ctx, reopened)
	got := call(t, ctx, cs, "diet_search_foods", map[string]any{"query": "custom:example"})
	if got["foods"].([]any)[0].(map[string]any)["per_100g"].(map[string]any)["calories_kcal"] != float64(123) {
		t.Fatalf("persisted import lost: %v", got)
	}

}

func TestInvalidConfigAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name string
		zone string
		file string
	}{
		{name: "missing timezone"},
		{name: "invalid timezone", zone: "not-a-timezone"},
		{name: "missing catalog", zone: "UTC", file: "missing.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "diet.sqlite")
			d, err := diet.New(context.Background(), diet.Config{DBPath: path, Timezone: tc.zone, FoodsFile: tc.file})
			if err == nil {
				_ = d.Close()
				t.Fatal("invalid config accepted")
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid config created database: %v", err)
			}
		})
	}
	for _, path := range []string{"", ":memory:"} {
		if d, err := diet.New(context.Background(), diet.Config{DBPath: path, Timezone: "UTC"}); err == nil {
			_ = d.Close()
			t.Fatalf("invalid persistent path %q accepted", path)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(t.TempDir(), "diet.sqlite")
	if _, err := diet.New(ctx, diet.Config{DBPath: path, Timezone: "UTC"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled constructor touched database: %v", err)
	}
}
