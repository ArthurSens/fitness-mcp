package catalog

import (
	"math"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
)

func TestOfficialCatalogAndPortionMath(t *testing.T) {
	c, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Count() != 597 {
		t.Fatalf("food count %d", c.Count())
	}
	r, err := c.Search("BANÁNA prata crua", 20)
	if err != nil || len(r.Foods) != 1 || r.Foods[0].ID != "taco:182" {
		t.Fatalf("search: %+v %v", r, err)
	}
	_, n, err := c.Calculate([]domain.ItemInput{{FoodID: "taco:182", Grams: 70}})
	if err != nil {
		t.Fatal(err)
	}
	// Independently checked against published TACO: 98 kcal, 1.3 P, 26 C, .1 F, 2 fiber per 100 g.
	want := domain.Nutrients{Calories: 68.6, Protein: domain.Number(.91), Carbs: domain.Number(18.2), Fat: domain.Number(.07), Fiber: domain.Number(1.4)}
	if math.Abs(n.Calories-want.Calories) > 1e-9 || math.Abs(*n.Protein-*want.Protein) > 1e-9 || math.Abs(*n.Carbs-*want.Carbs) > 1e-9 || math.Abs(*n.Fat-*want.Fat) > 1e-9 || math.Abs(*n.Fiber-*want.Fiber) > 1e-9 {
		t.Fatalf("portion %+v, want %+v", n, want)
	}
	_, meat, err := c.Calculate([]domain.ItemInput{{FoodID: "taco:377", Grams: 100}, {FoodID: "taco:260", Grams: 5}})
	if err != nil || math.Abs(meat.Calories-263.2) > 1e-9 {
		t.Fatalf("meat/oil NA handling: %+v %v", meat, err)
	}
}
func TestMissingIsNotZeroAndInputsAreBounded(t *testing.T) {
	c, _ := New("")
	var missing *Food
	for _, f := range c.foods {
		if f.Per100g.Calories == nil {
			copy := f
			missing = &copy
			break
		}
	}
	if missing == nil {
		t.Fatal("expected unavailable calories in original table")
	}
	if _, _, err := c.Calculate([]domain.ItemInput{{FoodID: missing.ID, Grams: 100}}); err == nil {
		t.Fatal("missing calories accepted")
	}
	for _, g := range []float64{0, -1, 10001, math.NaN(), math.Inf(1)} {
		if _, _, err := c.Calculate([]domain.ItemInput{{FoodID: "taco:182", Grams: g}}); err == nil {
			t.Fatalf("grams %v accepted", g)
		}
	}
	if _, _, err := c.Calculate([]domain.ItemInput{{FoodID: "guessed", Grams: 100}}); err == nil {
		t.Fatal("unknown ID accepted")
	}
	if _, err := c.Search("!!!", 20); err == nil {
		t.Fatal("empty normalized search accepted")
	}
}
