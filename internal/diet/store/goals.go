package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
)

type Goals struct {
	Version       int                    `json:"version"`
	PlanVersion   int                    `json:"plan_version"`
	EffectiveFrom string                 `json:"effective_from"`
	Goals         map[string]domain.Goal `json:"goals"`
	Source        string                 `json:"source"`
	UpdatedAt     string                 `json:"updated_at"`
	Date          string                 `json:"date"`
	Timezone      string                 `json:"timezone"`
	Storage       string                 `json:"storage"`
}
type GoalsResult struct {
	Plan     Goals `json:"plan"`
	Replayed bool  `json:"replayed"`
}

func (s *Store) GetGoals(ctx context.Context, date, timezone string) (Goals, error) {
	out := Goals{Goals: map[string]domain.Goal{}, Date: date, Timezone: timezone, Storage: "local"}
	var body sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0),
 (SELECT body FROM goal_plans WHERE effective_from<=? ORDER BY effective_from DESC,version DESC LIMIT 1) FROM goal_plans`, date).Scan(&out.Version, &body)
	if err != nil || !body.Valid {
		return out, err
	}
	version := out.Version
	if err = json.Unmarshal([]byte(body.String), &out); err != nil {
		return out, err
	}
	out.Version, out.Date, out.Timezone = version, date, timezone
	return out, nil
}

// AppendGoals retains historical snapshots and atomically journals the original response.
func (s *Store) AppendGoals(ctx context.Context, key, hash string, expected int, plan Goals) (GoalsResult, error) {
	out := GoalsResult{}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()
	var oldHash, raw string
	err = tx.QueryRowContext(ctx, `SELECT hash,result FROM goal_requests WHERE key=?`, key).Scan(&oldHash, &raw)
	if err == nil {
		if oldHash != hash {
			return out, ErrKeyConflict
		}
		err = json.Unmarshal([]byte(raw), &out.Plan)
		out.Replayed = true
		return out, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	var version int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM goal_plans`).Scan(&version); err != nil {
		return out, err
	}
	if version != expected {
		return out, ErrConflict
	}
	plan.Version, plan.PlanVersion = version+1, version+1
	plan.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	body, err := json.Marshal(plan)
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO goal_plans(version,effective_from,body) VALUES(?,?,?)`, plan.Version, plan.EffectiveFrom, string(body)); err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO goal_requests(key,hash,result) VALUES(?,?,?)`, key, hash, string(body)); err != nil {
		return out, err
	}
	out.Plan = plan
	return out, tx.Commit()
}
