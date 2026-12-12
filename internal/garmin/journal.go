package garmin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
)

// All calls run with Lock held. Persist pending BEFORE I/O so uncertain writes
// remain blocked after a crash; successful steps can be resumed independently.
type journal struct {
	db    *sql.DB
	key   string
	state map[string]json.RawMessage
}

func openJournal(ctx context.Context, dir, key, operation string, args any) (*journal, error) {
	path := filepath.Join(dir, "operations.sqlite")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	j := &journal{db: db, key: key, state: map[string]json.RawMessage{}}
	fail := func(e error) (*journal, error) { _ = db.Close(); return nil, e }
	if _, err = db.ExecContext(ctx, `PRAGMA busy_timeout=5000; CREATE TABLE IF NOT EXISTS operations(key TEXT PRIMARY KEY, fingerprint TEXT NOT NULL, state TEXT NOT NULL)`); err != nil {
		return fail(err)
	}
	raw, err := json.Marshal([]any{operation, args})
	if err != nil {
		return fail(err)
	}
	// Canonicalize object keys inside RawMessage workout payloads as well.
	var canonical any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err = decoder.Decode(&canonical); err != nil {
		return fail(err)
	}
	raw, err = json.Marshal(canonical)
	if err != nil {
		return fail(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	var old, state string
	err = db.QueryRowContext(ctx, "SELECT fingerprint,state FROM operations WHERE key=?", key).Scan(&old, &state)
	switch err {
	case sql.ErrNoRows:
		_, err = db.ExecContext(ctx, "INSERT INTO operations VALUES(?,?,?)", key, hash, "{}")
	case nil:
		if old != hash {
			return fail(failure("idempotency_conflict", "Chave já utilizada com outros argumentos."))
		}
		err = json.Unmarshal([]byte(state), &j.state)
	}
	if err != nil {
		return fail(err)
	}
	return j, nil
}
func (j *journal) save() error {
	raw, err := json.Marshal(j.state)
	if err != nil {
		return err
	}
	// Persist even if the network request's context was cancelled after applying.
	_, err = j.db.Exec("UPDATE operations SET state=? WHERE key=?", string(raw), j.key)
	return err
}
func (j *journal) step(name string, call func() (any, error)) (json.RawMessage, error) {
	if raw, ok := j.state[name]; ok {
		return raw, nil
	}
	if pending := j.state["pending"]; len(pending) > 0 {
		return nil, &Error{Code: "outcome_unknown", Message: "Escrita anterior pode ter sido aplicada. Verifique o Garmin antes de usar outra chave.", Details: map[string]any{"stage": json.RawMessage(pending), "upload": j.state["upload"]}}
	}
	j.state["pending"], _ = json.Marshal(name)
	if err := j.save(); err != nil {
		return nil, err
	}
	value, err := call()
	if err != nil {
		status := statusCode(err)
		if status >= 400 && status < 500 && status != 408 {
			delete(j.state, "pending")
			if e := j.save(); e != nil {
				return nil, e
			}
		}
		return nil, err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	j.state[name] = raw
	delete(j.state, "pending")
	return raw, j.save()
}
