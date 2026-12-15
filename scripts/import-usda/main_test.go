package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
)

func inputNutrient(id int, unit string, value *float64) nutrient {
	n := nutrient{Amount: value}
	n.Nutrient.ID = id
	n.Nutrient.Unit = unit
	return n
}
func TestConvertEnergyAndUnknowns(t *testing.T) {
	f := food{ID: 123, Name: "Test food", DataType: "Foundation", Nutrients: []nutrient{
		inputNutrient(1008, "kcal", domain.Number(100)),
		inputNutrient(2047, "kcal", domain.Number(110)),
		inputNutrient(2048, "kcal", domain.Number(120)),
		inputNutrient(1005, "g", domain.Number(-.475)),
		inputNutrient(1178, "µg", domain.Number(0)),
		inputNutrient(1292, "g", domain.Number(2)),
	}}
	for _, want := range []float64{120, 110, 100} {
		got, err := convert(f, foundation)
		if err != nil {
			t.Fatal(err)
		}
		if got.Per100g.Calories == nil || *got.Per100g.Calories != want {
			t.Fatalf("energy: %+v", got.Per100g)
		}
		if got.ID != "usda:123" || !strings.Contains(got.Source, "Foundation, release 2026-10-29") {
			t.Fatalf("source: %+v", got)
		}
		if got.Per100g.Carbs != nil || got.Per100g.Fiber != nil || got.Per100g.UnsaturatedFat != nil || got.Complete {
			t.Fatalf("unknown values invented: %+v", got)
		}
		if got.Per100g.B12 == nil || *got.Per100g.B12 != 0 {
			t.Fatal("explicit zero lost")
		}
		// Remove the currently preferred energy entry.
		for i, n := range f.Nutrients {
			if *n.Amount == want {
				f.Nutrients = append(f.Nutrients[:i], f.Nutrients[i+1:]...)
				break
			}
		}
	}
	got, err := convert(f, foundation)
	if err != nil || got.Per100g.Calories != nil {
		t.Fatalf("missing calories invented: %+v %v", got, err)
	}
	f.Nutrients = append(f.Nutrients, inputNutrient(1293, "g", domain.Number(3)))
	got, err = convert(f, foundation)
	if err != nil || got.Per100g.UnsaturatedFat == nil || *got.Per100g.UnsaturatedFat != 5 {
		t.Fatalf("fatty acid sum: %+v %v", got, err)
	}
}
func TestConvertRejectsInvalidSourceData(t *testing.T) {
	for _, nutrients := range [][]nutrient{
		{inputNutrient(1178, "mg", domain.Number(2))},
		{inputNutrient(1008, "kJ", domain.Number(200))},
		{inputNutrient(1003, "g", domain.Number(-1))},
		{inputNutrient(1003, "g", nil), inputNutrient(1003, "g", domain.Number(1))},
	} {
		if _, err := convert(food{ID: 1, Name: "Test", DataType: "Foundation", Nutrients: nutrients}, foundation); err == nil {
			t.Fatalf("invalid nutrients accepted: %+v", nutrients)
		}
	}
	if _, err := convert(food{ID: 1, Name: "Test", DataType: "Branded"}, foundation); err == nil {
		t.Fatal("wrong release accepted")
	}
}
func TestReadReleaseRejectsUnpinnedDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "download.zip")
	if err := os.WriteFile(path, []byte("not the pinned USDA archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRelease(path, foundation); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("unexpected result: %v", err)
	}
}
