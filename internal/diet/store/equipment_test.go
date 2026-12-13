package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEquipmentVersionFourMigrationPreservesFoodStock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v4.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	expiry := "2026-12-31"
	before, err := s.SetInventory(ctx, "food-add", "hash", "arroz", "Arroz", true, &expiry, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DROP TABLE kitchen_equipment; DROP TABLE kitchen_equipment_requests; DELETE FROM foods WHERE id LIKE 'taco:%'; DROP TABLE catalog_seed; DROP TABLE catalog_seed_foods; UPDATE schema_version SET version=4;`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = migrateFixture(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	stock, err := s.ListInventory(ctx, 100, 0)
	if err != nil || len(stock.Items) != 1 || !reflect.DeepEqual(stock.Items[0], before.Item) {
		t.Fatalf("migration altered stock: %+v %v", stock, err)
	}
	replay, err := s.SetInventory(ctx, "food-add", "hash", "arroz", "Arroz", true, &expiry, true)
	if err != nil || !replay.Replayed || !reflect.DeepEqual(replay.Item, before.Item) {
		t.Fatalf("migration altered food replay: %+v %v", replay, err)
	}
	equipment, err := s.ListEquipment(ctx, 100, 0)
	if err != nil || len(equipment.Items) != 0 || equipment.Items == nil {
		t.Fatalf("equipment not empty: %+v %v", equipment, err)
	}
	if _, err := s.SetEquipment(ctx, "equipment-add", "hash", "forno", "Forno", true, nil, false); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := s.db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || version != 6 {
		t.Fatalf("schema %d %v", version, err)
	}
}
