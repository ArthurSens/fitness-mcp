package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

func fixture(t *testing.T) (*Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "meals.sqlite")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	c, err := catalog.New("")
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	return &Service{c, db, loc}, path
}
func record(key, stamp string) RecordInput {
	return RecordInput{IdempotencyKey: key, OccurredAt: stamp, Label: "Almoço", Items: []domain.ItemInput{{FoodID: "taco:182", Grams: 100}}}
}
func TestIdempotencyConcurrencyAndDeletionTombstone(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	in := record("same-operation", "2026-11-29T12:00:00-03:00")
	var wg sync.WaitGroup
	ids := make(chan string, 12)
	for range 12 {
		wg.Go(func() {
			r, err := s.Record(ctx, in)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- r.Meal.ID
		})
	}
	wg.Wait()
	close(ids)
	var id string
	for got := range ids {
		if id != "" && id != got {
			t.Fatal("duplicate records")
		}
		id = got
	}
	if id == "" {
		t.Fatal("no record")
	}
	in.Items[0].Grams = 200
	if _, err := s.Record(ctx, in); !errors.Is(err, store.ErrKeyConflict) {
		t.Fatalf("key conflict: %v", err)
	}
	if err := s.Delete(ctx, DeleteInput{id, 1}); err != nil {
		t.Fatal(err)
	}
	in.Items[0].Grams = 100
	if _, err := s.Record(ctx, in); !errors.Is(err, store.ErrDeleted) {
		t.Fatalf("deleted meal recreated: %v", err)
	}
	total, err := s.Totals(ctx, domain.Range{StartDate: "2026-11-29", EndDate: "2026-11-29"})
	if err != nil || total.Meals != 0 {
		t.Fatalf("delete totals %+v %v", total, err)
	}
}
func TestInclusiveLocalDatesAndTotalsIgnorePagination(t *testing.T) {
	s, path := fixture(t)
	ctx := context.Background()
	for i := range 105 {
		if _, err := s.Record(ctx, record(fmt.Sprintf("meal-%d", i), "2026-11-29T15:00:00Z")); err != nil {
			t.Fatal(err)
		}
	}
	for key, stamp := range map[string]string{"before": "2026-11-29T02:59:59Z", "first": "2026-11-29T03:00:00Z", "last": "2026-11-30T02:59:59.999Z", "after": "2026-11-30T03:00:00Z"} {
		if _, err := s.Record(ctx, record(key, stamp)); err != nil {
			t.Fatal(err)
		}
	}
	page, err := s.List(ctx, ListInput{StartDate: "2026-11-29", EndDate: "2026-11-29"})
	if err != nil || len(page.Meals) != 100 || page.NextOffset == nil || *page.NextOffset != 100 {
		t.Fatalf("page %d %+v %v", len(page.Meals), page.NextOffset, err)
	}
	next, err := s.List(ctx, ListInput{StartDate: "2026-11-29", EndDate: "2026-11-29", Offset: 100})
	if err != nil || len(next.Meals) != 7 || next.NextOffset != nil {
		t.Fatalf("next page: %+v %v", next, err)
	}
	total, err := s.Totals(ctx, domain.Range{StartDate: "2026-11-29", EndDate: "2026-11-29"})
	if err != nil || total.Meals != 107 || math.Abs(total.Nutrients.Calories-107*98) > 1e-8 {
		t.Fatalf("total %+v %v", total, err)
	}
	// Restart persistence check uses a second actual SQLite handle.
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	s.Store = db
	total, err = s.Totals(ctx, domain.Range{StartDate: "2026-11-29", EndDate: "2026-11-29"})
	if err != nil || total.Meals != 107 {
		t.Fatalf("reopen: %+v %v", total, err)
	}
	for _, r := range []domain.Range{{StartDate: "2026-02-30", EndDate: "2026-03-01"}, {StartDate: "2026-12-01", EndDate: "2026-11-01"}} {
		if _, err := s.Totals(ctx, r); err == nil {
			t.Fatal("invalid dates accepted")
		}
	}
}
func TestSnapshotPreservedAndOptimisticUpdate(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	extra := filepath.Join(t.TempDir(), "custom.json")
	writeFood := func(kcal int) {
		t.Helper()
		body := fmt.Sprintf(`[{"id":"custom:brand","name":"Produto de teste","per_100g":{"calories_kcal":%d,"protein_g":10,"carbohydrates_g":20,"fat_g":5,"fiber_g":2}}]`, kcal)
		if err := os.WriteFile(extra, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		var err error
		s.Catalog, err = catalog.New(extra)
		if err != nil {
			t.Fatal(err)
		}
	}
	writeFood(100)
	in := record("snapshot", "2026-11-29T12:00:00-03:00")
	in.Items = []domain.ItemInput{{FoodID: "custom:brand", Grams: 100, Estimated: true}}
	r, err := s.Record(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	writeFood(200)
	r2, err := s.Record(ctx, in)
	if err != nil || !r2.Replayed || r2.Meal.Nutrients.Calories != 100 {
		t.Fatalf("replay recalculated %+v %v", r2, err)
	}
	note := "Quantidade estimada"
	m, err := s.Update(ctx, UpdateInput{ID: r.Meal.ID, ExpectedVersion: 1, Notes: &note})
	if err != nil || m.Nutrients.Calories != 100 || m.Version != 2 {
		t.Fatalf("notes changed nutrients: %+v %v", m, err)
	}
	var success atomic.Int32
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			_, e := s.Update(ctx, UpdateInput{ID: m.ID, ExpectedVersion: 2, Items: &in.Items})
			if e == nil {
				success.Add(1)
			} else if !errors.Is(e, store.ErrConflict) {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatal("lost update protection failed")
	}
	updated, err := s.Store.Get(ctx, m.ID)
	if err != nil || updated.Version != 3 || updated.Nutrients.Calories != 200 {
		t.Fatalf("recalculation %+v %v", updated, err)
	}
	encoded, _ := json.Marshal(updated)
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Error(err)
		return
	}
	if _, ok := fields["source"]; ok {
		t.Fatal("unrequested source stored")
	}
}
