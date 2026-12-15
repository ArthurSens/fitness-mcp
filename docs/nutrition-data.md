# Dados nutricionais

Fonte: **Tabela Brasileira de Composição de Alimentos (TACO), 4ª edição revisada e ampliada. NEPA/Unicamp, Campinas, 2011.**

- Publicação oficial: https://nepa.unicamp.br/publicacoes/
- Excel indicado pela publicação: https://www.nepa.unicamp.br/arquivo/uploads/taco-4a-edicao/taco-4a-edicao-2/
- PDF oficial: https://nepa.unicamp.br/wp-content/uploads/sites/27/2023/10/taco_4_edicao_ampliada_e_revisada.pdf
- SHA-256 do Excel: `a66b8ec528daeabc63bc2b015fc9bd8c6d76b941c2fc0ed93a4311d449302d14`.

A publicação permite reprodução total ou parcial desde que a fonte seja citada. Esta atribuição cobre o subconjunto de composição nutricional distribuído em `internal/diet/catalog/foods.json`. O catálogo não é uma base criada pelo autor deste MCP.

## Importação

O arquivo fornecido como quarta edição contém uma aba nomeada `CMVCol taco3`. Foram importadas as 597 linhas com código numérico e descrição, usando as colunas de kcal, proteína, carboidratos, fibra alimentar, cálcio, vitamina C, potássio e ferro. IDs são `taco:` seguidos do código original, sem renumeração por ordem de busca.

A planilha fixada não contém vitamina B12. Esse campo permanece `null` na TACO;
não se presume zero nem se completa um registro TACO com valores de outra tabela.

A aba `AGtaco3` fornece ácidos graxos para um subconjunto do catálogo. As 423
linhas são associadas por código e descrição normalizada (caixa/espaços), nunca
pela posição das linhas. Há uma divergência no código 540: `L` na composição
principal e `Feijoada` na aba de ácidos graxos. Esse item conserva os dados
anteriores e não recebe frações de um alimento com descrição diferente.

`saturated_fat_g` vem da coluna de saturados; `unsaturated_fat_g` é a soma de
monoinsaturados e poli-insaturados da mesma linha, em g/100 g e com uma casa
decimal. Se qualquer componente estiver ausente, os insaturados ficam `null`.
Há 422 alimentos com saturados conhecidos e 421 com insaturados calculáveis.
`Tr` contribui como zero aproximado; se a soma dos insaturados for zero e algum
componente for traço, o resultado também recebe `trace_nutrients`. Uma soma
positiva inclui a contribuição de traço aproximada a zero na precisão publicada.

O importador verifica o hash do Excel antes da leitura. Para reproduzir, baixe o arquivo oficial, instale `openpyxl` em um ambiente Python isolado e execute:

```sh
python scripts/import_taco.py /caminho/taco.xlsx
go test ./internal/diet/catalog
```

O Excel não é incluído no Git. O JSON gerado é incorporado ao executável para a carga inicial offline. Depois
da criação, os cálculos consultam somente o SQLite.

Os números usam a precisão publicada: kcal, cálcio (mg) e potássio (mg) inteiros;
gramas, vitamina C (mg) e ferro (mg) com uma casa decimal. Quatro resíduos negativos de carboidrato por diferença, menores que 0,05 g em magnitude, arredondam para zero nessa precisão: códigos 288, 322, 337 e 400. Cadastros personalizados preservam a precisão informada pela fonte, inclusive B12 em microgramas.

- `Tr` é zero aproximado, com marcador `trace_nutrients`.
- `NA` (não aplicável) tem contribuição zero, com marcador `not_applicable_nutrients`. Não é classificado como zero analítico medido.
- Ausentes, `*` e outros marcadores de indisponibilidade previstos permanecem `null`. Um formato ou marcador novo interrompe a importação.

A energia vem da coluna kcal. Fibras não são somadas novamente ao carboidrato e não se calcula energia a partir da soma dos macros.

## Bases e unidades

O catálogo opcional adicional permite alimentos com IDs `custom:`. Cada alimento
precisa de `id`, `name` e uma base nutricional. O formato `per_100g`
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
proteínas, carboidratos, lipídios saturados e insaturados,
fibras e os cinco micronutrientes abaixo são
opcionais. Não informe as duas
bases simultaneamente. A TACO incorporada mantém sua base original por 100 g;
entradas sem calorias continuam pesquisáveis, mas não podem ser consumidas.

| Campo opcional | Nutriente | Unidade |
| --- | --- | --- |
| `calcium_mg` | Cálcio | mg |
| `vitamin_b12_ug` | Vitamina B12 | µg |
| `vitamin_c_mg` | Vitamina C | mg |
| `potassium_mg` | Potássio | mg |
| `iron_mg` | Ferro | mg |

