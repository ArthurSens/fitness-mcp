package domain

import (
	"fmt"
	"math"
	"time"
)

type Nutrients struct {
	Calories float64 `json:"calories_kcal"`
	Protein  float64 `json:"protein_g"`
	Carbs    float64 `json:"carbohydrates_g"`
	Fat      float64 `json:"fat_g"`
	Fiber    float64 `json:"fiber_g"`
}

func (n Nutrients) Scale(f float64) Nutrients {
	return Nutrients{n.Calories * f, n.Protein * f, n.Carbs * f, n.Fat * f, n.Fiber * f}
}
func (n Nutrients) Add(o Nutrients) Nutrients {
	return Nutrients{n.Calories + o.Calories, n.Protein + o.Protein, n.Carbs + o.Carbs, n.Fat + o.Fat, n.Fiber + o.Fiber}
}
func (n Nutrients) Valid() bool {
	for _, v := range []float64{n.Calories, n.Protein, n.Carbs, n.Fat, n.Fiber} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return false
		}
	}
	return true
}

type ItemInput struct {
	FoodID    string  `json:"food_id" jsonschema:"Identificador exato de search_foods. Não usar o nome do alimento."`
	Grams     float64 `json:"grams" jsonschema:"Peso da parte comestível em gramas e no preparo correspondente ao alimento escolhido."`
	Estimated bool    `json:"estimated,omitempty" jsonschema:"Indica que a quantidade foi estimada pelo usuário ou modelo."`
}
type Item struct {
	FoodID                 string    `json:"food_id"`
	Name                   string    `json:"name"`
	Grams                  float64   `json:"grams"`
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
