package store

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"
)

func TestInventoryVersionThreeMigrationPreservesStateAndReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v3.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Reconstruct a v3 database with an original request hash and result.
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(`{"Name":"arroz","Action":"add"}`)))
	_, err = s.db.Exec(`
 ALTER TABLE inventory DROP COLUMN expires_on;
 DELETE FROM foods WHERE id LIKE 'taco:%'; DROP TABLE catalog_seed; DROP TABLE catalog_seed_foods; UPDATE schema_version SET version=3;
 INSERT INTO inventory VALUES('arroz','Arroz',1,1,'2026-12-01T12:00:00Z');
 INSERT INTO inventory_requests VALUES(?,?,?);`, "old-add", hash,
		`{"name":"Arroz","available":true,"version":1,"updated_at":"2026-12-01T12:00:00Z"}`)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = migrateFixture(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	ctx := context.Background()
	list, err := s.ListInventory(ctx, 1, 0)
	if err != nil || len(list.Items) != 1 || list.Items[0].ExpiresOn != nil || list.Items[0].Version != 1 {
		t.Fatalf("migration changed stock: %+v %v", list, err)
	}
	expiry := "2026-12-31"
	changed, err := s.SetInventory(ctx, "new-date", "new-hash", "arroz", "Arroz", true, &expiry, true)
	if err != nil || changed.Item.ExpiresOn == nil || *changed.Item.ExpiresOn != expiry {
		t.Fatalf("new expiry: %+v %v", changed, err)
	}
	replay, err := s.SetInventory(ctx, "old-add", hash, "arroz", "Arroz", true, nil, false)
	if err != nil || !replay.Replayed || replay.Item.ExpiresOn != nil || replay.Item.Version != 1 {
		t.Fatalf("legacy replay: %+v %v", replay, err)
	}
	list, err = s.ListInventory(ctx, 1, 0)
	if err != nil || len(list.Items) != 1 || list.Items[0].ExpiresOn == nil || *list.Items[0].ExpiresOn != expiry || list.Items[0].Version != 2 {
		t.Fatalf("replay changed migrated stock: %+v %v", list, err)
	}
}