Os campos são aceitos tanto em `nutrition_basis.nutrients` quanto em `per_100g`,
com valores finitos e não negativos. Zero explícito é preservado; omissão/null
significa desconhecido. B12 usa µg, sem conversão implícita de mg. Nenhum outro
micronutriente foi incluído nesta etapa.

Exemplo **fictício** de base em ml com os cinco campos:

```json
{
  "quantity": 200,
  "unit": "ml",
  "nutrients": {
    "calories_kcal": 100,
    "calcium_mg": 200,
    "vitamin_b12_ug": 0.8,
    "vitamin_c_mg": 12,
    "potassium_mg": 300,
    "iron_mg": 2
  }
}
```

`diet_create_food` e `diet_update_food` recebem a composição na base do alimento.
`diet_record_meal` continua recebendo somente IDs, quantidades e unidades dos itens:
o servidor calcula os cinco micronutrientes e os salva por item e no total da
refeição, com a mesma origem e versão do alimento. Não é necessário duplicar
composição nutricional no pedido de registro. Corrigir um cadastro substitui seus
dados completos; preserve campos conhecidos que devam continuar no alimento.

## Lipídios saturados e insaturados

`saturated_fat_g` e `unsaturated_fat_g` informam lipídios saturados e insaturados
em **gramas**. São opcionais nas duas bases nutricionais, calculados conforme a
quantidade consumida e preservados nos snapshots e totais.

Use insaturados explicitamente informados pela fonte ou a soma de mono e
poli-insaturados conhecidos na mesma fonte, preparo e base. Se algum componente
for desconhecido, a soma fica desconhecida. As calorias vêm da fonte nutricional,
sem inferência a partir da composição de lipídios. Cada classe é independente:
a ausência de uma não apaga a outra nem impede o registro da refeição.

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
não houve consumo. Calorias completas não tornam os macros nem os micronutrientes completos.

`complete` indica calorias, proteínas, carboidratos, lipídios saturados,
insaturados e fibras conhecidos. Os cinco micronutrientes são opcionais e
independentes desse indicador. Consulte valores individuais e `partial_nutrients`
para avaliar os totais.

## USDA FoodData Central

O catálogo `internal/diet/catalog/usda.json` incorpora **8.217 alimentos**:
424 de Foundation Foods (arquivo de 29/10/2026) e 7.793 de SR Legacy
(edição final de abril/2018). Com os 597 da TACO, são **8.814 alimentos**.
Não inclui os conjuntos Branded, FNDDS ou Experimental Foods.

