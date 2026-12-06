package diet

import (
	"context"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/service"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const Version = "0.2.0"

type Empty struct{}
type SearchInput struct {
	Query string `json:"query" jsonschema:"Nome, parte do nome ou identificador exato de alimento. Inclua preparo como cru, cozido ou grelhado."`
	Limit int    `json:"limit,omitempty"`
}

func Register(server *mcp.Server, s *service.Service) {
	read := func(name, desc string) *mcp.Tool {
		return &mcp.Tool{Name: name, Description: desc, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}}
	}
	write := func(name, desc string, destructive bool) *mcp.Tool {
		return &mcp.Tool{Name: name, Description: desc, Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: true}}
	}
	mcp.AddTool(server, read("diet_search_foods", "Busca alimentos e seus valores nutricionais e retorna candidatos com IDs, preparo, origem e nutrition_basis (quantidade, g ou ml, nutrientes), ou per_100g legado. Não seleciona automaticamente. complete=false indica nutrientes opcionais indisponíveis; calorias ausentes impedem consumo. Tr é aproximado a zero e identificado em trace_nutrients."), func(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, any, error) {
		out, err := s.SearchFoods(ctx, in.Query, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return nil, out, nil
	})
	mcp.AddTool(server, write("diet_create_food", "Cadastra alimento com nutrition_basis (quantidade positiva, unit g ou ml e nutrients). Calorias, nome e origem obrigatórios; proteínas, carboidratos, gorduras e fibras opcionais. per_100g legado é aceito. Nunca presuma g=ml. Disponível imediatamente em diet_search_foods e diet_record_meal. Reutilize idempotency_key para evitar duplicação.", false), func(ctx context.Context, _ *mcp.CallToolRequest, in service.CreateFoodInput) (*mcp.CallToolResult, any, error) {
		out, err := s.CreateFood(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_update_food", "Corrige cadastro completo de alimento com ID e expected_version atuais de diet_search_foods. Não altera valores das refeições salvas; novas refeições e recálculos explícitos usam o cadastro corrigido.", true), func(ctx context.Context, _ *mcp.CallToolRequest, in service.UpdateFoodInput) (*mcp.CallToolResult, any, error) {
		out, err := s.UpdateFood(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_record_meal", "Calcula nutrientes pelos IDs, quantity e unit (g ou ml) e registra uma refeição. grams legado é aceito. Ausentes permanecem null; partial_nutrients identifica somas incompletas. Conversão g/ml requer densidade conhecida. Repetir idempotency_key com o mesmo conteúdo retorna o registro atual sem duplicar; conteúdo diferente é recusado.", false), func(ctx context.Context, _ *mcp.CallToolRequest, in service.RecordInput) (*mcp.CallToolResult, service.RecordResult, error) {
		out, err := s.Record(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, read("diet_list_meals", "Lista refeições registradas neste MCP por datas inclusivas, com IDs e versões para correção/exclusão. Paginação: siga next_offset até null."), func(ctx context.Context, _ *mcp.CallToolRequest, in service.ListInput) (*mcp.CallToolResult, store.List, error) {
		out, err := s.List(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_update_meal", "Corrige uma refeição local existente. Informe expected_version atual. Campos omitidos são preservados. Informar items substitui todos os itens e recalcula com o catálogo atual; apenas editar notas, nome ou horário preserva os valores nutricionais anteriores.", true), func(ctx context.Context, _ *mcp.CallToolRequest, in service.UpdateInput) (*mcp.CallToolResult, domain.Meal, error) {
		out, err := s.Update(ctx, in)
		return nil, out, err
	})
	type deleted struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
		Storage string `json:"storage"`
	}
	mcp.AddTool(server, write("diet_delete_meal", "Exclui uma refeição local pelo ID e expected_version atual. Uma repetição da criação com a antiga idempotency_key não recria uma refeição excluída.", true), func(ctx context.Context, _ *mcp.CallToolRequest, in service.DeleteInput) (*mcp.CallToolResult, deleted, error) {
		err := s.Delete(ctx, in)
		if err != nil {
			return nil, deleted{}, err
		}
		return nil, deleted{in.ID, true, "local"}, nil
	})
	mcp.AddTool(server, read("diet_get_consumption_totals", "Retorna somente os totais de calorias, proteínas, carboidratos, gorduras e fibras do período e contagens. Agrega TODOS os registros entre start_date e end_date inclusivas no fuso configurado, independentemente da paginação de diet_list_meals. partial_nutrients identifica nutrientes cuja soma inclui somente contribuições conhecidas; null significa nenhum valor conhecido, não zero."), func(ctx context.Context, _ *mcp.CallToolRequest, in domain.Range) (*mcp.CallToolResult, store.Totals, error) {
		out, err := s.Totals(ctx, in)
		return nil, out, err
	})
}
