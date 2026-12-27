package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Inventory tracks presence; catalog identity and nutritional data are resolved separately.
type InventoryItem struct {
	Name      string `json:"name"`
	Version   int    `json:"version"`
	UpdatedAt string `json:"updated_at"`
}

type InventoryList struct {
	Items      []InventoryItem `json:"items"`
	NextOffset *int            `json:"next_offset"`
	Storage    string          `json:"storage"`
}

type InventoryResult struct {
	Item     *InventoryItem `json:"item"`
	Replayed bool           `json:"replayed"`
	Storage  string         `json:"storage"`
}

// Keep operation results separately: retrying an old add must not undo a later DELETE.
// Removal returns item=null, including when the item is already absent.
func (s *Store) SetInventory(ctx context.Context, key, hash, nameKey, name, action string) (InventoryResult, error) {
	out := InventoryResult{Storage: "local"}
	if action != "add" && action != "remove" {
		return out, errors.New("action deve ser add ou remove")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()
	var oldHash, raw string
	err = tx.QueryRowContext(ctx, `SELECT hash,result FROM inventory_requests WHERE key=?`, key).Scan(&oldHash, &raw)
	if err == nil {
		if oldHash != hash {
			return out, ErrKeyConflict
		}
		if err = json.Unmarshal([]byte(raw), &out.Item); err != nil {
			return out, err
		}
		// Old removal results stored an item snapshot. The matching hash
		// includes the action, so project those replays onto item=null.
		if action == "remove" {
			out.Item = nil
		}
		out.Replayed = true
		return out, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	if action == "remove" {
		_, err = tx.ExecContext(ctx, `DELETE FROM inventory WHERE name_key=?`, nameKey)
	} else {
		out.Item = &InventoryItem{}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		err = tx.QueryRowContext(ctx, `INSERT INTO inventory(name_key,name,version,updated_at)
 VALUES(?,?,1,?) ON CONFLICT(name_key) DO UPDATE SET
 version=inventory.version+1,updated_at=excluded.updated_at
 RETURNING name,version,updated_at`, nameKey, name, now).
			Scan(&out.Item.Name, &out.Item.Version, &out.Item.UpdatedAt)
	}
	if err != nil {
		return out, err
	}
	body, err := json.Marshal(out.Item)
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_requests(key,hash,result) VALUES(?,?,?)`, key, hash, string(body)); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *Store) ListInventory(ctx context.Context, limit, offset int) (InventoryList, error) {
	out := InventoryList{Items: []InventoryItem{}, Storage: "local"}
	rows, err := s.db.QueryContext(ctx, `SELECT name,version,updated_at FROM inventory
 ORDER BY name_key LIMIT ? OFFSET ?`, limit+1, offset)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item InventoryItem
		if err = rows.Scan(&item.Name, &item.Version, &item.UpdatedAt); err != nil {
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
