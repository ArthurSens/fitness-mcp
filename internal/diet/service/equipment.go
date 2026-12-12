package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

type EquipmentListInput struct {
	Limit  int `json:"limit,omitempty" jsonschema:"Tamanho da página: padrão 100, máximo 500."`
	Offset int `json:"offset,omitempty" jsonschema:"Siga next_offset até null para obter todos os utensílios e eletrodomésticos disponíveis."`
}

type EquipmentUpdateInput struct {
	IdempotencyKey string  `json:"idempotency_key" jsonschema:"Chave única da alteração deste item. Reutilize a mesma chave e conteúdo em retry; replay não reaplica uma ação antiga."`
	Action         string  `json:"action" jsonschema:"add para cadastrar ou atualizar um item disponível; remove para marcar indisponível. Apenas por declaração explícita de disponibilidade ou remoção."`
	Name           string  `json:"name" jsonschema:"Nome do utensílio ou eletrodoméstico de uma única cozinha. Consulte a listagem antes de alterar; use o nome retornado para atualizar/remover. Distinga itens como panela grande e panela pequena; não una sinônimos automaticamente."`
	Description    *string `json:"description,omitempty" jsonschema:"Descrição livre opcional, como capacidade e potência. Em add, substitui a descrição completa: preserve detalhes conhecidos ao complementar. Omitir preserva enquanto disponível; null ou texto vazio apaga. Readição sem descrição começa com descrição desconhecida. Não informar em remove."`

	descriptionSet bool
}

func (in *EquipmentUpdateInput) UnmarshalJSON(data []byte) error {
	type plain EquipmentUpdateInput
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*in = EquipmentUpdateInput(value)
	_, in.descriptionSet = fields["description"]
	return nil
}

func (s *Service) ListEquipment(ctx context.Context, in EquipmentListInput) (store.EquipmentList, error) {
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 500 || in.Offset < 0 || in.Offset > 10000000 {
		return store.EquipmentList{}, fmt.Errorf("limit ou offset inválido")
	}
	return s.Store.ListEquipment(ctx, in.Limit, in.Offset)
}

func (s *Service) UpdateEquipment(ctx context.Context, in EquipmentUpdateInput) (store.EquipmentResult, error) {
	if strings.TrimSpace(in.IdempotencyKey) == "" || len(in.IdempotencyKey) > 128 {
		return store.EquipmentResult{}, fmt.Errorf("idempotency_key deve ter de 1 a 128 bytes")
	}
	if in.Action != "add" && in.Action != "remove" {
		return store.EquipmentResult{}, fmt.Errorf("action deve ser add ou remove")
	}
	if strings.ContainsFunc(in.Name, unicode.IsControl) {
		return store.EquipmentResult{}, fmt.Errorf("name não aceita caracteres de controle")
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || len(in.Name) > 500 {
		return store.EquipmentResult{}, fmt.Errorf("name deve ter de 1 a 500 bytes")
	}
	descriptionSet := in.descriptionSet || in.Description != nil
	if in.Action == "remove" && descriptionSet {
		return store.EquipmentResult{}, fmt.Errorf("description só é aceita em action=add")
	}
	if in.Description != nil {
		if len(*in.Description) > 4000 || strings.ContainsFunc(*in.Description, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\t'
		}) {
			return store.EquipmentResult{}, fmt.Errorf("description deve ter até 4000 bytes, sem controles exceto quebra de linha e tabulação")
		}
		description := strings.TrimSpace(*in.Description)
		in.Description = &description
		if description == "" {
			in.Description = nil
		}
	}
	nameKey := catalog.Fold(in.Name)
	var description json.RawMessage
	if descriptionSet {
		description, _ = json.Marshal(in.Description)
	}
	body, err := json.Marshal(struct {
		Name, Action string
		Description  json.RawMessage `json:",omitempty"`
	}{nameKey, in.Action, description})
	if err != nil {
		return store.EquipmentResult{}, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(body))
	return s.Store.SetEquipment(ctx, in.IdempotencyKey, hash, nameKey, in.Name, in.Action == "add", in.Description, descriptionSet)
}
