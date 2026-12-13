package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorRejectsOldDatabaseWithoutModification(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "diet.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_version(version INTEGER NOT NULL); INSERT INTO schema_version VALUES(5)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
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
	if err := run(); err == nil || !strings.Contains(err.Error(), "antigo") {
		t.Fatalf("old database not rejected: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("doctor changed old database")
	}
	if _, err := os.Stat(filepath.Join(root, "garmin")); !os.IsNotExist(err) {
		t.Fatalf("doctor accessed Garmin storage: %v", err)
	}
}
