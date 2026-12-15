package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

func TestPrivateReopenPreservesMicronutrientsWithoutInferringLipids(t *testing.T) {
	path := filepath.Join(t.TempDir(), "micros.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	const body = `{"id":"micros","version":1,"occurred_at":"2026-11-29T15:00:00Z","items":[],"nutrients":{"calories_kcal":100,"protein_g":2,"carbohydrates_g":3,"fiber_g":0,"calcium_mg":200,"vitamin_b12_ug":0.8,"vitamin_c_mg":12,"potassium_mg":300,"iron_mg":2}}`
	if _, err := s.db.Exec(`INSERT INTO meals VALUES('micros',1,1,?)`, body); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO requests VALUES('old-key','old-hash','micros')`); err != nil {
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
	var raw string
	if err := s.db.QueryRow(`SELECT body FROM meals`).Scan(&raw); err != nil || raw != body {
		t.Fatalf("reopen changed snapshot: %q %v", raw, err)
	}
	ctx := context.Background()
	m, found, err := s.Replay(ctx, "old-key", "old-hash")
	if err != nil || !found || m.Nutrients.SaturatedFat != nil || m.Nutrients.UnsaturatedFat != nil || *m.Nutrients.B12 != .8 {
		t.Fatalf("micronutrient replay changed: %+v %v", m, err)
	}
	totals, err := s.Totals(ctx, 0, 2)
	if err != nil || totals.Meals != 1 || *totals.Nutrients.Calcium != 200 || *totals.Nutrients.Potassium != 300 {
		t.Fatalf("micronutrient totals changed: %+v %v", totals, err)
	}
	if totals.Nutrients.SaturatedFat != nil || totals.Nutrients.UnsaturatedFat != nil || !slices.Equal(totals.Nutrients.Partial, []string{"saturated_fat_g", "unsaturated_fat_g"}) {
		t.Fatalf("unknown lipid classes were filled: %+v", totals)
	}
}
