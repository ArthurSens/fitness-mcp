package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
)

var ErrFoodConflict = errors.New("versão do alimento desatualizada; consulte search_foods antes de alterar")

func (s *Store) Foods(ctx context.Context) ([]catalog.Food, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT body FROM foods ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	foods := []catalog.Food{}
	for rows.Next() {
		var raw string
		var food catalog.Food
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &food); err != nil {
			return nil, err
		}
		foods = append(foods, food)
	}
	return foods, rows.Err()
}

func (s *Store) Food(ctx context.Context, id string) (catalog.Food, error) {
	var raw string
	var food catalog.Food
	err := s.db.QueryRowContext(ctx, `SELECT body FROM foods WHERE id=?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return food, ErrNotFound
	}
	if err != nil {
		return food, err
	}
	err = json.Unmarshal([]byte(raw), &food)
	return food, err
}

func (s *Store) CreateFood(ctx context.Context, key, hash string, food catalog.Food) (catalog.Food, error) {
	raw, err := json.Marshal(food)
	if err != nil {
		return catalog.Food{}, err
	}
	// Only conflicts on the operation key are retries. ID collisions remain errors.
	_, err = s.db.ExecContext(ctx, `INSERT INTO foods(id,version,body,request_key,request_hash) VALUES(?,?,?,?,?) ON CONFLICT(request_key) DO NOTHING`, food.ID, food.Version, string(raw), key, hash)
	if err != nil {
		return catalog.Food{}, err
	}
	var oldHash string
	err = s.db.QueryRowContext(ctx, `SELECT body,request_hash FROM foods WHERE request_key=?`, key).Scan(&raw, &oldHash)
	if err != nil {
		return catalog.Food{}, err
	}
	if oldHash != hash {
		return catalog.Food{}, ErrKeyConflict
	}
	err = json.Unmarshal([]byte(raw), &food)
	return food, err
}

func (s *Store) UpdateFood(ctx context.Context, food catalog.Food, expected int) (catalog.Food, error) {
	raw, err := json.Marshal(food)
	if err != nil {
		return catalog.Food{}, err
	}
	r, err := s.db.ExecContext(ctx, `UPDATE foods SET version=?,body=? WHERE id=? AND version=?`, food.Version, string(raw), food.ID, expected)
	if err != nil {
		return catalog.Food{}, err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return catalog.Food{}, err
	}
	if n != 1 {
		return catalog.Food{}, ErrFoodConflict
	}
	return food, nil
}
