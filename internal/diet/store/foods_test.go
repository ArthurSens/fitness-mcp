package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
)

func TestVersionOneMigrationPreservesMealsAndRetries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	original := domain.Meal{ID: "old-meal", Version: 1, OccurredAt: "2026-11-29T12:00:00-03:00", Nutrients: domain.Nutrients{Calories: 123}}
	saved, _, err := s.Create(ctx, "old-key", "old-hash", original)
	if err != nil {
		t.Fatal(err)
	}
	// Reproduce the previous schema, including existing meals and request keys.
	if _, err := s.db.Exec(`DROP TABLE foods; ALTER TABLE inventory DROP COLUMN expires_on; DROP TABLE catalog_seed; DROP TABLE catalog_seed_foods; UPDATE schema_version SET version=1`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = migrateFixture(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	replay, found, err := s.Replay(ctx, "old-key", "old-hash")
	if err != nil || !found || !reflect.DeepEqual(replay, saved) {
		t.Fatalf("migration altered meal/retry: %+v %v", replay, err)
	}
	foods, err := s.Foods(ctx)
	if err != nil || len(foods) != 597 {
		t.Fatalf("foods: %+v %v", foods, err)
	}
	var version int
	if err := s.db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || version != 6 {
		t.Fatalf("schema %d %v", version, err)
	}
}
