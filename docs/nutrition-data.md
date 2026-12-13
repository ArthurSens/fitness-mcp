# Dados nutricionais

Fonte: **Tabela Brasileira de Composição de Alimentos (TACO), 4ª edição revisada e ampliada. NEPA/Unicamp, Campinas, 2011.**

- Publicação oficial: https://nepa.unicamp.br/publicacoes/
- Excel indicado pela publicação: https://www.nepa.unicamp.br/arquivo/uploads/taco-4a-edicao/taco-4a-edicao-2/
- PDF oficial: https://nepa.unicamp.br/wp-content/uploads/sites/27/2023/10/taco_4_edicao_ampliada_e_revisada.pdf
- SHA-256 do Excel: `a66b8ec528daeabc63bc2b015fc9bd8c6d76b941c2fc0ed93a4311d449302d14`.

A publicação permite reprodução total ou parcial desde que a fonte seja citada. Esta atribuição cobre o subconjunto de composição nutricional distribuído em `internal/diet/catalog/foods.json`. O catálogo não é uma base criada pelo autor deste MCP.

## Importação

O arquivo fornecido como quarta edição contém uma aba nomeada `CMVCol taco3`. Foram importadas as 597 linhas com código numérico e descrição, usando as colunas de kcal, proteína, carboidratos, lipídios e fibra alimentar. IDs são `taco:` seguidos do código original, sem renumeração por ordem de busca.

O importador verifica o hash do Excel antes da leitura. Para reproduzir, baixe o arquivo oficial, instale `openpyxl` em um ambiente Python isolado e execute:

```sh
python scripts/import_taco.py /caminho/taco.xlsx
go test ./internal/diet/catalog
```

O Excel não é incluído no Git. O JSON gerado é incorporado ao executável para a carga inicial offline. Depois
da criação ou migração explícita, os cálculos consultam somente o SQLite.

Os números usam a precisão publicada: kcal inteiras e gramas com uma casa decimal. Quatro resíduos negativos de carboidrato por diferença, menores que 0,05 g em magnitude, arredondam para zero nessa precisão: códigos 288, 322, 337 e 400.

- `Tr` é zero aproximado, com marcador `trace_nutrients`.
- `NA` (não aplicável) tem contribuição zero, com marcador `not_applicable_nutrients`. Não é classificado como zero analítico medido.
- Ausentes, `*` e outros marcadores de indisponibilidade previstos permanecem `null`. Um formato ou marcador novo interrompe a importação.

A energia vem da coluna kcal. Fibras não são somadas novamente ao carboidrato e não se calcula energia a partir da soma dos macros.

## Bases e unidades

O catálogo opcional adicional permite alimentos com IDs `custom:`. Cada alimento
precisa de `id`, `name` e uma base nutricional. O formato legado `per_100g`
continua válido. O novo `nutrition_basis` preserva a referência da fonte:

```json
{
  "quantity": 200,
  "unit": "ml",
  "nutrients": {"calories_kcal": 100, "protein_g": 4, "fiber_g": 0}
}
```

A base aceita qualquer quantidade positiva e finita em **g ou ml**, sem exigir
normalização para 100 g. Calorias são obrigatórias em cadastros e consumo;
proteínas, carboidratos, gorduras e fibras são opcionais. Não informe as duas
bases simultaneamente. A TACO incorporada mantém sua base original por 100 g;
entradas sem calorias continuam pesquisáveis, mas não podem ser consumidas.

Os itens de refeições aceitam `quantity` e `unit` (`g` ou `ml`); o campo legado
`grams` também é aceito, isoladamente. Não se aceitam unidades, colheres, kg ou L
no protocolo: o cliente resolve para g/ml. Quantidades devem ser positivas,
finitas e de até 10000 por item. A unidade apresentada e a origem dos nutrientes
são preservadas no snapshot. Conversão entre g e ml exige `grams_per_ml`
positivo e finito, com origem conhecida documentada em `source`; não se presume
que 1 ml = 1 g. Estimativas de quantidade são marcadas `estimated`.

## Valores desconhecidos e somas

