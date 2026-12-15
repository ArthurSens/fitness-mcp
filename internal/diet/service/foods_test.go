package service

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

func foodInput(kcal float64) FoodInput {
	p, c, f, fiber := 23.0, 4.0, 2.0, 0.0
	return FoodInput{Name: "Whey de baunilha", Brand: "Marca Teste", Preparation: "Em pó", Source: "Rótulo informado pelo usuário", Per100g: catalog.Values{Calories: &kcal, Protein: &p, Carbs: &c, SaturatedFat: &f, UnsaturatedFat: &f, Fiber: &fiber}}
}

func TestCustomFoodLifecycleAndMealHistory(t *testing.T) {
	s, path := fixture(t)
	ctx := context.Background()
	in := CreateFoodInput{IdempotencyKey: "whey", Food: foodInput(400)}
	food, err := s.CreateFood(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if !food.Complete || food.Version != 1 || food.CreatedAt == "" {
		t.Fatalf("food: %+v", food)
	}
	r, err := s.SearchFoods(ctx, "MARCA téste po", 20)
	if err != nil || len(r.Foods) != 1 || r.Foods[0].ID != food.ID {
		t.Fatalf("brand/preparation search: %+v %v", r, err)
	}
	// Both sources participate in a single search, including pagination counts.
	in2 := CreateFoodInput{IdempotencyKey: "banana", Food: foodInput(100)}
	in2.Food.Name = "Banana de marca"
	if _, err := s.CreateFood(ctx, in2); err != nil {
		t.Fatal(err)
	}
	bundled, err := catalog.New("")
	if err != nil {
		t.Fatal(err)
	}
	base, _ := bundled.Search("banana", 50)
	merged, err := s.SearchFoods(ctx, "banana", 1)
	if err != nil || merged.Matches != base.Matches+1 || !merged.RefineQuery || len(merged.Foods) != 1 {
		t.Fatalf("merged search: %+v %v", merged, err)
	}
	mealIn := record("food-history", "2026-11-29T12:00:00-03:00")
	mealIn.Items = []domain.ItemInput{{FoodID: food.ID, Grams: 30}, {FoodID: "taco:182", Grams: 100}}
	meal, err := s.Record(ctx, mealIn)
	if err != nil || meal.Meal.Nutrients.Calories != 218 {
		t.Fatalf("mixed meal: %+v %v", meal, err)
	}
	corrected := in.Food
	corrected.Name = "Whey corrigido"
	kcal := 500.0
	corrected.Per100g.Calories = &kcal
	update := UpdateFoodInput{ID: food.ID, ExpectedVersion: 1, Food: corrected}
	changed, err := s.UpdateFood(ctx, update)
	if err != nil || changed.ID != food.ID || changed.Version != 2 || changed.CreatedAt != food.CreatedAt {
		t.Fatalf("update: %+v %v", changed, err)
	}
	if _, err := s.UpdateFood(ctx, update); !errors.Is(err, store.ErrFoodConflict) {
		t.Fatalf("stale update: %v", err)
	}
	replay, err := s.CreateFood(ctx, in)
	if err != nil || replay.ID != food.ID || replay.Version != 2 {
		t.Fatalf("create retry: %+v %v", replay, err)
	}
	in.Food.Name = "outro"
	if _, err := s.CreateFood(ctx, in); !errors.Is(err, store.ErrKeyConflict) {
		t.Fatalf("key conflict: %v", err)
	}
	old, err := s.Store.Get(ctx, meal.Meal.ID)
	if err != nil || !reflect.DeepEqual(old, meal.Meal) {
		t.Fatalf("history modified: %+v %v", old, err)
	}
	note := "Só uma observação"
	old, err = s.Update(ctx, UpdateInput{ID: old.ID, ExpectedVersion: 1, Notes: &note})
	if err != nil || old.Nutrients.Calories != 218 || old.Items[0].Name != food.Name {
		t.Fatalf("notes recalculated: %+v %v", old, err)
	}
	repeated, err := s.Record(ctx, mealIn)
	if err != nil || !repeated.Replayed || repeated.Meal.Nutrients.Calories != 218 {
		t.Fatalf("meal retry recalculated: %+v %v", repeated, err)
	}
	totals, err := s.Totals(ctx, domain.Range{StartDate: "2026-11-29", EndDate: "2026-11-29"})
	if err != nil || totals.Nutrients.Calories != 218 {
		t.Fatalf("history totals: %+v %v", totals, err)
	}
	// New handle and fresh bundled catalog ensure persistence, without an in-memory cache.
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	s.Store = db
	found, err := s.SearchFoods(ctx, food.ID, 20)
	if err != nil || len(found.Foods) != 1 || found.Foods[0].Name != corrected.Name {
		t.Fatalf("reopen: %+v %v", found, err)
	}
	mealIn.IdempotencyKey = "new-meal"
	newer, err := s.Record(ctx, mealIn)
	if err != nil || newer.Meal.Nutrients.Calories != 248 {
		t.Fatalf("new values: %+v %v", newer, err)
	}
	recalculated, err := s.Update(ctx, UpdateInput{ID: old.ID, ExpectedVersion: 2, Items: &mealIn.Items})
	if err != nil || recalculated.Nutrients.Calories != 248 {
		t.Fatalf("explicit recalculation: %+v %v", recalculated, err)
	}
}

func TestFoodValidation(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	for _, change := range []func(*FoodInput){
		func(f *FoodInput) { f.Name = " " },
		func(f *FoodInput) { f.Source = " " },
		func(f *FoodInput) { f.Per100g.Calories = nil },
		func(f *FoodInput) { n := -1.0; f.Per100g.Protein = &n },
		func(f *FoodInput) { n := math.NaN(); f.Per100g.Calories = &n },
		func(f *FoodInput) { n := math.Inf(1); f.Per100g.Calories = &n },
	} {
		f := foodInput(400)
		change(&f)
		if _, err := s.CreateFood(ctx, CreateFoodInput{IdempotencyKey: "bad", Food: f}); err == nil {
			t.Fatal("invalid food accepted")
		}
	}
	if _, err := s.CreateFood(ctx, CreateFoodInput{Food: foodInput(400)}); err == nil {
		t.Fatal("empty key accepted")
	}
	if _, err := s.UpdateFood(ctx, UpdateFoodInput{ID: "taco:1", ExpectedVersion: 1, Food: foodInput(400)}); err != nil {
		t.Fatalf("stored reference correction failed: %v", err)
	}
	if _, err := s.UpdateFood(ctx, UpdateFoodInput{ID: "custom:missing", ExpectedVersion: 1, Food: foodInput(400)}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestConcurrentFoodCreationAndCorrection(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	ids := make(chan string, 8)
	for range 8 {
		wg.Go(func() {
			f, err := s.CreateFood(ctx, CreateFoodInput{IdempotencyKey: "same-food", Food: foodInput(400)})
			if err != nil {
				t.Error(err)
				return
			}
			ids <- f.ID
		})
	}
	wg.Wait()
	close(ids)
	var id string
	for got := range ids {
		if id != "" && id != got {
			t.Fatal("duplicate food")
		}
		id = got
	}
	if id == "" {
		t.Fatal("no food")
	}
	var success atomic.Int32
	for range 2 {
		wg.Go(func() {
			_, err := s.UpdateFood(ctx, UpdateFoodInput{ID: id, ExpectedVersion: 1, Food: foodInput(500)})
			if err == nil {
				success.Add(1)
			} else if !errors.Is(err, store.ErrFoodConflict) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatal("lost update protection failed")
	}
}
