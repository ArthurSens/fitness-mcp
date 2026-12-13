# Contratos do diário

Consulte os schemas MCP disponíveis; este guia descreve o servidor atualizado.
Se a conexão ainda mostrar apenas `grams` e `per_100g`, ela executa a versão antiga:
informe que ml e novos cadastros parciais exigem atualizar o servidor, sem enviar ml
como gramas ou fabricar valores para contornar o schema.

## Cadastro

`diet_create_food` recebe `idempotency_key` e `food`. Exemplo estrutural com dados
**fictícios**, apenas para demonstrar base de 200 ml e nutrientes desconhecidos:

```json
{
  "idempotency_key": "chave-unica-do-cadastro",
  "food": {
    "name": "Bebida de exemplo",
    "source": "Rótulo apresentado, porção de 200 ml",
    "nutrition_basis": {
      "quantity": 200,
      "unit": "ml",
      "nutrients": {"calories_kcal": 100, "protein_g": 4, "fiber_g": 0}
    }
  }
}
```

Campos opcionais de `food`: `brand`, `preparation`, `group`, `grams_per_ml`.
`source` deve identificar a origem; para pesquisa, inclua URL, código do registro,
versão/data da fonte quando disponível e preparo. `grams_per_ml` é densidade conhecida,
não um padrão de 1. Não informe `per_100g` e `nutrition_basis` simultaneamente.

Formato legado: `per_100g` contém os mesmos campos nutricionais por 100 g.
Na busca, `nutrition_basis` é autoritativa quando presente; senão use `per_100g`.
`complete=false` não impede consumo quando calorias estão presentes; indica que
um ou mais nutrientes opcionais estão desconhecidos.

## Correção da tabela nutricional

`diet_update_food` recebe `id`, `expected_version` e o cadastro completo em
`food`. Consulte a busca para obter a versão atual. Os IDs `taco:` pertencem à
cópia daquele diário e também podem ser corrigidos quando o usuário pedir.
A resposta distingue a referência inicial em `provenance.reference_catalog` e
`reference_source` da correção em `provenance.modified_by=user`.
Não apresente a correção como um novo valor publicado pela TACO.
A alteração vale para novos cálculos; refeições antigas preservam seus valores
até uma substituição explícita de `items` por `diet_update_meal`.

## Consumo

`diet_record_meal` recebe `idempotency_key`, `occurred_at`, `label` e `notes`
opcionais, e `items`:

```json
[{"food_id": "ID-real-retornado-pela-busca", "quantity": 250, "unit": "ml", "estimated": false}]
```

`quantity` deve ser positiva, finita, até 10000 por item; `unit` é g ou ml.
O formato antigo `grams` continua aceito, sem `quantity`/`unit` junto.
Notas guardam pressupostos/estimativas relevantes. A resposta contém `meal` e
`replayed`. Cada item preserva nutrientes, quantidade, unidade e origem usados;
editar um alimento não altera refeições já salvas.

## Valores desconhecidos e totais

Nutrientes dos itens: `calories_kcal` numérico obrigatório; `protein_g`,
`carbohydrates_g`, `fat_g` e `fiber_g` numéricos ou null.
No total de refeição/dia, `partial_nutrients` lista os campos com contribuições
desconhecidas. Um total numérico parcial é apenas a soma conhecida; quando não há
nenhum valor conhecido, o campo permanece null. Zero conhecido continua zero.

`diet_get_consumption_totals` usa datas locais inclusivas, não depende de paginação.
Para construir gráficos, use o retorno dessa ferramenta e o da refeição confirmada;
não some a refeição de novo ao total do dia. Leituras de refeições seguem `next_offset`.

## Garmin

`garmin_get_daily_activity` recebe `start_date` e `end_date` iguais à data da refeição.
Os registros ficam em `data`, por dia, com `data.activity` preservando o JSON Garmin.
Observe `errors`, `partial`, `timezone` e `next_start_date` quando aplicáveis.
Não busque dados Garmin para registrar apenas um alimento sem consumo.
