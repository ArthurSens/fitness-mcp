package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

func TestCalculateMatchesRecordWithoutSideEffects(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	food, err := s.CreateFood(ctx, CreateFoodInput{IdempotencyKey: "calculation-food", Food: FoodInput{
		Name: "Bebida de teste", Source: "Rótulo sintético", NutritionBasis: &catalog.NutritionBasis{
			Quantity: 200, Unit: "ml", Nutrients: catalog.Values{Calories: domain.Number(80), Protein: domain.Number(4), Fiber: domain.Number(0)},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateInventory(ctx, InventoryUpdateInput{IdempotencyKey: "stock", Action: "add", Name: "Bebida de teste"})
	if err != nil {
		t.Fatal(err)
	}
	items := []domain.ItemInput{{FoodID: food.ID, Quantity: domain.Number(250), Unit: "ml", Estimated: true}, {FoodID: "taco:182", Grams: 100}}
	before, err := s.ListInventory(ctx, InventoryListInput{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Calculate(ctx, CalculateInput{items})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Calculate(ctx, CalculateInput{items})
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatalf("not deterministic: %+v %v", again, err)
	}
	totals, err := s.Totals(ctx, domain.Range{StartDate: "2026-12-09", EndDate: "2026-12-09"})
	if err != nil || totals.Meals != 0 {
		t.Fatalf("calculation wrote meal: %+v %v", totals, err)
	}
	if got.Items[0].Nutrients.Calories != 100 || got.Items[0].Nutrients.Carbs != nil || got.Items[0].Nutrients.Fiber == nil || *got.Items[0].Nutrients.Fiber != 0 || len(got.Nutrients.Partial) == 0 || got.Items[0].Source != "Rótulo sintético" {
		t.Fatalf("lost units/source/unknowns: %+v", got)
	}
	in := record("actual-meal", "2026-12-09T12:00:00-03:00")
	in.Items = items
	recorded, err := s.Record(ctx, in)
	if err != nil || !reflect.DeepEqual(got.Items, recorded.Meal.Items) || !reflect.DeepEqual(got.Nutrients, recorded.Meal.Nutrients) {
		t.Fatalf("record differs: %+v %v", recorded, err)
	}
	after, err := s.ListInventory(ctx, InventoryListInput{})
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("inventory changed: %+v %v", after, err)
	}
	for _, bad := range [][]domain.ItemInput{nil, {{FoodID: "missing", Grams: 100}}, {{FoodID: food.ID, Grams: 100}}, {{FoodID: food.ID, Quantity: domain.Number(-1), Unit: "ml"}}} {
		if _, err = s.Calculate(ctx, CalculateInput{bad}); err == nil {
			t.Fatalf("accepted invalid calculation: %+v", bad)
		}
	}
}

func TestInventoryPresencePaginationPersistenceAndReplay(t *testing.T) {
	s, path := fixture(t)
	ctx := context.Background()
	set := func(key, action, name string) store.InventoryResult {
		t.Helper()
		out, err := s.UpdateInventory(ctx, InventoryUpdateInput{IdempotencyKey: key, Action: action, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := set("buy-rice", "add", "  ARROZ   cozido ")
	set("rice-again", "add", "arroz cozido")
	set("buy-banana", "add", "Banana")
	set("buy-raw-rice", "add", "arroz cru")
	page, err := s.ListInventory(ctx, InventoryListInput{Limit: 1})
	if err != nil || len(page.Items) != 1 || page.NextOffset == nil {
		t.Fatalf("page: %+v %v", page, err)
	}
	next, err := s.ListInventory(ctx, InventoryListInput{Limit: 2, Offset: *page.NextOffset})
	if err != nil || len(next.Items) != 2 || next.NextOffset != nil {
		t.Fatalf("next: %+v %v", next, err)
	}
	set("finished-rice", "remove", "arroz cozido")
	replay := set("buy-rice", "add", "ARROZ cozido")
	if !replay.Replayed || !reflect.DeepEqual(first.Item, replay.Item) {
		t.Fatalf("replay: %+v", replay)
	}
	if _, err = s.UpdateInventory(ctx, InventoryUpdateInput{IdempotencyKey: "buy-rice", Action: "remove", Name: "arroz cozido"}); !errors.Is(err, store.ErrKeyConflict) {
		t.Fatalf("key reuse: %v", err)
	}
	// Check durable state through a fresh database handle, not a service cache.
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	s.Store = db
	all, err := s.ListInventory(ctx, InventoryListInput{})
	if err != nil || len(all.Items) != 2 {
		t.Fatalf("reopen: %+v %v", all, err)
	}
	for _, i := range all.Items {
		if i.Name == first.Item.Name {
			t.Fatal("old retry resurrected rice")
		}
	}
	added := set("buy-rice-new", "add", "arroz cozido")
	if !added.Item.Available || added.Item.Version != 4 || added.Item.UpdatedAt == "" {
		t.Fatalf("re-add: %+v", added)
	}
	set("accent", "add", "Maçã")
	set("no-accent", "remove", "maca")
	set("remove-absent", "remove", "Morango")
	for _, in := range []InventoryUpdateInput{{Action: "add", Name: "Ovo"}, {IdempotencyKey: "bad-action", Action: "subtract", Name: "Ovo"}, {IdempotencyKey: "bad-name", Action: "add", Name: " "}} {
		if _, err = s.UpdateInventory(ctx, in); err == nil {
			t.Fatalf("accepted invalid input: %+v", in)
		}
	}
	if _, err = s.ListInventory(ctx, InventoryListInput{Offset: -1}); err == nil {
		t.Fatal("negative offset")
	}
}

func TestInventoryExpiryLifecycle(t *testing.T) {
	s, path := fixture(t)
	ctx := context.Background()
	update := func(raw string, want *string) store.InventoryResult {
		t.Helper()
		var in InventoryUpdateInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		out, err := s.UpdateInventory(ctx, in)
		if err != nil || !reflect.DeepEqual(out.Item.ExpiresOn, want) {
			t.Fatalf("update %s: %+v %v", raw, out, err)
		}
		return out
	}
	oldDate, newDate := "2000-01-01", "2028-02-29"
	first := update(`{"idempotency_key":"expiry-add","action":"add","name":"Iogurte","expires_on":"2000-01-01"}`, &oldDate)
	update(`{"idempotency_key":"expiry-preserve","action":"add","name":"iogurte"}`, &oldDate)
	update(`{"idempotency_key":"expiry-replace","action":"add","name":"iogurte","expires_on":"2028-02-29"}`, &newDate)
	// Expired items remain listed; expiry survives reopening the database.
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	s.Store = db
	list, err := s.ListInventory(ctx, InventoryListInput{})
	if err != nil || len(list.Items) != 1 || !reflect.DeepEqual(list.Items[0].ExpiresOn, &newDate) {
		t.Fatalf("persisted expiry: %+v %v", list, err)
	}
	update(`{"idempotency_key":"expiry-clear","action":"add","name":"iogurte","expires_on":null}`, nil)
	replay := update(`{"idempotency_key":"expiry-add","action":"add","name":"IOGURTE","expires_on":"2000-01-01"}`, &oldDate)
	if !replay.Replayed || !reflect.DeepEqual(first.Item, replay.Item) {
		t.Fatalf("replay changed: %+v", replay)
	}
	list, err = s.ListInventory(ctx, InventoryListInput{})
	if err != nil || list.Items[0].ExpiresOn != nil {
		t.Fatalf("retry reapplied expiry: %+v %v", list, err)
	}
	for _, raw := range []string{
		`{"idempotency_key":"expiry-add","action":"add","name":"iogurte","expires_on":"2028-02-29"}`,
		`{"idempotency_key":"expiry-preserve","action":"add","name":"iogurte","expires_on":null}`,
		`{"idempotency_key":"expiry-clear","action":"add","name":"iogurte"}`,
	} {
		var in InventoryUpdateInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateInventory(ctx, in); !errors.Is(err, store.ErrKeyConflict) {
			t.Fatalf("expected conflict: %v", err)
		}
	}
	update(`{"idempotency_key":"expiry-reset","action":"add","name":"iogurte","expires_on":"2000-01-01"}`, &oldDate)
	list, err = s.ListInventory(ctx, InventoryListInput{})
	if err != nil || len(list.Items) != 1 || !reflect.DeepEqual(list.Items[0].ExpiresOn, &oldDate) {
		t.Fatalf("expired item missing: %+v %v", list, err)
	}
	update(`{"idempotency_key":"expiry-remove","action":"remove","name":"iogurte"}`, &oldDate)
	update(`{"idempotency_key":"expiry-readd","action":"add","name":"iogurte"}`, nil)
	update(`{"idempotency_key":"expiry-remove-again","action":"remove","name":"iogurte"}`, nil)
	update(`{"idempotency_key":"expiry-readd-dated","action":"add","name":"iogurte","expires_on":"2028-02-29"}`, &newDate)
	for _, date := range []string{"", "2027-02-29", "2026-13-01", "2026-1-01", "2026-01-01T00:00:00Z"} {
		in := InventoryUpdateInput{IdempotencyKey: "bad-date", Action: "add", Name: "Iogurte", ExpiresOn: &date}
		if _, err := s.UpdateInventory(ctx, in); err == nil {
			t.Fatalf("accepted invalid date %q", date)
		}
	}
}
