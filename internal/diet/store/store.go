package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("registro não encontrado")
var ErrConflict = errors.New("versão desatualizada; consulte list_meals antes de alterar")
var ErrKeyConflict = errors.New("idempotency_key já utilizada com outro conteúdo")
var ErrDeleted = errors.New("registro dessa idempotency_key foi excluído; use outra chave para uma nova refeição")

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if path == "" || path == ":memory:" {
		return nil, fmt.Errorf("informe um caminho persistente para SQLite")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("não foi possível criar diretório de dados")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir banco")
	}
	_ = f.Close()
	if err := os.Chmod(path, 0600); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	_, err = db.Exec(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL);
INSERT INTO schema_version SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM schema_version);
CREATE TABLE IF NOT EXISTS meals(id TEXT PRIMARY KEY,version INTEGER NOT NULL,occurred_at INTEGER NOT NULL,body TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS meals_time ON meals(occurred_at,id);
CREATE TABLE IF NOT EXISTS requests(key TEXT PRIMARY KEY,hash TEXT NOT NULL,meal_id TEXT NOT NULL);`)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	var version int
	if err = db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || (version < 1 || version > 5) {
		_ = db.Close()
		return nil, fmt.Errorf("versão de banco incompatível")
	}

	tx, err := db.Begin()
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	_, err = tx.Exec(`CREATE TABLE IF NOT EXISTS foods (
 id TEXT PRIMARY KEY, version INTEGER NOT NULL, body TEXT NOT NULL,
 request_key TEXT NOT NULL UNIQUE, request_hash TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS inventory (
 name_key TEXT PRIMARY KEY, name TEXT NOT NULL, available INTEGER NOT NULL,
 version INTEGER NOT NULL, updated_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS inventory_requests (
 key TEXT PRIMARY KEY, hash TEXT NOT NULL, result TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS kitchen_equipment (
 name_key TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT,
 available INTEGER NOT NULL, version INTEGER NOT NULL, updated_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS kitchen_equipment_requests (
 key TEXT PRIMARY KEY, hash TEXT NOT NULL, result TEXT NOT NULL);
 UPDATE schema_version SET version=5;`)
	if err == nil && version < 4 {
		_, err = tx.Exec("ALTER TABLE inventory ADD COLUMN expires_on TEXT")
	}
	if err != nil {
		_ = tx.Rollback()
		_ = db.Close()
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
func decode(raw string) (domain.Meal, error) {
	var m domain.Meal
	err := json.Unmarshal([]byte(raw), &m)
	return m, err
}

// Requests are kept after deletion, preventing a retried create from resurrecting a meal.
func (s *Store) Create(ctx context.Context, key, hash string, m domain.Meal) (domain.Meal, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return m, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var oldHash, id string
	err = tx.QueryRowContext(ctx, `SELECT hash,meal_id FROM requests WHERE key=?`, key).Scan(&oldHash, &id)
	if err == nil {
		if oldHash != hash {
			return m, false, ErrKeyConflict
		}
		var raw string
		if err = tx.QueryRowContext(ctx, `SELECT body FROM meals WHERE id=?`, id).Scan(&raw); errors.Is(err, sql.ErrNoRows) {
			return m, false, ErrDeleted
		} else if err != nil {
			return m, false, err
		}
		old, err := decode(raw)
		return old, true, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return m, false, err
	}
	_, ts, err := domain.Timestamp(m.OccurredAt)
	if err != nil {
		return m, false, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return m, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO meals VALUES(?,?,?,?)`, m.ID, m.Version, ts, string(raw)); err != nil {
		return m, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO requests VALUES(?,?,?)`, key, hash, m.ID); err != nil {
		return m, false, err
	}
	return m, false, tx.Commit()
}
func (s *Store) Replay(ctx context.Context, key, hash string) (domain.Meal, bool, error) {
	var h, id string
	err := s.db.QueryRowContext(ctx, `SELECT hash,meal_id FROM requests WHERE key=?`, key).Scan(&h, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Meal{}, false, nil
	}
	if err != nil {
		return domain.Meal{}, false, err
	}
	if h != hash {
		return domain.Meal{}, false, ErrKeyConflict
	}
	m, err := s.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return m, false, ErrDeleted
	}
	return m, true, err
}
func (s *Store) Get(ctx context.Context, id string) (domain.Meal, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT body FROM meals WHERE id=?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Meal{}, ErrNotFound
	}
	if err != nil {
		return domain.Meal{}, err
	}
	return decode(raw)
}
func (s *Store) Update(ctx context.Context, m domain.Meal, expected int) (domain.Meal, error) {
	m.Version = expected + 1
	m.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	_, ts, err := domain.Timestamp(m.OccurredAt)
	if err != nil {
		return m, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return m, err
	}
	r, err := s.db.ExecContext(ctx, `UPDATE meals SET version=?,occurred_at=?,body=? WHERE id=? AND version=?`, m.Version, ts, string(raw), m.ID, expected)
	if err != nil {
		return m, err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return m, err
	}
	if n != 1 {
		return m, ErrConflict
	}
	return m, nil
}
func (s *Store) Delete(ctx context.Context, id string, expected int) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM meals WHERE id=? AND version=?`, id, expected)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}

type List struct {
	Meals      []domain.Meal `json:"meals"`
	NextOffset *int          `json:"next_offset"`
	Storage    string        `json:"storage"`
}

func (s *Store) List(ctx context.Context, start, end int64, limit, offset int) (List, error) {
	out := List{Meals: []domain.Meal{}, Storage: "local"}
	rows, err := s.db.QueryContext(ctx, `SELECT body FROM meals WHERE occurred_at>=? AND occurred_at<? ORDER BY occurred_at,id LIMIT ? OFFSET ?`, start, end, limit+1, offset)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		m, e := decode(raw)
		if e != nil {
			return out, e
		}
		out.Meals = append(out.Meals, m)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if len(out.Meals) > limit {
		out.Meals = out.Meals[:limit]
		next := offset + limit
		out.NextOffset = &next
	}
	return out, nil
}

type Totals struct {
	StartDate      string           `json:"start_date"`
	EndDate        string           `json:"end_date"`
	Timezone       string           `json:"timezone"`
	Meals          int              `json:"meal_count"`
	EstimatedMeals int              `json:"estimated_meal_count"`
	Nutrients      domain.Nutrients `json:"nutrients"`
	Storage        string           `json:"storage"`
	Coverage       string           `json:"coverage"`
}

func (s *Store) Totals(ctx context.Context, start, end int64) (Totals, error) {
	out := Totals{Nutrients: domain.ZeroNutrients(), Storage: "local", Coverage: "Somente refeições registradas neste MCP; não inclui registros externos nem comprova que todas as refeições foram informadas."}
	rows, err := s.db.QueryContext(ctx, `SELECT body FROM meals WHERE occurred_at>=? AND occurred_at<?`, start, end)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		m, e := decode(raw)
		if e != nil {
			return out, e
		}
		out.Meals++
		if out.Meals == 1 {
			out.Nutrients = m.Nutrients
		} else {
			out.Nutrients = out.Nutrients.Add(m.Nutrients)
		}
		for _, i := range m.Items {
			if i.Estimated {
				out.EstimatedMeals++
				break
			}
		}
	}
	return out, rows.Err()
}
