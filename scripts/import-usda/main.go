// Command import-usda converts pinned official FoodData Central ZIP downloads
// into the offline catalog. It performs no network access.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
)

type release struct {
	key, dataType, version, hash string
	count                        int
}

var foundation = release{"FoundationFoods", "Foundation", "2026-10-29", "dd414cc9f1a132626bad354ef6655972c78b44aff14f16114dc899708663c579", 424}
var legacy = release{"SRLegacyFoods", "SR Legacy", "2018-04", "0fe8ae486a2c8eb42cb96413f058deb51863a46c8fb8eeb4b1fb45006dd338ef", 7793}

type nutrient struct {
	Nutrient struct {
		ID   int    `json:"id"`
		Unit string `json:"unitName"`
	} `json:"nutrient"`
	Amount *float64 `json:"amount"`
}
type food struct {
	ID       int    `json:"fdcId"`
	Name     string `json:"description"`
	DataType string `json:"dataType"`
	Category struct {
		Description string `json:"description"`
	} `json:"foodCategory"`
	Nutrients []nutrient `json:"foodNutrients"`
}

func convert(f food, r release) (catalog.Food, error) {
	if f.ID <= 0 || f.Name == "" || f.DataType != r.dataType {
		return catalog.Food{}, fmt.Errorf("invalid food %d/type %q", f.ID, f.DataType)
	}
	units := map[int]string{1008: "kcal", 2047: "kcal", 2048: "kcal", 1003: "g", 1004: "g", 1005: "g", 1079: "g", 1087: "mg", 1089: "mg", 1092: "mg", 1162: "mg", 1178: "µg", 1258: "g", 1292: "g", 1293: "g"}
	values := map[int]*float64{}
	seen := map[int]bool{}
	for _, n := range f.Nutrients {
		unit, ok := units[n.Nutrient.ID]
		if !ok {
			continue
		}
		if seen[n.Nutrient.ID] {
			return catalog.Food{}, fmt.Errorf("duplicate nutrient %d in %d", n.Nutrient.ID, f.ID)
		}
		seen[n.Nutrient.ID] = true
		if !strings.EqualFold(n.Nutrient.Unit, unit) {
			return catalog.Food{}, fmt.Errorf("unexpected unit %q in %d nutrient %d", n.Nutrient.Unit, f.ID, n.Nutrient.ID)
		}
		if n.Amount == nil {
			continue
		}
		if math.IsNaN(*n.Amount) || math.IsInf(*n.Amount, 0) {
			return catalog.Food{}, fmt.Errorf("nonfinite nutrient in %d", f.ID)
		}
		if *n.Amount < 0 {
			// USDA publishes negative carbohydrate-by-difference residuals. They
			// cannot be used as intake; keep them unknown, never clamp to zero.
			if n.Nutrient.ID == 1005 {
				continue
			}
			return catalog.Food{}, fmt.Errorf("negative nutrient in %d", f.ID)
		}
		values[n.Nutrient.ID] = n.Amount
	}
	// Prefer USDA's specific Atwater energy, then general Atwater, then
	// legacy kcal. Do not calculate calories from macros or kJ.
	var energy *float64
	for _, id := range []int{2048, 2047, 1008} {
		if values[id] != nil {
			energy = values[id]
			break
		}
	}
	var unsaturated *float64
	if values[1292] != nil && values[1293] != nil {
		v := *values[1292] + *values[1293]
		unsaturated = &v
	}
	id := fmt.Sprintf("usda:%d", f.ID)
	out := catalog.Food{ID: id, Name: f.Name, Group: f.Category.Description,
		Source:  fmt.Sprintf("USDA FoodData Central, %s, release %s; %s; https://fdc.nal.usda.gov/food-details/%d/nutrients", r.dataType, r.version, id, f.ID),
		Per100g: catalog.Values{Calories: energy, Protein: values[1003], Carbs: values[1005], Fiber: values[1079], Calcium: values[1087], Iron: values[1089], Potassium: values[1092], VitaminC: values[1162], B12: values[1178], SaturatedFat: values[1258], UnsaturatedFat: unsaturated},
	}
	out.Complete = out.Per100g.Complete()
	return out, out.Validate()
}

func readRelease(path string, r release) ([]catalog.Food, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != r.hash {
		return nil, fmt.Errorf("SHA-256 mismatch for %s", path)
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		return nil, err
	}
	if len(archive.File) != 1 || !strings.HasSuffix(archive.File[0].Name, ".json") {
		return nil, fmt.Errorf("expected one JSON in %s", path)
	}
	stream, err := archive.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = stream.Close() }()
	dec := json.NewDecoder(stream)
	// Read one food at a time instead of retaining the full USDA document.
	for _, want := range []json.Token{json.Delim('{'), r.key, json.Delim('[')} {
		got, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if got != want {
			return nil, fmt.Errorf("unexpected JSON token %v", got)
		}
	}
	var foods []catalog.Food
	for dec.More() {
		var raw food
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		f, err := convert(raw, r)
		if err != nil {
			return nil, err
		}
		foods = append(foods, f)
	}
	for _, want := range []json.Token{json.Delim(']'), json.Delim('}')} {
		got, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if got != want {
			return nil, fmt.Errorf("unexpected JSON token %v", got)
		}
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing JSON: %v", err)
	}
	if len(foods) != r.count {
		return nil, fmt.Errorf("expected %d foods, got %d", r.count, len(foods))
	}
	return foods, nil
}

func run() error {
	foundationPath := flag.String("foundation", "", "Foundation Foods ZIP")
	legacyPath := flag.String("legacy", "", "SR Legacy ZIP")
	output := flag.String("out", "internal/diet/catalog/usda.json", "generated catalog")
	flag.Parse()
	a, err := readRelease(*foundationPath, foundation)
	if err != nil {
		return err
	}
	b, err := readRelease(*legacyPath, legacy)
	if err != nil {
		return err
	}
	foods := append(a, b...)
	sort.Slice(foods, func(i, j int) bool { return foods[i].ID < foods[j].ID })
	for i, f := range foods {
		if i > 0 && foods[i-1].ID == f.ID {
			return fmt.Errorf("duplicate ID %s", f.ID)
		}
	}
	data, err := json.MarshalIndent(foods, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*output, append(data, '\n'), 0644); err != nil {
		return err
	}
	fmt.Printf("Imported %d Foundation + %d SR Legacy foods into %s\n", len(a), len(b), *output)
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
