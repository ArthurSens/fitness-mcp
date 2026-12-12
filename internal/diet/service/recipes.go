package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"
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
	IdempotencyKey string  `json:"idempotency_key" jsonschema:"Chave única desta alteração. Em retry reutilize a mesma chave e conteúdo; um replay não reaplica uma alteração antiga."`
	Action         string  `json:"action" jsonschema:"add para marcar disponível; remove para marcar indisponível. Somente por declaração explícita do usuário, nunca automaticamente ao registrar refeições."`
	Name           string  `json:"name" jsonschema:"Nome de ingrediente, produto, sobra ou preparo. Preserve marca e preparo quando informados. Para remover, use o nome retornado por diet_list_inventory. Não inclui quantidades."`
	ExpiresOn      *string `json:"expires_on,omitempty" jsonschema:"Validade opcional no formato YYYY-MM-DD. Data substitui a anterior; omitir preserva enquanto disponível; null apaga. Readição após remoção sem data começa sem validade."`
	expiresOnSet   bool
}

// UnmarshalJSON distinguishes an omitted expiry from an explicit null.
func (in *InventoryUpdateInput) UnmarshalJSON(data []byte) error {
	type plain InventoryUpdateInput
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*in = InventoryUpdateInput(value)
	_, in.expiresOnSet = fields["expires_on"]
	return nil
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
	if in.ExpiresOn != nil {
		if _, err := time.Parse(time.DateOnly, *in.ExpiresOn); err != nil {
			return store.InventoryResult{}, fmt.Errorf("expires_on deve ser uma data válida no formato YYYY-MM-DD")
		}
	}
	// Fold accents/case and whitespace only; never merge different preparations or brands.
	nameKey := catalog.Fold(in.Name)
	var expiry json.RawMessage
	if in.expiresOnSet || in.ExpiresOn != nil {
		expiry, _ = json.Marshal(in.ExpiresOn)
	}
	// Keep the original hash representation when expiry is omitted, for old retries.
	body, err := json.Marshal(struct {
		Name, Action string
		ExpiresOn    json.RawMessage `json:",omitempty"`
	}{nameKey, in.Action, expiry})
	if err != nil {
		return store.InventoryResult{}, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(body))
	return s.Store.SetInventory(ctx, in.IdempotencyKey, hash, nameKey, in.Name, in.Action == "add", in.ExpiresOn, expiry != nil)
}
