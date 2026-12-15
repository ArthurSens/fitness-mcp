package catalog

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
)

func TestOfficialCatalogAndPortionMath(t *testing.T) {
	c, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Count() != 597+424+7793 {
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
	// Independently checked against published TACO: 98 kcal, 1.3 P, 26 C, 2 fiber per 100 g.
	want := domain.Nutrients{Calories: 68.6, Protein: domain.Number(.91), Carbs: domain.Number(18.2), Fiber: domain.Number(1.4)}
	if math.Abs(n.Calories-want.Calories) > 1e-9 || math.Abs(*n.Protein-*want.Protein) > 1e-9 || math.Abs(*n.Carbs-*want.Carbs) > 1e-9 || math.Abs(*n.Fiber-*want.Fiber) > 1e-9 {
		t.Fatalf("portion %+v, want %+v", n, want)
	}
	_, meat, err := c.Calculate([]domain.ItemInput{{FoodID: "taco:377", Grams: 100}, {FoodID: "taco:260", Grams: 5}})
	if err != nil || math.Abs(meat.Calories-263.2) > 1e-9 {
		t.Fatalf("meat/oil NA handling: %+v %v", meat, err)
	}
}

func TestTACOMicronutrientsAndProvenance(t *testing.T) {
	c, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	items, n, err := c.Calculate([]domain.ItemInput{{FoodID: "taco:182", Grams: 50}})
	if err != nil {
		t.Fatal(err)
	}
	// TACO 4th ed., banana prata per 100 g: Ca 8 mg, C 21.6 mg,
	// K 358 mg, Fe 0.4 mg. This table does not report vitamin B12.
	if *n.Calcium != 4 || *n.VitaminC != 10.8 || *n.Potassium != 179 || *n.Iron != .2 || n.B12 != nil || !slices.Contains(n.Partial, "vitamin_b12_ug") {
		t.Fatalf("TACO portion: %+v", n)
	}
	if items[0].Source != "TACO, 4ª edição, NEPA/Unicamp, 2011; taco:182" {
		t.Fatalf("provenance lost: %+v", items[0])
	}
	items, n, err = c.Calculate([]domain.ItemInput{{FoodID: "taco:10", Grams: 100}})
	if err != nil || n.VitaminC == nil || *n.VitaminC != 0 || !slices.Contains(items[0].TraceNutrients, "vitamin_c_mg") || slices.Contains(n.Partial, "vitamin_c_mg") {
		t.Fatalf("micronutrient trace lost: %+v %+v %v", items, n, err)
	}
	for _, f := range c.foods {
		if strings.HasPrefix(f.ID, "taco:") && f.Per100g.B12 != nil {
			t.Fatalf("B12 fabricated for %s", f.ID)
		}
	}
}

func TestTACOLipidFractionsUseMatchingSourceRows(t *testing.T) {
	c, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	// AGtaco3 reports 14.9 g saturated, 75.5 g mono and 9.5 g poly
	// for extra-virgin olive oil, per 100 g of edible food.
	_, n, err := c.Calculate([]domain.ItemInput{{FoodID: "taco:260", Grams: 100}})
	if err != nil || *n.SaturatedFat != 14.9 || *n.UnsaturatedFat != 85 {
		t.Fatalf("olive oil fractions: %+v %v", n, err)
	}
	_, n, err = c.Calculate([]domain.ItemInput{{FoodID: "taco:1", Grams: 50}})
	if err != nil || *n.SaturatedFat != .15 || *n.UnsaturatedFat != .35 {
		t.Fatalf("rice portion fractions: %+v %v", n, err)
	}
	// Missing polyunsaturates must not be replaced by zero or total minus
	// other components. The known lipid class remains independently usable.
	_, n, err = c.Calculate([]domain.ItemInput{{FoodID: "taco:449", Grams: 100}})
	if err != nil || *n.SaturatedFat != .2 || n.UnsaturatedFat != nil || !slices.Contains(n.Partial, "unsaturated_fat_g") {
		t.Fatalf("yogurt missing poly: %+v %v", n, err)
	}
	for _, id := range []string{"taco:182", "taco:540"} {
		found, err := c.Search(id, 1)
		if err != nil {
			t.Fatal(err)
		}
		// 182 has no fatty-acid row; 540 has mismatched descriptions across
		// the two sheets. Neither may acquire guessed fractions.
		v := found.Foods[0].Per100g
		if v.SaturatedFat != nil || v.UnsaturatedFat != nil {
			t.Fatalf("unmatched fatty-acid data attached to %s: %+v", id, v)
		}
	}
	items, n, err := c.Calculate([]domain.ItemInput{{FoodID: "taco:3", Grams: 100}})
	if err != nil || *n.UnsaturatedFat != 0 || !slices.Contains(items[0].TraceNutrients, "unsaturated_fat_g") || slices.Contains(n.Partial, "unsaturated_fat_g") {
		t.Fatalf("trace fractions: %+v %+v %v", items, n, err)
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
