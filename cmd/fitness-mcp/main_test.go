package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArthurSens/fitness-mcp/diet"
)

func TestDietMigrationRequiresExplicitCommand(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "diet.sqlite")
	cfg := diet.Config{DBPath: path, Timezone: "UTC"}
	d, err := diet.Create(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`DELETE FROM foods WHERE id LIKE 'taco:%'; DROP TABLE catalog_seed; DROP TABLE catalog_seed_foods; UPDATE schema_version SET version=5`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FITNESS_DATA_DIR", root)
	t.Setenv("DIET_DB_PATH", path)
	t.Setenv("FITNESS_TIMEZONE", "UTC")
	t.Setenv("DIET_FOODS_FILE", "")
	t.Setenv("GARMIN_TOKEN_FILE", filepath.Join(root, "no-garmin-session.json"))
	previous := os.Args
	t.Cleanup(func() { os.Args = previous })
	os.Args = []string{"fitness-mcp", "doctor"}
	if err := run(); err == nil || !strings.Contains(err.Error(), "diet migrate") {
		t.Fatalf("old database not rejected with migration instructions: %v", err)
	}
	os.Args = []string{"fitness-mcp", "diet", "migrate"}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatalf("repeating explicit migration: %v", err)
	}
	d, err = diet.Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	count, err := d.FoodCount(context.Background())
	if err != nil || count != 597 {
		t.Fatalf("migrated food count: %d %v", count, err)
	}
	if _, err := os.Stat(filepath.Join(root, "garmin")); !os.IsNotExist(err) {
		t.Fatalf("diet migration accessed Garmin storage: %v", err)
	}
}
