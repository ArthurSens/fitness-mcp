package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Equipment tracks declared availability in one kitchen, independently of food stock.
type Equipment struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Available   bool    `json:"available"`
	Version     int     `json:"version"`
	UpdatedAt   string  `json:"updated_at"`
}

type EquipmentList struct {
	Items      []Equipment `json:"items"`
	NextOffset *int        `json:"next_offset"`
	Storage    string      `json:"storage"`
}

type EquipmentResult struct {
	Item     Equipment `json:"item"`
	Replayed bool      `json:"replayed"`
	Storage  string    `json:"storage"`
}

// SetEquipment saves the mutation and its replay result in the same transaction.
// Tombstones prevent an omitted description from reviving old appliance details.
func (s *Store) SetEquipment(ctx context.Context, key, hash, nameKey, name string, available bool, description *string, descriptionSet bool) (EquipmentResult, error) {
	out := EquipmentResult{Storage: "local"}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()
	var oldHash, raw string
	err = tx.QueryRowContext(ctx, `SELECT hash,result FROM kitchen_equipment_requests WHERE key=?`, key).Scan(&oldHash, &raw)
	if err == nil {
		if oldHash != hash {
			return out, ErrKeyConflict
		}
		if err = json.Unmarshal([]byte(raw), &out.Item); err != nil {
			return out, err
		}
		out.Replayed = true
		return out, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	err = tx.QueryRowContext(ctx, `INSERT INTO kitchen_equipment(name_key,name,description,available,version,updated_at)
 VALUES(?,?,?,?,1,?) ON CONFLICT(name_key) DO UPDATE SET
 description=CASE WHEN ? THEN excluded.description
 WHEN kitchen_equipment.available=0 AND excluded.available=1 THEN NULL ELSE kitchen_equipment.description END,
 available=excluded.available,version=kitchen_equipment.version+1,updated_at=excluded.updated_at
 RETURNING name,description,available,version,updated_at`, nameKey, name, description, available, now, descriptionSet).
		Scan(&out.Item.Name, &out.Item.Description, &out.Item.Available, &out.Item.Version, &out.Item.UpdatedAt)
	if err != nil {
		return out, err
	}
	body, err := json.Marshal(out.Item)
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO kitchen_equipment_requests(key,hash,result) VALUES(?,?,?)`, key, hash, string(body)); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *Store) ListEquipment(ctx context.Context, limit, offset int) (EquipmentList, error) {
	out := EquipmentList{Items: []Equipment{}, Storage: "local"}
	rows, err := s.db.QueryContext(ctx, `SELECT name,description,available,version,updated_at FROM kitchen_equipment
 WHERE available=1 ORDER BY name_key LIMIT ? OFFSET ?`, limit+1, offset)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item Equipment
		if err = rows.Scan(&item.Name, &item.Description, &item.Available, &item.Version, &item.UpdatedAt); err != nil {
			return out, err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		next := offset + limit
		out.NextOffset = &next
	}
	return out, nil
}
