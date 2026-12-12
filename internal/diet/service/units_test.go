package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

func TestVolumePartialNutrientsAndSnapshots(t *testing.T) {
	s, path := fixture(t)
	ctx := context.Background()
	input := CreateFoodInput{IdempotencyKey: "milk", Food: FoodInput{Name: "Bebida", Source: "Rótulo sintético por 200 ml", NutritionBasis: &catalog.NutritionBasis{Quantity: 200, Unit: "ml", Nutrients: catalog.Values{Calories: domain.Number(100), Protein: domain.Number(4), Fat: domain.Number(0)}}}}
	food, err := s.CreateFood(ctx, input)
	if err != nil || food.Complete {
		t.Fatalf("partial food: %+v %v", food, err)
	}
	mealInput := record("volume", "2026-11-29T12:00:00-03:00")
	mealInput.Items = []domain.ItemInput{{FoodID: food.ID, Quantity: domain.Number(250), Unit: "ml"}}
	result, err := s.Record(ctx, mealInput)
	if err != nil {
		t.Fatal(err)
	}
	meal := result.Meal
	item := meal.Items[0]
	n := meal.Nutrients
	if n.Calories != 125 || *n.Protein != 5 || *n.Fat != 0 || n.Carbs != nil || n.Fiber != nil || !slices.Contains(n.Partial, "fiber_g") || item.Unit != "ml" || item.Quantity != 250 || item.Grams != 0 || item.Source != input.Food.Source {
		t.Fatalf("volume/partial: %+v", meal)
	}
	encoded, _ := json.Marshal(meal)
	var wire map[string]any
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Error(err)
		return
	}
	if wire["nutrients"].(map[string]any)["fiber_g"] != nil {
		t.Fatal("unknown serialized as zero")
	}
	if _, err = s.Record(ctx, record("banana", "2026-11-29T15:00:00-03:00")); err != nil {
		t.Fatal(err)
	}
	totals, err := s.Totals(ctx, domain.Range{StartDate: "2026-11-29", EndDate: "2026-11-29"})
	if err != nil || totals.Nutrients.Calories != 223 || *totals.Nutrients.Fiber != 2 || !slices.Contains(totals.Nutrients.Partial, "fiber_g") || math.Abs(*totals.Nutrients.Protein-6.3) > 1e-9 {
		t.Fatalf("known contributions: %+v %v", totals, err)
	}
	// Catalog correction cannot alter earlier snapshots or idempotent replays.
	input.Food.NutritionBasis.Nutrients.Calories = domain.Number(200)
	if _, err = s.UpdateFood(ctx, UpdateFoodInput{ID: food.ID, ExpectedVersion: 1, Food: input.Food}); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	s.Store = db
	replay, err := s.Record(ctx, mealInput)
	if err != nil || !replay.Replayed || !reflect.DeepEqual(replay.Meal, meal) {
		t.Fatalf("reopen/replay: %+v %v", replay, err)
	}
	note := "Horário confirmado"
	updated, err := s.Update(ctx, UpdateInput{ID: meal.ID, ExpectedVersion: 1, Notes: &note})
	if err != nil || !reflect.DeepEqual(updated.Nutrients, n) {
		t.Fatalf("metadata changed snapshot: %+v %v", updated, err)
	}
	updated, err = s.Update(ctx, UpdateInput{ID: meal.ID, ExpectedVersion: 2, Items: &mealInput.Items})
	if err != nil || updated.Nutrients.Calories != 250 || updated.Nutrients.Fiber != nil {
		t.Fatalf("explicit recalculation: %+v %v", updated, err)
	}
}

