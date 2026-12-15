package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
	"github.com/google/uuid"
)

type FoodInput struct {
	Name           string                  `json:"name" jsonschema:"Nome do alimento ou produto."`
	Group          string                  `json:"group,omitempty"`
	Brand          string                  `json:"brand,omitempty"`
	Preparation    string                  `json:"preparation,omitempty" jsonschema:"Preparo correspondente aos valores, como cozido ou cru."`
	Source         string                  `json:"source" jsonschema:"Origem dos valores: rótulo informado pelo usuário, fabricante ou outra referência identificada. Não invente dados ausentes."`
	Per100g        catalog.Values          `json:"per_100g,omitempty" jsonschema:"Formato legado por 100 g. Use per_100g OU nutrition_basis. Calorias obrigatórias; demais nutrientes opcionais."`
	NutritionBasis *catalog.NutritionBasis `json:"nutrition_basis,omitempty" jsonschema:"Base da fonte em qualquer quantidade positiva de g ou ml. Prefira este formato para novos cadastros."`
	GramsPerML     *float64                `json:"grams_per_ml,omitempty" jsonschema:"Densidade opcional conhecida e documentada em source. Necessária apenas para converter g para ml ou vice-versa."`
}

type CreateFoodInput struct {
	IdempotencyKey string    `json:"idempotency_key" jsonschema:"Chave estável desta operação; reutilize para repetir o cadastro sem duplicar."`
	Food           FoodInput `json:"food"`
}

type UpdateFoodInput struct {
	ID              string    `json:"id" jsonschema:"ID do alimento no SQLite, inclusive taco:, usda: ou custom:. Use diet_search_foods."`
	ExpectedVersion int       `json:"expected_version" jsonschema:"Versão atual retornada por search_foods; impede sobrescrever outra correção."`
	Food            FoodInput `json:"food" jsonschema:"Cadastro completo corrigido. Substitui os dados do alimento; não altera refeições salvas."`
}

func (in FoodInput) validated() (catalog.Food, error) {
	f := catalog.Food{Name: strings.TrimSpace(in.Name), Group: strings.TrimSpace(in.Group), Brand: strings.TrimSpace(in.Brand), Preparation: strings.TrimSpace(in.Preparation), Source: strings.TrimSpace(in.Source), Per100g: in.Per100g, NutritionBasis: in.NutritionBasis, GramsPerML: in.GramsPerML}
	if f.Name == "" || len(f.Name) > 500 || len(f.Group) > 200 || len(f.Brand) > 200 || len(f.Preparation) > 500 || f.Source == "" || len(f.Source) > 2000 {
		return catalog.Food{}, fmt.Errorf("nome e origem são obrigatórios; limites em bytes: nome/preparo 500, grupo/marca 200, origem 2000")
	}
	if err := f.Validate(); err != nil {
		return catalog.Food{}, err
	}
	if f.Basis().Nutrients.Calories == nil {
		return catalog.Food{}, fmt.Errorf("calorias são obrigatórias; demais nutrientes são opcionais e não negativos")
	}
	f.Complete = f.Basis().Nutrients.Complete()
	return f, nil
}

func (s *Service) CreateFood(ctx context.Context, in CreateFoodInput) (catalog.Food, error) {
	if strings.TrimSpace(in.IdempotencyKey) == "" || len(in.IdempotencyKey) > 128 {
		return catalog.Food{}, fmt.Errorf("idempotency_key deve ter de 1 a 128 bytes")
	}
	f, err := in.Food.validated()
	if err != nil {
		return catalog.Food{}, err
	}
	b, err := json.Marshal(f)
	if err != nil {
		return catalog.Food{}, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(b))
	f.ID = "custom:" + uuid.NewString()
	f.Provenance = &catalog.Provenance{ModifiedBy: "user"}
	f.Version = 1
	f.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	f.UpdatedAt = f.CreatedAt
	return s.Store.CreateFood(ctx, in.IdempotencyKey, hash, f)
}

func (s *Service) UpdateFood(ctx context.Context, in UpdateFoodInput) (catalog.Food, error) {
	if in.ID == "" || in.ExpectedVersion < 1 {
		return catalog.Food{}, fmt.Errorf("informe ID do banco e expected_version maior que zero")
	}
	f, err := in.Food.validated()
	if err != nil {
		return catalog.Food{}, err
	}
	old, err := s.Store.Food(ctx, in.ID)
	if err != nil {
		return catalog.Food{}, err
	}
	if old.Version != in.ExpectedVersion {
		return catalog.Food{}, store.ErrFoodConflict
	}
	provenance := catalog.Provenance{ModifiedBy: "user"}
	if old.Provenance != nil {
		provenance.ReferenceCatalog = old.Provenance.ReferenceCatalog
		provenance.ReferenceSource = old.Provenance.ReferenceSource
	}
	f.Provenance = &provenance

	f.ID, f.Version, f.CreatedAt = old.ID, old.Version+1, old.CreatedAt
	f.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return s.Store.UpdateFood(ctx, f, in.ExpectedVersion)
}

func (s *Service) FoodCatalog(ctx context.Context) (*catalog.Catalog, error) {
	extra, err := s.Store.Foods(ctx)
	if err != nil {
		return nil, err
	}
	return catalog.FromFoods(extra)
}

func (s *Service) SearchFoods(ctx context.Context, query string, limit int) (catalog.SearchResult, error) {
	c, err := s.FoodCatalog(ctx)
	if err != nil {
		return catalog.SearchResult{}, err
	}
	return c.Search(query, limit)
}
