package store

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
)

func migrateFixture(t *testing.T, path string) (*Store, error) {
	t.Helper()
	seed, err := catalog.InitialSeed("")
	if err != nil {
		t.Fatal(err)
	}
	return Migrate(context.Background(), path, seed)
}

func TestSeedSnapshotAndNoReseed(t *testing.T) {
	ctx := context.Background()
	seed, err := catalog.InitialSeed("")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "diet.sqlite")
	s, err := CreatePrivate(ctx, path, seed)
	if err != nil {
		t.Fatal(err)
	}
	var edition, hash, stamp string
	var count int
	if err := s.db.QueryRow(`SELECT seed_edition,seed_sha256,seed_count,seeded_at FROM catalog_seed`).Scan(&edition, &hash, &count, &stamp); err != nil {
		t.Fatal(err)
	}
	if edition != seed.Edition || hash != seed.SHA256 || count != len(seed.Foods) || stamp == "" {
		t.Fatal("incomplete seed metadata")
	}
	foods, err := s.Foods(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]catalog.Food{}
	for _, food := range foods {
		byID[food.ID] = food
	}
	for _, original := range seed.Foods {
		stored := byID[original.ID]
		if !reflect.DeepEqual(stored.Per100g, original.Per100g) || !reflect.DeepEqual(stored.TraceNutrients, original.TraceNutrients) || !reflect.DeepEqual(stored.NotApplicableNutrients, original.NotApplicableNutrients) || stored.Source != original.Source {
			t.Fatalf("reference was changed: %s", original.ID)
		}
	}
	// Removing a food from the working table must not cause fallback/reimport.
	if _, err := s.db.Exec(`DELETE FROM foods WHERE id='taco:182'; UPDATE catalog_seed SET seed_edition='older-edition'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenPrivate(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.Food(ctx, "taco:182"); err != ErrNotFound {
		t.Fatalf("reopen reseeded absent food: %v", err)
	}
	if err := s.db.QueryRow(`SELECT seed_edition FROM catalog_seed`).Scan(&edition); err != nil || edition != "older-edition" {
		t.Fatalf("reopen changed seed edition: %s %v", edition, err)
	}
	var originals int
	if err := s.db.QueryRow(`SELECT count(*) FROM catalog_seed_foods`).Scan(&originals); err != nil || originals != len(seed.Foods) {
		t.Fatalf("reference snapshots lost: %d %v", originals, err)
	}
}

func TestProvisioningRollsBackSchemaAndSeedTogether(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "incomplete.sqlite")
	db, err := connect(ctx, path, true)
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{db: db}
	// Simulate a storage failure during the second food insertion, after the
	// first row has been written. This fixture is never a production database.
	_, err = db.Exec(`CREATE TABLE foods(id TEXT PRIMARY KEY,version INTEGER NOT NULL,body TEXT NOT NULL,request_key TEXT NOT NULL UNIQUE,request_hash TEXT NOT NULL);
CREATE TRIGGER fail_seed BEFORE INSERT ON foods WHEN NEW.id='taco:2' BEGIN SELECT RAISE(ABORT,'synthetic failure'); END;`)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := catalog.InitialSeed("")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.initialize(ctx, seed); err == nil || !strings.Contains(err.Error(), "synthetic failure") {
		t.Fatalf("failure not injected: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM foods`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial seed persisted: %d %v", count, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name IN ('schema_version','catalog_seed','catalog_seed_foods','meals')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial schema persisted: %d %v", count, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenPrivate(ctx, path); err == nil {
		t.Fatal("incomplete provision accepted")
	}
	if _, err := CreatePrivate(ctx, path, seed); !os.IsExist(err) {
		t.Fatalf("incomplete destination overwritten: %v", err)
	}
}

func TestRejectUnsupportedAndDamagedDatabasesWithoutRepair(t *testing.T) {
	ctx := context.Background()
	for _, mutation := range []string{
		`UPDATE schema_version SET version=999`,
		`DELETE FROM catalog_seed`,
		`DROP TABLE meals`,
		`DELETE FROM catalog_seed_foods WHERE id='taco:1'`,
	} {
		t.Run(mutation, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "diet.sqlite")
			s, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(mutation); err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := OpenPrivate(ctx, path); err == nil {
				t.Fatal("damaged/unsupported database accepted")
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatal("rejected database was modified")
			}
		})
	}
}

func TestManualMigrationPreservesFoodCorrectionsAndIsRepeatable(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v5.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	food := catalog.Food{ID: "custom:existing", Name: "Original custom food", Source: "Synthetic label", Version: 3, Per100g: catalog.Values{Calories: new(float64(123))}}
	if _, err := s.CreateFood(ctx, "custom-operation", "custom-hash", food); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM foods WHERE id LIKE 'taco:%'; DROP TABLE catalog_seed; DROP TABLE catalog_seed_foods; UPDATE schema_version SET version=5`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenPrivate(ctx, path); err == nil {
		t.Fatal("old schema migrated automatically")
	}
	s, err = migrateFixture(t, path)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.Food(ctx, food.ID)
	if err != nil || !reflect.DeepEqual(saved, food) {
		t.Fatalf("migration modified custom food: %+v %v", saved, err)
	}
	replayed, err := s.CreateFood(ctx, "custom-operation", "custom-hash", food)
	if err != nil || !reflect.DeepEqual(replayed, food) {
		t.Fatalf("migration lost idempotency: %+v %v", replayed, err)
	}
	base, err := s.Food(ctx, "taco:182")
	if err != nil {
		t.Fatal(err)
	}
	base.Name = "User correction after migration"
	if _, err := s.UpdateFood(ctx, base, 1); err != nil {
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
	base, err = s.Food(ctx, "taco:182")
	if err != nil || base.Name != "User correction after migration" {
		t.Fatalf("repeated migration overwrote correction: %+v %v", base, err)
	}
}

func TestMigrationFailureCanBeRetriedWithoutLosingData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.SetInventory(ctx, "stock-operation", "stock-hash", "arroz", "Arroz", true, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec(`DELETE FROM foods WHERE id LIKE 'taco:%'; DROP TABLE catalog_seed; DROP TABLE catalog_seed_foods; UPDATE schema_version SET version=5;
CREATE TRIGGER fail_migration BEFORE INSERT ON foods WHEN NEW.id='taco:2' BEGIN SELECT RAISE(ABORT,'synthetic failure'); END;`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateFixture(t, path); err == nil || !strings.Contains(err.Error(), "synthetic failure") {
		t.Fatalf("migration failure not injected: %v", err)
	}
	db, err := connect(ctx, path, false)
	if err != nil {
		t.Fatal(err)
	}
	var version, count int
	if err := db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || version != 5 {
		t.Fatalf("partial schema migration: %d %v", version, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM foods`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial reference import: %d %v", count, err)
	}
	if _, err := db.Exec(`DROP TRIGGER fail_migration`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = migrateFixture(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	replayed, err := s.SetInventory(ctx, "stock-operation", "stock-hash", "arroz", "Arroz", true, nil, false)
	if err != nil || !replayed.Replayed || !reflect.DeepEqual(replayed.Item, before.Item) {
		t.Fatalf("migration retry lost inventory/replay: %+v %v", replayed, err)
	}
}

func TestSQLiteReconnectionCannotRecreateMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "diet.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	s.db.SetMaxIdleConns(0)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := s.Ping(context.Background()); err == nil {
		t.Fatal("SQLite recreated missing file on reconnect")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("missing file recreated: %v", err)
	}
}
