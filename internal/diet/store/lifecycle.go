package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
)

const schemaVersion = 4

func connect(ctx context.Context, path string, create bool) (*sql.DB, error) {
	if path == "" || path == ":memory:" {
		return nil, fmt.Errorf("informe um caminho persistente para SQLite")
	}
	if create {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
	}
	if !create {
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("banco deve ser um arquivo regular")
		}
	}
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE | os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if create {
		if err = os.Chmod(path, 0600); err != nil {
			return nil, err
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "mode=rw"}
	// SQLite itself must also refuse creation, including when a pooled
	// connection is reopened after the file has disappeared.
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err = db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// CreatePrivate reserves the destination exclusively. Schema, seed foods,
// reference snapshots and completion metadata commit in one transaction.
// Failed provisioning may leave an incomplete file, which OpenPrivate rejects.
func CreatePrivate(ctx context.Context, path string, seed catalog.Seed) (*Store, error) {
	db, err := connect(ctx, path, true)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err = s.initialize(ctx, seed); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func OpenPrivate(ctx context.Context, path string) (*Store, error) {
	db, err := connect(ctx, path, false)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err = validatePrivate(ctx, db); err == nil {
		err = configure(ctx, db)
	}
	if err == nil {
		err = s.migrate(ctx)
	}
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func configure(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL;`)
	return err
}

func validatePrivate(ctx context.Context, db *sql.DB) error {
	var version, rows int
	if err := db.QueryRowContext(ctx, `SELECT count(*),min(version) FROM schema_version`).Scan(&rows, &version); err != nil || rows != 1 {
		return fmt.Errorf("schema alimentar ausente ou incompleto")
	}
	if version != 2 && version != 3 && version != schemaVersion {
		return fmt.Errorf("versão de banco incompatível")
	}

	var edition, hash, stamp string
	var count, references int
	if err := db.QueryRowContext(ctx, `SELECT seed_edition,seed_sha256,seed_count,seeded_at FROM catalog_seed WHERE id=1`).Scan(&edition, &hash, &count, &stamp); err != nil || edition == "" || len(hash) != 64 || stamp == "" || count < 1 {
		return fmt.Errorf("catálogo privado ausente ou provisionamento incompleto")
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM catalog_seed_foods`).Scan(&references); err != nil || references != count {
		return fmt.Errorf("referências do catálogo privado incompletas")
	}
	// Do not repair missing tables with CREATE IF NOT EXISTS: that would turn
	// a damaged diary into a seemingly empty diary.
	for _, query := range []string{
		`SELECT id,version,occurred_at,body FROM meals LIMIT 0`,
		`SELECT key,hash,meal_id FROM requests LIMIT 0`,
		`SELECT id,version,body,request_key,request_hash FROM foods LIMIT 0`,
		`SELECT name_key,name,version,updated_at FROM inventory LIMIT 0`,
		`SELECT key,hash,result FROM inventory_requests LIMIT 0`,
		`SELECT name_key,name,description,available,version,updated_at FROM kitchen_equipment LIMIT 0`,
		`SELECT key,hash,result FROM kitchen_equipment_requests LIMIT 0`,
	} {
		r, err := db.QueryContext(ctx, query)
		if err != nil {
			return fmt.Errorf("schema do diário privado incompleto: %w", err)
		}
		if err = r.Close(); err != nil {
			return err
		}
	}
	if version < 4 {
		rows, err := db.QueryContext(ctx, `SELECT available,expires_on FROM inventory LIMIT 0`)
		if err != nil {
			return fmt.Errorf("schema do inventário incompleto: %w", err)
		}
		if err = rows.Close(); err != nil {
			return err
		}
	}
	if version >= 3 {
		for _, query := range []string{
			`SELECT version,effective_from,body FROM goal_plans LIMIT 0`,
			`SELECT key,hash,result FROM goal_requests LIMIT 0`,
		} {
			rows, err := db.QueryContext(ctx, query)
			if err != nil {
				return fmt.Errorf("schema de metas incompleto: %w", err)
			}
			if err = rows.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}

// Upgrade only validated private schemas, atomically, without reseeding or
// repairing damaged diaries. Historical request hashes and results stay intact.
func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err = tx.QueryRowContext(ctx, `SELECT version FROM schema_version`).Scan(&version); err != nil {
		return err
	}
	if version == schemaVersion {
		return nil
	}
	if version != 2 && version != 3 {
		return fmt.Errorf("versão de banco incompatível")
	}
	if version == 2 {
		if _, err = tx.ExecContext(ctx, goalsSchema); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM inventory WHERE available=0;
ALTER TABLE inventory DROP COLUMN available;
ALTER TABLE inventory DROP COLUMN expires_on;
UPDATE schema_version SET version=4;`); err != nil {
		return err
	}
	return tx.Commit()
}

const goalsSchema = `CREATE TABLE goal_plans(version INTEGER PRIMARY KEY,effective_from TEXT NOT NULL,body TEXT NOT NULL);
CREATE INDEX goals_date ON goal_plans(effective_from,version);
CREATE TABLE goal_requests(key TEXT PRIMARY KEY,hash TEXT NOT NULL,result TEXT NOT NULL);`

func (s *Store) initialize(ctx context.Context, seed catalog.Seed) error {
	// Reject incompatible versions before any DDL.
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='schema_version'`).Scan(&exists); err != nil {
		return err
	}
	if exists != 0 {
		return fmt.Errorf("banco já inicializado")
	}
	if err := configure(ctx, s.db); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL);
INSERT INTO schema_version SELECT 4 WHERE NOT EXISTS (SELECT 1 FROM schema_version);
CREATE TABLE IF NOT EXISTS meals(id TEXT PRIMARY KEY,version INTEGER NOT NULL,occurred_at INTEGER NOT NULL,body TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS meals_time ON meals(occurred_at,id);
CREATE TABLE IF NOT EXISTS requests(key TEXT PRIMARY KEY,hash TEXT NOT NULL,meal_id TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS foods(id TEXT PRIMARY KEY,version INTEGER NOT NULL,body TEXT NOT NULL,request_key TEXT NOT NULL UNIQUE,request_hash TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS inventory(name_key TEXT PRIMARY KEY,name TEXT NOT NULL,version INTEGER NOT NULL,updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS inventory_requests(key TEXT PRIMARY KEY,hash TEXT NOT NULL,result TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS kitchen_equipment(name_key TEXT PRIMARY KEY,name TEXT NOT NULL,description TEXT,available INTEGER NOT NULL,version INTEGER NOT NULL,updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS kitchen_equipment_requests(key TEXT PRIMARY KEY,hash TEXT NOT NULL,result TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS catalog_seed(id INTEGER PRIMARY KEY CHECK(id=1),seed_edition TEXT NOT NULL DEFAULT '',seed_sha256 TEXT NOT NULL DEFAULT '',seed_count INTEGER NOT NULL DEFAULT 0,seeded_at TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS catalog_seed_foods(id TEXT PRIMARY KEY,body TEXT NOT NULL);`+goalsSchema)
	if err != nil {
		return err
	}
	if err = seedPrivate(ctx, tx, seed); err != nil {
		return err
	}

	return tx.Commit()
}

func seedPrivate(ctx context.Context, tx *sql.Tx, seed catalog.Seed) error {
	if seed.Edition == "" || len(seed.SHA256) != 64 || len(seed.Foods) == 0 {
		return fmt.Errorf("carga inicial inválida")
	}
	if _, err := catalog.FromFoods(seed.Foods); err != nil {
		return err
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	for _, food := range seed.Foods {
		original, err := json.Marshal(food)
		if err != nil {
			return err
		}
		food.Version, food.CreatedAt, food.UpdatedAt = 1, stamp, stamp
		food.Provenance = &catalog.Provenance{ReferenceCatalog: seed.Edition, ReferenceSource: food.Source}
		raw, err := json.Marshal(food)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO foods(id,version,body,request_key,request_hash) VALUES(?,?,?,?,?)`, food.ID, 1, string(raw), "seed:"+food.ID, seed.SHA256); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO catalog_seed_foods(id,body) VALUES(?,?)`, food.ID, string(original)); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO catalog_seed(id,seed_edition,seed_sha256,seed_count,seeded_at) VALUES(1,?,?,?,?)`, seed.Edition, seed.SHA256, len(seed.Foods), stamp)
	return err
}
