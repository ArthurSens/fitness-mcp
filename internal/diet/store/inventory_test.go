package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryMigrationPreservesPresenceAndReplay(t *testing.T) {
	for _, version := range []int{2, 3} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "legacy.sqlite")
			s, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			const original = `{"name":"Arroz","available":true,"version":1,"updated_at":"2026-12-01T12:00:00Z","expires_on":"2026-12-10"}`
			// Include both an available item and a tombstone from a later removal.
			_, err = s.db.Exec(`ALTER TABLE inventory ADD COLUMN expires_on TEXT;
INSERT INTO inventory VALUES('banana','Banana',1,3,'2026-12-02T12:00:00Z','2020-01-01');
INSERT INTO inventory VALUES('arroz','Arroz',0,2,'2026-12-02T12:00:00Z','2026-12-10');
INSERT INTO inventory_requests VALUES('old-add','original-hash',?);`, original)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(`UPDATE schema_version SET version=?`, version); err != nil {
				t.Fatal(err)
			}
			if version == 2 {
				if _, err := s.db.Exec(`DROP TABLE goal_plans; DROP TABLE goal_requests`); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := s.db.Exec(`INSERT INTO goal_plans VALUES(1,'2026-12-01','{}'); INSERT INTO goal_requests VALUES('goal','goal-hash','{}')`); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s, err = OpenPrivate(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.Close() }()
			var gotVersion int
			if err := s.db.QueryRow(`SELECT version FROM schema_version`).Scan(&gotVersion); err != nil || gotVersion != schemaVersion {
				t.Fatalf("schema: %d %v", gotVersion, err)
			}
			if _, err := s.db.Exec(`SELECT expires_on FROM inventory`); err == nil {
				t.Fatal("migration retained expiry column")
			}
			list, err := s.ListInventory(ctx, 100, 0)
			if err != nil || len(list.Items) != 1 || list.Items[0] != (InventoryItem{Name: "Banana", Available: true, Version: 3, UpdatedAt: "2026-12-02T12:00:00Z"}) {
				t.Fatalf("migrated inventory: %+v %v", list, err)
			}
			var raw, hash string
			if err := s.db.QueryRow(`SELECT result,hash FROM inventory_requests WHERE key='old-add'`).Scan(&raw, &hash); err != nil || raw != original || hash != "original-hash" {
				t.Fatalf("historical request changed: %s %s %v", raw, hash, err)
			}
			replay, err := s.SetInventory(ctx, "old-add", hash, "arroz", "Arroz", true)
			if err != nil || !replay.Replayed || !replay.Item.Available || replay.Item.Version != 1 {
				t.Fatalf("historical replay: %+v %v", replay, err)
			}
			body, err := json.Marshal(replay)
			if err != nil || strings.Contains(string(body), "expires_on") {
				t.Fatalf("replay exposed removed field: %s %v", body, err)
			}
			if _, err := s.SetInventory(ctx, "old-add", "different-hash", "arroz", "Arroz", true); !errors.Is(err, ErrKeyConflict) {
				t.Fatalf("old key no longer reserved: %v", err)
			}
			list, err = s.ListInventory(ctx, 100, 0)
			if err != nil || len(list.Items) != 1 || list.Items[0].Name != "Banana" {
				t.Fatalf("replay resurrected removed item: %+v %v", list, err)
			}
			added, err := s.SetInventory(ctx, "new-add", "new-hash", "arroz", "Arroz", true)
			if err != nil || added.Item.Version != 3 || !added.Item.Available {
				t.Fatalf("write after migration: %+v %v", added, err)
			}
			if version == 3 {
				if err := s.db.QueryRow(`SELECT hash FROM goal_requests WHERE key='goal'`).Scan(&hash); err != nil || hash != "goal-hash" {
					t.Fatalf("goal request changed: %s %v", hash, err)
				}
				var count int
				if err := s.db.QueryRow(`SELECT count(*) FROM goal_plans`).Scan(&count); err != nil || count != 1 {
					t.Fatalf("goals lost: %d %v", count, err)
				}
			}
		})
	}
}

func TestInventoryMigrationRollsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec(`ALTER TABLE inventory ADD COLUMN expires_on TEXT;
DROP TABLE goal_plans; DROP TABLE goal_requests; UPDATE schema_version SET version=2;
INSERT INTO inventory VALUES('banana','Banana',1,1,'2026-12-01T12:00:00Z','2026-12-10');
CREATE TRIGGER fail_version BEFORE UPDATE ON schema_version BEGIN SELECT RAISE(ABORT,'synthetic migration failure'); END;`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenPrivate(ctx, path); err == nil || !strings.Contains(err.Error(), "synthetic migration failure") {
		t.Fatalf("migration failure not reported: %v", err)
	}
	db, err := connect(ctx, path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var version, goals int
	var expiry string
	if err := db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || version != 2 {
		t.Fatalf("version changed after rollback: %d %v", version, err)
	}
	if err := db.QueryRow(`SELECT expires_on FROM inventory WHERE name_key='banana'`).Scan(&expiry); err != nil || expiry != "2026-12-10" {
		t.Fatalf("expiry lost after rollback: %s %v", expiry, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name IN ('goal_plans','goal_requests')`).Scan(&goals); err != nil || goals != 0 {
		t.Fatalf("partial migration persisted: %d %v", goals, err)
	}
}
