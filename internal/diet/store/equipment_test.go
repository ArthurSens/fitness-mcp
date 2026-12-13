package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestVersionFourRejectedWithoutChangingFoodStock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v4.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	expiry := "2026-12-31"
	_, err = s.SetInventory(ctx, "food-add", "hash", "arroz", "Arroz", true, &expiry, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DROP TABLE kitchen_equipment; DROP TABLE kitchen_equipment_requests; DELETE FROM foods WHERE id LIKE 'taco:%'; DROP TABLE catalog_seed; DROP TABLE catalog_seed_foods; UPDATE schema_version SET version=4;`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	assertOldDatabaseUnchanged(t, path)
}
