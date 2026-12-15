package domain

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Nutrients keeps unknown values distinct from measured zero. In aggregates,
// Partial lists nutrients whose values sum only the known contributions.
type Nutrients struct {
	Calories       float64  `json:"calories_kcal"`
	Protein        *float64 `json:"protein_g"`
	Carbs          *float64 `json:"carbohydrates_g"`
	Fiber          *float64 `json:"fiber_g"`
	Calcium        *float64 `json:"calcium_mg"`
	B12            *float64 `json:"vitamin_b12_ug"`
	VitaminC       *float64 `json:"vitamin_c_mg"`
	Potassium      *float64 `json:"potassium_mg"`
	Iron           *float64 `json:"iron_mg"`
	SaturatedFat   *float64 `json:"saturated_fat_g"`
	UnsaturatedFat *float64 `json:"unsaturated_fat_g"`
	Partial        []string `json:"partial_nutrients,omitempty"`
}

func Number(v float64) *float64 { return &v }

// ZeroNutrients is the identity for an aggregate over zero records.
func ZeroNutrients() Nutrients {
	return Nutrients{
		Protein: Number(0), Carbs: Number(0), Fiber: Number(0),
		Calcium: Number(0), B12: Number(0), VitaminC: Number(0), Potassium: Number(0), Iron: Number(0),
		SaturatedFat: Number(0), UnsaturatedFat: Number(0),
	}
}
func scale(v *float64, f float64) *float64 {
	if v == nil {
		return nil
	}
	return Number(*v * f)
}
func (n Nutrients) Scale(f float64) Nutrients {
	return Nutrients{
		Calories: n.Calories * f, Protein: scale(n.Protein, f), Carbs: scale(n.Carbs, f),
		Fiber: scale(n.Fiber, f), Calcium: scale(n.Calcium, f),
		B12: scale(n.B12, f), VitaminC: scale(n.VitaminC, f), Potassium: scale(n.Potassium, f), Iron: scale(n.Iron, f),
		SaturatedFat: scale(n.SaturatedFat, f), UnsaturatedFat: scale(n.UnsaturatedFat, f),
		Partial: slices.Clone(n.Partial),
	}
}
func (n Nutrients) Add(o Nutrients) Nutrients {
	out := Nutrients{Calories: n.Calories + o.Calories}
	fields := []struct {
		name string
		a, b *float64
		dest **float64
	}{
		{"protein_g", n.Protein, o.Protein, &out.Protein},
		{"carbohydrates_g", n.Carbs, o.Carbs, &out.Carbs},
		{"fiber_g", n.Fiber, o.Fiber, &out.Fiber},
		{"calcium_mg", n.Calcium, o.Calcium, &out.Calcium},
		{"vitamin_b12_ug", n.B12, o.B12, &out.B12},
		{"vitamin_c_mg", n.VitaminC, o.VitaminC, &out.VitaminC},
		{"potassium_mg", n.Potassium, o.Potassium, &out.Potassium},
		{"iron_mg", n.Iron, o.Iron, &out.Iron},
		{"saturated_fat_g", n.SaturatedFat, o.SaturatedFat, &out.SaturatedFat},
		{"unsaturated_fat_g", n.UnsaturatedFat, o.UnsaturatedFat, &out.UnsaturatedFat},
	}
	for _, f := range fields {
		if f.a == nil || f.b == nil || slices.Contains(n.Partial, f.name) || slices.Contains(o.Partial, f.name) {
			out.Partial = append(out.Partial, f.name)
		}
		switch {
		case f.a != nil && f.b != nil:
			*f.dest = Number(*f.a + *f.b)
		case f.a != nil:
			*f.dest = Number(*f.a)
		case f.b != nil:
			*f.dest = Number(*f.b)
		}
	}
	return out
}

// MarkPartial flags unknown contributions even in a single-record aggregate.
// It does not change any nutrient value or mutate the original partial list.
func (n Nutrients) MarkPartial() Nutrients {
	n.Partial = slices.Clone(n.Partial)
	for _, field := range []struct {
		name  string
		value *float64
	}{
		{"protein_g", n.Protein}, {"carbohydrates_g", n.Carbs}, {"fiber_g", n.Fiber},
		{"calcium_mg", n.Calcium}, {"vitamin_b12_ug", n.B12},
		{"vitamin_c_mg", n.VitaminC}, {"potassium_mg", n.Potassium}, {"iron_mg", n.Iron},
		{"saturated_fat_g", n.SaturatedFat}, {"unsaturated_fat_g", n.UnsaturatedFat},
	} {
		if field.value == nil && !slices.Contains(n.Partial, field.name) {
			n.Partial = append(n.Partial, field.name)
		}
	}
	return n
}

