package catalog

import (
	"crypto/sha256"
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

//go:embed usda.json
var bundledUSDA []byte

type Values struct {
	Calories       *float64 `json:"calories_kcal"`
	Protein        *float64 `json:"protein_g,omitempty"`
	Carbs          *float64 `json:"carbohydrates_g,omitempty"`
	Fiber          *float64 `json:"fiber_g,omitempty"`
	Calcium        *float64 `json:"calcium_mg,omitempty" jsonschema:"Cálcio em mg na base informada. Opcional; desconhecido não é zero."`
	B12            *float64 `json:"vitamin_b12_ug,omitempty" jsonschema:"Vitamina B12 em microgramas (µg) na base informada. Opcional; desconhecido não é zero."`
	VitaminC       *float64 `json:"vitamin_c_mg,omitempty" jsonschema:"Vitamina C em mg na base informada. Opcional; desconhecido não é zero."`
	Potassium      *float64 `json:"potassium_mg,omitempty" jsonschema:"Potássio em mg na base informada. Opcional; desconhecido não é zero."`
	Iron           *float64 `json:"iron_mg,omitempty" jsonschema:"Ferro em mg na base informada. Opcional; desconhecido não é zero."`
	SaturatedFat   *float64 `json:"saturated_fat_g,omitempty" jsonschema:"Ácidos graxos saturados em g na base informada. Opcional; desconhecido não é zero."`
	UnsaturatedFat *float64 `json:"unsaturated_fat_g,omitempty" jsonschema:"Ácidos graxos insaturados em g: total informado pela fonte ou soma de mono + poli-insaturados conhecidos na mesma fonte/base. Opcional; use apenas dados da fonte."`
}

// Complete reports whether energy, proteins, carbohydrates, both lipid classes
// and fiber are known. Micronutrients are independently optional.
func (v Values) Complete() bool {
	return v.Calories != nil && v.Protein != nil && v.Carbs != nil && v.SaturatedFat != nil && v.UnsaturatedFat != nil && v.Fiber != nil
}
func (v Values) Nutrients() domain.Nutrients {
	return domain.Nutrients{
		Calories: *v.Calories, Protein: v.Protein, Carbs: v.Carbs, Fiber: v.Fiber,
		Calcium: v.Calcium, B12: v.B12, VitaminC: v.VitaminC, Potassium: v.Potassium, Iron: v.Iron,
		SaturatedFat: v.SaturatedFat, UnsaturatedFat: v.UnsaturatedFat,
	}
}

// NutritionBasis preserves the actual quantity and unit printed by the source.
type NutritionBasis struct {
	Quantity  float64 `json:"quantity" jsonschema:"Quantidade positiva de referência dos nutrientes, como 30 ou 200."`
	Unit      string  `json:"unit" jsonschema:"Unidade da base nutricional: somente g ou ml."`
	Nutrients Values  `json:"nutrients" jsonschema:"Calorias obrigatórias. Macros, fibras, frações saturada/insaturada dos lipídios, cálcio, vitamina B12, vitamina C, potássio e ferro opcionais; ausente não é zero. Unidades nos nomes: g, mg ou ug."`
}

func (b NutritionBasis) Valid() bool {
	return b.Quantity > 0 && (domain.Nutrients{Calories: b.Quantity}).Valid() &&
		(b.Unit == "g" || b.Unit == "ml") && b.Nutrients.Calories != nil && b.Nutrients.Nutrients().Valid()
}

// Provenance distinguishes a private reference copy from user corrections.
// The complete original reference is retained separately in SQLite.
type Provenance struct {
	ReferenceCatalog string `json:"reference_catalog,omitempty"`
	ReferenceSource  string `json:"reference_source,omitempty"`
	ModifiedBy       string `json:"modified_by,omitempty"`
}

type Food struct {
	Provenance             *Provenance     `json:"provenance,omitempty"`
	Brand                  string          `json:"brand,omitempty"`
	Preparation            string          `json:"preparation,omitempty"`
	Source                 string          `json:"source,omitempty"`
	Version                int             `json:"version,omitempty"`
	CreatedAt              string          `json:"created_at,omitempty"`
	UpdatedAt              string          `json:"updated_at,omitempty"`
	ID                     string          `json:"id"`
	Name                   string          `json:"name"`
	Group                  string          `json:"group"`
	Per100g                Values          `json:"per_100g"`
	TraceNutrients         []string        `json:"trace_nutrients,omitempty"`
	NotApplicableNutrients []string        `json:"not_applicable_nutrients,omitempty"`
	Complete               bool            `json:"complete"`
	NutritionBasis         *NutritionBasis `json:"nutrition_basis,omitempty"`
	GramsPerML             *float64        `json:"grams_per_ml,omitempty"`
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
	var usda []Food
	if err := json.Unmarshal(bundledUSDA, &usda); err != nil {
		return nil, err
	}
	foods = append(foods, usda...)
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
				return nil, fmt.Errorf("IDs adicionais devem começar com o prefixo custom")
			}
		}
		foods = append(foods, extra...)
	}
	return FromFoods(foods)
}

