package store

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"
)

func TestVersionThreeRejectedWithoutChangingInventoryAndReplay(t *testing.T) {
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
	assertOldDatabaseUnchanged(t, path)
}