func (n Nutrients) Valid() bool {
	for _, v := range []*float64{&n.Calories, n.Protein, n.Carbs, n.Fiber, n.Calcium, n.B12, n.VitaminC, n.Potassium, n.Iron, n.SaturatedFat, n.UnsaturatedFat} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0) {
			return false
		}
	}
	return true
}

type ItemInput struct {
	FoodID    string   `json:"food_id" jsonschema:"Identificador exato de search_foods. Não usar o nome do alimento."`
	Grams     float64  `json:"grams,omitempty" jsonschema:"Campo legado: peso em g. Use grams OU quantity e unit, nunca ambos."`
	Estimated bool     `json:"estimated,omitempty" jsonschema:"Indica que a quantidade foi estimada pelo usuário ou modelo."`
	Quantity  *float64 `json:"quantity,omitempty" jsonschema:"Quantidade consumida na unidade g ou ml. Não informar junto de grams."`
	Unit      string   `json:"unit,omitempty" jsonschema:"Unidade da quantidade: somente g ou ml."`
}

// Amount accepts the legacy grams input without silently converting ml to g.
func (i ItemInput) Amount() (float64, string, error) {
	if i.Quantity == nil {
		if i.Unit != "" {
			return 0, "", fmt.Errorf("unit exige quantity")
		}
		return i.Grams, "g", nil
	}
	if i.Grams != 0 {
		return 0, "", fmt.Errorf("use grams OU quantity/unit")
	}
	if i.Unit != "g" && i.Unit != "ml" {
		return 0, "", fmt.Errorf("unit deve ser g ou ml")
	}
	return *i.Quantity, i.Unit, nil
}

type Item struct {
	FoodID                 string    `json:"food_id"`
	Name                   string    `json:"name"`
	Grams                  float64   `json:"grams,omitempty"`
	Quantity               float64   `json:"quantity,omitempty"`
	Unit                   string    `json:"unit,omitempty"`
	Source                 string    `json:"source,omitempty"`
	FoodVersion            int       `json:"food_version,omitempty"`
	Estimated              bool      `json:"estimated"`
	Nutrients              Nutrients `json:"nutrients"`
	TraceNutrients         []string  `json:"trace_nutrients,omitempty"`
	NotApplicableNutrients []string  `json:"not_applicable_nutrients,omitempty"`
}
type Meal struct {
	ID         string    `json:"id"`
	Version    int       `json:"version"`
	OccurredAt string    `json:"occurred_at"`
	Label      string    `json:"label"`
	Notes      string    `json:"notes"`
	Items      []Item    `json:"items"`
	Nutrients  Nutrients `json:"nutrients"`
	CreatedAt  string    `json:"created_at"`
	UpdatedAt  string    `json:"updated_at"`
	Storage    string    `json:"storage"`
}
type Range struct {
	StartDate string `json:"start_date" jsonschema:"Primeira data inclusiva no formato YYYY-MM-DD, no fuso configurado."`
	EndDate   string `json:"end_date" jsonschema:"Última data inclusiva no formato YYYY-MM-DD, no fuso configurado."`
}

func (r Range) Bounds(loc *time.Location) (int64, int64, error) {
	a, err := time.Parse(time.DateOnly, r.StartDate)
	if err != nil {
		return 0, 0, fmt.Errorf("start_date deve ser YYYY-MM-DD")
	}
	b, err := time.Parse(time.DateOnly, r.EndDate)
	if err != nil {
		return 0, 0, fmt.Errorf("end_date deve ser YYYY-MM-DD")
	}
	if a.Year() < 1970 || b.Year() > 2200 || b.Before(a) || b.After(a.AddDate(10, 0, 0)) {
		return 0, 0, fmt.Errorf("intervalo inválido: ordem crescente, anos 1970–2200, máximo de 10 anos")
	}
	start := firstLocalDate(a, loc)
	if time.UnixMilli(start).In(loc).Format(time.DateOnly) != r.StartDate {
		return 0, 0, fmt.Errorf("start_date não existe no fuso configurado")
	}
	return start, firstLocalDate(b.AddDate(0, 0, 1), loc), nil
}

// Some historical DST changes skipped midnight (including São Paulo in 2018).
// Find the actual first instant of a civil date instead of normalizing a nonexistent 00:00.
func firstLocalDate(civil time.Time, loc *time.Location) int64 {
	target := civil.Format(time.DateOnly)
	lo, hi := civil.Add(-36*time.Hour).UnixMilli(), civil.Add(36*time.Hour).UnixMilli()
	for lo < hi {
		mid := lo + (hi-lo)/2
		if time.UnixMilli(mid).In(loc).Format(time.DateOnly) < target {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}
func Timestamp(value string) (string, int64, error) {
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || t.Year() < 1970 || t.Year() > 2200 {
		return "", 0, fmt.Errorf("occurred_at deve ser RFC3339 com fuso e ano entre 1970 e 2200")
	}
	return t.UTC().Format(time.RFC3339Nano), t.UnixMilli(), nil
}