func TestUnitsBasisAndDensityValidation(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	base := FoodInput{Name: "Óleo", Source: "Ficha sintética e densidade 0,8 g/ml", NutritionBasis: &catalog.NutritionBasis{Quantity: 20, Unit: "g", Nutrients: catalog.Values{Calories: domain.Number(180)}}}
	food, err := s.CreateFood(ctx, CreateFoodInput{IdempotencyKey: "oil", Food: base})
	if err != nil {
		t.Fatal(err)
	}
	in := record("oil-volume", "2026-11-29T12:00:00-03:00")
	in.Items = []domain.ItemInput{{FoodID: food.ID, Quantity: domain.Number(10), Unit: "ml"}}
	if _, err = s.Record(ctx, in); err == nil {
		t.Fatal("g treated as ml without density")
	}
	base.GramsPerML = domain.Number(.8)
	if _, err = s.UpdateFood(ctx, UpdateFoodInput{ID: food.ID, ExpectedVersion: 1, Food: base}); err != nil {
		t.Fatal(err)
	}
	meal, err := s.Record(ctx, in)
	if err != nil || meal.Meal.Nutrients.Calories != 72 {
		t.Fatalf("density: %+v %v", meal, err)
	}
	// Reverse conversion: 8 g = 10 ml when density is 0.8 g/ml.
	base.NutritionBasis = &catalog.NutritionBasis{Quantity: 10, Unit: "ml", Nutrients: catalog.Values{Calories: domain.Number(72)}}
	if _, err = s.UpdateFood(ctx, UpdateFoodInput{ID: food.ID, ExpectedVersion: 2, Food: base}); err != nil {
		t.Fatal(err)
	}
	in.IdempotencyKey = "oil-mass"
	in.Items[0].Quantity = domain.Number(8)
	in.Items[0].Unit = "g"
	meal, err = s.Record(ctx, in)
	if err != nil || meal.Meal.Nutrients.Calories != 72 {
		t.Fatalf("reverse density: %+v %v", meal, err)
	}
	for _, item := range []domain.ItemInput{
		{FoodID: food.ID, Quantity: domain.Number(10), Unit: "L"},
		{FoodID: food.ID, Quantity: domain.Number(10)},
		{FoodID: food.ID, Grams: 10, Quantity: domain.Number(10), Unit: "g"},
		{FoodID: food.ID, Unit: "ml"},
		{FoodID: food.ID, Quantity: domain.Number(0), Unit: "g"},
		{FoodID: food.ID, Quantity: domain.Number(math.Inf(1)), Unit: "ml"},
	} {
		in.IdempotencyKey = "invalid"
		in.Items = []domain.ItemInput{item}
		if _, err = s.Record(ctx, in); err == nil {
			t.Fatalf("invalid item accepted: %+v", item)
		}
	}
	for _, change := range []func(*FoodInput){
		func(f *FoodInput) { f.NutritionBasis.Quantity = 0 },
		func(f *FoodInput) { f.NutritionBasis.Quantity = math.NaN() },
		func(f *FoodInput) { f.NutritionBasis.Unit = "kg" },
		func(f *FoodInput) { f.NutritionBasis.Nutrients.Calories = nil },
		func(f *FoodInput) { f.NutritionBasis.Nutrients.Protein = domain.Number(-1) },
		func(f *FoodInput) { f.Per100g.Calories = domain.Number(5) },
		func(f *FoodInput) { f.GramsPerML = domain.Number(0) },
	} {
		basis := *base.NutritionBasis
		f := base
		f.NutritionBasis = &basis
		change(&f)
		if _, err = s.CreateFood(ctx, CreateFoodInput{IdempotencyKey: "bad-basis", Food: f}); err == nil {
			t.Fatalf("invalid food accepted: %+v", f)
		}
	}
}

func TestLegacyRequestFingerprintsSurviveUpgrade(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	// Frozen pre-upgrade JSON, including its original field ordering and zero fields.
	const oldMeal = `{"idempotency_key":"legacy","occurred_at":"2026-11-29T15:00:00Z","label":"Almoço","items":[{"food_id":"taco:182","grams":100}]}`
	sum := sha256.Sum256([]byte(oldMeal))
	saved := domain.Meal{ID: "old-meal", Version: 1, Nutrients: domain.Nutrients{Calories: 98}, OccurredAt: "2026-11-29T15:00:00Z"}
	if _, _, err := s.Store.Create(ctx, "legacy", fmt.Sprintf("%x", sum), saved); err != nil {
		t.Fatal(err)
	}
	got, err := s.Record(ctx, record("legacy", "2026-11-29T12:00:00-03:00"))
	if err != nil || !got.Replayed || got.Meal.ID != "old-meal" {
		t.Fatalf("legacy meal fingerprint: %+v %v", got, err)
	}
	const oldFood = `{"brand":"Marca Teste","preparation":"Em pó","source":"Rótulo informado pelo usuário","id":"","name":"Whey de baunilha","group":"","per_100g":{"calories_kcal":400,"protein_g":23,"carbohydrates_g":4,"fat_g":2,"fiber_g":0},"complete":true}`
	sum = sha256.Sum256([]byte(oldFood))
	f := catalog.Food{ID: "custom:old", Name: "Whey de baunilha", Version: 1}
	if _, err := s.Store.CreateFood(ctx, "old-food", fmt.Sprintf("%x", sum), f); err != nil {
		t.Fatal(err)
	}
	food, err := s.CreateFood(ctx, CreateFoodInput{IdempotencyKey: "old-food", Food: foodInput(400)})
	if err != nil || food.ID != "custom:old" {
		t.Fatalf("legacy food fingerprint: %+v %v", food, err)
	}
}
