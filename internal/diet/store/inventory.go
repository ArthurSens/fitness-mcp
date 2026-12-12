package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Inventory tracks presence and optional expiry; catalog identity and nutritional data are resolved separately.
type InventoryItem struct {
	ExpiresOn *string `json:"expires_on"`
	Name      string  `json:"name"`
	Available bool    `json:"available"`
	Version   int     `json:"version"`
	UpdatedAt string  `json:"updated_at"`
}

type InventoryList struct {
	Items      []InventoryItem `json:"items"`
	NextOffset *int            `json:"next_offset"`
	Storage    string          `json:"storage"`
}

type InventoryResult struct {
	Item     InventoryItem `json:"item"`
	Replayed bool          `json:"replayed"`
	Storage  string        `json:"storage"`
}

// Keep tombstones and operation results: retrying an old add must not undo a later removal.
func (s *Store) SetInventory(ctx context.Context, key, hash, nameKey, name string, available bool, expiresOn *string, expirySet bool) (InventoryResult, error) {
	out := InventoryResult{Storage: "local"}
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
		out.Replayed = true
		return out, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory(name_key,name,available,version,updated_at,expires_on)
 VALUES(?,?,?,1,?,?) ON CONFLICT(name_key) DO UPDATE SET
 expires_on=CASE WHEN ? THEN excluded.expires_on
 WHEN inventory.available=0 AND excluded.available=1 THEN NULL ELSE inventory.expires_on END,
 available=excluded.available,version=inventory.version+1,updated_at=excluded.updated_at
 RETURNING name,available,version,updated_at,expires_on`, nameKey, name, available, now, expiresOn, expirySet).
		Scan(&out.Item.Name, &out.Item.Available, &out.Item.Version, &out.Item.UpdatedAt, &out.Item.ExpiresOn)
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
	rows, err := s.db.QueryContext(ctx, `SELECT name,available,version,updated_at,expires_on FROM inventory
 WHERE available=1 ORDER BY name_key LIMIT ? OFFSET ?`, limit+1, offset)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item InventoryItem
		if err = rows.Scan(&item.Name, &item.Available, &item.Version, &item.UpdatedAt, &item.ExpiresOn); err != nil {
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
