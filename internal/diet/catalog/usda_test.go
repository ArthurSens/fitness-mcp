package catalog

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
)

func TestUSDASearchPortionsAndProvenance(t *testing.T) {
	c, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	result, err := c.Search("bánanas raw", 50)
	if err != nil || !slices.ContainsFunc(result.Foods, func(f Food) bool { return f.ID == "usda:173944" }) {
		t.Fatalf("USDA name search: %+v %v", result, err)
	}
	limited, err := c.Search("raw", 1)
	if err != nil || len(limited.Foods) != 1 || limited.Matches <= 1 || !limited.RefineQuery {
		t.Fatalf("search truncation: %+v %v", limited, err)
	}
	// SR Legacy 171287: 143 kcal, 12.6 g protein, 56 mg Ca,
	// 0.89 µg B12, 3.13 g saturated, 3.66+1.91 g unsaturated /100 g.
	items, n, err := c.Calculate([]domain.ItemInput{{FoodID: "usda:171287", Grams: 50}})
	if err != nil {
		t.Fatal(err)
	}
	if n.Calories != 71.5 || *n.Protein != 6.3 || *n.Calcium != 28 || *n.B12 != .445 || *n.SaturatedFat != 1.565 || math.Abs(*n.UnsaturatedFat-2.785) > 1e-9 {
		t.Fatalf("USDA units/portion: %+v", n)
	}
	if !strings.Contains(items[0].Source, "SR Legacy, release 2018-04; usda:171287;") {
		t.Fatalf("USDA source lost: %+v", items[0])
	}
	// Foundation 321358 supplies no B12; preserve unknown even though
	// other USDA records supply measured zero.
	items, n, err = c.Calculate([]domain.ItemInput{{FoodID: "usda:321358", Grams: 50}})
	if err != nil || n.Calories != 114.5 || n.B12 != nil || !slices.Contains(n.Partial, "vitamin_b12_ug") || !strings.Contains(items[0].Source, "Foundation, release 2026-10-29") {
		t.Fatalf("Foundation partial nutrients: %+v %v", n, err)
	}
	_, n, err = c.Calculate([]domain.ItemInput{{FoodID: "usda:2727566", Grams: 100}})
	if err != nil || n.Carbs != nil || !slices.Contains(n.Partial, "carbohydrates_g") {
		t.Fatalf("negative residual not preserved as unknown: %+v %v", n, err)
	}
	if _, _, err := c.Calculate([]domain.ItemInput{{FoodID: "usda:746775", Grams: 1}}); err == nil {
		t.Fatal("missing USDA calories accepted")
	}
	// Sources coexist without filling missing TACO B12 from USDA.
	_, n, err = c.Calculate([]domain.ItemInput{{FoodID: "taco:182", Grams: 100}, {FoodID: "usda:171287", Grams: 100}})
	if err != nil || n.Calories != 241 || !slices.Contains(n.Partial, "vitamin_b12_ug") {
		t.Fatalf("mixed sources: %+v %v", n, err)
	}
}