Nutrientes opcionais ausentes permanecem `null` nos itens e snapshots, não zero.
Totais de refeições/dias somam contribuições conhecidas e listam os campos
incompletos em `partial_nutrients`. Quando todas as contribuições de um nutriente
são desconhecidas, o total permanece `null`. Um zero explicitamente informado
continua sendo zero. Em um dia sem registros os totais são zero, sem inferir que
não houve consumo. Calorias completas não tornam os macros completos.

## Alimentos cadastrados pelo MCP

`diet_create_food` e `diet_update_food` persistem alimentos personalizados no
SQLite do diário. A TACO e o arquivo adicional também são copiados para esse
banco na criação ou migração manual. Cada cadastro personalizado tem ID
`custom:<uuid>`, versão, origem, datas e base nutricional. A busca e o cálculo
consultam somente os registros daquele diário a cada chamada. `complete=false` informa nutrientes ausentes,
mas não bloqueia refeições que tenham calorias. Esses valores não herdam a
atribuição à TACO.

A skill pesquisa no catálogo existente, depois na
[TBCA](https://www.tbca.net.br/base-dados/composicao_alimentos.php) e no
[USDA FoodData Central](https://fdc.nal.usda.gov/) para alimentos naturais.
Para industrializados, usa rótulo e fabricante oficial. A pesquisa é feita
pelo cliente, que cadastra os dados e sua fonte no MCP; o servidor não navega
nem importa dados automaticamente da internet.

A correção exige versão atual e não modifica refeições salvas. Um recálculo
explícito dos itens usa o catálogo atual. Alterar apenas notas/horário preserva
o snapshot, inclusive valores desconhecidos. As chaves de idempotência e os
registros antigos são preservados.

## Atualização do armazenamento

O servidor atualiza o marcador do schema para **3**, preservando os corpos JSON,
IDs e hashes existentes. Os novos campos usam as tabelas JSON existentes; não
reescrevem o histórico. O marcador impede que uma versão antiga do servidor
reabra a base e interprete ml ou nutrientes desconhecidos incorretamente.
Pare o servidor antigo antes de atualizar; para voltar a uma versão anterior,
restaure um backup consistente anterior à atualização em vez de rebaixar o marcador.
Os testes usam apenas bases temporárias, sem abrir o diário pessoal.


## Inventário e cálculo de sugestões — versão 1.2.0

`diet_calculate_nutrients` usa o mesmo catálogo e cálculo do registro de refeições,
mas retorna somente os ingredientes calculados e seus totais, sem escrita.
O resultado é determinístico para as mesmas quantidades e dados do catálogo;
atualizar um cadastro pode alterar cálculos futuros. As regras de unidades,
fontes, estimativas e nutrientes ausentes são as mesmas do diário.

O inventário de disponibilidade fica em tabelas adicionais `inventory` e
`inventory_requests`, no mesmo SQLite, criadas transacionalmente ao abrir.
O schema permanece em 3: a extensão é aditiva, sem mudar o formato de refeições,
alimentos ou suas chaves. Servidores antigos não disponibilizam essas ferramentas.
O inventário não guarda quantidades nem composição e não é alterado pelo diário.
Remoções mantêm tombstones; as operações guardam seus resultados para que um retry
antigo não ressuscite um alimento removido depois. Reutilizar chave com outro
conteúdo é recusado. `updated_at` informa a última declaração, não frescor físico.

## Cópias privadas e correções

Todos os catálogos são privados, sem modo alternativo gravado no banco. A carga
inicial registra a edição, SHA-256 e quantidade da referência em `catalog_seed`;
`catalog_seed_foods` conserva os dados completos de origem, incluindo marcadores
`Tr`, `NA` e valores ausentes. A tabela `foods` contém as cópias editáveis.
O SHA-256 usa o JSON embutido; quando há arquivo adicional, usa a serialização
normalizada do conjunto inicial importado. Nenhum alimento é buscado na rede.

A ferramenta `diet_update_food` também aceita os IDs `taco:` do próprio diário.
A correção substitui os dados atuais, preserva a referência original e retorna
`provenance.modified_by=user`, separadamente de `reference_source` e
`reference_catalog`. Isso não modifica a publicação da TACO nem outras contas.
A tabela completa e sua referência acompanham o backup do SQLite. Reabrir ou
restaurar não acrescenta alimentos da versão atual do executável.
