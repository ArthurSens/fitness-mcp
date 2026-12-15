package domain

// Goal stores a declared daily rule, never a prescription or a resolved Garmin weight.
// Units follow the nutrient key (kcal, g, mg, ug); per_kg divides that unit by kg.
type Goal struct {
	Basis     string   `json:"basis" jsonschema:"daily para valor fixo por dia; per_kg para valor por kg de peso Garmin por dia."`
	Value     float64  `json:"value"`
	Criterion string   `json:"criterion" jsonschema:"target, minimum, maximum ou range."`
	MaxValue  *float64 `json:"max_value,omitempty" jsonschema:"Limite superior obrigatório somente para range; value é o limite inferior."`
}
