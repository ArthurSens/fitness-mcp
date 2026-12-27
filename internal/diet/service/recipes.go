package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

type CalculateInput struct {
	Items []domain.ItemInput `json:"items" jsonschema:"Ingredientes da receita com IDs reais do catálogo e quantidades propostas em g/ml. Não registra consumo."`
}
type Calculation struct {
	Items     []domain.Item    `json:"items"`
	Nutrients domain.Nutrients `json:"nutrients"`
}

func (s *Service) Calculate(ctx context.Context, in CalculateInput) (Calculation, error) {
	var out Calculation
	c, err := s.FoodCatalog(ctx)
	if err != nil {
		return out, err
	}
	out.Items, out.Nutrients, err = c.Calculate(in.Items)
	return out, err
}

type InventoryListInput struct {
	Limit  int `json:"limit,omitempty" jsonschema:"Tamanho da página: padrão 100, máximo 500."`
	Offset int `json:"offset,omitempty" jsonschema:"Siga next_offset até null para obter todo o estoque."`
}
type InventoryUpdateInput struct {
	IdempotencyKey string `json:"idempotency_key" jsonschema:"Chave única desta alteração. Em retry reutilize a mesma chave e conteúdo; um replay não reaplica uma alteração antiga."`
	Action         string `json:"action" jsonschema:"add para marcar disponível; remove para marcar indisponível. Somente por declaração explícita do usuário, nunca automaticamente ao registrar refeições."`
	Name           string `json:"name" jsonschema:"Nome de ingrediente, produto, sobra ou preparo. Preserve marca e preparo quando informados. Para remover, use o nome retornado por diet_list_inventory. Não inclui quantidades."`
}

func (s *Service) ListInventory(ctx context.Context, in InventoryListInput) (store.InventoryList, error) {
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 500 || in.Offset < 0 || in.Offset > 10000000 {
		return store.InventoryList{}, fmt.Errorf("limit ou offset inválido")
	}
	return s.Store.ListInventory(ctx, in.Limit, in.Offset)
}

func (s *Service) UpdateInventory(ctx context.Context, in InventoryUpdateInput) (store.InventoryResult, error) {
	if strings.TrimSpace(in.IdempotencyKey) == "" || len(in.IdempotencyKey) > 128 {
		return store.InventoryResult{}, fmt.Errorf("idempotency_key deve ter de 1 a 128 bytes")
	}
	if in.Action != "add" && in.Action != "remove" {
		return store.InventoryResult{}, fmt.Errorf("action deve ser add ou remove")
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || len(in.Name) > 500 || strings.ContainsFunc(in.Name, unicode.IsControl) {
		return store.InventoryResult{}, fmt.Errorf("name deve ter de 1 a 500 bytes, sem caracteres de controle")
	}
	// Fold accents/case and whitespace only; never merge different preparations or brands.
	nameKey := catalog.Fold(in.Name)
	// Preserve the hash representation of existing requests without expiry.
	body, err := json.Marshal(struct {
		Name, Action string
	}{nameKey, in.Action})
	if err != nil {
		return store.InventoryResult{}, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(body))
	return s.Store.SetInventory(ctx, in.IdempotencyKey, hash, nameKey, in.Name, in.Action == "add")
}