// FromFoods builds a catalog exclusively from the supplied records.
func FromFoods(foods []Food) (*Catalog, error) {
	c := &Catalog{byID: map[string]Food{}}
	for _, f := range foods {
		if f.ID == "" || len(f.ID) > 128 || strings.TrimSpace(f.Name) == "" || len(f.Name) > 500 {
			return nil, fmt.Errorf("alimento inválido no catálogo")
		}
		if _, ok := c.byID[f.ID]; ok {
			return nil, fmt.Errorf("ID duplicado no catálogo: %s", f.ID)
		}
		if err := f.Validate(); err != nil {
			return nil, err
		}
		f.Complete = f.Basis().Nutrients.Complete()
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

// Basis falls back to the legacy per_100g representation without rewriting history.
func (f Food) Basis() NutritionBasis {
	if f.NutritionBasis != nil {
		return *f.NutritionBasis
	}
	return NutritionBasis{Quantity: 100, Unit: "g", Nutrients: f.Per100g}
}
func (f Food) Validate() error {
	b := f.Basis()
	if f.NutritionBasis != nil && (!b.Valid() || hasValues(f.Per100g)) {
		return fmt.Errorf("nutrition_basis inválida ou conflitante com per_100g: %s", f.ID)
	}
	for _, v := range []*float64{b.Nutrients.Calories, b.Nutrients.Protein, b.Nutrients.Carbs, b.Nutrients.Fiber, b.Nutrients.Calcium, b.Nutrients.B12, b.Nutrients.VitaminC, b.Nutrients.Potassium, b.Nutrients.Iron, b.Nutrients.SaturatedFat, b.Nutrients.UnsaturatedFat} {
		if v != nil && !(domain.Nutrients{Calories: *v}).Valid() {
			return fmt.Errorf("nutriente inválido: %s", f.ID)
		}
	}
	if f.GramsPerML != nil && (*f.GramsPerML <= 0 || !(domain.Nutrients{Calories: *f.GramsPerML}).Valid()) {
		return fmt.Errorf("grams_per_ml deve ser positivo e finito")
	}
	return nil
}
func hasValues(v Values) bool {
	return v.Calories != nil || v.Protein != nil || v.Carbs != nil || v.Fiber != nil || v.Calcium != nil || v.B12 != nil || v.VitaminC != nil || v.Potassium != nil || v.Iron != nil || v.SaturatedFat != nil || v.UnsaturatedFat != nil
}
func (c *Catalog) Calculate(input []domain.ItemInput) ([]domain.Item, domain.Nutrients, error) {
	if len(input) < 1 || len(input) > 100 {
		return nil, domain.Nutrients{}, fmt.Errorf("items deve conter de 1 a 100 alimentos")
	}
	items := make([]domain.Item, 0, len(input))
	var total domain.Nutrients
	for _, i := range input {
		quantity, unit, err := i.Amount()
		if err != nil {
			return nil, total, err
		}
		if quantity <= 0 || quantity > 10000 || !(domain.Nutrients{Calories: quantity}).Valid() {
			return nil, total, fmt.Errorf("quantidade deve ser positiva, finita e no máximo 10000 g ou ml")
		}
		f, ok := c.byID[i.FoodID]
		if !ok {
			return nil, total, fmt.Errorf("food_id desconhecido: %s; use search_foods", i.FoodID)
		}
		b := f.Basis()
		if b.Nutrients.Calories == nil {
			return nil, total, fmt.Errorf("alimento %s não informa calorias", f.ID)
		}
		basisQuantity := quantity
		if unit != b.Unit {
			if f.GramsPerML == nil {
				return nil, total, fmt.Errorf("conversão entre g e ml exige grams_per_ml conhecido para %s", f.ID)
			}
			if unit == "ml" {
				basisQuantity *= *f.GramsPerML
			} else {
				basisQuantity /= *f.GramsPerML
			}
		}
		n := b.Nutrients.Nutrients().Scale(basisQuantity / b.Quantity)
		if !n.Valid() {
			return nil, total, fmt.Errorf("cálculo nutricional fora dos limites")
		}
		item := domain.Item{FoodID: f.ID, Name: f.Name, Quantity: quantity, Unit: unit, Estimated: i.Estimated, Nutrients: n, Source: f.Source, FoodVersion: f.Version, TraceNutrients: f.TraceNutrients, NotApplicableNutrients: f.NotApplicableNutrients}
		if unit == "g" {
			item.Grams = quantity
		}
		if f.Source == "" && strings.HasPrefix(f.ID, "taco:") {
			item.Source = "TACO, 4ª edição, NEPA/Unicamp, 2011; " + f.ID
		}
		if len(items) == 0 {
			total = n
		} else {
			total = total.Add(n)
		}
		items = append(items, item)
		if !total.Valid() {
			return nil, total, fmt.Errorf("total nutricional fora dos limites")
		}
	}
	// Even one incomplete item must flag an incomplete aggregate.
	total = total.MarkPartial()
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
		if err := f.Validate(); err != nil {
			return nil, err
		}
		f.Complete = f.Basis().Nutrients.Complete()
		out.foods = append(out.foods, f)
		out.byID[f.ID] = f
	}
	return out, nil
}

// Seed identifies the exact reference dataset used for initial provisioning.
type Seed struct {
	Edition string
	SHA256  string
	Foods   []Food
}

func InitialSeed(extraPath string) (Seed, error) {
	c, err := New(extraPath)
	if err != nil {
		return Seed{}, err
	}
	data, err := json.Marshal(c.foods)
	if err != nil {
		return Seed{}, err
	}
	edition := "TACO-4-2011/project-subset-v2+USDA-Foundation-2026-10-29+SR-Legacy-2018-04"
	if extraPath != "" {
		edition += "+json"
	}
	return Seed{Edition: edition, SHA256: fmt.Sprintf("%x", sha256.Sum256(data)), Foods: c.foods}, nil
}
