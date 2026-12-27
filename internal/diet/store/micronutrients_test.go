package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
)

func TestOptionalNutrientsPreserveExistingPrivateJSONAndHashes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	const meal = `{"id":"legacy","version":1,"occurred_at":"2026-11-29T15:00:00Z","items":[],"nutrients":{"calories_kcal":100,"protein_g":2,"carbohydrates_g":3,"fiber_g":0}}`
	const food = `{"id":"custom:legacy","name":"Fixture","version":1,"per_100g":{"calories_kcal":100}}`
	_, stamp, err := domain.Timestamp("2026-11-29T15:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	for _, seed := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO meals VALUES('legacy',1,?,?)`, []any{stamp, meal}},
		{`INSERT INTO requests VALUES('legacy-key','meal-hash','legacy')`, nil},
		{`INSERT INTO foods VALUES('custom:legacy',1,?,'legacy-food-key','food-hash')`, []any{food}},
	} {
		if _, err := s.db.Exec(seed.query, seed.args...); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate the previous private schema, retaining all existing diary data.
	if _, err := s.db.Exec(`ALTER TABLE inventory ADD COLUMN available INTEGER NOT NULL DEFAULT 1; ALTER TABLE inventory ADD COLUMN expires_on TEXT; DROP TABLE goal_plans; DROP TABLE goal_requests; UPDATE schema_version SET version=2`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	var version int
	if err := s.db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("schema: %d %v", version, err)
	}
	for _, fixture := range []struct{ table, body, hash string }{
		{"meals", meal, "meal-hash"}, {"foods", food, "food-hash"},
	} {
		var body, hash string
		if err := s.db.QueryRow(`SELECT body FROM ` + fixture.table + ` WHERE id IN ('legacy','custom:legacy')`).Scan(&body); err != nil || body != fixture.body {
			t.Fatalf("legacy %s rewritten: %q %v", fixture.table, body, err)
		}
		query := `SELECT hash FROM requests WHERE key='legacy-key'`
		if fixture.table == "foods" {
			query = `SELECT request_hash FROM foods WHERE id='custom:legacy'`
		}
		if err := s.db.QueryRow(query).Scan(&hash); err != nil || hash != fixture.hash {
			t.Fatalf("legacy hash changed: %q %v", hash, err)
		}
	}
	ctx := context.Background()
	if goals, err := s.GetGoals(ctx, "2026-12-01", "UTC"); err != nil || len(goals.Goals) != 0 {
		t.Fatalf("migrated goals: %+v %v", goals, err)
	}
	old, found, err := s.Replay(ctx, "legacy-key", "meal-hash")
	if err != nil || !found || old.Nutrients.Calcium != nil || old.Nutrients.B12 != nil {
		t.Fatalf("legacy replay: %+v %v", old, err)
	}
	totals, err := s.Totals(ctx, stamp, stamp+1)
	if err != nil || totals.Meals != 1 {
		t.Fatalf("legacy totals: %+v %v", totals, err)
	}
	for _, key := range []string{"calcium_mg", "vitamin_b12_ug", "vitamin_c_mg", "potassium_mg", "iron_mg", "saturated_fat_g", "unsaturated_fat_g"} {
		if !slices.Contains(totals.Nutrients.Partial, key) {
			t.Fatalf("legacy-only total omitted partial %s: %+v", key, totals)
		}
	}
	if totals.Nutrients.Calcium != nil || totals.Nutrients.B12 != nil || totals.Nutrients.VitaminC != nil || totals.Nutrients.Potassium != nil || totals.Nutrients.Iron != nil || totals.Nutrients.SaturatedFat != nil || totals.Nutrients.UnsaturatedFat != nil {
		t.Fatalf("legacy unknowns became zero: %+v", totals)
	}
	empty, err := s.Totals(ctx, stamp+1, stamp+2)
	if err != nil || empty.Meals != 0 || len(empty.Nutrients.Partial) != 0 || *empty.Nutrients.Calcium != 0 || *empty.Nutrients.B12 != 0 || *empty.Nutrients.VitaminC != 0 || *empty.Nutrients.Potassium != 0 || *empty.Nutrients.Iron != 0 || *empty.Nutrients.SaturatedFat != 0 || *empty.Nutrients.UnsaturatedFat != 0 {
		t.Fatalf("empty period: %+v %v", empty, err)
	}
}
