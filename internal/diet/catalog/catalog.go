package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"golang.org/x/text/unicode/norm"
)

//go:embed foods.json
var bundled []byte

type Values struct {
	Calories *float64 `json:"calories_kcal"`
	Protein  *float64 `json:"protein_g"`
	Carbs    *float64 `json:"carbohydrates_g"`
	Fat      *float64 `json:"fat_g"`
	Fiber    *float64 `json:"fiber_g"`
}

func (v Values) Complete() bool {
	return v.Calories != nil && v.Protein != nil && v.Carbs != nil && v.Fat != nil && v.Fiber != nil
}
func (v Values) Nutrients() domain.Nutrients {
	return domain.Nutrients{Calories: *v.Calories, Protein: *v.Protein, Carbs: *v.Carbs, Fat: *v.Fat, Fiber: *v.Fiber}
}

type Food struct {
	Brand                  string   `json:"brand,omitempty"`
	Preparation            string   `json:"preparation,omitempty"`
	Source                 string   `json:"source,omitempty"`
	Version                int      `json:"version,omitempty"`
	CreatedAt              string   `json:"created_at,omitempty"`
	UpdatedAt              string   `json:"updated_at,omitempty"`
	ID                     string   `json:"id"`
	Name                   string   `json:"name"`
	Group                  string   `json:"group"`
	Per100g                Values   `json:"per_100g"`
	TraceNutrients         []string `json:"trace_nutrients,omitempty"`
	NotApplicableNutrients []string `json:"not_applicable_nutrients,omitempty"`
	Complete               bool     `json:"complete"`
}
type Catalog struct {
	foods []Food
	byID  map[string]Food
}

func New(extraPath string) (*Catalog, error) {
	var foods []Food
	if err := json.Unmarshal(bundled, &foods); err != nil {
		return nil, err
	}
	if extraPath != "" {
		b, err := os.ReadFile(extraPath)
		if err != nil {
			return nil, fmt.Errorf("não foi possível ler catálogo adicional")
		}
		var extra []Food
		if err := json.Unmarshal(b, &extra); err != nil {
			return nil, fmt.Errorf("catálogo adicional não é JSON válido")
		}
		for _, f := range extra {
			if !strings.HasPrefix(f.ID, "custom:") {
				return nil, fmt.Errorf("IDs adicionais devem começar com custom:")
			}
		}
		foods = append(foods, extra...)
	}
	c := &Catalog{byID: map[string]Food{}}
	for _, f := range foods {
		if f.ID == "" || len(f.ID) > 128 || strings.TrimSpace(f.Name) == "" || len(f.Name) > 500 {
			return nil, fmt.Errorf("alimento inválido no catálogo")
		}
		if _, ok := c.byID[f.ID]; ok {
			return nil, fmt.Errorf("ID duplicado no catálogo: %s", f.ID)
		}
		f.Complete = f.Per100g.Complete()
		for _, p := range []*float64{f.Per100g.Calories, f.Per100g.Protein, f.Per100g.Carbs, f.Per100g.Fat, f.Per100g.Fiber} {
			if p != nil && !(domain.Nutrients{Calories: *p}).Valid() {
				return nil, fmt.Errorf("nutriente inválido no catálogo: %s", f.ID)
			}
		}
		c.foods = append(c.foods, f)
		c.byID[f.ID] = f
	}
	return c, nil
}
func (c *Catalog) Count() int { return len(c.foods) }
func Fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type SearchResult struct {
	Foods       []Food `json:"foods"`
	Matches     int    `json:"matches"`
	RefineQuery bool   `json:"refine_query"`
}

func (c *Catalog) Search(query string, limit int) (SearchResult, error) {
	query = strings.TrimSpace(query)
	if len([]rune(query)) < 2 || len(query) > 200 {
		return SearchResult{}, fmt.Errorf("query deve ter de 2 a 200 caracteres")
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return SearchResult{}, fmt.Errorf("limit deve estar entre 1 e 50")
	}
	if f, ok := c.byID[query]; ok {
		return SearchResult{Foods: []Food{f}, Matches: 1}, nil
	}
	tokens := strings.FieldsFunc(Fold(query), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(tokens) == 0 {
		return SearchResult{}, fmt.Errorf("query deve conter letras ou números")
	}
	var found []Food
	for _, f := range c.foods {
		name := Fold(f.Name + " " + f.Brand + " " + f.Preparation)
		matches := true
		for _, t := range tokens {
			if !strings.Contains(name, t) {
				matches = false
				break
			}
		}
		if matches {
			found = append(found, f)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		a, b := Fold(found[i].Name), Fold(found[j].Name)
		if a == b {
			return found[i].ID < found[j].ID
		}
		return a < b
	})
	total := len(found)
	if total > limit {
		found = found[:limit]
	}
	if found == nil {
		found = []Food{}
	}
	return SearchResult{found, total, total > limit}, nil
}
func (c *Catalog) Calculate(input []domain.ItemInput) ([]domain.Item, domain.Nutrients, error) {
	if len(input) < 1 || len(input) > 100 {
		return nil, domain.Nutrients{}, fmt.Errorf("items deve conter de 1 a 100 alimentos")
	}
	items := make([]domain.Item, 0, len(input))
	var total domain.Nutrients
	for _, i := range input {
		if i.Grams <= 0 || i.Grams > 10000 || !(domain.Nutrients{Calories: i.Grams}).Valid() {
			return nil, total, fmt.Errorf("grams deve ser maior que zero e no máximo 10000")
		}
		f, ok := c.byID[i.FoodID]
		if !ok {
			return nil, total, fmt.Errorf("food_id desconhecido: %s; use search_foods", i.FoodID)
		}
		if !f.Complete {
			return nil, total, fmt.Errorf("alimento %s tem nutrientes indisponíveis; não serão assumidos como zero", i.FoodID)
		}
		n := f.Per100g.Nutrients().Scale(i.Grams / 100)
		items = append(items, domain.Item{FoodID: f.ID, Name: f.Name, Grams: i.Grams, Estimated: i.Estimated, Nutrients: n, TraceNutrients: f.TraceNutrients, NotApplicableNutrients: f.NotApplicableNutrients})
		total = total.Add(n)
	}
	return items, total, nil
}

// WithFoods returns a request-local view. The bundled catalog is never mutated.
func (c *Catalog) WithFoods(extra []Food) (*Catalog, error) {
	out := &Catalog{foods: append([]Food(nil), c.foods...), byID: make(map[string]Food, len(c.byID)+len(extra))}
	for id, f := range c.byID {
		out.byID[id] = f
	}
	for _, f := range extra {
		if _, exists := out.byID[f.ID]; exists {
			return nil, fmt.Errorf("ID duplicado no catálogo: %s", f.ID)
		}
		f.Complete = f.Per100g.Complete()
		out.foods = append(out.foods, f)
		out.byID[f.ID] = f
	}
	return out, nil
}
