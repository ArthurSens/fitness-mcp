package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
)

type GoalsGetInput struct {
	Date string `json:"date,omitempty" jsonschema:"Dia local YYYY-MM-DD; omitir usa hoje no fuso configurado."`
}
type GoalsUpdateInput struct {
	IdempotencyKey  string                 `json:"idempotency_key"`
	ExpectedVersion int                    `json:"expected_version" jsonschema:"version retornada por diet_get_goals, inclusive ao editar uma data passada. Inicialmente 0."`
	EffectiveFrom   string                 `json:"effective_from" jsonschema:"Data local YYYY-MM-DD de início da vigência deste conjunto completo."`
	Goals           map[string]domain.Goal `json:"goals" jsonschema:"Substitui o conjunto completo a partir da vigência. Preserve metas que deseja manter; omitir nutriente remove a meta. Objeto vazio encerra todas. Chaves são os nutrientes do diário com suas unidades."`
	Source          string                 `json:"source,omitempty" jsonschema:"Origem declarada pelo usuário, sem interpretar prescrição."`
}

func goalDate(date string) bool {
	parsed, err := time.Parse(time.DateOnly, date)
	return err == nil && parsed.Format(time.DateOnly) == date
}
func (s *Service) GetGoals(ctx context.Context, in GoalsGetInput) (store.Goals, error) {
	if in.Date == "" {
		in.Date = time.Now().In(s.Location).Format(time.DateOnly)
	}
	if !goalDate(in.Date) {
		return store.Goals{}, fmt.Errorf("date inválida")
	}
	return s.Store.GetGoals(ctx, in.Date, s.Location.String())
}
func (s *Service) UpdateGoals(ctx context.Context, in GoalsUpdateInput) (store.GoalsResult, error) {
	invalid := func() (store.GoalsResult, error) {
		return store.GoalsResult{}, fmt.Errorf("metas inválidas: confira chave, versão, data, nutrientes, basis, criterion e valores finitos não negativos")
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" || len(in.IdempotencyKey) > 128 || in.ExpectedVersion < 0 || !goalDate(in.EffectiveFrom) || in.Goals == nil || len(in.Source) > 4000 {
		return invalid()
	}
	supported := map[string]bool{"calories_kcal": true, "protein_g": true, "carbohydrates_g": true, "fat_g": true, "fiber_g": true, "calcium_mg": true, "vitamin_b12_ug": true, "vitamin_c_mg": true, "potassium_mg": true, "iron_mg": true, "saturated_fat_g": true, "unsaturated_fat_g": true}
	valid := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 }
	for nutrient, g := range in.Goals {
		if !supported[nutrient] || (g.Basis != "daily" && g.Basis != "per_kg") || !valid(g.Value) {
			return invalid()
		}
		switch g.Criterion {
		case "target", "minimum", "maximum":
			if g.MaxValue != nil {
				return invalid()
			}
		case "range":
			if g.MaxValue == nil || !valid(*g.MaxValue) || *g.MaxValue < g.Value {
				return invalid()
			}
		default:
			return invalid()
		}
	}
	body, err := json.Marshal(in)
	if err != nil {
		return store.GoalsResult{}, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(body))
	return s.Store.AppendGoals(ctx, in.IdempotencyKey, hash, in.ExpectedVersion, store.Goals{EffectiveFrom: in.EffectiveFrom, Goals: in.Goals, Source: in.Source, Date: in.EffectiveFrom, Timezone: s.Location.String(), Storage: "local"})
}
