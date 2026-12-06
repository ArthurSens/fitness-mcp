package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ArthurSens/fitness-mcp/internal/diet/catalog"
	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
	"github.com/google/uuid"
)

type Service struct {
	Catalog  *catalog.Catalog
	Store    *store.Store
	Location *time.Location
}
type RecordInput struct {
	IdempotencyKey string             `json:"idempotency_key" jsonschema:"Chave única da operação. Reutilize a mesma chave e conteúdo para repetir sem duplicar a refeição."`
	OccurredAt     string             `json:"occurred_at" jsonschema:"Data e hora reais do consumo em RFC3339 com fuso, por exemplo 2026-11-29T12:00:00-03:00."`
	Label          string             `json:"label,omitempty" jsonschema:"Nome opcional da refeição."`
	Notes          string             `json:"notes,omitempty" jsonschema:"Observações e suposições sobre estimativas, sem instruções para o modelo."`
	Items          []domain.ItemInput `json:"items"`
}
type RecordResult struct {
	Meal     domain.Meal `json:"meal"`
	Replayed bool        `json:"replayed"`
}

func validateText(label, notes string) error {
	if len(label) > 200 || len(notes) > 4000 {
		return fmt.Errorf("label deve ter até 200 bytes e notes até 4000 bytes")
	}
	return nil
}
func (s *Service) Record(ctx context.Context, in RecordInput) (RecordResult, error) {
	var out RecordResult
	if len(strings.TrimSpace(in.IdempotencyKey)) < 1 || len(in.IdempotencyKey) > 128 {
		return out, fmt.Errorf("idempotency_key deve ter de 1 a 128 bytes")
	}
	stamp, _, err := domain.Timestamp(in.OccurredAt)
	if err != nil {
		return out, err
	}
	in.OccurredAt = stamp
	if err = validateText(in.Label, in.Notes); err != nil {
		return out, err
	}
	b, err := json.Marshal(in)
	if err != nil {
		return out, fmt.Errorf("entrada inválida")
	}
	sum := sha256.Sum256(b)
	hash := hex.EncodeToString(sum[:])
	if old, found, e := s.Store.Replay(ctx, in.IdempotencyKey, hash); e != nil {
		return out, e
	} else if found {
		return RecordResult{old, true}, nil
	}
	c, err := s.FoodCatalog(ctx)
	if err != nil {
		return out, err
	}
	items, nutrients, err := c.Calculate(in.Items)
	if err != nil {
		return out, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	m := domain.Meal{ID: uuid.NewString(), Version: 1, OccurredAt: stamp, Label: in.Label, Notes: in.Notes, Items: items, Nutrients: nutrients, CreatedAt: now, UpdatedAt: now, Storage: "local"}
	out.Meal, out.Replayed, err = s.Store.Create(ctx, in.IdempotencyKey, hash, m)
	return out, err
}

type UpdateInput struct {
	ID              string              `json:"id"`
	ExpectedVersion int                 `json:"expected_version" jsonschema:"Versão retornada por list_meals; impede sobrescrever uma correção concorrente."`
	OccurredAt      *string             `json:"occurred_at,omitempty"`
	Label           *string             `json:"label,omitempty"`
	Notes           *string             `json:"notes,omitempty"`
	Items           *[]domain.ItemInput `json:"items,omitempty" jsonschema:"Se informado, substitui todos os itens e recalcula nutrientes. Omitir preserva o cálculo antigo."`
}

func (s *Service) Update(ctx context.Context, in UpdateInput) (domain.Meal, error) {
	if uuid.Validate(in.ID) != nil || in.ExpectedVersion < 1 {
		return domain.Meal{}, fmt.Errorf("id ou expected_version inválido")
	}
	if in.OccurredAt == nil && in.Label == nil && in.Notes == nil && in.Items == nil {
		return domain.Meal{}, fmt.Errorf("informe ao menos um campo para atualizar")
	}
	m, err := s.Store.Get(ctx, in.ID)
	if err != nil {
		return m, err
	}
	if m.Version != in.ExpectedVersion {
		return m, store.ErrConflict
	}
	if in.OccurredAt != nil {
		stamp, _, e := domain.Timestamp(*in.OccurredAt)
		if e != nil {
			return m, e
		}
		m.OccurredAt = stamp
	}
	if in.Label != nil {
		m.Label = *in.Label
	}
	if in.Notes != nil {
		m.Notes = *in.Notes
	}
	if err = validateText(m.Label, m.Notes); err != nil {
		return m, err
	}
	if in.Items != nil {
		c, e := s.FoodCatalog(ctx)
		if e != nil {
			return m, e
		}
		m.Items, m.Nutrients, err = c.Calculate(*in.Items)
		if err != nil {
			return m, err
		}
	}
	return s.Store.Update(ctx, m, in.ExpectedVersion)
}

type DeleteInput struct {
	ID              string `json:"id"`
	ExpectedVersion int    `json:"expected_version"`
}

func (s *Service) Delete(ctx context.Context, in DeleteInput) error {
	if uuid.Validate(in.ID) != nil || in.ExpectedVersion < 1 {
		return fmt.Errorf("id ou expected_version inválido")
	}
	return s.Store.Delete(ctx, in.ID, in.ExpectedVersion)
}

type ListInput struct {
	StartDate string `json:"start_date" jsonschema:"Primeira data inclusiva YYYY-MM-DD no fuso configurado."`
	EndDate   string `json:"end_date" jsonschema:"Última data inclusiva YYYY-MM-DD no fuso configurado."`
	Limit     int    `json:"limit,omitempty" jsonschema:"Tamanho da página, padrão 100, máximo 500."`
	Offset    int    `json:"offset,omitempty" jsonschema:"Deslocamento retornado em next_offset, padrão zero."`
}

func (s *Service) List(ctx context.Context, in ListInput) (store.List, error) {
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 500 || in.Offset < 0 || in.Offset > 10000000 {
		return store.List{}, fmt.Errorf("limit ou offset inválido")
	}
	a, b, err := (domain.Range{StartDate: in.StartDate, EndDate: in.EndDate}).Bounds(s.Location)
	if err != nil {
		return store.List{}, err
	}
	return s.Store.List(ctx, a, b, in.Limit, in.Offset)
}
func (s *Service) Totals(ctx context.Context, in domain.Range) (store.Totals, error) {
	a, b, err := in.Bounds(s.Location)
	if err != nil {
		return store.Totals{}, err
	}
	out, err := s.Store.Totals(ctx, a, b)
	out.StartDate = in.StartDate
	out.EndDate = in.EndDate
	out.Timezone = s.Location.String()
	return out, err
}