Fonte: U.S. Department of Agriculture, Agricultural Research Service,
Beltsville Human Nutrition Research Center. FoodData Central. Consultado em
15/12/2026. Dados em domínio público, publicados sob **CC0 1.0**:
[licenciamento](https://fdc.nal.usda.gov/),
[downloads oficiais](https://fdc.nal.usda.gov/download-datasets/) e
[documentação Foundation Foods](https://fdc.nal.usda.gov/Foundation_Foods_Documentation/).

Arquivos de entrada fixados (não incluídos no Git):

| Conjunto | Arquivo oficial | SHA-256 do ZIP |
| --- | --- | --- |
| Foundation | [FoodData_Central_foundation_food_json_2026-10-29.zip](https://fdc.nal.usda.gov/fdc-datasets/FoodData_Central_foundation_food_json_2026-10-29.zip) | `dd414cc9f1a132626bad354ef6655972c78b44aff14f16114dc899708663c579` |
| SR Legacy | [FoodData_Central_sr_legacy_food_json_2018-04.zip](https://fdc.nal.usda.gov/fdc-datasets/FoodData_Central_sr_legacy_food_json_2018-04.zip) | `0fe8ae486a2c8eb42cb96413f058deb51863a46c8fb8eeb4b1fb45006dd338ef` |

O importador em Go verifica hashes, tipo de conjunto, contagens, IDs duplicados,
unidades e validade dos nutrientes. Para reproduzir, baixe os dois ZIPs acima e execute
na raiz do repositório:

```sh
go run ./scripts/import-usda -foundation /caminho/foundation.zip -legacy /caminho/legacy.zip
```

IDs são `usda:<fdcId>`; nomes e grupos permanecem em inglês, como publicados.
Buscas por nome usam esses termos; não há tradução automática. Cada registro
informa conjunto, versão do download e URL oficial em `source`, preservados nos
itens de refeições. Registros de fontes distintas permanecem separados.
O servidor não precisa de chave de API, rede ou arquivos de entrada em execução.

Os nutrientes representam 100 g da parte descrita na fonte (incluindo descrições
especiais, como alimentos em base seca). O mapeamento usa IDs de nutrientes USDA:

| Campo | ID USDA | Unidade |
| --- | --- | --- |
| Calorias | 2048, depois 2047, depois 1008 | kcal |
| Proteína / carboidratos por diferença | 1003 / 1005 | g |
| Fibra / saturados | 1079 / 1258 | g |
| Cálcio / ferro / potássio / vitamina C | 1087 / 1089 / 1092 / 1162 | mg |
| Vitamina B12 | 1178 | µg |
| Insaturados | soma de 1292 (mono) + 1293 (poli), somente com ambos conhecidos | g |

A energia prioriza o valor publicado com fatores específicos de Atwater (2048),
depois os gerais (2047), depois a energia legada em kcal (1008). Não se recalcula
energia por macros nem se usa kJ como kcal. O modelo atual usa apenas saturados e insaturados; lipídios totais (1004) não são exportados.
São preservados os valores publicados, inclusive zeros explícitos; ausências
continuam desconhecidas. Os 50 registros Foundation sem calorias continuam
pesquisáveis, mas não podem ser usados em cálculos até haver calorias conhecidas,
seguindo a regra já aplicada à TACO.

Dez registros Foundation publicam carboidratos por diferença negativos (IDs
2727566–2727571, 2727575–2727576, 2747656 e 2747673). Apenas esse campo fica
indisponível no catálogo, sem convertê-lo em zero; cálculos indicam
`carbohydrates_g` como parcial. Os demais dados desses registros são preservados.
Não se preenchem lacunas usando outro alimento ou outra tabela.

## Alimentos cadastrados pelo MCP

`diet_create_food` e `diet_update_food` persistem alimentos personalizados no
SQLite do diário. TACO, USDA e o arquivo adicional também são copiados para esse
banco na criação. Cada cadastro personalizado tem ID
`custom:<uuid>`, versão, origem, datas e base nutricional. A busca e o cálculo
consultam somente os registros daquele diário a cada chamada. `complete=false` informa calorias/macros/fibras ausentes,
mas não bloqueia refeições que tenham calorias. Esses valores não herdam a
atribuição à TACO.

A skill pesquisa no catálogo existente, depois na
[TBCA](https://www.tbca.net.br/base-dados/composicao_alimentos.php) e no
[USDA FoodData Central](https://fdc.nal.usda.gov/) para alimentos naturais.
Para industrializados, usa rótulo e fabricante oficial. A pesquisa é feita
pelo cliente, que cadastra os dados e sua fonte no MCP; o servidor não navega
nem importa dados automaticamente da internet.

TACO e USDA FoodData Central são embutidas no executável e copiadas para o
SQLite ao criar um diário. As consultas carregam o catálogo privado em memória,
sem rede. A TBCA continua sendo referência externa de pesquisa. Bancos existentes
não são repopulados: atualizar o executável não adiciona a USDA a esses diários
nem reescreve refeições salvas.

A correção exige versão atual e não modifica refeições salvas. Um recálculo
explícito dos itens usa o catálogo atual. Alterar apenas notas/horário preserva
o snapshot, inclusive valores desconhecidos. As chaves de idempotência e os
registros salvos são preservados.

## Armazenamento e apresentação

O SQLite do diário armazena composição nutricional, fontes, versões e snapshots
em JSON. O schema atual é **2**. A abertura valida o schema e a conclusão do
provisionamento antes de disponibilizar os dados. A referência nutricional é
copiada para o catálogo privado durante a criação do diário.

As tabelas mostram uma única coluna “Lipídios”, somando as contribuições conhecidas
de saturados e insaturados, com dados ausentes e parciais identificados. Gráficos agrupam as duas
classes em uma única barra “Lipídios”, com segmentos amarelos em tons próximos.
A soma de apresentação preserva contribuições desconhecidas e parciais. Na pizza,
os dois setores são adjacentes e a legenda agrupa os valores em “Lipídios”. Os critérios de
escolha de receitas permanecem os mesmos.

## Inventário e cálculo de sugestões

`diet_calculate_nutrients` usa o mesmo catálogo e cálculo do registro de refeições,
mas retorna somente os ingredientes calculados e seus totais, sem escrita.
O resultado é determinístico para as mesmas quantidades e dados do catálogo;
atualizar um cadastro pode alterar cálculos futuros. As regras de unidades,
fontes, estimativas e nutrientes ausentes são as mesmas do diário.

O inventário de disponibilidade fica em tabelas adicionais `inventory` e
`inventory_requests`, no mesmo SQLite, criadas transacionalmente com o diário.
O inventário não guarda quantidades nem composição e não é alterado pelo diário.
Remoções mantêm tombstones; as operações guardam seus resultados para que um retry
antigo não ressuscite um alimento removido depois. Reutilizar chave com outro
conteúdo é recusado. `updated_at` informa a última declaração, não frescor físico.

## Cópias privadas e correções

Cada diário mantém seu catálogo privado no SQLite. A carga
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
