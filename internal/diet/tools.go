package diet

import (
	"context"

	"github.com/ArthurSens/fitness-mcp/internal/diet/domain"
	"github.com/ArthurSens/fitness-mcp/internal/diet/service"
	"github.com/ArthurSens/fitness-mcp/internal/diet/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const Version = "0.7.0"

type Empty struct{}
type SearchInput struct {
	Query string `json:"query" jsonschema:"Nome, parte do nome ou identificador exato de alimento. Inclua preparo como cru, cozido ou grelhado."`
	Limit int    `json:"limit,omitempty"`
}

func Register(server *mcp.Server, s *service.Service, observers ...func(*mcp.Tool)) {
	notify := func(tool *mcp.Tool) *mcp.Tool {
		for _, observe := range observers {
			observe(tool)
		}
		return tool
	}
	read := func(name, desc string) *mcp.Tool {
		return notify(&mcp.Tool{Name: name, Description: desc, Meta: mcp.Meta{"fitness.required_scope": "diet:read"}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}})
	}
	write := func(name, desc string, destructive bool) *mcp.Tool {
		return notify(&mcp.Tool{Name: name, Description: desc, Meta: mcp.Meta{"fitness.required_scope": "diet:write"}, Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: true}})
	}
	mcp.AddTool(server, read("diet_get_goals", "Consulta metas vigentes em date (hoje por padrão), origem, unidades nas chaves, fuso e versões. Sem metas retorna goals vazio. version é a revisão global para expected_version; plan_version identifica o conjunto vigente. Não calcula progresso nem consulta Garmin. Regras daily são valores diários; per_kg exigem peso de garmin_get_body_measurements: use a pesagem mais recente até a data consultada, respeite unidades e informe peso/data/origem. Sem peso mantenha fórmula e valor diário indisponível, nunca zero."), func(ctx context.Context, _ *mcp.CallToolRequest, in service.GoalsGetInput) (*mcp.CallToolResult, store.Goals, error) {
		out, err := s.GetGoals(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_update_goals", "Salva um conjunto completo de metas opcionais por nutriente, somente por pedido explícito. Consulte diet_get_goals antes e use version em expected_version. goals substitui o conjunto: preserve as metas que deseja manter; objeto vazio encerra todas na vigência indicada. fat_g nas metas é a soma de saturados e insaturados usada na apresentação, parcial se uma classe estiver desconhecida; não é um campo do catálogo. Chaves aceitas: calories_kcal, protein_g, carbohydrates_g, fat_g, fiber_g, saturated_fat_g, unsaturated_fat_g, calcium_mg, vitamin_b12_ug, vitamin_c_mg, potassium_mg, iron_mg. basis daily ou per_kg, criterion target/minimum/maximum/range; range usa value e max_value. Unidades nas chaves, por dia ou por kg por dia. Não deduz metas para outros nutrientes, não interpreta prescrições, não guarda peso Garmin. Histórico preservado; vale até o próximo conjunto por data, mesma data usa a última revisão. Retry exige mesma chave e conteúdo e retorna resposta original sem reaplicar; consulte novamente para estado atual.", true), func(ctx context.Context, _ *mcp.CallToolRequest, in service.GoalsUpdateInput) (*mcp.CallToolResult, store.GoalsResult, error) {
		out, err := s.UpdateGoals(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, read("diet_list_kitchen_equipment", "Lista utensílios e eletrodomésticos declarados disponíveis em uma única cozinha, separados dos alimentos. Retorna nome, descrição opcional (null quando desconhecida), disponibilidade, versão, updated_at e storage=local. Descrição é contexto declarado, não ficha técnica verificada. updated_at é a última declaração, não uma verificação atual. Ausência não comprova que o usuário não possui o item; falha não significa inventário vazio. Siga next_offset até null."), func(ctx context.Context, _ *mcp.CallToolRequest, in service.EquipmentListInput) (*mcp.CallToolResult, store.EquipmentList, error) {
		out, err := s.ListEquipment(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_update_kitchen_equipment", "Cadastra/atualiza (add) ou remove disponibilidade (remove) de um utensílio ou eletrodoméstico, somente por declaração explícita do usuário, inclusive resposta afirmativa a uma pergunta de disponibilidade. Consulte diet_list_kitchen_equipment antes de alterar para resolver possíveis sinônimos; pergunte se houver ambiguidade. Não una nomes diferentes automaticamente. Caixa, acentos e espaços são normalizados. Menções indiretas, hipóteses e empréstimos pontuais não autorizam cadastro permanente. Em add, description é opcional e substitui o texto completo; ao complementar preserve os demais detalhes conhecidos, sem inventar especificações. Omitir preserva enquanto disponível; null/texto vazio apaga. Readição sem descrição não recupera a antiga. remove não aceita description. Para vários itens, faça uma operação e chave por item; confirme sucessos e esclareça somente pendências. Reutilize idempotency_key e conteúdo em retry: retorna o resultado original sem reaplicar a ação; consulte a listagem para o estado atual. Não altera alimentos ou refeições nem interpreta receitas.", true), func(ctx context.Context, _ *mcp.CallToolRequest, in service.EquipmentUpdateInput) (*mcp.CallToolResult, store.EquipmentResult, error) {
		out, err := s.UpdateEquipment(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, read("diet_list_inventory", "Lista somente alimentos disponíveis no inventário local: ingredientes, produtos, sobras e preparos. Guarda presença e validade opcional em expires_on (YYYY-MM-DD ou null), sem quantidades ou baixa automática. Itens vencidos continuam na listagem. Não comprova composição nutricional nem estoque atualizado; updated_at é a última declaração. Siga next_offset até null."), func(ctx context.Context, _ *mcp.CallToolRequest, in service.InventoryListInput) (*mcp.CallToolResult, store.InventoryList, error) {
		out, err := s.ListInventory(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_update_inventory", "Adiciona (action=add) ou remove (action=remove) a disponibilidade de um alimento por nome, apenas quando o usuário informar compra, disponibilidade ou que acabou. Aceita ingredientes, produtos, sobras e preparos, sem quantidades. expires_on opcional recebe YYYY-MM-DD; null apaga a validade e omitir preserva enquanto disponível. Readição após remoção sem data começa sem validade. Aceita datas passadas e não remove itens vencidos. Também permite corrigir a validade por declaração do usuário. Não chama nem altera o diário alimentar. Não deduz consumo de ingredientes de refeições. Nomes equivalentes em caixa, acentos e espaços são o mesmo item; marcas/preparos distintos permanecem separados. Reutilize idempotency_key em retry; replay retorna resultado original sem reaplicar a ação. Consulte diet_list_inventory para o estado atual.", true), func(ctx context.Context, _ *mcp.CallToolRequest, in service.InventoryUpdateInput) (*mcp.CallToolResult, store.InventoryResult, error) {
		out, err := s.UpdateInventory(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, read("diet_calculate_nutrients", "Calcula nutrientes por ingrediente e total para quantidades propostas de uma receita, sem registrar consumo nem alterar inventário ou catálogo. Usa os mesmos IDs, bases, fontes, validações e regras do registro: g/ml, densidade para conversão, calorias obrigatórias; null não é zero e partial_nutrients indica totais incompletos."), func(ctx context.Context, _ *mcp.CallToolRequest, in service.CalculateInput) (*mcp.CallToolResult, service.Calculation, error) {
		out, err := s.Calculate(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, read("diet_search_foods", "Busca alimentos e seus valores nutricionais e retorna candidatos com IDs, preparo, origem e nutrition_basis (quantidade, g ou ml, nutrientes), ou per_100g legado. Inclui frações saturada/insaturada dos lipídios, cálcio, vitamina B12, vitamina C, potássio e ferro quando conhecidos. Não seleciona automaticamente. complete informa calorias, proteínas, carboidratos, lipídios saturados, insaturados e fibras conhecidos; micronutrientes são independentes. Calorias ausentes impedem consumo. Tr é aproximado a zero e identificado em trace_nutrients."), func(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, any, error) {
		out, err := s.SearchFoods(ctx, in.Query, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return nil, out, nil
	})
	mcp.AddTool(server, write("diet_create_food", "Cadastra alimento com nutrition_basis (quantidade positiva, unit g ou ml e nutrients). Calorias, nome e origem obrigatórios; proteínas, carboidratos, lipídios saturados (saturated_fat_g), insaturados (unsaturated_fat_g) em g e fibras opcionais. Micronutrientes opcionais: calcium_mg, vitamin_b12_ug (microgramas), vitamin_c_mg, potassium_mg e iron_mg. Informe apenas valores da fonte; ausente não é zero. per_100g legado é aceito. Nunca presuma g=ml. Disponível imediatamente em diet_search_foods e diet_record_meal. Reutilize idempotency_key para evitar duplicação.", false), func(ctx context.Context, _ *mcp.CallToolRequest, in service.CreateFoodInput) (*mcp.CallToolResult, any, error) {
		out, err := s.CreateFood(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_update_food", "Corrige um alimento do banco, inclusive sua cópia inicial da TACO, com ID e expected_version atuais. Marca os valores como informados pelo usuário e preserva a referência original. Aceita os cinco micronutrientes e saturated_fat_g/unsaturated_fat_g opcionais; preserve os demais campos conhecidos ao substituir o cadastro. Não altera refeições salvas; novos cálculos usam a correção.", true), func(ctx context.Context, _ *mcp.CallToolRequest, in service.UpdateFoodInput) (*mcp.CallToolResult, any, error) {
		out, err := s.UpdateFood(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(server, write("diet_record_meal", "Calcula nutrientes pelos IDs, quantity e unit (g ou ml) e registra uma refeição. Preserva por item e no total calorias, macronutrientes, fibras, saturated_fat_g, unsaturated_fat_g e cálcio, vitamina B12, vitamina C, potássio e ferro disponíveis no catálogo; não recebe composição nutricional manual nos itens. grams legado é aceito. Ausentes permanecem null; partial_nutrients identifica somas incompletas. Conversão g/ml requer densidade conhecida. Repetir idempotency_key com o mesmo conteúdo retorna o registro atual sem duplicar; conteúdo diferente é recusado.", false), func(ctx context.Context, _ *mcp.CallToolRequest, in service.RecordInput) (*mcp.CallToolResult, service.RecordResult, error) {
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
	mcp.AddTool(server, read("diet_get_consumption_totals", "Retorna somente os totais de calorias, proteínas, carboidratos, lipídios saturados e insaturados em g, fibras, cálcio, vitamina B12, vitamina C, potássio e ferro do período e contagens. B12 em ug; demais micronutrientes em mg. Agrega TODOS os registros entre start_date e end_date inclusivas no fuso configurado, independentemente da paginação de diet_list_meals. partial_nutrients identifica nutrientes cuja soma inclui somente contribuições conhecidas; null significa nenhum valor conhecido, não zero."), func(ctx context.Context, _ *mcp.CallToolRequest, in domain.Range) (*mcp.CallToolResult, store.Totals, error) {
		out, err := s.Totals(ctx, in)
		return nil, out, err
	})
}
